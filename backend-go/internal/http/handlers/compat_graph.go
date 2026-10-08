// Package handlers contains compat HTTP handlers.
// Deprecated: compat_graph.go 中的旧版知识图谱（graph_* 多表结构）已全面弃用。
// 叙事连续性与事实追踪已升级为单章叙事状态账本（chapter_narrative_states，见 compat_narrative_ledger.go）。
// 本文件保留仅供历史接口向下兼容。
package handlers

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm/clause"
)

func (h *CompatHandler) GraphData(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	characterStates := h.graphRows("graph_character_state", novelID, "last_updated_chapter DESC, id DESC")
	relationshipStates := h.graphRows("graph_relationship_state", novelID, "strength DESC, last_updated_chapter DESC, id DESC")
	openQuests := h.graphRows("graph_open_quest", novelID, "last_updated_chapter DESC, id DESC")
	events := h.graphEventRows(novelID)
	data := gin.H{
		"characterStates":         characterStates,
		"relationshipStates":      relationshipStates,
		"openQuests":              openQuests,
		"events":                  events,
		"totalCharacterStates":    len(characterStates),
		"totalRelationshipStates": len(relationshipStates),
		"totalOpenQuests":         len(openQuests),
		"totalEvents":             len(events),
	}
	c.JSON(http.StatusOK, gin.H{
		"status":                  "success",
		"data":                    data,
		"characterStates":         characterStates,
		"relationshipStates":      relationshipStates,
		"openQuests":              openQuests,
		"events":                  events,
		"totalCharacterStates":    len(characterStates),
		"totalRelationshipStates": len(relationshipStates),
		"totalOpenQuests":         len(openQuests),
		"totalEvents":             len(events),
	})
}

func (h *CompatHandler) GraphUpdate(c *gin.Context) {
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	if novelID := pickCompatInt64(payload["novelId"], pickCompatInt64(payload["novel_id"], 0)); novelID > 0 && !requireNovelOwner(c, h.services, novelID) {
		return
	}
	kind := graphKindFromPath(c.Request.URL.Path)
	if err := h.upsertGraph(kind, payload); err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "success": true, "message": graphSuccessMessage(kind, "update")})
}

func (h *CompatHandler) GraphDelete(c *gin.Context) {
	kind := graphKindFromPath(c.Request.URL.Path)
	novelID, _ := strconv.ParseInt(c.Query("novelId"), 10, 64)
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	if err := h.deleteGraph(kind, novelID, c); err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "success": true, "message": graphSuccessMessage(kind, "delete")})
}

func (h *CompatHandler) graphRows(table string, novelID int64, orderBy string) []map[string]any {
	rows := make([]map[string]any, 0)
	if !h.services.Schema.TableExists(table) {
		return rows
	}
	_ = h.services.DB.Raw(`SELECT * FROM `+table+` WHERE novel_id = ? ORDER BY `+orderBy, novelID).Scan(&rows).Error
	for _, row := range rows {
		normalizeGraphRow(row)
	}
	return rows
}

func (h *CompatHandler) graphEventRows(novelID int64) []map[string]any {
	rows := h.graphRows("graph_event", novelID, "chapter_number DESC, id DESC")
	if len(rows) == 0 || !h.services.Schema.TableExists("graph_event_participant") {
		return rows
	}
	eventIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		if id := pickCompatInt64(row["dbId"], pickCompatInt64(row["id"], 0)); id > 0 {
			eventIDs = append(eventIDs, id)
		}
	}
	if len(eventIDs) == 0 {
		return rows
	}
	participants := make([]map[string]any, 0)
	_ = h.services.DB.Raw(`SELECT event_id, character_name FROM graph_event_participant WHERE event_id IN ? ORDER BY id ASC`, eventIDs).Scan(&participants).Error
	byEventID := map[int64][]string{}
	for _, participant := range participants {
		id := pickCompatInt64(participant["event_id"], 0)
		name := firstPayloadText(participant, "character_name", "characterName", "name")
		if id > 0 && name != "" {
			byEventID[id] = append(byEventID[id], name)
		}
	}
	for _, row := range rows {
		id := pickCompatInt64(row["dbId"], pickCompatInt64(row["id"], 0))
		if names := byEventID[id]; len(names) > 0 {
			row["participants"] = names
		}
	}
	return rows
}

