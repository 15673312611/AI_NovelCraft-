package handlers

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"reflect"
	"sort"
	"strings"

	"novel-backend-go/internal/service"
)

// The model describes changes, never the replacement state. Omitted fields
// inherit their exact previous value; arrays below contain additions.
type LedgerDelta struct {
	SchemaVersion  int               `json:"schemaVersion"`
	ChapterSummary string            `json:"chapterSummary"`
	Changes        []LedgerChange    `json:"changes"`
	Entities       []LedgerEntity    `json:"entities,omitempty"`
	EndScenes      *[]LedgerEndScene `json:"endScenes,omitempty"`
}

type LedgerChange struct {
	Type           string                   `json:"type"`
	Action         string                   `json:"action,omitempty"`
	Evidence       string                   `json:"evidence"`
	Scene          string                   `json:"scene"` // PRESENT / MENTIONED / FLASHBACK / DREAM
	Certainty      string                   `json:"certainty"`
	PreviousValue  *string                  `json:"previousValue,omitempty"` // Optional compare-before-write for fact replacements.
	PreviousHash   string                   `json:"previousHash,omitempty"`
	ClearCondition bool                     `json:"clearCondition,omitempty"`
	Character      *LedgerCharacterChange   `json:"character,omitempty"`
	Protagonist    *LedgerProtagonistChange `json:"protagonist,omitempty"`
	Fact           *StoryFact               `json:"fact,omitempty"`
	Crisis         *LedgerCrisisChange      `json:"crisis,omitempty"`
	Seed           *LedgerSeedChange        `json:"seed,omitempty"`
	Text           string                   `json:"text,omitempty"`
}

type LedgerCharacterChange struct {
	ID         string   `json:"id,omitempty"`
	Name       string   `json:"name,omitempty"`
	Aliases    []string `json:"aliases,omitempty"`
	RoleType   *string  `json:"roleType,omitempty"`
	Status     *string  `json:"status,omitempty"`
	LifeState  *string  `json:"lifeState,omitempty"`
	Location   *string  `json:"location,omitempty"`
	Attitude   *string  `json:"attitude,omitempty"`
	KnownTruth *string  `json:"knownTruth,omitempty"`
}

type LedgerProtagonistChange struct {
	Name              *string  `json:"name,omitempty"`
	PublicIdentity    *string  `json:"publicIdentity,omitempty"`
	RevealedSkills    []string `json:"revealedSkills,omitempty"`
	HiddenCards       []string `json:"hiddenCards,omitempty"`
	RevealHiddenCards []string `json:"revealHiddenCards,omitempty"`
	RemoveHiddenCards []string `json:"removeHiddenCards,omitempty"`
}

type LedgerCrisisChange struct {
	ID              string   `json:"id,omitempty"`
	Description     *string  `json:"description,omitempty"`
	Urgency         *string  `json:"urgency,omitempty"`
	Status          *string  `json:"status,omitempty"`
	RelatedEntities []string `json:"relatedEntities,omitempty"`
}

type LedgerSeedChange struct {
	ID              string   `json:"id,omitempty"`
	Clue            *string  `json:"clue,omitempty"`
	Status          *string  `json:"status,omitempty"`
	RelatedEntities []string `json:"relatedEntities,omitempty"`
}

func stableLedgerID(prefix, name string) string {
	hash := sha256.Sum256([]byte(strings.TrimSpace(name)))
	return fmt.Sprintf("%s_%x", prefix, hash[:8])
}

func ledgerStrings(groups ...[]string) []string {
	result := []string{}
	seen := map[string]bool{}
	for _, group := range groups {
		for _, value := range group {
			value = strings.TrimSpace(value)
			if value != "" && !seen[value] {
				result = append(result, value)
				seen[value] = true
			}
		}
	}
	return result
}

func characterMatches(query, name string, char CharacterLedger) bool {
	for _, candidate := range append([]string{name}, char.Aliases...) {
		if candidate != "" && strings.Contains(query, candidate) {
			return true
		}
	}
	return false
}

// Clone before reducing/projecting: a failed batch must not mutate its input.
func cloneNarrativeLedger(ledger NarrativeLedger) NarrativeLedger {
	data, _ := json.Marshal(ledger)
	var result NarrativeLedger
	_ = json.Unmarshal(data, &result)
	if result.Characters == nil {
		result.Characters = map[string]CharacterLedger{}
	}
	return result
}

func normalizeLedger(ledger NarrativeLedger) NarrativeLedger {
	ledger = cloneNarrativeLedger(ledger)
	for name, char := range ledger.Characters {
		if char.ID == "" {
			char.ID = stableLedgerID("char", name)
		}
		// Legacy EXITED also meant retirement, and may have been a keyword
		// false positive. Never turn it into a confirmed death during migration.
		if char.LifeState == "" {
			char.LifeState = "UNKNOWN"
		}
		for _, fact := range ledger.Facts {
			// v2 identity is changed only by a character operation. A claim's
			// search aliases must never silently become confirmed identity.
			if ledger.SchemaVersion < 2 && fact.Entity == name && enumLedgerValue(fact.Certainty, "explicit", "author_override") {
				char.Aliases = ledgerStrings(char.Aliases, fact.Aliases)
			}
		}
		ledger.Characters[name] = char
	}
	for i := range ledger.Crises {
		if ledger.Crises[i].ID == "" {
			ledger.Crises[i].ID = stableLedgerID("crisis", ledger.Crises[i].Description)
		}
		if ledger.Crises[i].Status == "" {
			ledger.Crises[i].Status = "OPEN"
		}
	}
	for i := range ledger.SeedBank {
		if ledger.SeedBank[i].ID == "" {
			ledger.SeedBank[i].ID = stableLedgerID("seed", ledger.SeedBank[i].Clue)
		}
	}
	normalizeLedgerEntities(&ledger)
	return ledger
}

// Excerpts help recall, but are not a condition for committing story memory.
// Prefer the saved text when it matches; otherwise retain the model's excerpt.
// Chapter and revision provenance are assigned separately by the program.
func ledgerEvidenceExcerpt(content, excerpt string) string {
	if quote, ok := service.SavedProseEvidence(content, excerpt); ok {
		return quote
	}
	return strings.TrimSpace(excerpt)
}

