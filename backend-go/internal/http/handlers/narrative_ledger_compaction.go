package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"sort"
	"strings"
	"time"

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
type ledgerCompactionView struct {
	Annotations     []ledgerRecordAnnotation `json:"annotations"`
	Groups          []ledgerHistoryGroup     `json:"groups"`
	SourceRevisions map[string]string        `json:"sourceRevisions,omitempty"`
}

const ledgerConsolidationPrompt = `
你整理长篇小说已写事实的工作账本，不写新剧情，不修改原始档案。适用于任何题材。
为每条输入记录返回 annotation：id、memoryType(STATE/CONSTRAINT/ANCHOR/EVENT)、persistence(PERSISTENT/EPISODIC/RESOLVED/UNKNOWN)、relatedEntities、indexValue，可选 relation。
indexValue 用一句话忠实记录当前值、否定和条件。关联实体从实体目录选择。代码不会识别槽位词，语义分类由你完成。LEGACY/UNKNOWN 可补标；已有 STATE/CONSTRAINT/ANCHOR、条件与 PERSISTENT 不能降级为过去事件。没有正文证明的期限结束、痊愈、死亡、交接、解除约定，不能推测。OPEN/PENDING/ACTIVATED 不能被当成 RESOLVED。
relation 为 {type:POSSESSION/KNOWLEDGE/RELATIONSHIP,subject,object}，只标正文已明确的直接关系，subject/object 用登记实体名或ID。只被人物声称的事仍是其说法，不变成世界事实。
groups 合并已经结束、不会作为当前限制的普通 EVENT 经过和已结事项，减少反复叙述。每组 sourceIds 引用完整原记录，summary 保留关键结果与因果，不加入计划或新事实。持续状态、约束、精确辨识锚点不能进入摘要组。无法安全合并就留独立记录。
每个输入ID必须且只能有一个 annotation；groups不必覆盖全部记录，同一ID最多进入一组。不得删除未结事项，不能因为已经很久就判定失效。原值由程序保留，你只补结构并压缩可归档经过。
只输出 {"annotations":[...],"groups":[...]}，不要输出解释、正文、代码围栏。
`

func ledgerPolicyHash(policy service.LedgerPolicy) string {
	raw, _ := json.Marshal(policy)
	return service.ContentHash(string(raw))
}

func decodeLedgerCompaction(raw string, records []LedgerReadRecord, entities map[string]LedgerEntity) (ledgerCompactionView, error) {
	var view ledgerCompactionView
	decoder := json.NewDecoder(strings.NewReader(extractJSONPayload(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&view); err != nil {
		return view, err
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
		if !enumLedgerValue(annotation.MemoryType, "STATE", "CONSTRAINT", "ANCHOR", "EVENT") || !enumLedgerValue(annotation.Persistence, "PERSISTENT", "EPISODIC", "RESOLVED", "UNKNOWN") || strings.TrimSpace(annotation.IndexValue) == "" {
			return view, fmt.Errorf("incomplete consolidation annotation")
		}
		terminal := enumLedgerValue(source.Status, "RESOLVED", "ABANDONED") && source.Persistence == "RESOLVED"
		if source.MemoryType != "LEGACY" && annotation.MemoryType != source.MemoryType && !(terminal && annotation.MemoryType == "EVENT") {
			return view, fmt.Errorf("consolidation cannot change an established memory type")
		}
		if source.Persistence != "UNKNOWN" && annotation.Persistence != source.Persistence {
			return view, fmt.Errorf("consolidation cannot change established validity/status")
		}
		if source.Condition != "" && annotation.MemoryType == "EVENT" {
			return view, fmt.Errorf("conditional constraint cannot be demoted")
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
	grouped := map[string]bool{}
	groups := []LedgerReadRecord{}
	for _, group := range view.Groups {
		valid := len(group.SourceIDs) > 0
		related := []string{}
		chapter := 0
		for _, id := range group.SourceIDs {
			record, ok := current[id]
			if !ok || view.SourceRevisions[id] != revisions[id] || record.protected() {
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
		if !grouped[original.ID] {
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
	for _, annotation := range next.Annotations {
		source := inputs[annotation.ID]
		annotation.RelatedEntities = ledgerStrings(source.RelatedEntities, annotation.RelatedEntities)
		if annotation.Relation == nil {
			annotation.Relation = source.Relation
		}
		annotations[annotation.ID] = annotation
	}
	result := ledgerCompactionView{}
	for _, record := range rawRecords {
		annotation, ok := annotations[record.ID]
		if !ok {
			return result, fmt.Errorf("missing original source annotation")
		}
		result.Annotations = append(result.Annotations, annotation)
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
	return h.consolidateLedgerWithCall(ctx, novelID, before, func(callCtx context.Context, prompt string) (string, error) {
		base := h.baseModelIDForExtraction("")
		if base == "" {
			return "", fmt.Errorf("base ledger model unavailable")
		}
		result, err := h.services.AI.Call(callCtx, userID, prompt, base, nil, nil, "ledger_consolidate")
		return result.Content, err
	})
}

func (h *CompatHandler) consolidateLedgerWithCall(ctx context.Context, novelID int64, before int, call func(context.Context, string) (string, error)) error {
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
		Entities map[string]LedgerEntity `json:"entities"`
		Records  []LedgerReadRecord      `json:"records"`
	}{archive.Entities, inputs})
	var raw string
	callErr := callCtx.Err()
	if callErr == nil {
		raw, callErr = call(callCtx, ledgerConsolidationPrompt+"\n"+string(data))
	}
	if callErr == nil {
		callErr = callCtx.Err()
	}
	var view ledgerCompactionView
	if callErr == nil {
		view, callErr = decodeLedgerCompaction(raw, inputs, archive.Entities)
	}
	if callErr == nil {
		view, callErr = rebaseLedgerCompaction(records, inputs, previous, view, archive.Entities)
	}
	if callErr == nil {
		callErr = callCtx.Err()
	}
	if callErr != nil {
		_ = h.services.FinishLedgerCompaction(*ticket, "", callErr)
		return callErr
	}
	encoded, _ := json.Marshal(view)
	return h.services.FinishLedgerCompaction(*ticket, string(encoded), nil)
}

// Deliberately internal. Optional optimization failure must not break a valid
// outline workflow or leak model diagnostics into the customer's response.
func (h *CompatHandler) tryConsolidateLedgerBeforeOutline(ctx context.Context, userID, novelID int64, before int) {
	if err := h.consolidateLedgerBeforeOutline(ctx, userID, novelID, before); err != nil {
		log.Printf("ledger consolidation deferred: novel=%d boundary=%d error=%v", novelID, before, err)
	}
}