func (h *CompatHandler) upsertGraph(kind string, payload map[string]any) error {
	novelID := pickCompatInt64(payload["novelId"], 0)
	if novelID <= 0 {
		return errors.New("novelId不能为空")
	}
	switch kind {
	case "character":
		name := firstPayloadText(payload, "name", "characterName")
		if name == "" {
			return errors.New("角色名称不能为空")
		}
		record := map[string]any{
			"novel_id":             novelID,
			"character_name":       name,
			"location":             payload["location"],
			"realm":                payload["realm"],
			"alive":                payload["alive"],
			"affiliation":          payload["affiliation"],
			"social_status":        payload["socialStatus"],
			"backers":              jsonString(payload["backers"], "[]"),
			"tags":                 jsonString(payload["tags"], "[]"),
			"secrets":              jsonString(payload["secrets"], "[]"),
			"key_items":            jsonString(payload["keyItems"], "[]"),
			"known_by":             jsonString(payload["knownBy"], "[]"),
			"inventory":            jsonString(payload["inventory"], "[]"),
			"character_info":       payload["characterInfo"],
			"last_updated_chapter": pickCompatInt(payload["chapter"], pickCompatInt(payload["lastUpdatedChapter"], 0)),
			"updated_at":           time.Now(),
		}
		return h.services.DB.Table("graph_character_state").Clauses(upsertClause([]string{"novel_id", "character_name"}, record)).Create(record).Error
	case "relationship":
		a := firstPayloadText(payload, "a", "characterA")
		b := firstPayloadText(payload, "b", "characterB")
		if a == "" || b == "" {
			return errors.New("关系角色不能为空")
		}
		if strings.Compare(a, b) > 0 {
			a, b = b, a
		}
		record := map[string]any{
			"novel_id":             novelID,
			"character_a":          a,
			"character_b":          b,
			"type":                 payload["type"],
			"strength":             payload["strength"],
			"description":          valueOr(asString(payload["description"]), asString(payload["type"])),
			"public_status":        payload["publicStatus"],
			"last_updated_chapter": pickCompatInt(payload["chapter"], pickCompatInt(payload["lastUpdatedChapter"], 0)),
			"updated_at":           time.Now(),
		}
		return h.services.DB.Table("graph_relationship_state").Clauses(upsertClause([]string{"novel_id", "character_a", "character_b"}, record)).Create(record).Error
	case "quest":
		questID := firstPayloadText(payload, "id", "questId")
		if questID == "" {
			return errors.New("任务ID不能为空")
		}
		record := map[string]any{
			"novel_id":             novelID,
			"quest_id":             questID,
			"description":          payload["description"],
			"status":               valueOr(asString(payload["status"]), "OPEN"),
			"introduced_chapter":   nullableInt(payload["introduced"], payload["introducedChapter"]),
			"due_by_chapter":       nullableInt(payload["due"], payload["dueByChapter"]),
			"last_updated_chapter": nullableInt(payload["lastUpdated"], payload["lastUpdatedChapter"]),
			"updated_at":           time.Now(),
		}
		return h.services.DB.Table("graph_open_quest").Clauses(upsertClause([]string{"novel_id", "quest_id"}, record)).Create(record).Error
	}
	return errors.New("未知图谱类型")
}