func decodeLedgerDelta(raw string) (LedgerDelta, error) {
	var delta LedgerDelta
	extracted := extractJSONPayload(raw)
	payload, err := normalizeLedgerExtractionMetadata(extracted)
	if err != nil {
		return delta, fmt.Errorf("记忆增量格式错误：%s", service.FormatJSONSyntaxError(extracted, err))
	}
	var wire struct {
		SchemaVersion  int               `json:"schemaVersion"`
		ChapterSummary string            `json:"chapterSummary"`
		Changes        []json.RawMessage `json:"changes"`
		Entities       []LedgerEntity    `json:"entities,omitempty"`
		EndScenes      *[]LedgerEndScene `json:"endScenes,omitempty"`
	}
	decoder := json.NewDecoder(strings.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&wire); err != nil {
		return delta, fmt.Errorf("记忆增量格式错误：%s", service.FormatJSONSyntaxError(payload, err))
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return delta, fmt.Errorf("记忆增量包含额外内容")
	}
	delta.SchemaVersion, delta.ChapterSummary = wire.SchemaVersion, wire.ChapterSummary
	delta.Entities, delta.EndScenes = wire.Entities, wire.EndScenes
	if wire.Changes != nil {
		delta.Changes = make([]LedgerChange, 0, len(wire.Changes))
	}
	var firstDecodeErr error
	for i, rawChange := range wire.Changes {
		change, err := decodeLedgerChange(rawChange)
		if err != nil {
			itemErr := fmt.Errorf("记忆增量第%d项格式错误：%w", i+1, err)
			if len(wire.Changes) == 1 {
				return LedgerDelta{}, itemErr
			}
			if firstDecodeErr == nil {
				firstDecodeErr = itemErr
			}
			log.Printf("skip malformed ledger delta item %d/%d: %v", i+1, len(wire.Changes), err)
			continue
		}
		delta.Changes = append(delta.Changes, change)
	}
	if len(wire.Changes) > 0 && len(delta.Changes) == 0 && firstDecodeErr != nil {
		return LedgerDelta{}, firstDecodeErr
	}
	if delta.SchemaVersion != 2 || delta.Changes == nil || strings.TrimSpace(delta.ChapterSummary) == "" {
		return delta, fmt.Errorf("记忆增量须包含 schemaVersion:2、changes 数组和本章摘要")
	}
	return delta, nil
}

// Models sometimes attach explanatory or computed metadata to otherwise valid
// operations. Remove only explicitly recognized annotations inside changes,
// keeping top-level schema validation intact.
func normalizeLedgerExtractionMetadata(raw string) (string, error) {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return "", err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return "", fmt.Errorf("记忆增量包含额外内容")
	}
	var clean func(any, bool)
	clean = func(value any, insideChanges bool) {
		switch value := value.(type) {
		case map[string]any:
			delete(value, "cue")
			if insideChanges {
				for _, key := range []string{"reason", "note", "comment", "explanation", "lastAppearedChapter", "lastChangedChapter", "sourceChapter", "sourceHash"} {
					delete(value, key)
				}
			}
			for key, nested := range value {
				clean(nested, insideChanges || key == "changes")
			}
		case []any:
			for _, nested := range value {
				clean(nested, insideChanges)
			}
		}
	}
	clean(value, false)
	encoded, err := json.Marshal(value)
	return string(encoded), err
}

// Accept only unambiguous string or {text:string} aliases from older/custom
// prompts, as well as compare-before-write fields placed inside fact. Unknown
// keys and mixed payloads remain invalid.
func decodeLedgerChange(raw json.RawMessage) (LedgerChange, error) {
	type canonicalChange LedgerChange
	type factWire struct {
		StoryFact
		PreviousValue  *string `json:"previousValue,omitempty"`
		PreviousHash   string  `json:"previousHash,omitempty"`
		ClearCondition bool    `json:"clearCondition,omitempty"`
	}
	var wire struct {
		canonicalChange
		Fact        *factWire       `json:"fact,omitempty"`
		ID          *string         `json:"id"`
		Milestone   json.RawMessage `json:"milestone"`
		Anchor      json.RawMessage `json:"anchor"`
		Perspective *string         `json:"perspective"`
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&wire); err != nil {
		return LedgerChange{}, err
	}
	change := LedgerChange(wire.canonicalChange)
	if wire.Fact != nil {
		fact := wire.Fact.StoryFact
		change.Fact = &fact
		if change.PreviousValue == nil && wire.Fact.PreviousValue != nil {
			change.PreviousValue = wire.Fact.PreviousValue
		}
		if change.PreviousHash == "" && strings.TrimSpace(wire.Fact.PreviousHash) != "" {
			change.PreviousHash = strings.TrimSpace(wire.Fact.PreviousHash)
		}
		if wire.Fact.ClearCondition {
			change.ClearCondition = true
		}
	}
	// A few models put the target ID next to type. It has one unambiguous
	// meaning only for an existing object payload; conflicting IDs still fail.
	if wire.ID != nil {
		var target *string
		switch change.Type {
		case "character":
			if change.Character != nil {
				target = &change.Character.ID
			}
		case "fact":
			if change.Fact != nil {
				target = &change.Fact.ID
			}
		case "crisis":
			if change.Crisis != nil {
				target = &change.Crisis.ID
			}
		case "seed":
			if change.Seed != nil {
				target = &change.Seed.ID
			}
		}
		if target == nil {
			return LedgerChange{}, fmt.Errorf("id 须放在 character/fact/crisis/seed 载荷内")
		}
		id := strings.TrimSpace(*wire.ID)
		if *target != "" && id != "" && *target != id {
			return LedgerChange{}, fmt.Errorf("外层 id 与载荷 id 不一致")
		}
		if *target == "" {
			*target = id
		}
	}
	// Some models place the fact's observer alongside scene/certainty. This
	// is an unambiguous alias only for fact operations; preserve its scope.
	if wire.Perspective != nil {
		if change.Type != "fact" || change.Fact == nil {
			return LedgerChange{}, fmt.Errorf("perspective 仅用于 fact，请将说法或推测写入 fact 对象")
		}
		fact := *change.Fact
		observer := strings.TrimSpace(*wire.Perspective)
		if strings.TrimSpace(fact.Perspective) != "" && observer != "" && strings.TrimSpace(fact.Perspective) != observer {
			return LedgerChange{}, fmt.Errorf("外层 perspective 与 fact.perspective 不一致")
		}
		if strings.TrimSpace(fact.Perspective) == "" {
			fact.Perspective = observer
		}
		change.Fact = &fact
	}
	if wire.Milestone == nil && wire.Anchor == nil {
		return change, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return LedgerChange{}, err
	}
	_, hasText := fields["text"]
	if wire.Milestone != nil && wire.Anchor != nil || hasText {
		return LedgerChange{}, fmt.Errorf("anchor/milestone 只能使用一个 text 字符串，不能同时提供多个载荷")
	}
	payload := wire.Milestone
	if payload != nil && change.Type != "milestone" || wire.Anchor != nil && change.Type != "anchor" {
		return LedgerChange{}, fmt.Errorf("anchor/milestone 载荷与 type 不一致，请改用 text 字符串")
	}
	if payload == nil {
		payload = wire.Anchor
	}
	var text string
	if err := json.Unmarshal(payload, &text); err != nil {
		var object struct {
			Text string `json:"text"`
		}
		decoder := json.NewDecoder(strings.NewReader(string(payload)))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&object); err != nil {
			return LedgerChange{}, fmt.Errorf("anchor/milestone 须改用 text 字符串：%w", err)
		}
		text = object.Text
	}
	if strings.TrimSpace(text) == "" {
		return LedgerChange{}, fmt.Errorf("anchor/milestone 的 text 不能为空")
	}
	change.Text = text
	return change, nil
}

