package service

import (
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// A durable deployment result, separate from chapter memory validity.
// It explains skipped imports and also prevents a later restart from silently
// restoring an imported checkpoint the author has invalidated.
type LegacyGraphMigration struct {
	NovelID        int64     `gorm:"primaryKey" json:"-"`
	Status         string    `gorm:"size:20;not null" json:"status"`
	Code           string    `gorm:"size:64;not null" json:"code"`
	ThroughChapter int       `json:"throughChapter"`
	Message        string    `gorm:"size:500;not null" json:"message"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// Only current graph state is available in many old installations. Import one
// continuation checkpoint, never copy the current graph into earlier chapters.
var legacyGraphTables = []string{
	"graph_character_state", "graph_relationship_state", "graph_open_quest",
	"graph_foreshadowing", "graph_event", "graph_world_rule",
}

type legacyGraphData map[string][]map[string]any

func graphText(value any) string {
	if value == nil {
		return ""
	}
	switch v := value.(type) {
	case []byte:
		return strings.TrimSpace(string(v))
	case string:
		return strings.TrimSpace(v)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func graphChapter(row map[string]any, keys ...string) int {
	n := 0
	for _, key := range keys {
		v, _ := strconv.Atoi(graphText(row[key]))
		if v > n {
			n = v
		}
	}
	return n
}

func graphRecordChapter(row map[string]any) int {
	// Planned deadlines/reveals are deliberately excluded.
	return graphChapter(row, "chapter_number", "last_updated_chapter", "introduced_chapter", "resolved_chapter", "introduced_at", "last_touched_chapter")
}

func graphTimestamp(value any) time.Time {
	if v, ok := value.(time.Time); ok {
		return v
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999", "2006-01-02 15:04:05"} {
		if v, err := time.Parse(layout, graphText(value)); err == nil {
			return v
		}
	}
	return time.Time{}
}

func (s *Services) migrateLegacyGraphs() error {
	if !s.Schema.TableExists("chapters") || !s.Schema.TableExists("chapter_narrative_states") {
		return nil
	}
	ids := map[int64]bool{}
	for _, table := range legacyGraphTables {
		if !s.Schema.TableExists(table) {
			continue
		}
		var found []int64
		if err := s.DB.Table(table+" g").Distinct("g.novel_id").Joins("JOIN novels v ON v.id = g.novel_id").Pluck("g.novel_id", &found).Error; err != nil {
			return err
		}
		for _, id := range found {
			ids[id] = true
		}
	}
	ordered := make([]int64, 0, len(ids))
	for id := range ids {
		ordered = append(ordered, id)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	for _, id := range ordered {
		if err := s.migrateLegacyGraphNovel(id); err != nil {
			return fmt.Errorf("migrate graph for novel %d: %w", id, err)
		}
	}
	if len(ordered) > 0 {
		var results []struct {
			Status string
			Total  int64
		}
		if err := s.DB.Model(&LegacyGraphMigration{}).Where("novel_id IN ?", ordered).Select("status, COUNT(*) AS total").Group("status").Scan(&results).Error; err != nil {
			return err
		}
		for _, result := range results {
			log.Printf("legacy graph migration: %s=%d (details: legacy_graph_migrations)", result.Status, result.Total)
		}
	}
	return nil
}

// Explicit synchronization always retries an eligible free graph import first.
// Missing old graphs are not a reason to invoke a model for every old chapter.
func (s *Services) TryMigrateLegacyGraph(novelID int64) error {
	for _, table := range legacyGraphTables {
		if !s.Schema.TableExists(table) {
			continue
		}
		var exists int
		if err := s.DB.Table(table).Select("1").Where("novel_id = ?", novelID).Limit(1).Scan(&exists).Error; err != nil {
			return err
		}
		if exists == 1 {
			return s.migrateLegacyGraphNovel(novelID)
		}
	}
	return nil
}

func (s *Services) migrateLegacyGraphNovel(novelID int64) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := LockStoryNovel(tx, novelID); err != nil {
			return err
		}
		var prior LegacyGraphMigration
		if err := tx.Where("novel_id = ?", novelID).Limit(1).Find(&prior).Error; err != nil {
			return err
		}
		if prior.Status == "migrated" {
			return nil
		}
		saveResult := func(status, code string, through int, message string) error {
			row := LegacyGraphMigration{NovelID: novelID, Status: status, Code: code, ThroughChapter: through, Message: message, UpdatedAt: time.Now()}
			return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}}, DoUpdates: clause.AssignmentColumns([]string{"status", "code", "through_chapter", "message", "updated_at"})}).Create(&row).Error
		}
		skip := func(code string, through int, message string) error {
			return saveResult("skipped", code, through, message)
		}
		// Detect a successful import made by the previous release before the
		// deployment report existed. Keep its checkpoint and invalidations.
		var importedThrough int
		if err := tx.Table("story_memory_archives").Select("COALESCE(MIN(chapter_number),0)").
			Where("novel_id = ? AND JSON_UNQUOTE(JSON_EXTRACT(IF(JSON_VALID(state_json), state_json, '{}'), '$.migrationSource')) = ?", novelID, "legacy_graph").
			Scan(&importedThrough).Error; err != nil {
			return err
		}
		if importedThrough > 0 {
			return saveResult("migrated", "IMPORTED", importedThrough, fmt.Sprintf("旧图谱已迁移为第%d章末的接续账本；从该章之后继续写作无需重新提取此前正文。", importedThrough))
		}
		var jobs []ChapterMemoryJob
		if err := tx.Where("novel_id = ?", novelID).Find(&jobs).Error; err != nil {
			return err
		}
		for _, job := range jobs {
			if job.AuthorCorrected {
				return skip("EXISTING_MEMORY_STATE", 0, fmt.Sprintf("第%d章有作者修正，未用旧图谱覆盖作者确认的记忆。", job.ChapterNumber))
			}
			if job.LegacyThrough > 0 {
				return skip("EXISTING_MEMORY_STATE", 0, fmt.Sprintf("第%d章已有迁移覆盖记录，未重复导入旧图谱；请核查原迁移账本。", job.ChapterNumber))
			}
			if job.State == "running" && time.Since(job.UpdatedAt) <= 15*time.Minute {
				return skip("EXISTING_MEMORY_STATE", 0, fmt.Sprintf("第%d章账本正在同步，请等待完成后重试迁移。", job.ChapterNumber))
			}
		}
		data := legacyGraphData{}
		through := 0
		var graphUpdated time.Time
		for _, table := range legacyGraphTables {
			if !s.Schema.TableExists(table) {
				continue
			}
			var rows []map[string]any
			if err := tx.Table(table).Where("novel_id = ?", novelID).Order("id ASC").Find(&rows).Error; err != nil {
				return err
			}
			data[table] = rows
			for _, row := range rows {
				for _, key := range []string{"updated_at", "created_at"} {
					if stamp := graphTimestamp(row[key]); stamp.After(graphUpdated) {
						graphUpdated = stamp
					}
				}
				if n := graphRecordChapter(row); n > through {
					through = n
				}
			}
		}
		if through <= 0 {
			return skip("UNKNOWN_BOUNDARY", 0, "旧图谱没有可确认的已发生章节编号，未自动迁移；需要按正文同步账本。")
		} // No trustworthy chapter boundary.
		// A handful of early snapshots must not exclude a long graph-backed
		// book. Append at the graph boundary, preserving all existing payloads.
		// Never replace author edits. Invalid snapshots and failed/stale jobs
		// are not usable memory and must not veto a first graph import.
		for _, table := range []string{"chapter_narrative_states", "story_memory_archives"} {
			var count int64
			if err := tx.Table(table).Where("novel_id = ? AND (state_json LIKE ? OR state_json LIKE ?)", novelID, "%author_override%", "%作者修正%").Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return skip("EXISTING_LEDGER", through, "已有作者修正，未用旧图谱覆盖作者确认的记忆。")
			}
		}
		revisions, err := storyRevisionRows(tx, novelID, 0)
		if err != nil {
			return err
		}
		readyChapters := map[int]bool{}
		for _, chapter := range revisions {
			accepted := chapter.AcceptedHash
			if accepted == "" {
				accepted = chapter.SourceHash
			}
			if chapter.State == "ready" && !chapter.ReviewRequired && accepted == chapter.ContentHash && chapter.SnapshotReady && chapter.ArchiveReady {
				if chapter.ChapterNumber >= through {
					return skip("EXISTING_LEDGER", through, fmt.Sprintf("第%d章已有有效账本，未用较早的旧图谱覆盖。", chapter.ChapterNumber))
				}
				readyChapters[chapter.ChapterNumber] = true
			}
		}
		var chapters []struct {
			ChapterNumber int
			Content       string
			UpdatedAt     time.Time
		}
		if err := tx.Table("chapters").Select("chapter_number, content, updated_at").Where("novel_id = ? AND TRIM(COALESCE(content, '')) <> ''", novelID).Order("chapter_number ASC").Scan(&chapters).Error; err != nil {
			return err
		}
		endpoint := -1
		for i, chapter := range chapters {
			if chapter.ChapterNumber == through {
				endpoint = i
			}
		}
		if endpoint < 0 {
			return skip("MISSING_BOUNDARY_PROSE", through, fmt.Sprintf("旧图谱记录到第%d章，但该章没有已保存正文，未自动迁移。", through))
		} // Future/planned/deleted graph chapters cannot certify prose.
		// updated_at also changes on title/summary edits and no-op saves. It
		// cannot establish that prose diverged from the old graph. Preserve
		// the timestamp difference as migration provenance, not a veto.
		laterSavedCount, firstLaterSaved := 0, 0
		for _, chapter := range chapters[:endpoint+1] {
			if !graphUpdated.IsZero() && chapter.UpdatedAt.After(graphUpdated) {
				laterSavedCount++
				if firstLaterSaved == 0 {
					firstLaterSaved = chapter.ChapterNumber
				}
			}
		}
		protagonist := "主角"
		if s.Schema.TableExists("characters") {
			var rows []map[string]any
			if err := tx.Table("characters").Where("novel_id = ?", novelID).Order("id ASC").Find(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				role := strings.ToUpper(graphText(row["role"]))
				if role == "PROTAGONIST" || role == "主角" || role == "男主" || role == "女主" {
					if name := graphText(row["name"]); name != "" {
						protagonist = name
						break
					}
				}
			}
		}
		if protagonist == "主角" && len(readyChapters) > 0 {
			var priorName string
			if err := tx.Table("chapter_narrative_states s").
				Joins("JOIN chapter_memory_jobs j ON j.novel_id = s.novel_id AND j.chapter_number = s.chapter_number AND j.state = 'ready'").
				Select("JSON_UNQUOTE(JSON_EXTRACT(s.state_json, '$.protagonist.name'))").
				Where("s.novel_id = ? AND s.chapter_number < ?", novelID, through).
				Order("s.chapter_number DESC").Limit(1).Scan(&priorName).Error; err != nil {
				return err
			}
			if strings.TrimSpace(priorName) != "" {
				protagonist = priorName
			}
		}
		state := legacyGraphLedger(data, protagonist, through, ContentHash(chapters[endpoint].Content))
		if !state.usable {
			return skip("NO_USABLE_GRAPH_STATE", through, "旧图谱没有可转换的人物、关系、事件或规则，未自动迁移。")
		}
		encoded, err := json.Marshal(state.ledger)
		if err != nil {
			return err
		}
		now := time.Now()
		row := map[string]any{"novel_id": novelID, "chapter_number": through, "volume_id": 0, "state_json": string(encoded), "created_at": now, "updated_at": now}
		if err := tx.Table("chapter_narrative_states").Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}, {Name: "chapter_number"}}, DoUpdates: clause.AssignmentColumns([]string{"volume_id", "state_json", "updated_at"})}).Create(row).Error; err != nil {
			return err
		}
		archive := StoryMemoryArchive{NovelID: novelID, ChapterNumber: through, SourceHash: ContentHash(chapters[endpoint].Content), StateJSON: string(encoded), CreatedAt: now}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}, {Name: "chapter_number"}, {Name: "source_hash"}}, DoUpdates: clause.AssignmentColumns([]string{"state_json"})}).Create(&archive).Error; err != nil {
			return err
		}
		for _, chapter := range chapters[:endpoint+1] {
			if readyChapters[chapter.ChapterNumber] {
				continue // Keep the original per-chapter ledger and its job intact.
			}
			hash := ContentHash(chapter.Content)
			job := ChapterMemoryJob{NovelID: novelID, ChapterNumber: chapter.ChapterNumber, SourceHash: hash, AcceptedHash: hash, SourceContent: chapter.Content, State: "ready", LegacyThrough: through, UpdatedAt: now}
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "novel_id"}, {Name: "chapter_number"}}, DoUpdates: clause.AssignmentColumns([]string{"source_hash", "accepted_hash", "source_content", "state", "legacy_through", "updated_at", "last_error", "retry_model", "review_required"})}).Create(&job).Error; err != nil {
				return err
			}
		}
		message := fmt.Sprintf("旧图谱已迁移为第%d章末的接续账本；从该章之后继续写作无需重新提取此前正文。", through)
		if laterSavedCount > 0 {
			message += fmt.Sprintf("另有%d章保存时间晚于图谱（含第%d章），已按旧图谱建立记忆基线，不据保存时间判定正文变化。", laterSavedCount, firstLaterSaved)
		}
		return saveResult("migrated", "IMPORTED", through, message)
	})
}

type legacyGraphConversion struct {
	ledger map[string]any
	usable bool
}

func legacyGraphLedger(data legacyGraphData, protagonist string, through int, hash string) legacyGraphConversion {
	characters := map[string]any{}
	facts, crises, seeds := []any{}, []any{}, []any{}
	milestones := []string{}
	usable := false
	identity := "旧图谱未记录"
	// These are imported records, not newly verified prose quotations.
	addFact := func(table string, row map[string]any, entity, kind, value string, aliases []string) {
		if entity == "" || value == "" || value == "[]" || value == "{}" {
			return
		}
		facts = append(facts, map[string]any{"entity": entity, "aliases": aliases, "kind": kind, "value": value, "certainty": "inferred", "perspective": "旧图谱记录（升级迁移，未重新核验正文）", "sourceChapter": graphRecordChapter(row), "evidence": "旧图谱迁移：" + table + "/" + graphText(row["id"])})
		usable = true
	}
	for _, row := range data["graph_character_state"] {
		name := graphText(row["character_name"])
		if name == "" {
			continue
		}
		life := "UNKNOWN"
		switch strings.ToLower(graphText(row["alive"])) {
		case "0", "false":
			life = "DEAD"
		case "1", "true":
			life = "ALIVE"
		}
		characters[name] = map[string]any{"lifeState": life, "location": graphText(row["location"]), "lastChangedChapter": graphRecordChapter(row), "lastAppearedChapter": 0, "attitude": "", "knownTruth": "旧图谱未记录个人知情度，不能据秘密持有者推定其他人知晓", "evidence": "旧图谱迁移：graph_character_state/" + graphText(row["id"])}
		if name == protagonist && graphText(row["social_status"]) != "" {
			identity = graphText(row["social_status"])
		}
		for _, field := range []struct{ key, kind string }{{"realm", "境界"}, {"affiliation", "所属势力"}, {"social_status", "身份"}, {"backers", "靠山"}, {"tags", "人物标签"}, {"secrets", "持有秘密（不代表他人知晓）"}, {"key_items", "关键物品"}, {"known_by", "旧版known_by记录（未指明具体秘密）"}, {"inventory", "持有物品"}, {"character_info", "人物信息"}} {
			addFact("graph_character_state", row, name, field.kind, graphText(row[field.key]), nil)
		}
		usable = true
	}
	for _, row := range data["graph_relationship_state"] {
		a, b := graphText(row["character_a"]), graphText(row["character_b"])
		if a == "" || b == "" {
			continue
		}
		parts := []string{}
		for _, key := range []string{"type", "description", "public_status", "strength"} {
			if value := graphText(row[key]); value != "" {
				parts = append(parts, key+"："+value)
			}
		}
		addFact("graph_relationship_state", row, a, "关系:"+b, b+"；"+strings.Join(parts, "；"), nil)
		addFact("graph_relationship_state", row, b, "关系:"+a, a+"；"+strings.Join(parts, "；"), nil)
	}
	for _, row := range data["graph_open_quest"] {
		description := graphText(row["description"])
		if description == "" {
			continue
		}
		status := "OPEN"
		switch strings.ToUpper(graphText(row["status"])) {
		case "RESOLVED", "COMPLETED", "CLOSED", "ABANDONED", "CANCELLED":
			status = "RESOLVED"
		}
		crises = append(crises, map[string]any{"id": "legacy-quest-" + graphText(row["quest_id"]), "description": description, "status": status, "urgency": "MEDIUM", "introducedChapter": graphChapter(row, "introduced_chapter"), "lastChangedChapter": graphRecordChapter(row), "evidence": "旧图谱迁移：graph_open_quest/" + graphText(row["id"])})
		usable = true
	}
	for _, row := range data["graph_foreshadowing"] {
		clue := graphText(row["content"])
		if clue == "" {
			continue
		}
		status := "PENDING"
		switch strings.ToUpper(graphText(row["status"])) {
		case "ACTIVATED", "TRIGGERED":
			status = "ACTIVATED"
		case "RESOLVED", "REVEALED", "PAID_OFF", "COMPLETED":
			status = "RESOLVED"
		case "ABANDONED", "CANCELLED":
			status = "ABANDONED"
		}
		seeds = append(seeds, map[string]any{"id": "legacy-seed-" + graphText(row["foreshadow_id"]), "clue": clue, "status": status, "plantedChapter": graphChapter(row, "introduced_chapter"), "lastChangedChapter": graphRecordChapter(row), "evidence": "旧图谱迁移：graph_foreshadowing/" + graphText(row["id"])})
		usable = true
	}
	for _, row := range data["graph_event"] {
		value := graphText(row["summary"])
		if value == "" {
			value = graphText(row["description"])
		}
		entity := "历史事件:" + value
		addFact("graph_event", row, entity, "已发生事件", value, nil)
		if value != "" {
			milestones = append(milestones, value)
		}
	}
	for _, row := range data["graph_world_rule"] {
		if graphChapter(row, "applicable_chapter") > through {
			continue
		}
		value := graphText(row["content"])
		if constraint := graphText(row["constraint_text"]); constraint != "" {
			value += "；约束：" + constraint
		}
		entity := graphText(row["name"])
		if entity == "" {
			entity = "世界规则:" + graphText(row["rule_id"])
		}
		addFact("graph_world_rule", row, entity, "世界规则", value, nil)
	}
	if len(milestones) > 4 {
		milestones = milestones[len(milestones)-4:]
	}
	return legacyGraphConversion{usable: usable, ledger: map[string]any{
		"schemaVersion": 2, "complete": true, "sourceChapter": through, "sourceHash": hash,
		"protagonist": map[string]any{"name": protagonist, "publicIdentity": identity, "revealedSkills": []string{}, "hiddenCards": []string{}},
		"characters":  characters, "facts": facts, "crises": crises, "seedBank": seeds,
		"volumeAnchors": []string{}, "recentMilestones": milestones, "milestones": milestones,
		// All original tables remain untouched. Planning fields and history are
		// not copied into the model context or promoted to established facts.
		"migrationSource": "legacy_graph",
	}}
}