func (h *CompatHandler) deleteGraph(kind string, novelID int64, c *gin.Context) error {
	if novelID <= 0 {
		return errors.New("novelId不能为空")
	}
	switch kind {
	case "character":
		name := strings.TrimSpace(c.Query("characterName"))
		if name == "" {
			return errors.New("角色名称不能为空")
		}
		return h.services.DB.Exec(`DELETE FROM graph_character_state WHERE novel_id = ? AND character_name = ?`, novelID, name).Error
	case "relationship":
		a := strings.TrimSpace(c.Query("a"))
		b := strings.TrimSpace(c.Query("b"))
		if a == "" || b == "" {
			return errors.New("关系角色不能为空")
		}
		if strings.Compare(a, b) > 0 {
			a, b = b, a
		}
		return h.services.DB.Exec(`DELETE FROM graph_relationship_state WHERE novel_id = ? AND character_a = ? AND character_b = ?`, novelID, a, b).Error
	case "quest":
		id := strings.TrimSpace(c.Query("id"))
		if id == "" {
			return errors.New("任务ID不能为空")
		}
		return h.services.DB.Exec(`DELETE FROM graph_open_quest WHERE novel_id = ? AND quest_id = ?`, novelID, id).Error
	}
	return errors.New("未知图谱类型")
}

func graphKindFromPath(path string) string {
	switch {
	case strings.Contains(path, "character-state"):
		return "character"
	case strings.Contains(path, "relationship-state"):
		return "relationship"
	case strings.Contains(path, "open-quest"):
		return "quest"
	default:
		return ""
	}
}

func graphSuccessMessage(kind, action string) string {
	if action == "delete" {
		switch kind {
		case "character":
			return "角色状态已删除"
		case "relationship":
			return "关系已删除"
		case "quest":
			return "任务已删除"
		}
	}
	switch kind {
	case "character":
		return "角色状态已更新"
	case "relationship":
		return "关系已更新"
	case "quest":
		return "任务已更新"
	default:
		return "图谱已更新"
	}
}

func normalizeGraphRow(row map[string]any) {
	if _, ok := row["character_name"]; ok {
		copyGraphAlias(row, "name", "character_name", "characterName")
		copyGraphAlias(row, "characterName", "character_name", "name")
		copyGraphAlias(row, "chapter", "last_updated_chapter", "lastUpdatedChapter")
		copyGraphAlias(row, "lastUpdatedChapter", "last_updated_chapter", "chapter")
		copyGraphAlias(row, "characterInfo", "character_info")
		copyGraphAlias(row, "socialStatus", "social_status")
		copyGraphAlias(row, "keyItems", "key_items")
		copyGraphAlias(row, "knownBy", "known_by")
	}
	if _, ok := row["character_a"]; ok {
		copyGraphAlias(row, "a", "character_a", "characterA")
		copyGraphAlias(row, "b", "character_b", "characterB")
		copyGraphAlias(row, "characterA", "character_a", "a")
		copyGraphAlias(row, "characterB", "character_b", "b")
		copyGraphAlias(row, "chapter", "last_updated_chapter", "lastUpdatedChapter")
		copyGraphAlias(row, "lastChapter", "last_updated_chapter", "chapter")
		copyGraphAlias(row, "lastUpdatedChapter", "last_updated_chapter", "chapter")
		copyGraphAlias(row, "publicStatus", "public_status")
	}
	if _, ok := row["quest_id"]; ok {
		if _, hasDBID := row["dbId"]; !hasDBID {
			row["dbId"] = row["id"]
		}
		if value, ok := row["quest_id"]; ok && strings.TrimSpace(asString(value)) != "" {
			row["id"] = value
		}
		copyGraphAlias(row, "questId", "quest_id", "id")
		copyGraphAlias(row, "introduced", "introduced_chapter", "introducedChapter")
		copyGraphAlias(row, "introducedChapter", "introduced_chapter", "introduced")
		copyGraphAlias(row, "due", "due_by_chapter", "dueByChapter")
		copyGraphAlias(row, "dueByChapter", "due_by_chapter", "due")
		copyGraphAlias(row, "resolvedChapter", "resolved_chapter")
		copyGraphAlias(row, "lastUpdated", "last_updated_chapter", "lastUpdatedChapter")
		copyGraphAlias(row, "lastUpdatedChapter", "last_updated_chapter", "lastUpdated")
	}
	if _, ok := row["event_id"]; ok {
		if _, hasDBID := row["dbId"]; !hasDBID {
			row["dbId"] = row["id"]
		}
		if value, ok := row["event_id"]; ok && strings.TrimSpace(asString(value)) != "" {
			row["id"] = value
		}
		copyGraphAlias(row, "eventId", "event_id", "id")
		copyGraphAlias(row, "chapter", "chapter_number", "chapterNumber")
		copyGraphAlias(row, "chapterNumber", "chapter_number", "chapter")
		copyGraphAlias(row, "emotionalTone", "emotional_tone")
	}
	for _, key := range []string{"backers", "tags", "secrets", "key_items", "keyItems", "known_by", "knownBy", "inventory"} {
		if value, ok := row[key]; ok {
			row[key] = parseJSONArray(value)
		}
	}
}