func enumLedgerValue(value string, allowed ...string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}

func resolveLedgerCharacter(ledger NarrativeLedger, patch LedgerCharacterChange) (string, CharacterLedger, bool, error) {
	names := []string{}
	for name, char := range ledger.Characters {
		if (patch.ID != "" && char.ID == patch.ID) || (patch.Name != "" &&
			(patch.Name == name || containsLedgerString(char.Aliases, patch.Name))) {
			names = append(names, name)
		}
		for _, alias := range patch.Aliases {
			if alias == name || containsLedgerString(char.Aliases, alias) {
				names = append(names, name)
			}
		}
	}
	entityNames := []string{}
	for name, entity := range ledger.Entities {
		if (patch.ID != "" && entity.ID == patch.ID) || (patch.Name != "" &&
			(patch.Name == name || patch.Name == entity.Name || containsLedgerString(entity.Aliases, patch.Name))) {
			entityNames = append(entityNames, name)
		}
		for _, alias := range patch.Aliases {
			if alias == name || alias == entity.Name || containsLedgerString(entity.Aliases, alias) {
				entityNames = append(entityNames, name)
			}
		}
	}
	entityNames = ledgerStrings(entityNames)
	if len(entityNames) > 1 {
		return "", CharacterLedger{}, false, fmt.Errorf("人物名或别名指向多个登记实体，不能自动合并")
	}
	names = ledgerStrings(names)
	if len(names) > 1 {
		return "", CharacterLedger{}, false, fmt.Errorf("人物名或别名指向多个旧人物，不能自动合并")
	}
	if len(names) == 1 {
		char := ledger.Characters[names[0]]
		if len(entityNames) == 1 && entityNames[0] != names[0] {
			return "", CharacterLedger{}, false, fmt.Errorf("人物 ID 与登记实体姓名/别名不一致")
		}
		if patch.ID != "" && patch.ID != char.ID {
			return "", char, false, fmt.Errorf("人物 ID 与姓名/别名不一致")
		}
		return names[0], char, true, nil
	}
	if len(entityNames) == 1 {
		name := entityNames[0]
		entity := ledger.Entities[name]
		if patch.ID != "" && patch.ID != entity.ID {
			return "", CharacterLedger{}, false, fmt.Errorf("人物 ID 与登记实体不一致")
		}
		if patch.Name != "" && patch.Name != entity.Name && !containsLedgerString(entity.Aliases, patch.Name) {
			return "", CharacterLedger{}, false, fmt.Errorf("人物姓名与登记实体不一致")
		}
		return name, CharacterLedger{ID: entity.ID, Aliases: append([]string(nil), entity.Aliases...), LifeState: "UNKNOWN", RoleType: "ACTIVE"}, false, nil
	}
	if patch.ID != "" {
		return "", CharacterLedger{}, false, fmt.Errorf("未知人物 ID %s；新人物须省略 ID 并提供姓名", patch.ID)
	}
	if strings.TrimSpace(patch.Name) == "" {
		return "", CharacterLedger{}, false, fmt.Errorf("新人物缺少姓名")
	}
	return patch.Name, CharacterLedger{ID: stableLedgerID("char", patch.Name), LifeState: "UNKNOWN", RoleType: "ACTIVE"}, false, nil
}

