package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"novel-backend-go/internal/service"
)

type ledgerRecordAnnotation struct {
	ID              string          `json:"id"`
	MemoryType      string          `json:"memoryType"`
	Persistence     string          `json:"persistence"`
	RelatedEntities []string        `json:"relatedEntities"`
	Relation        *LedgerRelation `json:"relation,omitempty"`
	IndexValue      string          `json:"indexValue"`
}
type ledgerHistoryGroup struct {
	SourceIDs []string `json:"sourceIds"`
	Summary   string   `json:"summary"`
}
type ledgerSupersededRecord struct {
	ID           string `json:"id"`
	ReplacedByID string `json:"replacedById,omitempty"`
	Reason       string `json:"reason,omitempty"`
}
type ledgerCompactionView struct {
	Annotations     []ledgerRecordAnnotation `json:"annotations"`
	Groups          []ledgerHistoryGroup     `json:"groups"`
	Superseded      []ledgerSupersededRecord `json:"superseded,omitempty"`
	SourceRevisions map[string]string        `json:"sourceRevisions,omitempty"`
}

type ledgerCompactionContextItem struct {
	ID            string `json:"id"`
	Entity        string `json:"entity,omitempty"`
	Slot          string `json:"slot"`
	MemoryType    string `json:"memoryType"`
	Persistence   string `json:"persistence"`
	Status        string `json:"status,omitempty"`
	IndexValue    string `json:"indexValue"`
	SourceChapter int    `json:"sourceChapter"`
}

const ledgerConsolidationPrompt = `
你整理长篇小说已写事实的工作账本，不写新剧情，不修改原始档案。适用于任何题材。
输入包含：
- entities：实体目录；
- records：本次新增、变动或待分类的记录，只需为 records 中的记录输出 annotation；
- unchangedContext（如有）：上次已整理且未变化的老记录只读目录，**不要**为它们重复输出 annotation（程序自动继承），仅用于对照去重、淘汰旧状态或合并历史经过。

1. annotations：为 records 中每条记录返回 id、memoryType(STATE/CONSTRAINT/ANCHOR/EVENT)、persistence(PERSISTENT/EPISODIC/RESOLVED/UNKNOWN)、relatedEntities、indexValue，可选 relation。
   - indexValue 用一句话忠实记录当前值、否定和条件。关联实体从实体目录选择。
   - LEGACY/UNKNOWN 可补标；已有 STATE/CONSTRAINT/ANCHOR、条件与 PERSISTENT 不能降级为过去事件。没有正文证明的期限结束、痊愈、死亡、交接、解除约定，不能推测。OPEN/PENDING/ACTIVATED 不能标为 RESOLVED。
   - relation 为 {type:POSSESSION/KNOWLEDGE/RELATIONSHIP,subject,object}，只标正文已明确的直接关系。人物说法仍是其说法，不变成世界事实。
2. superseded（可选，用于清理同义槽位与已过时旧状态；不确定时宁可留空 []，绝不乱删）：
   - 同义槽位去重：若某条新记录与某条旧记录描述同一实体的同一类状态（如“伤势”与“身体状态”），且新记录已完整覆盖旧记录，输出 {"id":"旧记录ID","replacedById":"新记录ID","reason":"简短原因"}。人物说法不能覆盖已证实事实。
   - 过时状态退休：若某条普通临时状态已被后续事件自然结束且不再约束后文，输出 {"id":"旧记录ID","reason":"简短原因"}。禁止对人物主卡、未结危机/伏笔、带生效条件约束或全局锚点执行退休。
3. groups：合并已经结束、不会作为当前限制的普通 EVENT 经过和已结事项。每组 sourceIds 引用原记录或旧摘要组 ID，summary 保留关键结果与因果。持续状态、约束、人物说法与锚点不能进入摘要组；无须合并则返回 []。

重要提醒：unchangedContext 里的记录程序会自动保留，绝对不要把它们重复抄进 annotations；所有字段名和字符串必须用英文双引号，字符串内双引号转义为 \"，只输出一个完整 JSON 对象，不要输出解释或 Markdown 围栏。
合法格式示例（内容须替换为真实输入）：
{"annotations":[{"id":"输入记录原ID","memoryType":"EVENT","persistence":"EPISODIC","relatedEntities":[],"indexValue":"该记录的实际当前值"}],"groups":[],"superseded":[]}
`

func ledgerPolicyHash(policy service.LedgerPolicy) string {
	raw, _ := json.Marshal(policy)
	return service.ContentHash(string(raw))
}