func copyGraphAlias(row map[string]any, target string, sources ...string) {
	if current, ok := row[target]; ok && strings.TrimSpace(asString(current)) != "" {
		return
	}
	for _, source := range sources {
		if value, ok := row[source]; ok && strings.TrimSpace(asString(value)) != "" {
			row[target] = value
			return
		}
	}
}

func relationshipStrength(text string) float64 {
	normalized := strings.ToLower(strings.TrimSpace(text))
	switch {
	case strings.Contains(normalized, "敌对") || strings.Contains(normalized, "仇") || strings.Contains(normalized, "敌人"):
		return 0.9
	case strings.Contains(normalized, "盟友") || strings.Contains(normalized, "合作") || strings.Contains(normalized, "互援"):
		return 0.8
	case strings.Contains(normalized, "亲密") || strings.Contains(normalized, "恋人") || strings.Contains(normalized, "挚友"):
		return 0.95
	case strings.Contains(normalized, "朋友") || strings.Contains(normalized, "友好"):
		return 0.6
	case strings.Contains(normalized, "竞争") || strings.Contains(normalized, "对立"):
		return 0.7
	case strings.Contains(normalized, "陌生") || strings.Contains(normalized, "路人"):
		return 0.2
	case strings.Contains(normalized, "认识") || strings.Contains(normalized, "熟人"):
		return 0.4
	default:
		return 0.5
	}
}

func normalizeStrength(value any, fallback float64) float64 {
	switch typed := value.(type) {
	case float64:
		return clamp01(typed)
	case float32:
		return clamp01(float64(typed))
	case int:
		return clamp01(float64(typed))
	case int64:
		return clamp01(float64(typed))
	case string:
		text := strings.TrimSpace(strings.ToLower(typed))
		switch text {
		case "high", "critical", "核心", "urgent":
			return 0.85
		case "medium", "mid", "中":
			return 0.6
		case "low", "minor", "次要":
			return 0.35
		default:
			if parsed, err := strconv.ParseFloat(text, 64); err == nil {
				return clamp01(parsed)
			}
		}
	}
	return fallback
}

func clamp01(value float64) float64 {
	if value > 1 {
		value = value / 10
	}
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func normalizeQuestName(name string) string {
	name = strings.TrimSpace(name)
	for {
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "q-") || strings.HasPrefix(lower, "q_") {
			name = strings.TrimSpace(name[2:])
			continue
		}
		break
	}
	name = strings.Trim(name, " _-")
	fields := strings.FieldsFunc(name, func(r rune) bool {
		return r == '-' || r == '_' || r == '\t' || r == '\n' || r == '\r'
	})
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		if trimmed := strings.TrimSpace(field); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	return strings.Join(parts, "_")
}