func containsLedgerString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func applyLedgerCharacter(ledger *NarrativeLedger, change LedgerChange, chapter int, content string) error {
	p := *change.Character
	if p.RoleType != nil {
		v := strings.ToUpper(strings.TrimSpace(*p.RoleType))
		p.RoleType = &v
	}
	if p.Status != nil {
		v := strings.ToUpper(strings.TrimSpace(*p.Status))
		p.Status = &v
	}
	if p.LifeState != nil {
		v := strings.ToUpper(strings.TrimSpace(*p.LifeState))
		p.LifeState = &v
	}
	name, char, exists, err := resolveLedgerCharacter(*ledger, p)
	if err != nil {
		return err
	}
	prior := char
	if change.Scene == "DREAM" || change.Scene == "FLASHBACK" {
		// Historical appearances cannot update today's location/knowledge/life.
		if p.Status != nil || p.Location != nil || p.KnownTruth != nil || p.Attitude != nil || p.LifeState != nil {
			return fmt.Errorf("回忆/梦境不能覆盖 %s 的当前状态，应记录有范围的 fact", name)
		}
	}
	if change.Action != "" && !enumLedgerValue(change.Action, "revive", "reveal_alive") {
		return fmt.Errorf("未知人物操作 %s", change.Action)
	}
	if change.Action != "" && (change.Scene != "PRESENT" || p.LifeState == nil || *p.LifeState != "ALIVE") {
		return fmt.Errorf("复活/假死揭晓须有当前场景与 ALIVE 状态")
	}
	if char.LifeState == "DEAD" && (change.Scene == "PRESENT" || (p.LifeState != nil && *p.LifeState != "DEAD")) && change.Action == "" {
		return fmt.Errorf("已确认死亡人物 %s 再次出场，缺少明确复活/假死揭晓证据", name)
	}
	for _, field := range []struct {
		value *string
		valid []string
	}{{p.RoleType, []string{"CORE", "ACTIVE", "PASSING"}}, {p.Status, []string{"ACTIVE", "DORMANT", "EXITED"}}, {p.LifeState, []string{"ALIVE", "DEAD", "MISSING", "UNKNOWN"}}} {
		if field.value != nil && !enumLedgerValue(*field.value, field.valid...) {
			return fmt.Errorf("人物 %s 的枚举值无效：%s", name, *field.value)
		}
	}
	char.Aliases = ledgerStrings(char.Aliases, p.Aliases)
	if p.Name != "" && p.Name != name {
		char.Aliases = ledgerStrings(char.Aliases, []string{p.Name})
	}
	if p.RoleType != nil {
		char.RoleType = *p.RoleType
	}
	if p.Status != nil {
		char.Status = *p.Status
	}
	if p.LifeState != nil {
		char.LifeState = *p.LifeState
	}
	if p.Location != nil {
		char.Location = *p.Location
	}
	if p.Attitude != nil {
		char.Attitude = *p.Attitude
	}
	if p.KnownTruth != nil {
		char.KnownTruth = *p.KnownTruth
	}
	if change.Scene == "PRESENT" {
		char.LastAppearedChapter = chapter
		if char.LifeState == "UNKNOWN" {
			char.LifeState = "ALIVE"
		}
		if p.Status == nil && char.LifeState == "ALIVE" {
			char.Status = "ACTIVE"
		}
	}
	if char.LifeState == "DEAD" {
		char.Status = "EXITED"
	}
	if !exists || !reflect.DeepEqual(char, prior) {
		char.LastChangedChapter, char.Evidence = chapter, change.Evidence
	}
	ledger.Characters[name] = char
	// A later alias/attitude update must not replace the evidence establishing
	// life state. Keep that constraint in the existing fact store as well.
	if char.LifeState != "UNKNOWN" && (prior.LifeState != char.LifeState || (p.LifeState != nil && *p.LifeState != "UNKNOWN")) {
		putLedgerFact(ledger, StoryFact{Entity: name, Aliases: char.Aliases, Kind: "生死", Value: char.LifeState, Evidence: change.Evidence, Certainty: "explicit", SourceChapter: chapter, SourceHash: service.ContentHash(content), Scene: change.Scene})
	}
	return nil
}

func applyLedgerProtagonist(ledger *NarrativeLedger, p LedgerProtagonistChange) error {
	if p.Name != nil && strings.TrimSpace(*p.Name) != "" {
		// The extraction model can misread a protagonist's name in a later
		// chapter. A memory sync must not fail (and block writing) because of
		// that noisy field. The persisted protagonist is the authoritative name;
		// keep it and continue applying the other validated changes.
		if ledger.Protagonist.Name != "" && ledger.Protagonist.Name != "主角" && ledger.Protagonist.Name != *p.Name {
			// Ignore the conflicting name. An explicit author override is the
			// appropriate path for a real rename.
		} else {
			ledger.Protagonist.Name = *p.Name
		}
	}
	if p.PublicIdentity != nil {
		ledger.Protagonist.PublicIdentity = *p.PublicIdentity
	}
	ledger.Protagonist.HiddenCards = ledgerStrings(ledger.Protagonist.HiddenCards, p.HiddenCards)
	for _, card := range ledgerStrings(p.RevealHiddenCards, p.RemoveHiddenCards) {
		if !containsLedgerString(ledger.Protagonist.HiddenCards, card) && !containsLedgerString(ledger.Protagonist.RevealedSkills, card) {
			return fmt.Errorf("移除未知底牌 %s", card)
		}
		remaining := []string{}
		for _, existing := range ledger.Protagonist.HiddenCards {
			if existing != card {
				remaining = append(remaining, existing)
			}
		}
		ledger.Protagonist.HiddenCards = remaining
	}
	ledger.Protagonist.RevealedSkills = ledgerStrings(ledger.Protagonist.RevealedSkills, p.RevealedSkills, p.RevealHiddenCards)
	return nil
}

