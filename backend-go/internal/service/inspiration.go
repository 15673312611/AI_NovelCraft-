package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// A claim or cache hit must not invalidate another generation's snapshot.
var ErrInspirationUnchanged = errors.New("inspiration unchanged")

// Only the program edits this document. Models return bounded, validated deltas.
// The novel lock serializes it with prose saves; Revision protects author edits.
type NovelInspirationPool struct {
	NovelID   int64 `gorm:"primaryKey;autoIncrement:false"`
	Revision  int64
	DataJSON  string `gorm:"type:longtext"`
	UpdatedAt time.Time
}

type InspirationSource struct {
	ChapterNumber int    `json:"chapterNumber"`
	SourceHash    string `json:"sourceHash"`
	BodyHash      string `json:"bodyHash,omitempty"`
	Evidence      string `json:"evidence"`
}

type InspirationResolution struct {
	ChapterNumber int    `json:"chapterNumber"`
	SourceHash    string `json:"sourceHash"`
	BodyHash      string `json:"bodyHash,omitempty"`
	Evidence      string `json:"evidence"`
	Reason        string `json:"reason"`
}

type InspirationEntry struct {
	ID                   int64                  `json:"id"`
	Version              int64                  `json:"version"`
	Stage                string                 `json:"stage"`  // CANDIDATE, POOL, MERGED, DISCARDED
	Status               string                 `json:"status"` // UNUSED, ACTIVE, USED, ABANDONED
	Expectation          string                 `json:"expectation"`
	Possibilities        []string               `json:"possibilities"`
	Suggestions          []string               `json:"suggestions,omitempty"`
	Entities             []string               `json:"entities"`
	Sources              []InspirationSource    `json:"sources"`
	Starred              bool                   `json:"starred"`
	Locked               bool                   `json:"locked"`
	AuthorEdited         bool                   `json:"authorEdited"`
	AuthorConfirmed      bool                   `json:"authorConfirmed"`
	ConfirmedFingerprint string                 `json:"confirmedFingerprint,omitempty"`
	ObservedFingerprint  string                 `json:"sourceRevision,omitempty"`
	ReviewRequired       bool                   `json:"reviewRequired"`
	Cold                 bool                   `json:"cold"`
	Deleted              bool                   `json:"deleted"`
	MergedInto           int64                  `json:"mergedInto,omitempty"`
	Reason               string                 `json:"reason,omitempty"`
	Resolution           *InspirationResolution `json:"resolution,omitempty"`
}

type InspirationPlan struct {
	ID            int64  `json:"id"`
	ChapterNumber int    `json:"chapterNumber"`
	Action        string `json:"action"`
	Detail        string `json:"detail"`
	OutlineHash   string `json:"outlineHash"`
}