func (h *CompatHandler) upsertGraphCharacterState(novelID int64, name string, payload map[string]any) error {
	if !h.services.Schema.TableExists("graph_character_state") {
		return nil
	}
	name = strings.TrimSpace(name)
	if novelID <= 0 || name == "" {
		return errors.New("角色名称不能为空")
	}
	chapterNumber := pickCompatInt(firstNonNil(payload, "lastUpdatedChapter", "chapter", "snapshotChapterNumber"), 0)
	record := map[string]any{
		"novel_id":             novelID,
		"character_name":       name,
		"location":             nilIfBlank(payload["location"]),
		"realm":                nilIfBlank(payload["realm"]),
		"alive":                boolDefault(firstNonNil(payload, "alive"), true),
		"affiliation":          nilIfBlank(payload["affiliation"]),
		"social_status":        nilIfBlank(firstNonNil(payload, "socialStatus", "social_status")),
		"backers":              jsonStringOrNil(firstNonNil(payload, "backers")),
		"tags":                 jsonStringOrNil(firstNonNil(payload, "tags")),
		"secrets":              jsonStringOrNil(firstNonNil(payload, "secrets")),
		"key_items":            jsonStringOrNil(firstNonNil(payload, "keyItems", "key_items")),
		"known_by":             jsonStringOrNil(firstNonNil(payload, "knownBy", "known_by")),
		"inventory":            jsonStringOrNil(firstNonNil(payload, "inventory")),
		"character_info":       nilIfBlank(firstNonNil(payload, "characterInfo", "character_info")),
		"last_updated_chapter": chapterNumber,
		"updated_at":           time.Now(),
	}
	if err := h.services.DB.Table("graph_character_state").Clauses(upsertClause([]string{"novel_id", "character_name"}, record)).Create(record).Error; err != nil {
		return err
	}
	if h.services.Schema.TableExists("graph_character_state_history") && chapterNumber > 0 {
		_ = h.services.DB.Table("graph_character_state_history").Create(map[string]any{
			"novel_id":       novelID,
			"character_name": name,
			"location":       record["location"],
			"realm":          record["realm"],
			"alive":          record["alive"],
			"inventory":      record["inventory"],
			"character_info": record["character_info"],
			"chapter_number": chapterNumber,
			"created_at":     time.Now(),
		}).Error
	}
	return nil
}

func (h *CompatHandler) upsertGraphRelationshipState(novelID int64, a, b string, payload map[string]any) error {
	if !h.services.Schema.TableExists("graph_relationship_state") {
		return nil
	}
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if novelID <= 0 || a == "" || b == "" || a == b {
		return errors.New("关系角色不能为空")
	}
	if strings.Compare(a, b) > 0 {
		a, b = b, a
	}
	chapterNumber := pickCompatInt(firstNonNil(payload, "lastUpdatedChapter", "chapter"), 0)
	record := map[string]any{
		"novel_id":             novelID,
		"character_a":          a,
		"character_b":          b,
		"type":                 nilIfBlank(firstPayloadText(payload, "type")),
		"strength":             normalizeStrength(firstNonNil(payload, "strength"), 0.5),
		"description":          nilIfBlank(firstPayloadText(payload, "description", "status", "analysis")),
		"public_status":        nilIfBlank(firstPayloadText(payload, "publicStatus", "public_status", "visibility")),
		"last_updated_chapter": chapterNumber,
		"updated_at":           time.Now(),
	}
	if err := h.services.DB.Table("graph_relationship_state").Clauses(upsertClause([]string{"novel_id", "character_a", "character_b"}, record)).Create(record).Error; err != nil {
		return err
	}
	if h.services.Schema.TableExists("graph_relationship_state_history") && chapterNumber > 0 {
		_ = h.services.DB.Table("graph_relationship_state_history").Create(map[string]any{
			"novel_id":       novelID,
			"character_a":    a,
			"character_b":    b,
			"type":           record["type"],
			"strength":       record["strength"],
			"description":    record["description"],
			"public_status":  record["public_status"],
			"chapter_number": chapterNumber,
			"created_at":     time.Now(),
		}).Error
	}
	return nil
}