func applyLedgerCrisis(ledger *NarrativeLedger, change LedgerChange, chapter int) error {
	p := change.Crisis
	index := -1
	for i, crisis := range ledger.Crises {
		if (p.ID != "" && crisis.ID == p.ID) || (p.ID == "" && p.Description != nil && crisis.Description == *p.Description) {
			index = i
			break
		}
	}
	if index < 0 && p.Description != nil {
		for i, crisis := range ledger.Crises {
			if strings.TrimSpace(crisis.Description) == strings.TrimSpace(*p.Description) {
				index = i
				break
			}
		}
	}
	if change.Action != "" && change.Action != "reopen" {
		return fmt.Errorf("未知危机操作")
	}
	if index < 0 {
		if p.Description == nil || strings.TrimSpace(*p.Description) == "" {
			return fmt.Errorf("新危机缺少 description")
		}
		id := p.ID
		if id == "" {
			id = stableLedgerID("crisis", *p.Description)
		}
		ledger.Crises = append(ledger.Crises, CrisisLedger{ID: id, IntroducedChapter: chapter, Urgency: "MEDIUM", Status: "OPEN"})
		index = len(ledger.Crises) - 1
	}
	c := ledger.Crises[index]
	if p.Status != nil {
		status := strings.ToUpper(strings.TrimSpace(*p.Status))
		if !enumLedgerValue(status, "OPEN", "RESOLVED") {
			return fmt.Errorf("危机状态无效")
		}
		if c.Status == "RESOLVED" && status == "OPEN" && change.Action != "reopen" {
			return fmt.Errorf("已解决危机不能无理由重启")
		}
		c.Status = status
	}
	if p.Urgency != nil {
		urgency := strings.ToUpper(strings.TrimSpace(*p.Urgency))
		if !enumLedgerValue(urgency, "HIGH", "MEDIUM", "LOW") {
			return fmt.Errorf("危机紧迫度无效")
		}
		c.Urgency = urgency
	}
	if p.Description != nil {
		c.Description = *p.Description
	}
	c.LastChangedChapter, c.Evidence = chapter, change.Evidence
	c.RelatedEntities = ledgerStrings(c.RelatedEntities, p.RelatedEntities)
	ledger.Crises[index] = c
	return nil
}

func applyLedgerSeed(ledger *NarrativeLedger, change LedgerChange, chapter int) error {
	p := change.Seed
	index := -1
	for i, seed := range ledger.SeedBank {
		if (p.ID != "" && seed.ID == p.ID) || (p.ID == "" && p.Clue != nil && seed.Clue == *p.Clue) {
			index = i
			break
		}
	}
	if index < 0 && p.Clue != nil {
		for i, seed := range ledger.SeedBank {
			if strings.TrimSpace(seed.Clue) == strings.TrimSpace(*p.Clue) {
				index = i
				break
			}
		}
	}
	if change.Action != "" && change.Action != "reopen" {
		return fmt.Errorf("未知伏笔操作")
	}
	if index < 0 {
		if p.Clue == nil || strings.TrimSpace(*p.Clue) == "" {
			return fmt.Errorf("新伏笔缺少 clue")
		}
		id := p.ID
		if id == "" {
			id = stableLedgerID("seed", *p.Clue)
		}
		ledger.SeedBank = append(ledger.SeedBank, SeedLedger{ID: id, PlantedChapter: chapter, Status: "PENDING"})
		index = len(ledger.SeedBank) - 1
	}
	s := ledger.SeedBank[index]
	if p.Status != nil {
		status := strings.ToUpper(strings.TrimSpace(*p.Status))
		if !enumLedgerValue(status, "PENDING", "ACTIVATED", "RESOLVED", "ABANDONED") {
			return fmt.Errorf("伏笔状态无效")
		}
		if enumLedgerValue(s.Status, "RESOLVED", "ABANDONED") && !enumLedgerValue(status, "RESOLVED", "ABANDONED") && change.Action != "reopen" {
			return fmt.Errorf("已回收/放弃的伏笔不能无理由恢复")
		}
		s.Status = status
	}
	if p.Clue != nil {
		s.Clue = *p.Clue
	}
	s.LastChangedChapter, s.Evidence = chapter, change.Evidence
	s.RelatedEntities = ledgerStrings(s.RelatedEntities, p.RelatedEntities)
	ledger.SeedBank[index] = s
	return nil
}

func storyFactKey(fact StoryFact) string {
	key := strings.TrimSpace(fact.Entity) + "\x00" + factSlot(fact)
	if fact.Certainty == "claim" || fact.Certainty == "inferred" {
		// Beliefs never displace a world fact, and two speakers may disagree.
		key += "\x00" + fact.Certainty + "\x00" + fact.Perspective
	}
	return key
}

func putLedgerFact(ledger *NarrativeLedger, fact StoryFact) {
	fact.Entity = ledgerEntityName(*ledger, fact.Entity)
	fact.Kind = canonicalLedgerKind(fact.Kind)
	if fact.Slot != "" {
		fact.Kind = fact.Slot
	}
	key := storyFactKey(fact)
	for i, prior := range ledger.Facts {
		if storyFactKey(prior) == key {
			fact = inheritLedgerFactMetadata(prior, fact)
			if fact.Value == prior.Value && fact.Removed == prior.Removed && fact.Condition == prior.Condition && fact.Scene == prior.Scene {
				// Repeating a fact is not a new transition and must not keep an
				// ancient event permanently "recent" in every writing prompt.
				fact.SourceChapter, fact.SourceHash, fact.Evidence = prior.SourceChapter, prior.SourceHash, prior.Evidence
			}
			// Keep writes in operation order, including repeated updates within
			// one chapter. Alias consolidation must keep the last actual write.
			ledger.Facts = append(ledger.Facts[:i], ledger.Facts[i+1:]...)
			break
		}
	}
	if fact.ID == "" {
		fact.ID = stableLedgerID("fact", storyFactKey(fact))
	}
	ledger.Facts = append(ledger.Facts, fact)
}

// An alias can be established after a fact using that alias in the same batch.
// Normalize against the final identity map; newer sources/operations win.
func canonicalizeLedgerFacts(ledger *NarrativeLedger) error {
	facts := append([]StoryFact{}, ledger.Facts...)
	sort.SliceStable(facts, func(i, j int) bool { return facts[i].SourceChapter < facts[j].SourceChapter })
	merged := []StoryFact{}
	slots := map[string]int{}
	for _, fact := range facts {
		fact.Kind = canonicalLedgerKind(fact.Kind)
		name, char, exists, err := resolveLedgerCharacter(*ledger, LedgerCharacterChange{Name: fact.Entity})
		if err != nil {
			return err
		}
		if exists {
			fact.Aliases = ledgerStrings(fact.Aliases, char.Aliases, []string{fact.Entity})
			fact.Entity = name
		}
		fact.Entity = ledgerEntityName(*ledger, fact.Entity)
		key := storyFactKey(fact)
		if fact.ID == "" {
			fact.ID = stableLedgerID("fact", key)
		}
		if index, ok := slots[key]; ok {
			fact.ID = merged[index].ID
			fact = inheritLedgerFactMetadata(merged[index], fact)
			merged[index] = fact
		} else {
			slots[key] = len(merged)
			merged = append(merged, fact)
		}
	}
	ledger.Facts = merged
	return nil
}