type InspirationJob struct {
	SourceHash string    `json:"sourceHash"`
	BodyHash   string    `json:"bodyHash,omitempty"`
	Completed  bool      `json:"completed,omitempty"`
	State      string    `json:"state"`
	Attempt    int       `json:"attempt"`
	LastError  string    `json:"lastError,omitempty"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type InspirationState struct {
	Revision                int64                  `json:"revision"`
	NextID                  int64                  `json:"nextId"`
	Entries                 []InspirationEntry     `json:"entries"`
	Plans                   []InspirationPlan      `json:"plans"`
	Jobs                    map[int]InspirationJob `json:"jobs"`
	Consolidating           string                 `json:"-"`
	ConsolidatingAt         time.Time              `json:"-"`
	LastConsolidatedThrough int                    `json:"lastConsolidatedThrough"`
	LastConsolidationError  string                 `json:"lastConsolidationError,omitempty"`
	LastConsolidationHash   string                 `json:"-"`
}

// Persist internal lease fields separately from the public JSON representation.
type inspirationDocument struct {
	InspirationState
	Lease    string    `json:"lease,omitempty"`
	LeaseAt  time.Time `json:"leaseAt"`
	LastHash string    `json:"lastHash,omitempty"`
}

func (s *Services) EnsureInspirationSchema() error {
	if err := s.DB.AutoMigrate(&NovelInspirationPool{}); err != nil {
		return err
	}
	s.Schema.MarkTableExists("novel_inspiration_pools")
	return nil
}

func emptyInspirationState() InspirationState {
	return InspirationState{NextID: 1, Entries: []InspirationEntry{}, Plans: []InspirationPlan{}, Jobs: map[int]InspirationJob{}}
}

func readInspirationState(db *gorm.DB, novelID int64) (InspirationState, error) {
	state := emptyInspirationState()
	var row NovelInspirationPool
	err := db.Where("novel_id = ?", novelID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	var document inspirationDocument
	if err := json.Unmarshal([]byte(row.DataJSON), &document); err != nil {
		return state, fmt.Errorf("灵感池数据无法读取：%w", err)
	}
	state = document.InspirationState
	state.Revision = row.Revision
	state.Consolidating, state.ConsolidatingAt, state.LastConsolidationHash = document.Lease, document.LeaseAt, document.LastHash
	if state.Jobs == nil {
		state.Jobs = map[int]InspirationJob{}
	}
	if state.NextID < 1 {
		state.NextID = 1
	}
	return state, nil
}

func saveInspirationState(tx *gorm.DB, novelID int64, state *InspirationState) error {
	state.Revision++
	doc := inspirationDocument{InspirationState: *state, Lease: state.Consolidating, LeaseAt: state.ConsolidatingAt, LastHash: state.LastConsolidationHash}
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	row := NovelInspirationPool{NovelID: novelID, Revision: state.Revision, DataJSON: string(raw), UpdatedAt: time.Now()}
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}}, DoUpdates: clause.AssignmentColumns([]string{"revision", "data_json", "updated_at"})}).Create(&row).Error
}

// Presentation changes do not invalidate reader ideas. Keep the original hash
// for provenance and compare a separate body fingerprint for applicability.
func InspirationBodyHash(content string) string {
	if title, body := SplitGeneratedChapterHeading(content); title != "" {
		content = body
	}
	return ContentHash(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, content))
}

// A saved stylistic edit keeps the same reader ideas. Advance applicability
// hashes only for references that matched the replaced body; retain the
// extraction hash and excerpt as provenance, and never bless older stale data.
func reuseEditorialInspirations(tx *gorm.DB, novelID int64, number int, previous, current string) error {
	state, err := readInspirationState(tx, novelID)
	if err != nil {
		return err
	}
	oldHash, oldBody, newBody := ContentHash(previous), InspirationBodyHash(previous), InspirationBodyHash(current)
	changed := false
	advance := func(chapter int, hash string, body *string) {
		if chapter == number && (hash == oldHash || *body == oldBody) {
			*body = newBody
			changed = true
		}
	}
	if job, ok := state.Jobs[number]; ok {
		advance(number, job.SourceHash, &job.BodyHash)
		state.Jobs[number] = job
	}
	confirmed := map[int64]bool{}
	for i := range state.Entries {
		entry := &state.Entries[i]
		confirmed[entry.ID] = entry.AuthorConfirmed || (entry.ConfirmedFingerprint != "" && entry.ConfirmedFingerprint == entry.ObservedFingerprint)
		for j := range entry.Sources {
			source := &entry.Sources[j]
			advance(source.ChapterNumber, source.SourceHash, &source.BodyHash)
		}
		if entry.Resolution != nil {
			advance(entry.Resolution.ChapterNumber, entry.Resolution.SourceHash, &entry.Resolution.BodyHash)
		}
	}
	if !changed {
		return nil
	}
	if err := hydrateInspirationState(tx, novelID, &state); err != nil {
		return err
	}
	for i := range state.Entries {
		entry := &state.Entries[i]
		if confirmed[entry.ID] && !entry.ReviewRequired {
			entry.ConfirmedFingerprint, entry.AuthorConfirmed = entry.ObservedFingerprint, true
		}
	}
	return saveInspirationState(tx, novelID, &state)
}

func hydrateInspirationState(db *gorm.DB, novelID int64, state *InspirationState) error {
	var chapters []struct {
		ChapterNumber int
		SourceHash    string
	}
	if err := db.Table("chapters").Select("chapter_number, SHA2(COALESCE(content, ''), 256) AS source_hash").Where("novel_id = ?", novelID).Scan(&chapters).Error; err != nil {
		return err
	}
	hashes := map[int]string{}
	bodyHashes := map[int]string{}
	for _, ch := range chapters {
		hashes[ch.ChapterNumber] = ch.SourceHash
	}
	// Reuse already known fingerprints when the exact version is unchanged.
	// Only newly referenced or changed chapters need their full prose loaded.
	referenced := map[int]bool{}
	cache := func(number int, hash, bodyHash string) {
		referenced[number] = true
		if hash == hashes[number] && bodyHash != "" {
			bodyHashes[number] = bodyHash
		}
	}
	for number, job := range state.Jobs {
		cache(number, job.SourceHash, job.BodyHash)
	}
	for _, entry := range state.Entries {
		for _, source := range entry.Sources {
			cache(source.ChapterNumber, source.SourceHash, source.BodyHash)
		}
		if entry.Resolution != nil {
			cache(entry.Resolution.ChapterNumber, entry.Resolution.SourceHash, entry.Resolution.BodyHash)
		}
	}
	loadNumbers := []int{}
	for number := range referenced {
		if _, exists := hashes[number]; exists && bodyHashes[number] == "" {
			loadNumbers = append(loadNumbers, number)
		}
	}
	if len(loadNumbers) > 0 {
		var bodies []struct {
			ChapterNumber int
			Content       string
		}
		if err := db.Table("chapters").Select("chapter_number, content").Where("novel_id = ? AND chapter_number IN ?", novelID, loadNumbers).Scan(&bodies).Error; err != nil {
			return err
		}
		for _, row := range bodies {
			bodyHashes[row.ChapterNumber] = InspirationBodyHash(row.Content)
		}
	}
	// Legacy entries stored only the exact prose hash. Recover their baseline
	// from a verified historical version; an excerpt match alone is insufficient.
	missing := map[string]bool{}
	need := func(number int, hash, bodyHash string) {
		if bodyHash == "" && hash != hashes[number] {
			missing[hash] = true
		}
	}
	for number, job := range state.Jobs {
		need(number, job.SourceHash, job.BodyHash)
	}
	for _, entry := range state.Entries {
		for _, source := range entry.Sources {
			need(source.ChapterNumber, source.SourceHash, source.BodyHash)
		}
		if entry.Resolution != nil {
			need(entry.Resolution.ChapterNumber, entry.Resolution.SourceHash, entry.Resolution.BodyHash)
		}
	}
	legacy := map[string]string{}
	if len(missing) > 0 && db.Migrator().HasTable("writing_version_history") {
		wanted := []string{}
		for hash := range missing {
			wanted = append(wanted, hash)
		}
		var history []struct {
			Content    string
			SourceHash string
		}
		if err := db.Table("writing_version_history").Select("content, SHA2(content, 256) AS source_hash").Where("novel_id = ? AND chapter_id IS NOT NULL AND SHA2(content, 256) IN ?", novelID, wanted).Scan(&history).Error; err != nil {
			return err
		}
		for _, row := range history {
			legacy[row.SourceHash] = InspirationBodyHash(row.Content)
		}
	}
	matches := func(number int, hash string, baseline *string) bool {
		current, exists := hashes[number]
		if !exists {
			return false
		}
		if *baseline == "" {
			if current == hash {
				*baseline = bodyHashes[number]
			} else {
				*baseline = legacy[hash]
			}
		}
		return current == hash || (*baseline != "" && *baseline == bodyHashes[number])
	}
	completedSources := map[string]bool{}
	for _, entry := range state.Entries {
		for _, source := range entry.Sources {
			completedSources[fmt.Sprintf("%d:%s", source.ChapterNumber, source.SourceHash)] = true
		}
	}
	for number, job := range state.Jobs {
		if !matches(number, job.SourceHash, &job.BodyHash) {
			job.State = "stale"
		} else if job.State == "stale" && job.LastError == "" && (job.Completed || completedSources[fmt.Sprintf("%d:%s", number, job.SourceHash)]) {
			job.State = "ready"
		}
		state.Jobs[number] = job
	}
	for i := range state.Entries {
		e := &state.Entries[i]
		e.ReviewRequired = false
		fingerprint := ""
		legacyFingerprint := ""
		for j := range e.Sources {
			source := &e.Sources[j]
			if !matches(source.ChapterNumber, source.SourceHash, &source.BodyHash) {
				e.ReviewRequired = true
			}
		}
		for _, source := range e.Sources {
			fingerprint += fmt.Sprintf("%d:%s:%s;", source.ChapterNumber, source.SourceHash, bodyHashes[source.ChapterNumber])
			legacyFingerprint += fmt.Sprintf("%d:%s:%s;", source.ChapterNumber, source.SourceHash, hashes[source.ChapterNumber])
		}
		if e.Resolution != nil && !matches(e.Resolution.ChapterNumber, e.Resolution.SourceHash, &e.Resolution.BodyHash) {
			e.ReviewRequired = true
		}
		if e.Resolution != nil {
			fingerprint += fmt.Sprintf("resolution:%d:%s:%s", e.Resolution.ChapterNumber, e.Resolution.SourceHash, bodyHashes[e.Resolution.ChapterNumber])
			legacyFingerprint += fmt.Sprintf("resolution:%d:%s:%s", e.Resolution.ChapterNumber, e.Resolution.SourceHash, hashes[e.Resolution.ChapterNumber])
		}
		e.ObservedFingerprint = ContentHash(fingerprint)
		if e.ConfirmedFingerprint == ContentHash(legacyFingerprint) {
			e.ConfirmedFingerprint = e.ObservedFingerprint
		}
		e.AuthorConfirmed = e.ConfirmedFingerprint != "" && e.ConfirmedFingerprint == e.ObservedFingerprint
		if e.AuthorConfirmed {
			e.ReviewRequired = false
		}
	}
	if len(state.Plans) > 0 && db.Migrator().HasTable("volume_chapter_outlines") {
		var outlines []struct {
			GlobalChapterNumber int
			Direction           string
		}
		if err := db.Table("volume_chapter_outlines").Select("global_chapter_number, direction").Where("novel_id = ?", novelID).Scan(&outlines).Error; err != nil {
			return err
		}
		outlineHashes := map[int]string{}
		for _, outline := range outlines {
			outlineHashes[outline.GlobalChapterNumber] = ContentHash(outline.Direction)
		}
		valid := []InspirationPlan{}
		for _, p := range state.Plans {
			if p.OutlineHash == outlineHashes[p.ChapterNumber] {
				valid = append(valid, p)
			}
		}
		state.Plans = valid
	}
	reconcileInspirationPlans(state)
	return nil
}

func (s *Services) InspirationState(novelID int64) (InspirationState, error) {
	state, err := readInspirationState(s.DB, novelID)
	if err == nil {
		err = hydrateInspirationState(s.DB, novelID, &state)
	}
	return state, err
}

func (s *Services) MutateInspiration(novelID int64, change func(*gorm.DB, *InspirationState) error) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := LockStoryNovel(tx, novelID); err != nil {
			return err
		}
		return MutateInspirationTx(tx, novelID, change)
	})
}

// The caller must hold the novel lock (also used by chapter and outline writes).
func MutateInspirationTx(tx *gorm.DB, novelID int64, change func(*gorm.DB, *InspirationState) error) error {
	state, err := readInspirationState(tx, novelID)
	if err != nil {
		return err
	}
	if err := hydrateInspirationState(tx, novelID, &state); err != nil {
		return err
	}
	if err := change(tx, &state); err != nil {
		if errors.Is(err, ErrInspirationUnchanged) {
			return nil
		}
		return err
	}
	return saveInspirationState(tx, novelID, &state)
}

func inspirationProtected(e InspirationEntry) bool { return e.Starred || e.Locked || e.AuthorEdited }

func (s *InspirationState) Entry(id int64) *InspirationEntry {
	for i := range s.Entries {
		if s.Entries[i].ID == id {
			return &s.Entries[i]
		}
	}
	return nil
}

func (e InspirationEntry) LastChapter() int {
	last := 0
	for _, source := range e.Sources {
		if source.ChapterNumber > last {
			last = source.ChapterNumber
		}
	}
	return last
}

func NormalizeInspirationText(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, text)
}

func inspirationUnion(a, b []string, limit int) []string {
	result, seen := []string{}, map[string]bool{}
	for _, group := range [][]string{a, b} {
		for _, value := range group {
			value = strings.TrimSpace(value)
			key := NormalizeInspirationText(value)
			if key != "" && !seen[key] {
				result = append(result, value)
				seen[key] = true
			}
		}
	}
	if len(result) > limit {
		result = result[:limit]
	}
	return result
}

type InspirationCandidate struct {
	Evidence      string   `json:"evidence"`
	Expectation   string   `json:"expectation"`
	Possibilities []string `json:"possibilities"`
	Entities      []string `json:"entities"`
}

func ValidateInspirationCandidates(items []InspirationCandidate, prose string) error {
	if items == nil || len(items) > 3 {
		return fmt.Errorf("灵感必须为0到3条的 candidates 数组")
	}
	for _, item := range items {
		if n := len([]rune(strings.TrimSpace(item.Evidence))); n > 300 {
			return fmt.Errorf("灵感原文依据超过300字")
		}
		if n := len([]rune(strings.TrimSpace(item.Expectation))); n == 0 || n > 250 {
			return fmt.Errorf("读者期待须为1到250字")
		}
		if len(item.Possibilities) < 1 || len(item.Possibilities) > 3 {
			return fmt.Errorf("每条灵感须有1到3个发展方向")
		}
		for _, text := range item.Possibilities {
			if n := len([]rune(strings.TrimSpace(text))); n == 0 || n > 250 {
				return fmt.Errorf("发展方向须为1到250字")
			}
		}
		if len(item.Entities) > 6 {
			return fmt.Errorf("关联对象不能超过6个")
		}
		for _, entity := range item.Entities {
			if n := len([]rune(strings.TrimSpace(entity))); n == 0 || n > 30 {
				return fmt.Errorf("关联对象须为1到30字")
			}
		}
	}
	return nil
}

func AddInspirationCandidates(state *InspirationState, number int, hash string, items []InspirationCandidate, bodyHash ...string) {
	baseline := ""
	if len(bodyHash) > 0 {
		baseline = bodyHash[0]
	}
	for _, item := range items {
		duplicate := false
		for _, e := range state.Entries {
			if NormalizeInspirationText(e.Expectation) != NormalizeInspirationText(item.Expectation) {
				continue
			}
			for _, src := range e.Sources {
				if src.ChapterNumber == number && src.SourceHash == hash {
					duplicate = true
				}
			}
		}
		if duplicate {
			continue
		}
		state.Entries = append(state.Entries, InspirationEntry{ID: state.NextID, Version: 1, Stage: "CANDIDATE", Status: "UNUSED", Expectation: strings.TrimSpace(item.Expectation), Possibilities: inspirationUnion(nil, item.Possibilities, 3), Entities: inspirationUnion(nil, item.Entities, 6), Sources: []InspirationSource{{ChapterNumber: number, SourceHash: hash, BodyHash: baseline, Evidence: item.Evidence}}})
		state.NextID++
	}
}

type InspirationAction struct {
	CandidateID int64  `json:"candidateId"`
	Action      string `json:"action"`
	TargetID    int64  `json:"targetId,omitempty"`
	Reason      string `json:"reason"`
}

type InspirationResolveAction struct {
	ID            int64  `json:"id"`
	Status        string `json:"status"`
	ChapterNumber int    `json:"chapterNumber"`
	Evidence      string `json:"evidence"`
	Reason        string `json:"reason"`
}

type InspirationDelta struct {
	Actions     []InspirationAction        `json:"actions"`
	Resolutions []InspirationResolveAction `json:"resolutions"`
}

// Selection never uses a volume outline: relevance comes from prose and entities.
func SelectInspirations(state InspirationState, before, limit int, query string, includeClosed bool) []InspirationEntry {
	if limit <= 0 {
		return []InspirationEntry{}
	}
	query = NormalizeInspirationText(query)
	type ranked struct {
		entry InspirationEntry
		score int
	}
	rows := []ranked{}
	for _, e := range state.Entries {
		if (e.Stage != "POOL" && !(includeClosed && (e.Stage == "DISCARDED" || e.Deleted))) || e.ReviewRequired || e.LastChapter() >= before {
			continue
		}
		if !includeClosed && (e.Deleted || e.Cold || (e.Status != "UNUSED" && e.Status != "ACTIVE")) {
			continue
		}
		score := e.LastChapter()
		if score > 9999 {
			score = 9999
		}
		if strings.Contains(query, NormalizeInspirationText(e.Expectation)) {
			score += 1000000
		}
		if e.Status == "ACTIVE" {
			score += 100000
		}
		if e.Starred {
			score += 50000
		}
		for _, name := range e.Entities {
			if strings.Contains(query, NormalizeInspirationText(name)) {
				score += 10000
			}
		}
		// Short character n-grams also recall older unnamed ideas and tombstones.
		runes := []rune(NormalizeInspirationText(e.Expectation))
		for i := 0; i+3 <= len(runes); i++ {
			if strings.Contains(query, string(runes[i:i+3])) {
				score += 100
			}
		}
		rows = append(rows, ranked{e, score})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].score == rows[j].score {
			return rows[i].entry.ID < rows[j].entry.ID
		}
		return rows[i].score > rows[j].score
	})
	result := []InspirationEntry{}
	for _, row := range rows {
		if len(result) == limit {
			break
		}
		result = append(result, row.entry)
	}
	// Reserve one place for a dormant older idea instead of only recent choices.
	if !includeClosed && len(rows) > limit && limit > 1 {
		for i := len(rows) - 1; i >= limit; i-- {
			if rows[i].entry.Status == "UNUSED" {
				result[limit-1] = rows[i].entry
				break
			}
		}
	}
	return result
}

func PendingInspirations(state InspirationState, before, limit int) []InspirationEntry {
	result := []InspirationEntry{}
	for _, e := range state.Entries {
		if e.Stage == "CANDIDATE" && !e.Deleted && !e.ReviewRequired && e.LastChapter() < before {
			result = append(result, e)
		}
		if len(result) == limit {
			break
		}
	}
	return result
}

// Apply a complete delta to a cloned state. The caller persists it atomically.
// Text, stars and manual edits can never be replaced by this API.
func ApplyInspirationDelta(state *InspirationState, delta InspirationDelta, pending, related []InspirationEntry, evidence map[int]InspirationResolution) error {
	copy := *state
	copy.Entries = append([]InspirationEntry(nil), state.Entries...)
	for i := range copy.Entries {
		e := &copy.Entries[i]
		e.Sources = append([]InspirationSource(nil), e.Sources...)
		e.Possibilities = append([]string(nil), e.Possibilities...)
		e.Suggestions = append([]string(nil), e.Suggestions...)
		e.Entities = append([]string(nil), e.Entities...)
	}
	if err := applyInspirationDelta(&copy, delta, pending, related, evidence); err != nil {
		return err
	}
	*state = copy
	return nil
}

func applyInspirationDelta(state *InspirationState, delta InspirationDelta, pending, related []InspirationEntry, evidence map[int]InspirationResolution) error {
	allowed, seen, keeps := map[int64]bool{}, map[int64]bool{}, map[int64]bool{}
	for _, e := range related {
		allowed[e.ID] = true
	}
	for _, a := range delta.Actions {
		if a.Action == "keep" {
			keeps[a.CandidateID] = true
		}
	}
	pendingIDs := map[int64]bool{}
	for _, e := range pending {
		pendingIDs[e.ID] = true
		allowed[e.ID] = true
	}
	if len(delta.Actions) != len(pending) {
		return fmt.Errorf("整合必须逐条处理本次全部候选")
	}
	for _, a := range delta.Actions {
		e := state.Entry(a.CandidateID)
		if !pendingIDs[a.CandidateID] || seen[a.CandidateID] || e == nil || e.Stage != "CANDIDATE" || e.ReviewRequired || e.Deleted {
			return fmt.Errorf("整合引用了无效或重复的候选编号")
		}
		seen[a.CandidateID] = true
		if inspirationProtected(*e) && a.Action != "keep" {
			return fmt.Errorf("人工加星、锁定或编辑的候选必须保留")
		}
		if len([]rune(a.Reason)) > 300 {
			return fmt.Errorf("整合原因过长")
		}
		switch a.Action {
		case "keep", "discard":
		case "merge":
			target := state.Entry(a.TargetID)
			if a.TargetID == a.CandidateID || !allowed[a.TargetID] || target == nil || target.ReviewRequired || (target.Stage != "POOL" && target.Stage != "DISCARDED" && !target.Deleted && !keeps[target.ID]) {
				return fmt.Errorf("合并目标不在本次输入或不是保留条目")
			}
		default:
			return fmt.Errorf("不支持的灵感整合动作")
		}
	}
	// Promote before merging so action order cannot change the result.
	for _, a := range delta.Actions {
		if a.Action == "keep" {
			e := state.Entry(a.CandidateID)
			e.Stage = "POOL"
			e.Version++
		}
	}
	for _, a := range delta.Actions {
		e := state.Entry(a.CandidateID)
		switch a.Action {
		case "discard":
			e.Stage, e.Reason = "DISCARDED", a.Reason
			e.Version++
		case "merge":
			target := state.Entry(a.TargetID)
			for _, source := range e.Sources {
				found := false
				for _, old := range target.Sources {
					if old == source {
						found = true
					}
				}
				if !found {
					target.Sources = append(target.Sources, source)
				}
			}
			if inspirationProtected(*target) {
				target.Suggestions = inspirationUnion(target.Suggestions, e.Possibilities, 6)
			} else {
				target.Possibilities = inspirationUnion(target.Possibilities, e.Possibilities, 6)
			}
			target.Entities = inspirationUnion(target.Entities, e.Entities, 8)
			if !target.Deleted && target.Status == "UNUSED" {
				target.Cold = false
			}
			target.Version++
			e.Stage, e.MergedInto, e.Reason = "MERGED", target.ID, a.Reason
			e.Version++
		}
	}
	resolved := map[int64]bool{}
	for _, action := range delta.Resolutions {
		e := state.Entry(action.ID)
		source, ok := evidence[action.ChapterNumber]
		if e == nil || !allowed[action.ID] || e.Stage != "POOL" || e.Deleted || e.ReviewRequired || resolved[action.ID] {
			return fmt.Errorf("状态变化引用了无效灵感")
		}
		if inspirationProtected(*e) {
			return fmt.Errorf("人工保护条目的状态只能由作者修改")
		}
		if action.Status != "USED" && action.Status != "ABANDONED" {
			return fmt.Errorf("整合只能确认已用或有证据的放弃")
		}
		quote := strings.TrimSpace(action.Evidence)
		if ok {
			if exact, matched := SavedProseEvidence(source.Evidence, action.Evidence); matched {
				quote = exact
			}
		}
		if runes := []rune(quote); len(runes) > 300 {
			quote = string(runes[:300])
		}
		reason := strings.TrimSpace(action.Reason)
		if runes := []rune(reason); len(runes) > 300 {
			reason = string(runes[:300])
		}
		if !ok || action.ChapterNumber < e.LastChapter() || quote == "" || reason == "" {
			return fmt.Errorf("状态变化缺少本次真实正文证据")
		}
		if e.Status == "USED" || e.Status == "ABANDONED" {
			return fmt.Errorf("已关闭的灵感不可由AI重新改变状态")
		}
		e.Status = action.Status
		e.Resolution = &InspirationResolution{ChapterNumber: action.ChapterNumber, SourceHash: source.SourceHash, BodyHash: source.BodyHash, Evidence: quote, Reason: reason}
		e.Version++
		resolved[action.ID] = true
	}
	return nil
}

func CoolInspirationEntries(state *InspirationState, chapter int) {
	for i := range state.Entries {
		e := &state.Entries[i]
		if e.Stage == "POOL" && e.Status == "UNUSED" && !inspirationProtected(*e) && !e.ReviewRequired && chapter-e.LastChapter() > 30 && !e.Cold {
			e.Cold = true
			e.Version++
		}
	}
}

func reconcileInspirationPlans(state *InspirationState) {
	active := map[int64]bool{}
	for _, p := range state.Plans {
		active[p.ID] = true
	}
	for i := range state.Entries {
		e := &state.Entries[i]
		if e.Status == "ACTIVE" && !active[e.ID] {
			e.Status = "UNUSED"
			e.Version++
		}
		if e.Stage == "POOL" && !e.Deleted && active[e.ID] && e.Status == "UNUSED" {
			e.Status = "ACTIVE"
			e.Cold = false
			e.Version++
		}
	}
}

func ReplaceInspirationPlans(state *InspirationState, start, end int, plans []InspirationPlan, selected map[int64]bool) error {
	for _, p := range plans {
		e := state.Entry(p.ID)
		if !selected[p.ID] || e == nil || e.Stage != "POOL" || e.Deleted || e.ReviewRequired || (e.Status != "UNUSED" && e.Status != "ACTIVE") || p.ChapterNumber < start || p.ChapterNumber > end || strings.TrimSpace(p.Detail) == "" || len([]rune(p.Detail)) > 300 {
			return fmt.Errorf("章纲采用了未提供、不可用的灵感或章节安排无效")
		}
		if p.Action != "START" && p.Action != "ADVANCE" && p.Action != "REVEAL" {
			return fmt.Errorf("灵感动作只能是 START、ADVANCE 或 REVEAL")
		}
	}
	kept := []InspirationPlan{}
	for _, p := range state.Plans {
		if p.ChapterNumber < start || p.ChapterNumber > end {
			kept = append(kept, p)
		}
	}
	state.Plans = append(kept, plans...)
	reconcileInspirationPlans(state)
	return nil
}