func (h *CompatHandler) upsertGraphQuest(novelID int64, questName, progress string, chapterNumber int) error {
	if !h.services.Schema.TableExists("graph_open_quest") {
		return nil
	}
	normalized := normalizeQuestName(questName)
	if normalized == "" {
		return nil
	}
	questID := "Q-" + strings.ReplaceAll(normalized, " ", "_")
	status := "OPEN"
	resolvedChapter := any(nil)
	if strings.Contains(progress, "完成") || strings.Contains(progress, "解决") {
		status = "RESOLVED"
		resolvedChapter = chapterNumber
	}
	dueWindow := 5
	if strings.Contains(progress, "受阻") {
		dueWindow = 10
	}
	record := map[string]any{
		"novel_id":             novelID,
		"quest_id":             questID,
		"description":          progress,
		"status":               status,
		"introduced_chapter":   chapterNumber,
		"due_by_chapter":       chapterNumber + dueWindow,
		"resolved_chapter":     resolvedChapter,
		"last_updated_chapter": chapterNumber,
		"updated_at":           time.Now(),
	}
	if err := h.services.DB.Table("graph_open_quest").Clauses(upsertClause([]string{"novel_id", "quest_id"}, record)).Create(record).Error; err != nil {
		return err
	}
	if h.services.Schema.TableExists("graph_open_quest_history") {
		_ = h.services.DB.Table("graph_open_quest_history").Create(map[string]any{
			"novel_id":       novelID,
			"quest_id":       questID,
			"description":    progress,
			"status":         status,
			"chapter_number": chapterNumber,
			"created_at":     time.Now(),
		}).Error
	}
	return nil
}

func (h *CompatHandler) saveGraphEvent(novelID int64, chapterNumber int, event map[string]any) bool {
	if !h.services.Schema.TableExists("graph_event") || len(event) == 0 {
		return false
	}
	eventID := valueOr(firstPayloadText(event, "id", "eventId"), fmt.Sprintf("event_%d_%x", chapterNumber, time.Now().UnixNano()))
	record := map[string]any{
		"novel_id":       novelID,
		"event_id":       eventID,
		"chapter_number": chapterNumber,
		"summary":        firstPayloadText(event, "summary"),
		"description":    firstPayloadText(event, "description"),
		"location":       firstPayloadText(event, "location"),
		"emotional_tone": firstPayloadText(event, "emotionalTone", "emotional_tone"),
		"tags":           jsonString(firstNonNil(event, "tags"), "[]"),
		"importance":     normalizeStrength(firstNonNil(event, "importance"), 0.5),
		"updated_at":     time.Now(),
	}
	if err := h.services.DB.Table("graph_event").Clauses(upsertClause([]string{"novel_id", "event_id"}, record)).Create(record).Error; err != nil {
		return false
	}
	if h.services.Schema.TableExists("graph_event_participant") {
		var id int64
		_ = h.services.DB.Raw(`SELECT id FROM graph_event WHERE novel_id = ? AND event_id = ? LIMIT 1`, novelID, eventID).Scan(&id).Error
		for _, participant := range parseJSONArray(firstNonNil(event, "participants", "onSceneParticipants")) {
			name := strings.TrimSpace(asString(participant))
			if id > 0 && name != "" {
				_ = h.services.DB.Table("graph_event_participant").Create(map[string]any{"event_id": id, "character_name": name}).Error
			}
		}
	}
	return true
}

func (h *CompatHandler) saveGraphForeshadow(novelID int64, chapterNumber int, row map[string]any) bool {
	if !h.services.Schema.TableExists("graph_foreshadowing") || len(row) == 0 {
		return false
	}
	content := strings.TrimSpace(firstPayloadText(row, "content"))
	if content == "" {
		return false
	}
	id := strings.TrimSpace(firstPayloadText(row, "id", "foreshadowId"))
	if id == "" {
		// AI responses without a business ID must still be idempotent. Reusing
		// an exact existing row also keeps records created by the old timestamp
		// fallback from multiplying on the next extraction.
		var existingID string
		_ = h.services.DB.Raw(`
			SELECT foreshadow_id
			FROM graph_foreshadowing
			WHERE novel_id = ? AND introduced_chapter = ? AND content = ?
			ORDER BY id ASC
			LIMIT 1
		`, novelID, chapterNumber, content).Scan(&existingID).Error
		if strings.TrimSpace(existingID) != "" {
			id = strings.TrimSpace(existingID)
		} else {
			hash := md5.Sum([]byte(fmt.Sprintf("%d|%s", chapterNumber, content)))
			id = fmt.Sprintf("foreshadow_%d_%s", chapterNumber, hex.EncodeToString(hash[:8]))
		}
	}
	record := map[string]any{
		"novel_id":               novelID,
		"foreshadow_id":          id,
		"content":                content,
		"importance":             valueOr(firstPayloadText(row, "importance"), "medium"),
		"status":                 valueOr(firstPayloadText(row, "status"), "PLANTED"),
		"introduced_chapter":     chapterNumber,
		"planned_reveal_chapter": pickCompatInt(firstNonNil(row, "suggestedRevealChapter", "plannedRevealChapter"), 0),
		"updated_at":             time.Now(),
	}
	return h.services.DB.Table("graph_foreshadowing").Clauses(upsertClause([]string{"novel_id", "foreshadow_id"}, record)).Create(record).Error == nil
}