func applyLedgerDelta(previous NarrativeLedger, delta LedgerDelta, chapter int, content string) (NarrativeLedger, error) {
	ledger := normalizeLedger(previous)
	if err := canonicalizeLedgerFacts(&ledger); err != nil {
		return NarrativeLedger{}, fmt.Errorf("旧人物事实无法合并：%w", err)
	}
	if delta.SchemaVersion != 2 || delta.Changes == nil || strings.TrimSpace(delta.ChapterSummary) == "" {
		return NarrativeLedger{}, fmt.Errorf("不完整的记忆增量")
	}
	if err := applyLedgerEntities(&ledger, delta.Entities); err != nil {
		return NarrativeLedger{}, err
	}
	// The result records only the changes that reached the ledger. Individual
	// invalid items are isolated and skipped so one noisy item cannot block the
	// entire chapter; if every item in a non-empty batch fails, the batch fails.
	changes := make([]LedgerChange, 0, len(delta.Changes))
	var firstItemErr error
	skippedItems := 0
	for i, change := range delta.Changes {
		var beforeItem *NarrativeLedger
		snapshot := func() {
			if beforeItem == nil {
				cloned := cloneNarrativeLedger(ledger)
				beforeItem = &cloned
			}
		}
		skipOrFail := func(err error) {
			if beforeItem != nil {
				ledger = *beforeItem
			}
			wrapped := fmt.Errorf("第%d项 %s 变化被拒绝：%w", i+1, change.Type, err)
			if firstItemErr == nil {
				firstItemErr = wrapped
			}
			skippedItems++
			log.Printf("skip invalid ledger delta item %d/%d (chapter %d): %v", i+1, len(delta.Changes), chapter, err)
		}
		change.Type = strings.ToLower(strings.TrimSpace(change.Type))
		change.Scene = strings.ToUpper(strings.TrimSpace(change.Scene))
		change.Certainty = strings.ToLower(strings.TrimSpace(change.Certainty))
		change.Action = strings.ToLower(strings.TrimSpace(change.Action))
		quote := ledgerEvidenceExcerpt(content, change.Evidence)
		change.Evidence = quote
		if !enumLedgerValue(change.Scene, "PRESENT", "MENTIONED", "FLASHBACK", "DREAM") || !enumLedgerValue(change.Certainty, "explicit", "claim", "inferred") {
			skipOrFail(fmt.Errorf("缺少有效 scene/certainty"))
			continue
		}
		payloads := 0
		for _, exists := range []bool{change.Character != nil, change.Protagonist != nil, change.Fact != nil, change.Crisis != nil, change.Seed != nil, strings.TrimSpace(change.Text) != ""} {
			if exists {
				payloads++
			}
		}
		if payloads != 1 {
			skipOrFail(fmt.Errorf("每项变化须恰有一个对应数据对象"))
			continue
		}
		if change.Type != "fact" {
			change.PreviousValue = nil
			change.PreviousHash = ""
			change.ClearCondition = false
		}
		if change.Type != "fact" && (change.Certainty != "explicit" || change.Scene == "DREAM") {
			skipOrFail(fmt.Errorf("说法、推测或梦境只能记录为有范围的 fact，不能改变世界状态"))
			continue
		}
		var err error
		switch {
		case change.Type == "character" && change.Character != nil:
			err = applyLedgerCharacter(&ledger, change, chapter, content)
		case change.Type == "protagonist" && change.Protagonist != nil:
			if change.Action != "" || change.Scene != "PRESENT" {
				err = fmt.Errorf("主角状态只能由当前明确事件改变")
			} else {
				snapshot()
				err = applyLedgerProtagonist(&ledger, *change.Protagonist)
			}
		case change.Type == "crisis" && change.Crisis != nil:
			if change.Scene == "FLASHBACK" {
				err = fmt.Errorf("回忆不能改变当前危机")
			} else {
				snapshot()
				err = applyLedgerCrisis(&ledger, change, chapter)
			}
		case change.Type == "seed" && change.Seed != nil:
			if change.Scene == "FLASHBACK" {
				err = fmt.Errorf("回忆不能改变当前伏笔，应记录有范围的 fact")
			} else {
				snapshot()
				err = applyLedgerSeed(&ledger, change, chapter)
			}
		case change.Type == "fact" && change.Fact != nil:
			fact := *change.Fact
			if strings.TrimSpace(fact.Entity) == "主角" && ledger.Protagonist.Name != "" && ledger.Protagonist.Name != "主角" {
				fact.Entity = ledger.Protagonist.Name
			}
			fact.MemoryType = strings.ToUpper(strings.TrimSpace(fact.MemoryType))
			fact.Persistence = strings.ToUpper(strings.TrimSpace(fact.Persistence))
			if fact.Relation != nil {
				rel := *fact.Relation
				rel.Type = strings.ToUpper(strings.TrimSpace(rel.Type))
				fact.Relation = &rel
			}
			var identified *StoryFact
			if fact.ID != "" {
				found := false
				for _, prior := range ledger.Facts {
					if prior.ID == fact.ID {
						resolvedEntity := ledgerEntityName(ledger, fact.Entity)
						entityMismatch := fact.Entity != "" && resolvedEntity != prior.Entity
						slotMismatch := factSlot(fact) != "" && factSlot(fact) != factSlot(prior)
						if entityMismatch || slotMismatch {
							// The model mis-copied a nearby fact ID while describing a
							// distinct entity/slot. Detach the wrong ID so prior stays
							// untouched and this fact is keyed by its own entity+slot.
							if strings.TrimSpace(fact.Entity) != "" && factSlot(fact) != "" {
								fact.ID = ""
								found = true
								break
							}
							if entityMismatch {
								err = fmt.Errorf("fact ID cannot change entity")
							} else {
								err = fmt.Errorf("fact ID cannot change slot")
							}
							break
						}
						fact.Entity, fact.Kind, fact.Slot = prior.Entity, prior.Kind, prior.Slot
						copy := prior
						identified = &copy
						found = true
						break
					}
				}
				if err != nil {
					break
				}
				if !found {
					if strings.TrimSpace(fact.Entity) != "" && factSlot(fact) != "" {
						// Unknown/invented fact ID: treat as a normal fact keyed by entity+slot.
						fact.ID = ""
					} else {
						err = fmt.Errorf("unknown fact ID; new facts omit id")
						break
					}
				}
			}
			if fact.Slot != "" {
				fact.Kind = fact.Slot
			}
			fact.Entity = ledgerEntityName(ledger, fact.Entity)
			if change.Action != "" || strings.TrimSpace(fact.Entity) == "" || strings.TrimSpace(fact.Kind) == "" || (!fact.Removed && strings.TrimSpace(fact.Value) == "") {
				err = fmt.Errorf("事实缺少 entity/kind/value 或包含未知 action")
				break
			}
			fact.Certainty, fact.Scene = change.Certainty, change.Scene
			fact.Kind = canonicalLedgerKind(fact.Kind)
			if fact.MemoryType != "" && !enumLedgerValue(fact.MemoryType, "STATE", "EVENT", "CONSTRAINT", "ANCHOR") {
				err = fmt.Errorf("fact.memoryType 须为 STATE/EVENT/CONSTRAINT/ANCHOR")
				break
			}
			if vErr := validateLedgerFactAnnotations(fact); vErr != nil {
				err = vErr
				break
			}
			if (fact.Certainty != "explicit" || enumLedgerValue(change.Scene, "DREAM", "FLASHBACK")) && strings.TrimSpace(fact.Perspective) == "" {
				err = fmt.Errorf("说法/推测/回忆/梦境须标明 perspective（说话人或观察者）")
				break
			}
			if enumLedgerValue(change.Scene, "DREAM", "FLASHBACK") {
				// Preserve historical/dream observations as scoped information.
				fact.Perspective = change.Scene + ":" + fact.Perspective
				fact.Certainty = "claim"
			}
			if identified != nil && storyFactKey(*identified) != storyFactKey(fact) {
				err = fmt.Errorf("fact ID cannot change certainty/perspective scope")
				break
			}
			if change.PreviousValue != nil {
				candidate := fact
				name, _, exists, resolveErr := resolveLedgerCharacter(ledger, LedgerCharacterChange{Name: candidate.Entity})
				if resolveErr != nil {
					err = resolveErr
					break
				}
				if exists {
					candidate.Entity = name
				}
				found := false
				for _, prior := range ledger.Facts {
					if storyFactKey(prior) == storyFactKey(candidate) && !prior.Removed {
						found = prior.Value == *change.PreviousValue
						break
					}
				}
				if !found {
					// The model may have copied an abbreviated index value or
					// remembered a stale value. Keep the old fact and apply the
					// rest of the chapter so this one item cannot block writing.
					continue
				}
			}
			if change.PreviousHash != "" {
				found := false
				for _, prior := range ledger.Facts {
					if storyFactKey(prior) == storyFactKey(fact) && ledgerFactRevision(prior) == change.PreviousHash {
						found = true
						break
					}
				}
				if !found {
					continue
				}
			}
			fact.SourceChapter, fact.SourceHash, fact.Evidence = chapter, service.ContentHash(content), quote
			putLedgerFact(&ledger, fact)
			if change.ClearCondition {
				for j := range ledger.Facts {
					if storyFactKey(ledger.Facts[j]) == storyFactKey(fact) {
						ledger.Facts[j].Condition = ""
						ledger.Facts[j].SourceChapter, ledger.Facts[j].SourceHash, ledger.Facts[j].Evidence = chapter, service.ContentHash(content), quote
					}
				}
			}
		case (change.Type == "anchor" || change.Type == "milestone") && change.Text != "":
			if change.Scene == "FLASHBACK" {
				err = fmt.Errorf("回忆不等于本章新发生的定局")
				break
			}
			if change.Type == "anchor" {
				if change.Action == "retract" {
					if !containsLedgerString(ledger.VolumeAnchors, change.Text) {
						err = fmt.Errorf("撤销的锚点不存在")
						break
					}
					kept := []string{}
					for _, anchor := range ledger.VolumeAnchors {
						if anchor != change.Text {
							kept = append(kept, anchor)
						}
					}
					ledger.VolumeAnchors = kept
				} else if change.Action == "" {
					ledger.VolumeAnchors = ledgerStrings(ledger.VolumeAnchors, []string{change.Text})
				} else {
					err = fmt.Errorf("未知锚点操作")
				}
			} else if change.Action == "" {
				ledger.RecentMilestones = ledgerStrings(ledger.RecentMilestones, []string{change.Text})
			} else {
				err = fmt.Errorf("未知里程碑操作")
			}
		default:
			err = fmt.Errorf("未知类型或数据对象与 type 不一致")
		}
		if err != nil {
			skipOrFail(err)
			continue
		}
		changes = append(changes, change)
	}
	if len(delta.Changes) > 0 && len(changes) == 0 && skippedItems > 0 {
		return NarrativeLedger{}, firstItemErr
	}
	if err := canonicalizeLedgerFacts(&ledger); err != nil {
		return NarrativeLedger{}, fmt.Errorf("人物事实无法合并：%w", err)
	}
	normalizeLedgerEntities(&ledger)
	if delta.EndScenes != nil {
		scenes, err := validateLedgerEndScenes(ledger, *delta.EndScenes, chapter)
		if err != nil {
			return NarrativeLedger{}, err
		}
		ledger.EndScenes = scenes
	}
	if ledger.Protagonist.Name == "" {
		ledger.Protagonist.Name = "主角"
	}
	if len(ledger.RecentMilestones) > 4 {
		ledger.RecentMilestones = ledger.RecentMilestones[len(ledger.RecentMilestones)-4:]
	}
	ledger.Milestones = ledgerStrings(ledger.VolumeAnchors, ledger.RecentMilestones)
	ledger.SchemaVersion, ledger.Complete = 2, true
	ledger.SourceChapter, ledger.SourceHash = chapter, service.ContentHash(content)
	ledger.ChapterSummary, ledger.Changes = delta.ChapterSummary, changes
	return ledger, nil
}