func canSupersedeLedgerRecord(record LedgerReadRecord) bool {
	if record.Slot == "character" || record.Slot == "anchor" || record.Slot == "history" || len(record.SourceIDs) > 0 {
		return false
	}
	if record.Slot == "crisis" || record.Slot == "seed" {
		return !enumLedgerValue(record.Status, "OPEN", "PENDING", "ACTIVATED")
	}
	if record.Condition != "" {
		return false
	}
	return record.MemoryType != "ANCHOR"
}

func validateSupersededRecords(entries []ledgerSupersededRecord, sources map[string]LedgerReadRecord, strict bool) ([]ledgerSupersededRecord, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	seen := map[string]bool{}
	valid := make([]ledgerSupersededRecord, 0, len(entries))
	for _, item := range entries {
		item.ID = strings.TrimSpace(item.ID)
		item.ReplacedByID = strings.TrimSpace(item.ReplacedByID)
		item.Reason = truncateRunes(strings.TrimSpace(item.Reason), 200)
		old, ok := sources[item.ID]
		if !ok || seen[item.ID] || !canSupersedeLedgerRecord(old) {
			if strict {
				return nil, fmt.Errorf("invalid superseded record %s", item.ID)
			}
			continue
		}
		if item.ReplacedByID != "" {
			target, ok := sources[item.ReplacedByID]
			if !ok || item.ReplacedByID == item.ID || target.Slot == "character" || target.Slot == "anchor" || target.Slot == "history" || len(target.SourceIDs) > 0 {
				if strict {
					return nil, fmt.Errorf("invalid replacement record %s", item.ReplacedByID)
				}
				continue
			}
			if target.SourceChapter < old.SourceChapter {
				if strict {
					return nil, fmt.Errorf("older record %s cannot replace newer %s", item.ReplacedByID, item.ID)
				}
				continue
			}
			// A rumor/claim can never supersede a confirmed world fact.
			if enumLedgerValue(old.Certainty, "explicit", "author_override") && !enumLedgerValue(target.Certainty, "explicit", "author_override") {
				if strict {
					return nil, fmt.Errorf("unconfirmed claim %s cannot supersede confirmed fact %s", item.ReplacedByID, item.ID)
				}
				continue
			}
		}
		seen[item.ID] = true
		valid = append(valid, item)
	}
	// Prevent cycles or chains pointing into another superseded record.
	filtered := make([]ledgerSupersededRecord, 0, len(valid))
	for _, item := range valid {
		if item.ReplacedByID != "" && seen[item.ReplacedByID] {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered, nil
}

func defaultCompactionAnnotation(record LedgerReadRecord) ledgerRecordAnnotation {
	kind, persistence := record.MemoryType, record.Persistence
	if kind == "" || kind == "LEGACY" {
		kind = "CONSTRAINT"
	}
	if persistence == "" || persistence == "UNKNOWN" {
		persistence = "PERSISTENT"
		if kind == "EVENT" {
			persistence = "EPISODIC"
		}
	}
	return ledgerRecordAnnotation{
		ID:              record.ID,
		MemoryType:      kind,
		Persistence:     persistence,
		RelatedEntities: append([]string(nil), record.RelatedEntities...),
		Relation:        record.Relation,
		IndexValue:      firstNonBlankString(record.IndexValue, record.Value),
	}
}

func splitCompactionInputs(rawRecords, inputs []LedgerReadRecord, previous ledgerCompactionView) ([]LedgerReadRecord, []ledgerCompactionContextItem) {
	rawByID := make(map[string]LedgerReadRecord, len(rawRecords))
	for _, record := range rawRecords {
		rawByID[record.ID] = record
	}
	prevAnnotated := make(map[string]bool, len(previous.Annotations))
	for _, ann := range previous.Annotations {
		prevAnnotated[ann.ID] = true
	}
	pending := make([]LedgerReadRecord, 0, len(inputs))
	unchanged := make([]ledgerCompactionContextItem, 0, len(inputs))
	for _, record := range inputs {
		if len(record.SourceIDs) > 0 {
			pending = append(pending, record)
			continue
		}
		raw, hasRaw := rawByID[record.ID]
		unmodified := hasRaw && prevAnnotated[record.ID] && previous.SourceRevisions[record.ID] != "" && previous.SourceRevisions[record.ID] == raw.revision()
		classified := record.MemoryType != "" && record.MemoryType != "LEGACY" && record.Persistence != "" && record.Persistence != "UNKNOWN"
		if unmodified && classified {
			// Already-resolved/closed unchanged records stay inherited in Go
			// without occupying the compaction prompt's unchangedContext.
			if record.Persistence != "RESOLVED" && !enumLedgerValue(record.Status, "RESOLVED", "ABANDONED") {
				unchanged = append(unchanged, ledgerCompactionContextItem{
					ID:            record.ID,
					Entity:        record.Entity,
					Slot:          record.Slot,
					MemoryType:    record.MemoryType,
					Persistence:   record.Persistence,
					Status:        record.Status,
					IndexValue:    truncateRunes(firstNonBlankString(record.IndexValue, record.Value), 160),
					SourceChapter: record.SourceChapter,
				})
			}
			continue
		}
		pending = append(pending, record)
	}
	return pending, unchanged
}

func decodeLedgerCompaction(raw string, records []LedgerReadRecord, entities map[string]LedgerEntity) (ledgerCompactionView, error) {
	var view ledgerCompactionView
	payload := extractJSONPayload(raw)
	decoder := json.NewDecoder(strings.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&view); err != nil {
		return view, fmt.Errorf("%s", service.FormatJSONSyntaxError(payload, err))
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return view, fmt.Errorf("extra consolidation output")
	}
	if len(view.Annotations) != len(records) {
		return view, fmt.Errorf("consolidation must account for every source ID")
	}
	sources := map[string]LedgerReadRecord{}
	for _, record := range records {
		sources[record.ID] = record
	}
	seen := map[string]bool{}
	annotated := map[string]LedgerReadRecord{}
	view.SourceRevisions = map[string]string{}
	for i, annotation := range view.Annotations {
		source, ok := sources[annotation.ID]
		if !ok || seen[annotation.ID] {
			return view, fmt.Errorf("unknown/duplicate consolidation ID")
		}
		annotation.MemoryType = strings.ToUpper(strings.TrimSpace(annotation.MemoryType))
		annotation.Persistence = strings.ToUpper(strings.TrimSpace(annotation.Persistence))
		if !enumLedgerValue(annotation.MemoryType, "STATE", "CONSTRAINT", "ANCHOR", "EVENT") || !enumLedgerValue(annotation.Persistence, "PERSISTENT", "EPISODIC", "RESOLVED", "UNKNOWN") || strings.TrimSpace(annotation.IndexValue) == "" {
			return view, fmt.Errorf("incomplete consolidation annotation")
		}
		terminal := enumLedgerValue(source.Status, "RESOLVED", "ABANDONED") && source.Persistence == "RESOLVED"
		if source.MemoryType != "LEGACY" && !(terminal && annotation.MemoryType == "EVENT") {
			annotation.MemoryType = source.MemoryType
		}
		if source.Persistence != "UNKNOWN" && annotation.Persistence != source.Persistence {
			annotation.Persistence = source.Persistence
		}
		if source.Condition != "" && annotation.MemoryType == "EVENT" {
			return view, fmt.Errorf("conditional constraint cannot be demoted")
		}
		if annotation.Relation != nil {
			rel := *annotation.Relation
			rel.Type = strings.ToUpper(strings.TrimSpace(rel.Type))
			annotation.Relation = &rel
		}
		if err := validateLedgerFactAnnotations(StoryFact{Persistence: annotation.Persistence, Relation: annotation.Relation}); err != nil {
			return view, err
		}
		catalog := NarrativeLedger{Entities: entities}
		for j, entity := range annotation.RelatedEntities {
			name := ledgerEntityName(catalog, entity)
			if _, ok := entities[name]; !ok {
				return view, fmt.Errorf("unknown consolidation entity")
			}
			annotation.RelatedEntities[j] = name
		}
		if annotation.Relation != nil {
			relation := *annotation.Relation
			relation.Subject = ledgerEntityName(catalog, relation.Subject)
			relation.Object = ledgerEntityName(catalog, relation.Object)
			if _, ok := entities[relation.Subject]; !ok {
				return view, fmt.Errorf("unknown relation subject")
			}
			if _, ok := entities[relation.Object]; !ok {
				return view, fmt.Errorf("unknown relation object")
			}
			if source.Relation != nil && (relation.Type != source.Relation.Type || relation.Subject != ledgerEntityName(catalog, source.Relation.Subject) || relation.Object != ledgerEntityName(catalog, source.Relation.Object)) {
				return view, fmt.Errorf("consolidation cannot change an established relation")
			}
			annotation.Relation = &relation
		}
		view.Annotations[i] = annotation
		seen[annotation.ID] = true
		view.SourceRevisions[annotation.ID] = source.revision()
		source.MemoryType, source.Persistence = annotation.MemoryType, annotation.Persistence
		annotated[annotation.ID] = source
	}
	superseded, err := validateSupersededRecords(view.Superseded, annotated, true)
	if err != nil {
		return view, err
	}
	view.Superseded = superseded
	grouped := map[string]bool{}
	for _, group := range view.Groups {
		if len(group.SourceIDs) == 0 || strings.TrimSpace(group.Summary) == "" {
			return view, fmt.Errorf("empty history group")
		}
		for _, id := range group.SourceIDs {
			source, ok := annotated[id]
			if !ok || grouped[id] || source.protected() || source.MemoryType != "EVENT" || !enumLedgerValue(source.Persistence, "EPISODIC", "RESOLVED") || enumLedgerValue(source.Status, "OPEN", "PENDING", "ACTIVATED") {
				return view, fmt.Errorf("history group contains a protected or duplicate source")
			}
			grouped[id] = true
		}
	}
	return view, nil
}

// decodeLedgerCompactionDelta parses an incremental compaction output where the
// model only needs to annotate new/changed records. Unchanged records inherit
// their prior validated annotations automatically, slashing output tokens on
// long novels while preserving every safety invariant.
func decodeLedgerCompactionDelta(raw string, inputs, pending []LedgerReadRecord, previous ledgerCompactionView, entities map[string]LedgerEntity) (ledgerCompactionView, error) {
	payload := extractJSONPayload(raw)
	var wire ledgerCompactionView
	decoder := json.NewDecoder(strings.NewReader(payload))
	if err := decoder.Decode(&wire); err != nil {
		return wire, fmt.Errorf("%s", service.FormatJSONSyntaxError(payload, err))
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return wire, fmt.Errorf("extra consolidation output")
	}
	sources := make(map[string]LedgerReadRecord, len(inputs))
	for _, record := range inputs {
		sources[record.ID] = record
	}
	prevAnn := make(map[string]ledgerRecordAnnotation, len(previous.Annotations))
	for _, ann := range previous.Annotations {
		prevAnn[ann.ID] = ann
	}
	catalog := NarrativeLedger{Entities: entities}
	annByID := make(map[string]ledgerRecordAnnotation, len(inputs))
	annotated := make(map[string]LedgerReadRecord, len(inputs))
	view := ledgerCompactionView{SourceRevisions: map[string]string{}}
	applyAnnotation := func(annotation ledgerRecordAnnotation, source LedgerReadRecord) (ledgerRecordAnnotation, bool) {
		annotation.MemoryType = strings.ToUpper(strings.TrimSpace(annotation.MemoryType))
		annotation.Persistence = strings.ToUpper(strings.TrimSpace(annotation.Persistence))
		if !enumLedgerValue(annotation.MemoryType, "STATE", "CONSTRAINT", "ANCHOR", "EVENT") || !enumLedgerValue(annotation.Persistence, "PERSISTENT", "EPISODIC", "RESOLVED", "UNKNOWN") || strings.TrimSpace(annotation.IndexValue) == "" {
			return annotation, false
		}
		terminal := enumLedgerValue(source.Status, "RESOLVED", "ABANDONED") && source.Persistence == "RESOLVED"
		if source.MemoryType != "LEGACY" && !(terminal && annotation.MemoryType == "EVENT") {
			annotation.MemoryType = source.MemoryType
		}
		if source.Persistence != "UNKNOWN" && annotation.Persistence != source.Persistence {
			annotation.Persistence = source.Persistence
		}
		if source.Condition != "" && annotation.MemoryType == "EVENT" {
			annotation.MemoryType = "CONSTRAINT"
		}
		cleanedEntities := make([]string, 0, len(annotation.RelatedEntities))
		for _, entity := range annotation.RelatedEntities {
			name := ledgerEntityName(catalog, entity)
			if _, ok := entities[name]; ok {
				cleanedEntities = append(cleanedEntities, name)
			}
		}
		annotation.RelatedEntities = ledgerStrings(cleanedEntities)
		if annotation.Relation != nil {
			rel := *annotation.Relation
			rel.Type = strings.ToUpper(strings.TrimSpace(rel.Type))
			rel.Subject = ledgerEntityName(catalog, rel.Subject)
			rel.Object = ledgerEntityName(catalog, rel.Object)
			_, okS := entities[rel.Subject]
			_, okO := entities[rel.Object]
			validRel := enumLedgerValue(rel.Type, "POSSESSION", "KNOWLEDGE", "RELATIONSHIP") && okS && okO
			if validRel && source.Relation != nil && (rel.Type != source.Relation.Type || rel.Subject != ledgerEntityName(catalog, source.Relation.Subject) || rel.Object != ledgerEntityName(catalog, source.Relation.Object)) {
				rel = *source.Relation
			}
			if validRel {
				annotation.Relation = &rel
			} else {
				annotation.Relation = source.Relation
			}
		}
		return annotation, true
	}

	for _, annotation := range wire.Annotations {
		source, ok := sources[annotation.ID]
		if !ok {
			continue
		}
		cleaned, ok := applyAnnotation(annotation, source)
		if !ok {
			continue
		}
		annByID[cleaned.ID] = cleaned
	}
	pendingUnclassified := map[string]bool{}
	for _, record := range pending {
		if record.MemoryType == "LEGACY" || record.Persistence == "UNKNOWN" {
			pendingUnclassified[record.ID] = true
		}
	}
	for _, source := range inputs {
		ann, ok := annByID[source.ID]
		if !ok {
			if prior, hasPrior := prevAnn[source.ID]; hasPrior {
				if cleaned, valid := applyAnnotation(prior, source); valid {
					ann, ok = cleaned, true
				}
			}
		}
		if !ok {
			if pendingUnclassified[source.ID] {
				return view, fmt.Errorf("consolidation missing classification for %s", source.ID)
			}
			ann, _ = applyAnnotation(defaultCompactionAnnotation(source), source)
		}
		view.Annotations = append(view.Annotations, ann)
		view.SourceRevisions[source.ID] = source.revision()
		updated := source
		updated.MemoryType, updated.Persistence = ann.MemoryType, ann.Persistence
		annotated[source.ID] = updated
	}
	superseded, _ := validateSupersededRecords(wire.Superseded, annotated, false)
	view.Superseded = superseded
	grouped := map[string]bool{}
	for _, group := range wire.Groups {
		if len(group.SourceIDs) == 0 || strings.TrimSpace(group.Summary) == "" {
			continue
		}
		validGroup := true
		for _, id := range group.SourceIDs {
			source, ok := annotated[id]
			if !ok || grouped[id] || source.protected() || source.MemoryType != "EVENT" || !enumLedgerValue(source.Persistence, "EPISODIC", "RESOLVED") || enumLedgerValue(source.Status, "OPEN", "PENDING", "ACTIVATED") {
				validGroup = false
				break
			}
		}
		if !validGroup {
			continue
		}
		for _, id := range group.SourceIDs {
			grouped[id] = true
		}
		view.Groups = append(view.Groups, group)
	}
	return view, nil
}

// Only metadata and ordinary event renderings are replaced. Original constraint
// values/conditions/attribution remain byte-for-byte in the record and archive.
func applyLedgerCompaction(records []LedgerReadRecord, view ledgerCompactionView) []LedgerReadRecord {
	current := map[string]LedgerReadRecord{}
	revisions := map[string]string{}
	for _, record := range records {
		current[record.ID] = record
		revisions[record.ID] = record.revision()
	}
	for _, annotation := range view.Annotations {
		record, ok := current[annotation.ID]
		if !ok || view.SourceRevisions[annotation.ID] != record.revision() {
			continue
		}
		if record.MemoryType == "LEGACY" || enumLedgerValue(record.Status, "RESOLVED", "ABANDONED") && record.Persistence == "RESOLVED" {
			record.MemoryType = annotation.MemoryType
		}
		if record.Persistence == "UNKNOWN" {
			record.Persistence = annotation.Persistence
		}
		record.RelatedEntities = ledgerStrings(record.RelatedEntities, annotation.RelatedEntities)
		if record.Relation == nil {
			record.Relation = annotation.Relation
		}
		record.IndexValue = annotation.IndexValue
		current[record.ID] = record
	}
	supersededHidden := map[string]bool{}
	for _, sup := range view.Superseded {
		record, ok := current[sup.ID]
		if !ok || view.SourceRevisions[sup.ID] != revisions[sup.ID] || !canSupersedeLedgerRecord(record) {
			continue
		}
		if sup.ReplacedByID != "" {
			target, ok := current[sup.ReplacedByID]
			if !ok || sup.ReplacedByID == sup.ID || (view.SourceRevisions[sup.ReplacedByID] != "" && view.SourceRevisions[sup.ReplacedByID] != revisions[sup.ReplacedByID]) {
				continue
			}
			if enumLedgerValue(record.Certainty, "explicit", "author_override") && !enumLedgerValue(target.Certainty, "explicit", "author_override") {
				continue
			}
			supersededHidden[sup.ID] = true
			continue
		}
		record.Persistence = "RESOLVED"
		current[sup.ID] = record
	}
	grouped := map[string]bool{}
	groups := []LedgerReadRecord{}
	for _, group := range view.Groups {
		valid := len(group.SourceIDs) > 0
		related := []string{}
		chapter := 0
		for _, id := range group.SourceIDs {
			record, ok := current[id]
			if !ok || supersededHidden[id] || view.SourceRevisions[id] != revisions[id] || record.protected() {
				valid = false
				break
			}
			related = ledgerStrings(related, record.RelatedEntities, []string{record.Entity})
			chapter = max(chapter, record.SourceChapter)
		}
		if !valid {
			continue
		}
		for _, id := range group.SourceIDs {
			grouped[id] = true
		}
		groups = append(groups, LedgerReadRecord{ID: stableLedgerID("history", strings.Join(group.SourceIDs, "\x00")), Slot: "history", Value: group.Summary, MemoryType: "EVENT", Persistence: "EPISODIC", RelatedEntities: related, SourceChapter: chapter, SourceIDs: group.SourceIDs})
	}
	result := []LedgerReadRecord{}
	for _, original := range records {
		if !grouped[original.ID] && !supersededHidden[original.ID] {
			result = append(result, current[original.ID])
		}
	}
	return append(result, groups...)
}

// Rebase summaries onto original IDs. Each batch reuses the preceding working
// view; summary-of-summary chains never replace the underlying provenance.
func rebaseLedgerCompaction(rawRecords, inputRecords []LedgerReadRecord, previous, next ledgerCompactionView, entities map[string]LedgerEntity) (ledgerCompactionView, error) {
	annotations := map[string]ledgerRecordAnnotation{}
	for _, annotation := range previous.Annotations {
		annotations[annotation.ID] = annotation
	}
	inputs := map[string]LedgerReadRecord{}
	for _, record := range inputRecords {
		inputs[record.ID] = record
	}
	catalog := NarrativeLedger{Entities: entities}
	for _, annotation := range next.Annotations {
		source := inputs[annotation.ID]
		mergedEntities := ledgerStrings(source.RelatedEntities, annotation.RelatedEntities)
		validEntities := make([]string, 0, len(mergedEntities))
		for _, entity := range mergedEntities {
			name := ledgerEntityName(catalog, entity)
			if _, ok := entities[name]; ok {
				validEntities = append(validEntities, name)
			}
		}
		annotation.RelatedEntities = ledgerStrings(validEntities)
		if annotation.Relation == nil {
			annotation.Relation = source.Relation
		}
		annotations[annotation.ID] = annotation
	}
	result := ledgerCompactionView{}
	rawByID := make(map[string]LedgerReadRecord, len(rawRecords))
	for _, record := range rawRecords {
		rawByID[record.ID] = record
		annotation, ok := annotations[record.ID]
		if !ok {
			return result, fmt.Errorf("missing original source annotation")
		}
		result.Annotations = append(result.Annotations, annotation)
	}
	supersededByID := map[string]ledgerSupersededRecord{}
	supersededOrder := []string{}
	addSuperseded := func(item ledgerSupersededRecord) {
		if _, exists := supersededByID[item.ID]; !exists {
			supersededOrder = append(supersededOrder, item.ID)
		}
		supersededByID[item.ID] = item
	}
	for _, item := range previous.Superseded {
		raw, ok := rawByID[item.ID]
		if !ok {
			continue
		}
		if prevRev := previous.SourceRevisions[item.ID]; prevRev != "" && prevRev != raw.revision() {
			continue
		}
		if item.ReplacedByID != "" {
			target, targetOK := rawByID[item.ReplacedByID]
			if !targetOK {
				continue
			}
			if prevTargetRev := previous.SourceRevisions[item.ReplacedByID]; prevTargetRev != "" && prevTargetRev != target.revision() {
				continue
			}
		}
		addSuperseded(item)
	}
	for _, item := range next.Superseded {
		if _, ok := rawByID[item.ID]; !ok {
			continue
		}
		if item.ReplacedByID != "" {
			if _, targetOK := rawByID[item.ReplacedByID]; !targetOK {
				continue
			}
		}
		addSuperseded(item)
	}
	// Flatten replacement chains (e.g., f1 -> f2 -> f3 becomes f1 -> f3) safely.
	for _, id := range supersededOrder {
		item := supersededByID[id]
		if item.ReplacedByID != "" {
			visited := map[string]bool{id: true}
			cur := item.ReplacedByID
			for nextSup, chained := supersededByID[cur]; chained && nextSup.ReplacedByID != "" && !visited[nextSup.ReplacedByID]; nextSup, chained = supersededByID[cur] {
				visited[cur] = true
				cur = nextSup.ReplacedByID
			}
			if cur != id {
				item.ReplacedByID = cur
			}
		}
		result.Superseded = append(result.Superseded, item)
	}
	grouped := map[string]bool{}
	for _, group := range next.Groups {
		expanded := []string{}
		for _, id := range group.SourceIDs {
			grouped[id] = true
			source := inputs[id]
			if len(source.SourceIDs) > 0 {
				expanded = append(expanded, source.SourceIDs...)
			} else {
				expanded = append(expanded, id)
			}
		}
		sort.Strings(expanded)
		result.Groups = append(result.Groups, ledgerHistoryGroup{SourceIDs: expanded, Summary: group.Summary})
	}
	for _, record := range inputRecords {
		if len(record.SourceIDs) > 0 && !grouped[record.ID] {
			result.Groups = append(result.Groups, ledgerHistoryGroup{SourceIDs: record.SourceIDs, Summary: record.Value})
		}
	}
	encoded, _ := json.Marshal(result)
	return decodeLedgerCompaction(string(encoded), rawRecords, entities)
}

func (h *CompatHandler) ledgerRecordsForTask(novelID int64, before int, archive NarrativeLedger, policy service.LedgerPolicy) ([]LedgerReadRecord, error) {
	records := ledgerReadRecords(archive, policy)
	row, err := h.services.LatestLedgerCompaction(novelID, before, ledgerPolicyHash(policy))
	if err != nil {
		log.Printf("ledger view unavailable; reading originals: novel=%d boundary=%d error=%v", novelID, before, err)
		return records, nil
	}
	if row == nil {
		return records, nil
	}
	var view ledgerCompactionView
	if json.Unmarshal([]byte(row.ViewJSON), &view) != nil {
		return records, nil
	}
	return applyLedgerCompaction(records, view), nil
}

func (h *CompatHandler) consolidateLedgerBeforeOutline(ctx context.Context, userID, novelID int64, before int) error {
	return h.consolidateLedgerWithValidatedCall(ctx, novelID, before, func(callCtx context.Context, prompt string, validate func(string) error, commit func(*gorm.DB) error) (string, error) {
		base, err := h.writingPostProcessingModel(novelID, "ledger_consolidate")
		if err != nil {
			return "", err
		}
		if base == "" {
			return "", fmt.Errorf("没有可用的账本整合模型，请检查后台账本整合或基础模型配置")
		}
		fallbackModel := h.services.AI.TaskFallbackModelID("ledger_consolidate")
		temperature := 0.2
		trace := h.services.BeginErrorTrace(service.ApplicationErrorLog{Module: "ledger", Operation: "ledger_consolidate", UserID: userID, NovelID: novelID, ChapterNumber: before - 1, Model: base}, callCtx)
		var lastErr error
		nextPrompt := prompt
		for attempt := 0; attempt < 2; attempt++ {
			modelID := base
			if attempt > 0 && strings.TrimSpace(fallbackModel) != "" {
				modelID = fallbackModel
			}
			trace.SetModel(modelID)
			check := func(raw string) error {
				err := validate(raw)
				if err != nil {
					trace.Record(attempt+1, "LEDGER_VALIDATION_FAILED", raw, err)
				}
				return err
			}
			result, err := h.services.AI.CallWithValidation(callCtx, userID, nextPrompt, modelID, nil, generationMaxTokens(nil), &temperature, "ledger_consolidate", check, commit)
			if err == nil {
				trace.Finish(nil)
				return result.Content, nil
			}
			lastErr = err
			var rejected *service.AIOutputValidationError
			if !errors.As(err, &rejected) || attempt == 1 {
				break
			}
			nextPrompt = prompt + "\n\n【上次整理输出未通过校验】\n" + truncateRunes(err.Error(), 600) + "\n请严格按 JSON 格式重新输出本次增量 annotations、groups 和 superseded，注意字符串内双引号转义。"
		}
		trace.Finish(lastErr)
		return "", lastErr
	})
}

func (h *CompatHandler) consolidateLedgerWithCall(ctx context.Context, novelID int64, before int, call func(context.Context, string) (string, error)) error {
	return h.consolidateLedgerWithValidatedCall(ctx, novelID, before, func(callCtx context.Context, prompt string, validate func(string) error, commit func(*gorm.DB) error) (string, error) {
		raw, err := call(callCtx, prompt)
		if err == nil {
			err = validate(raw)
		}
		if err == nil {
			err = commit(h.services.DB)
		}
		return raw, err
	})
}

func (h *CompatHandler) consolidateLedgerWithValidatedCall(ctx context.Context, novelID int64, before int, call func(context.Context, string, func(string) error, func(*gorm.DB) error) (string, error)) error {
	policy, err := h.services.LedgerPolicy(novelID)
	if err != nil {
		return err
	}
	if !policy.Compaction.Enabled || !h.services.Schema.TableExists("ledger_compactions") {
		return nil
	}
	status, err := h.services.StoryMemoryStatus(novelID, before)
	if err != nil {
		return err
	}
	if err := requireReadyStoryMemory(status); err != nil {
		return err
	}
	latest, err := h.services.LatestLedgerCompaction(novelID, before, ledgerPolicyHash(policy))
	if err != nil {
		return err
	}
	through := 0
	if latest != nil {
		through = latest.ThroughChapter
	}
	newChapters := 0
	for _, chapter := range status.Chapters {
		if chapter.ChapterNumber > through && chapter.State == "ready" {
			newChapters++
		}
	}
	if newChapters < policy.Compaction.MinNewChapters {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	archive, err := h.readStoryArchive(novelID, before)
	if err != nil {
		return err
	}
	archive = normalizeLedger(archive)
	records := ledgerReadRecords(archive, policy)
	if len(records) == 0 {
		return nil
	}
	var previous ledgerCompactionView
	if latest != nil {
		_ = json.Unmarshal([]byte(latest.ViewJSON), &previous)
	}
	inputs := applyLedgerCompaction(records, previous)
	pending, unchanged := splitCompactionInputs(records, inputs, previous)
	if len(pending) == 0 {
		return nil
	}
	revision, err := service.StoryMemoryRevision(h.services.DB, novelID, status.ValidThrough+1)
	if err != nil {
		return err
	}
	if revision != status.Revision {
		return fmt.Errorf("ledger boundary changed before consolidation")
	}
	ticket, err := h.services.ClaimLedgerCompaction(novelID, status.ValidThrough, revision, ledgerPolicyHash(policy), policy.Compaction.LeaseSeconds)
	if err != nil || ticket == nil {
		return err
	}
	// Bound the actual HTTP request before its claim lease can expire. An
	// attempt guard rejects late commits, but cannot prevent duplicate billing
	// if the previous provider request is still running when a retry is claimed.
	callCtx, cancel := context.WithDeadline(ctx, ticket.UpdatedAt.Add(time.Duration(policy.Compaction.TimeoutSeconds)*time.Second))
	defer cancel()
	data, _ := json.Marshal(struct {
		Entities         map[string]LedgerEntity       `json:"entities"`
		Records          []LedgerReadRecord            `json:"records"`
		UnchangedContext []ledgerCompactionContextItem `json:"unchangedContext,omitempty"`
	}{archive.Entities, pending, unchanged})
	var view ledgerCompactionView
	validate := func(raw string) error {
		if err := callCtx.Err(); err != nil {
			return err
		}
		decoded, err := decodeLedgerCompactionDelta(raw, inputs, pending, previous, archive.Entities)
		if err != nil {
			return err
		}
		view, err = rebaseLedgerCompaction(records, inputs, previous, decoded, archive.Entities)
		return err
	}
	commit := func(tx *gorm.DB) error {
		if err := callCtx.Err(); err != nil {
			return err
		}
		encoded, err := json.Marshal(view)
		if err != nil {
			return err
		}
		writer := *h.services
		writer.DB = tx
		return writer.FinishLedgerCompaction(*ticket, string(encoded), nil)
	}
	callErr := callCtx.Err()
	if callErr == nil {
		_, callErr = call(callCtx, ledgerConsolidationPrompt+"\n"+string(data), validate, commit)
	}
	if callErr != nil {
		_ = h.services.FinishLedgerCompaction(*ticket, "", callErr)
		return callErr
	}
	return nil
}

// Deliberately internal. Optional optimization failure must not break a valid
// outline workflow or leak model diagnostics into the customer's response.
func (h *CompatHandler) tryConsolidateLedgerBeforeOutline(ctx context.Context, userID, novelID int64, before int) {
	if err := h.consolidateLedgerBeforeOutline(ctx, userID, novelID, before); err != nil {
		log.Printf("ledger consolidation deferred: novel=%d boundary=%d error=%v", novelID, before, err)
	}
}