func (h *CompatHandler) saveGraphPlotline(novelID int64, chapterNumber int, row map[string]any) bool {
	if !h.services.Schema.TableExists("graph_plotline") || len(row) == 0 {
		return false
	}
	id := valueOr(firstPayloadText(row, "id", "plotlineId"), fmt.Sprintf("plotline_%d", chapterNumber))
	record := map[string]any{"novel_id": novelID, "plotline_id": id, "name": firstPayloadText(row, "name"), "priority": normalizeStrength(row["priority"], 0.5), "last_touched_chapter": chapterNumber, "updated_at": time.Now()}
	return h.services.DB.Table("graph_plotline").Clauses(upsertClause([]string{"novel_id", "plotline_id"}, record)).Create(record).Error == nil
}

func (h *CompatHandler) saveGraphWorldRule(novelID int64, chapterNumber int, row map[string]any) bool {
	if !h.services.Schema.TableExists("graph_world_rule") || len(row) == 0 {
		return false
	}
	id := valueOr(firstPayloadText(row, "id", "ruleId"), fmt.Sprintf("rule_%d_%x", chapterNumber, time.Now().UnixNano()))
	record := map[string]any{"novel_id": novelID, "rule_id": id, "name": firstPayloadText(row, "name"), "content": firstPayloadText(row, "content"), "constraint_text": firstPayloadText(row, "constraint"), "category": valueOr(firstPayloadText(row, "category"), "general"), "scope": valueOr(firstPayloadText(row, "scope"), "global"), "importance": normalizeStrength(row["importance"], 0.5), "introduced_at": chapterNumber, "updated_at": time.Now()}
	return h.services.DB.Table("graph_world_rule").Clauses(upsertClause([]string{"novel_id", "rule_id"}, record)).Create(record).Error == nil
}

func (h *CompatHandler) saveGraphCausalRelation(novelID int64, row map[string]any) bool {
	if !h.services.Schema.TableExists("graph_event_causal") {
		return false
	}
	from := firstPayloadText(row, "from", "fromEventId")
	to := firstPayloadText(row, "to", "toEventId")
	if from == "" || to == "" {
		return false
	}
	return h.services.DB.Table("graph_event_causal").Create(map[string]any{"novel_id": novelID, "from_event_id": from, "to_event_id": to, "relation_type": valueOr(firstPayloadText(row, "type"), "CAUSES"), "created_at": time.Now()}).Error == nil
}

func (h *CompatHandler) saveGraphNarrativeBeat(novelID int64, chapterNumber int, row map[string]any) bool {
	if !h.services.Schema.TableExists("graph_narrative_beat") || len(row) == 0 {
		return false
	}
	record := map[string]any{"novel_id": novelID, "beat_id": valueOr(firstPayloadText(row, "id"), fmt.Sprintf("beat_%d", chapterNumber)), "chapter_number": chapterNumber, "beat_type": firstPayloadText(row, "beatType", "beat_type"), "focus": firstPayloadText(row, "focus"), "sentiment": firstPayloadText(row, "sentiment"), "tension": normalizeStrength(row["tension"], 0.5), "pace_score": normalizeStrength(firstNonNil(row, "paceScore", "pace_score"), 0.5), "viewpoint": firstPayloadText(row, "viewpoint"), "updated_at": time.Now()}
	return h.services.DB.Table("graph_narrative_beat").Clauses(upsertClause([]string{"novel_id", "chapter_number"}, record)).Create(record).Error == nil
}