// New defaults use v2; customized legacy prompts can still return v1. No
// missing character, crisis, seed or hidden card in that output implies deletion.
func reduceNarrativeLedgerResult(previous NarrativeLedger, raw string, chapter int, title, content string) (NarrativeLedger, error) {
	return reduceNarrativeLedgerResultWithIDMap(previous, raw, chapter, title, content, nil)
}

func reduceNarrativeLedgerResultWithIDMap(previous NarrativeLedger, raw string, chapter int, title, content string, shortIDMap map[string]string) (NarrativeLedger, error) {
	var header struct {
		SchemaVersion int             `json:"schemaVersion"`
		Changes       json.RawMessage `json:"changes"`
	}
	payload := extractJSONPayload(raw)
	if err := json.Unmarshal([]byte(payload), &header); err != nil {
		return NarrativeLedger{}, fmt.Errorf("记忆提取返回了非法 JSON：%s", service.FormatJSONSyntaxError(payload, err))
	}
	if header.SchemaVersion != 0 || header.Changes != nil {
		delta, err := decodeLedgerDelta(raw)
		if err != nil {
			return NarrativeLedger{}, err
		}
		resolveLedgerShortIDs(&delta, shortIDMap)
		return applyLedgerDelta(previous, delta, chapter, content)
	}
	current, err := decodeStoryLedger(raw)
	// Legacy prompts sometimes omit protagonist when the chapter contains no
	// protagonist state change. That omission means "unchanged", rather than
	// "there is no protagonist". Keep the validated prior identity so the
	// memory job can complete and writing can proceed.
	legacyPayload := strings.TrimSpace(extractJSONPayload(raw))
	if err != nil && strings.Contains(err.Error(), "记忆提取缺少主角信息") && legacyPayload != "" && legacyPayload != "{}" && strings.HasPrefix(legacyPayload, "{") {
		var candidate NarrativeLedger
		if jsonErr := json.Unmarshal([]byte(legacyPayload), &candidate); jsonErr == nil && strings.TrimSpace(previous.Protagonist.Name) != "" {
			candidate.Protagonist = previous.Protagonist
			if candidate.Characters == nil {
				candidate.Characters = map[string]CharacterLedger{}
			}
			current, err = candidate, nil
		}
	}
	if err != nil {
		return NarrativeLedger{}, err
	}
	previous = normalizeLedger(previous)
	// A legacy extraction must not rename an already established protagonist
	// based on a single noisy model response.
	if previous.Protagonist.Name != "" && previous.Protagonist.Name != "主角" && current.Protagonist.Name != "" && current.Protagonist.Name != previous.Protagonist.Name {
		current.Protagonist.Name = previous.Protagonist.Name
	}
	characters := map[string]CharacterLedger{}
	for name, char := range current.Characters {
		if !characterMatches(content, name, char) {
			continue
		}
		patch := LedgerCharacterChange{Name: name, Aliases: char.Aliases}
		canonical, prior, exists, resolveErr := resolveLedgerCharacter(previous, patch)
		if resolveErr != nil {
			return NarrativeLedger{}, resolveErr
		}
		if exists && prior.LifeState == "DEAD" && char.LastAppearedChapter == chapter {
			return NarrativeLedger{}, fmt.Errorf("旧格式不能解释死亡人物 %s 再次出场，请使用增量格式或修正记忆", name)
		}
		if exists {
			if char.RoleType == "" {
				char.RoleType = prior.RoleType
			}
			if char.Status == "" {
				char.Status = prior.Status
			}
			if char.Location == "" {
				char.Location = prior.Location
			}
			if char.Attitude == "" {
				char.Attitude = prior.Attitude
			}
			if char.KnownTruth == "" {
				char.KnownTruth = prior.KnownTruth
			}
			char.LifeState, char.ID = prior.LifeState, prior.ID
			char.Aliases = ledgerStrings(prior.Aliases, char.Aliases)
			char.LastAppearedChapter = max(prior.LastAppearedChapter, min(chapter, char.LastAppearedChapter))
		}
		char.LastChangedChapter = chapter
		characters[canonical] = char
	}
	current.Characters = characters
	for i := range current.Facts {
		current.Facts[i].SourceChapter, current.Facts[i].SourceHash = chapter, service.ContentHash(content)
	}
	merged := mergeStoryArchive(previous, current, content)
	merged = normalizeLedger(merged)
	if err := canonicalizeLedgerFacts(&merged); err != nil {
		return NarrativeLedger{}, fmt.Errorf("人物事实无法合并：%w", err)
	}
	merged.SchemaVersion, merged.Complete, merged.SourceChapter, merged.SourceHash = 2, true, chapter, service.ContentHash(content)
	merged.Changes = nil // Legacy extraction has no validated operation log.
	merged.ChapterSummary = service.MemorySummary(current.RecentMilestones, chapter, title)
	return merged, nil
}

// Deterministic ordering gives an urgent new crisis precedence over older low
// urgency entries, regardless of the order in which the model listed them.
func crisisPriority(c CrisisLedger) int {
	switch c.Urgency {
	case "HIGH":
		return 3
	case "LOW":
		return 1
	default:
		return 2
	}
}

func sortedLedgerCharacters(ledger NarrativeLedger, query string) []string {
	names := make([]string, 0, len(ledger.Characters))
	for name := range ledger.Characters {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := ledger.Characters[names[i]], ledger.Characters[names[j]]
		am, bm := characterMatches(query, names[i], a), characterMatches(query, names[j], b)
		if am != bm {
			return am
		}
		if (a.RoleType == "CORE") != (b.RoleType == "CORE") {
			return a.RoleType == "CORE"
		}
		if a.LastAppearedChapter != b.LastAppearedChapter {
			return a.LastAppearedChapter > b.LastAppearedChapter
		}
		return names[i] < names[j]
	})
	return names
}