func (h *CompatHandler) saveGraphConflictArc(novelID int64, chapterNumber int, row map[string]any) bool {
	if !h.services.Schema.TableExists("graph_conflict_arc") || len(row) == 0 {
		return false
	}
	id := valueOr(firstPayloadText(row, "id"), fmt.Sprintf("conflict_arc_%d_%x", chapterNumber, time.Now().UnixNano()))
	record := map[string]any{"novel_id": novelID, "arc_id": id, "name": firstPayloadText(row, "name"), "stage": firstPayloadText(row, "stage"), "urgency": normalizeStrength(row["urgency"], 0.5), "next_action": firstPayloadText(row, "nextAction", "next_action"), "protagonist": firstPayloadText(row, "protagonist"), "antagonist": firstPayloadText(row, "antagonist"), "trend": firstPayloadText(row, "trend"), "last_updated_chapter": chapterNumber, "updated_at": time.Now()}
	return h.services.DB.Table("graph_conflict_arc").Clauses(upsertClause([]string{"novel_id", "arc_id"}, record)).Create(record).Error == nil
}

func (h *CompatHandler) saveGraphCharacterArc(novelID int64, chapterNumber int, row map[string]any) bool {
	if !h.services.Schema.TableExists("graph_character_arc") || len(row) == 0 {
		return false
	}
	id := valueOr(firstPayloadText(row, "id"), fmt.Sprintf("character_arc_%d_%x", chapterNumber, time.Now().UnixNano()))
	record := map[string]any{"novel_id": novelID, "arc_id": id, "character_name": firstPayloadText(row, "characterName", "character_name"), "arc_name": firstPayloadText(row, "arcName", "arc_name"), "pending_beat": firstPayloadText(row, "pendingBeat", "pending_beat"), "next_goal": firstPayloadText(row, "nextGoal", "next_goal"), "priority": normalizeStrength(row["priority"], 0.5), "progress": pickCompatInt(row["progress"], 0), "total_beats": pickCompatInt(firstNonNil(row, "totalBeats", "total_beats"), 0), "last_updated_chapter": chapterNumber, "updated_at": time.Now()}
	return h.services.DB.Table("graph_character_arc").Clauses(upsertClause([]string{"novel_id", "arc_id"}, record)).Create(record).Error == nil
}

func (h *CompatHandler) saveGraphPerspectiveUsage(novelID int64, chapterNumber int, row map[string]any) {
	if !h.services.Schema.TableExists("graph_perspective_usage") || len(row) == 0 {
		return
	}
	_ = h.services.DB.Table("graph_perspective_usage").Create(map[string]any{"novel_id": novelID, "perspective_id": valueOr(firstPayloadText(row, "id"), fmt.Sprintf("perspective_%d", chapterNumber)), "chapter_number": chapterNumber, "character_name": firstPayloadText(row, "characterName", "character_name"), "mode": valueOr(firstPayloadText(row, "mode"), "第三人称"), "tone": firstPayloadText(row, "tone"), "purpose": firstPayloadText(row, "purpose"), "created_at": time.Now()}).Error
}

func upsertClause(uniqueColumns []string, record map[string]any) clause.OnConflict {
	columns := make([]clause.Column, 0, len(uniqueColumns))
	for _, column := range uniqueColumns {
		columns = append(columns, clause.Column{Name: column})
	}
	assignments := map[string]any{}
	for key, value := range record {
		skip := false
		for _, unique := range uniqueColumns {
			if key == unique {
				skip = true
				break
			}
		}
		if !skip && key != "created_at" && value != nil {
			assignments[key] = value
		}
	}
	return clause.OnConflict{Columns: columns, DoUpdates: clause.Assignments(assignments)}
}
