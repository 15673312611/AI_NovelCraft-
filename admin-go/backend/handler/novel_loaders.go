package handler

import (
	"math"
	"unicode"

	"novel-admin/model"
)

func (h *NovelHandler) loadNovelOverview(id string) (model.NovelOverview, bool) {
	var row model.NovelOverview
	joins := "LEFT JOIN users u ON u.id = COALESCE(n.created_by, n.author_id)"
	wordCountSQL := "COALESCE(n.word_count, 0) AS word_count"
	chapterCountSQL := "COALESCE(n.chapter_count, 0) AS chapter_count"
	outlineSQL := "COALESCE(n.outline, '')"
	if h.schema.TableExists("novel_outlines") {
		outlineSQL = "COALESCE((SELECT NULLIF(no.plot_structure, '') FROM novel_outlines no WHERE no.novel_id = n.id ORDER BY CASE WHEN no.status = 'CONFIRMED' THEN 0 ELSE 1 END, no.updated_at DESC, no.id DESC LIMIT 1), COALESCE(n.outline, ''))"
	}

	if h.schema.TableExists("chapters") {
		joins += `
		LEFT JOIN (
			SELECT
				novel_id,
				COUNT(*) AS total_chapters,
				COALESCE(SUM(word_count), 0) AS total_words
			FROM chapters
			GROUP BY novel_id
		) chapter_stats ON chapter_stats.novel_id = n.id`
		wordCountSQL = "COALESCE(chapter_stats.total_words, COALESCE(n.word_count, 0)) AS word_count"
		chapterCountSQL = "COALESCE(chapter_stats.total_chapters, COALESCE(n.chapter_count, 0)) AS chapter_count"
	}

	h.db.Raw(`
		SELECT
			n.id,
			n.title,
			COALESCE(n.subtitle, '') AS subtitle,
			COALESCE(n.author_id, 0) AS author_id,
			COALESCE(n.created_by, 0) AS created_by,
			COALESCE(NULLIF(u.nickname, ''), u.username, '') AS author_name,
			COALESCE(n.description, '') AS description,
			COALESCE(n.cover_image_url, '') AS cover_image_url,
			COALESCE(n.genre, '') AS genre,
			COALESCE(n.tags, '') AS tags,
			COALESCE(n.target_audience, '') AS target_audience,
			COALESCE(n.status, '') AS status,
			COALESCE(n.creation_stage, '') AS creation_stage,
			COALESCE(n.is_public, 0) AS is_public,
			`+wordCountSQL+`,
			`+chapterCountSQL+`,
			COALESCE(n.target_total_chapters, 0) AS target_total_chapters,
			COALESCE(n.words_per_chapter, 0) AS words_per_chapter,
			COALESCE(n.planned_volume_count, 0) AS planned_volume_count,
			COALESCE(n.total_word_target, 0) AS total_word_target,
			COALESCE(n.rating, 0) AS rating,
			COALESCE(n.rating_count, 0) AS rating_count,
			`+outlineSQL+` AS outline,
			n.started_at,
			n.completed_at,
			n.estimated_completion,
			n.created_at,
			n.updated_at
		FROM novels n
		`+joins+`
		WHERE n.id = ?
	`, id).Scan(&row)
	return row, row.ID != 0
}

func (h *NovelHandler) loadLatestOutline(novelID string) *model.NovelOutlineDetail {
	if !h.schema.TableExists("novel_outlines") {
		return nil
	}
	var row model.NovelOutlineDetail
	h.db.Raw(`
		SELECT
			id,
			novel_id,
			title,
			COALESCE(genre, '') AS genre,
			COALESCE(basic_idea, '') AS basic_idea,
			COALESCE(core_theme, '') AS core_theme,
			COALESCE(main_characters, '') AS main_characters,
			COALESCE(plot_structure, '') AS plot_structure,
			COALESCE(world_setting, '') AS world_setting,
			COALESCE(key_elements, '') AS key_elements,
			COALESCE(conflict_types, '') AS conflict_types,
			COALESCE(target_word_count, 0) AS target_word_count,
			COALESCE(target_chapter_count, 0) AS target_chapter_count,
			COALESCE(status, '') AS status,
			COALESCE(feedback_history, '') AS feedback_history,
			COALESCE(revision_count, 0) AS revision_count,
			COALESCE(is_ai_generated, 0) AS is_ai_generated,
			COALESCE(last_modified_by_ai, '') AS last_modified_by_ai,
			COALESCE(created_by, 0) AS created_by,
			created_at,
			updated_at
		FROM novel_outlines
		WHERE novel_id = ?
		ORDER BY id DESC
		LIMIT 1
	`, novelID).Scan(&row)
	if row.ID == 0 {
		return nil
	}
	return &row
}

func (h *NovelHandler) loadVolumes(novelID string) []model.NovelVolumeDetail {
	rows := make([]model.NovelVolumeDetail, 0)
	if !h.schema.TableExists("novel_volumes") {
		return rows
	}
	h.db.Raw(`
		SELECT
			id,
			novel_id,
			COALESCE(outline_id, 0) AS outline_id,
			title,
			COALESCE(theme, '') AS theme,
			COALESCE(description, '') AS description,
			COALESCE(content_outline, '') AS content_outline,
			COALESCE(volume_number, 0) AS volume_number,
			COALESCE(chapter_start, 0) AS chapter_start,
			COALESCE(chapter_end, 0) AS chapter_end,
			COALESCE(estimated_word_count, 0) AS estimated_word_count,
			COALESCE(actual_word_count, 0) AS actual_word_count,
			COALESCE(key_events, '') AS key_events,
			COALESCE(character_development, '') AS character_development,
			COALESCE(plot_threads, '') AS plot_threads,
			COALESCE(status, '') AS status,
			COALESCE(is_ai_generated, 0) AS is_ai_generated,
			COALESCE(last_modified_by_ai, '') AS last_modified_by_ai,
			COALESCE(created_by, 0) AS created_by,
			created_at,
			updated_at
		FROM novel_volumes
		WHERE novel_id = ?
		ORDER BY volume_number ASC, id ASC
	`, novelID).Scan(&rows)
	return rows
}

func (h *NovelHandler) loadChapters(novelID string) []model.ChapterDetail {
	rows := make([]model.ChapterDetail, 0)
	if !h.schema.TableExists("chapters") {
		return rows
	}
	h.db.Raw(`
		SELECT
			id,
			novel_id,
			title,
			COALESCE(subtitle, '') AS subtitle,
			COALESCE(content, '') AS content,
			COALESCE(simple_content, '') AS simple_content,
			COALESCE(order_num, 0) AS order_num,
			COALESCE(status, '') AS status,
			COALESCE(word_count, 0) AS word_count,
			COALESCE(chapter_number, 0) AS chapter_number,
			COALESCE(summary, '') AS summary,
			COALESCE(notes, '') AS notes,
			COALESCE(is_public, 0) AS is_public,
			published_at,
			COALESCE(reading_time_minutes, 0) AS reading_time_minutes,
			COALESCE(previous_chapter_id, 0) AS previous_chapter_id,
			COALESCE(next_chapter_id, 0) AS next_chapter_id,
			created_at,
			updated_at
		FROM chapters
		WHERE novel_id = ?
		ORDER BY chapter_number ASC, order_num ASC, id ASC
	`, novelID).Scan(&rows)
	return rows
}

func (h *NovelHandler) loadChapterOutlines(novelID string) []model.VolumeChapterOutlineDetail {
	rows := make([]model.VolumeChapterOutlineDetail, 0)
	if !h.schema.TableExists("volume_chapter_outlines") || !h.schema.TableExists("novel_volumes") {
		return rows
	}
	h.db.Raw(`
		SELECT
			o.id,
			o.novel_id,
			COALESCE(o.volume_id, 0) AS volume_id,
			COALESCE(o.volume_number, 0) AS volume_number,
			COALESCE(o.chapter_in_volume, 0) AS chapter_in_volume,
			COALESCE(o.global_chapter_number, 0) AS global_chapter_number,
			COALESCE(o.direction, '') AS direction,
			COALESCE(o.key_plot_points, '') AS key_plot_points,
			COALESCE(o.emotional_tone, '') AS emotional_tone,
			COALESCE(o.foreshadow_action, '') AS foreshadow_action,
			COALESCE(o.foreshadow_detail, '') AS foreshadow_detail,
			COALESCE(o.subplot, '') AS subplot,
			COALESCE(o.antagonism, '') AS antagonism,
			COALESCE(o.status, '') AS status,
			o.created_at,
			o.updated_at
		FROM volume_chapter_outlines o
		INNER JOIN novel_volumes v
			ON v.id = o.volume_id AND v.novel_id = o.novel_id
		WHERE o.novel_id = ?
		ORDER BY o.global_chapter_number ASC, o.chapter_in_volume ASC, o.id ASC
	`, novelID).Scan(&rows)
	return rows
}

func (h *NovelHandler) loadCharacters(novelID string) []model.CharacterDetail {
	rows := make([]model.CharacterDetail, 0)
	if !h.schema.TableExists("characters") {
		return rows
	}
	h.db.Raw(`
		SELECT
			id,
			novel_id,
			name,
			COALESCE(alias, '') AS alias,
			COALESCE(description, '') AS description,
			COALESCE(appearance, '') AS appearance,
			COALESCE(personality, '') AS personality,
			COALESCE(background, '') AS background,
			COALESCE(motivation, '') AS motivation,
			COALESCE(goals, '') AS goals,
			COALESCE(conflicts, '') AS conflicts,
			COALESCE(relationships, '') AS relationships,
			COALESCE(character_arc, '') AS character_arc,
			COALESCE(is_protagonist, 0) AS is_protagonist,
			COALESCE(is_antagonist, 0) AS is_antagonist,
			COALESCE(is_major_character, 0) AS is_major_character,
			COALESCE(first_appearance_chapter, 0) AS first_appearance_chapter,
			COALESCE(last_appearance_chapter, 0) AS last_appearance_chapter,
			COALESCE(appearance_count, 0) AS appearance_count,
			COALESCE(character_type, '') AS character_type,
			COALESCE(status, '') AS status,
			COALESCE(importance_score, 0) AS importance_score,
			COALESCE(tags, '') AS tags,
			COALESCE(character_image_url, '') AS character_image_url,
			created_at,
			updated_at
		FROM characters
		WHERE novel_id = ?
		ORDER BY importance_score DESC, id ASC
	`, novelID).Scan(&rows)
	return rows
}

func (h *NovelHandler) loadCharacterProfiles(novelID string) []model.CharacterProfileDetail {
	rows := make([]model.CharacterProfileDetail, 0)
	if !h.schema.TableExists("novel_character_profiles") {
		return rows
	}
	h.db.Raw(`
		SELECT
			id,
			novel_id,
			name,
			COALESCE(first_appearance, 0) AS first_appearance,
			COALESCE(last_appearance, 0) AS last_appearance,
			COALESCE(appearance_count, 0) AS appearance_count,
			COALESCE(status, '') AS status,
			COALESCE(status_change_chapter, 0) AS status_change_chapter,
			COALESCE(personality_traits, '') AS personality_traits,
			COALESCE(key_events, '') AS key_events,
			COALESCE(relationships, '') AS relationships,
			COALESCE(actions_history, '') AS actions_history,
			COALESCE(importance_score, 0) AS importance_score,
			created_time,
			updated_time
		FROM novel_character_profiles
		WHERE novel_id = ?
		ORDER BY importance_score DESC, id ASC
	`, novelID).Scan(&rows)
	return rows
}

func (h *NovelHandler) loadForeshadowing(novelID string) []model.ForeshadowingDetail {
	rows := make([]model.ForeshadowingDetail, 0)
	table := h.foreshadowingTable()
	if table == "" {
		return rows
	}
	h.db.Raw(`
		SELECT `+foreshadowingSelectColumns(table)+`
		FROM `+table+`
		WHERE novel_id = ?
		ORDER BY `+foreshadowingOrderBy(table)+`
	`, novelID).Scan(&rows)
	return rows
}

func (h *NovelHandler) loadChronicles(novelID string) []model.ChronicleDetail {
	rows := make([]model.ChronicleDetail, 0)
	if !h.schema.TableExists("novel_chronicle") {
		return rows
	}
	h.db.Raw(`
		SELECT
			id,
			novel_id,
			COALESCE(chapter_number, 0) AS chapter_number,
			COALESCE(events, '') AS events,
			COALESCE(timeline_info, '') AS timeline_info,
			COALESCE(event_type, '') AS event_type,
			COALESCE(importance_level, 0) AS importance_level,
			created_time
		FROM novel_chronicle
		WHERE novel_id = ?
		ORDER BY chapter_number ASC, id ASC
	`, novelID).Scan(&rows)
	return rows
}

func (h *NovelHandler) loadWorldDictionary(novelID string) []model.WorldDictionaryDetail {
	rows := make([]model.WorldDictionaryDetail, 0)
	if !h.schema.TableExists("novel_world_dictionary") {
		return rows
	}
	h.db.Raw(`
		SELECT
			id,
			novel_id,
			term,
			COALESCE(type, '') AS type,
			COALESCE(first_mention, 0) AS first_mention,
			COALESCE(description, '') AS description,
			COALESCE(context_info, '') AS context_info,
			COALESCE(usage_count, 0) AS usage_count,
			COALESCE(is_important, 0) AS is_important,
			created_time,
			updated_time
		FROM novel_world_dictionary
		WHERE novel_id = ?
		ORDER BY is_important DESC, usage_count DESC, id ASC
	`, novelID).Scan(&rows)
	return rows
}

func (h *NovelHandler) loadNovelStatistics(novelID string) model.NovelStatistics {
	stats := model.NovelStatistics{}
	if h.schema.TableExists("chapters") {
		h.db.Raw(`
			SELECT
				COALESCE(SUM(word_count), 0) AS total_words,
				COUNT(*) AS total_chapters,
				COALESCE(SUM(CASE WHEN status = 'PUBLISHED' THEN 1 ELSE 0 END), 0) AS published_chapters,
				COALESCE(SUM(CASE WHEN status = 'DRAFT' THEN 1 ELSE 0 END), 0) AS draft_chapters
			FROM chapters
			WHERE novel_id = ?
		`, novelID).Scan(&stats)
		if stats.TotalChapters > 0 {
			stats.AverageChapterWords = float64(stats.TotalWords) / float64(stats.TotalChapters)
		}
	}
	if h.schema.TableExists("novel_volumes") {
		h.db.Raw("SELECT COUNT(*) FROM novel_volumes WHERE novel_id = ?", novelID).Scan(&stats.TotalVolumes)
		var completedVolumes int64
		h.db.Raw("SELECT COUNT(*) FROM novel_volumes WHERE novel_id = ? AND status = 'COMPLETED'", novelID).Scan(&completedVolumes)
		if stats.TotalVolumes > 0 {
			stats.VolumeProgress = float64(completedVolumes) / float64(stats.TotalVolumes) * 100
		}
	}
	if h.schema.TableExists("characters") {
		h.db.Raw("SELECT COUNT(*) FROM characters WHERE novel_id = ?", novelID).Scan(&stats.CharacterCount)
	}
	if h.schema.TableExists("novel_character_profiles") {
		h.db.Raw("SELECT COUNT(*) FROM novel_character_profiles WHERE novel_id = ?", novelID).Scan(&stats.CharacterProfileCount)
	}
	if table := h.foreshadowingTable(); table != "" {
		h.db.Raw("SELECT COUNT(*) FROM "+table+" WHERE novel_id = ?", novelID).Scan(&stats.ForeshadowingCount)
		h.db.Raw("SELECT COUNT(*) FROM "+table+" WHERE novel_id = ? AND (status IS NULL OR UPPER(status) NOT IN ('RESOLVED', 'CLOSED'))", novelID).Scan(&stats.OpenForeshadowingCount)
	}
	if h.schema.TableExists("novel_chronicle") {
		h.db.Raw("SELECT COUNT(*) FROM novel_chronicle WHERE novel_id = ?", novelID).Scan(&stats.ChronicleCount)
	}
	if h.schema.TableExists("novel_world_dictionary") {
		h.db.Raw("SELECT COUNT(*) FROM novel_world_dictionary WHERE novel_id = ?", novelID).Scan(&stats.WorldTermCount)
	}
	if h.schema.TableExists("volume_chapter_outlines") && h.schema.TableExists("novel_volumes") {
		h.db.Raw(`
			SELECT COUNT(*)
			FROM volume_chapter_outlines o
			INNER JOIN novel_volumes v
				ON v.id = o.volume_id AND v.novel_id = o.novel_id
			WHERE o.novel_id = ?
		`, novelID).Scan(&stats.ChapterOutlineCount)
	}
	return stats
}

func assignString(dst map[string]interface{}, src map[string]interface{}, bodyKey, column string) {
	value, ok := src[bodyKey]
	if !ok {
		return
	}
	if str, ok := value.(string); ok {
		dst[column] = str
	}
}

func assignInt(dst map[string]interface{}, src map[string]interface{}, bodyKey, column string) {
	value, ok := src[bodyKey]
	if !ok {
		return
	}
	if num, ok := toInt(value); ok {
		dst[column] = num
	}
}

func assignInt64(dst map[string]interface{}, src map[string]interface{}, bodyKey, column string) {
	value, ok := src[bodyKey]
	if !ok {
		return
	}
	if num, ok := toInt64(value); ok {
		dst[column] = num
	}
}

func assignFloat(dst map[string]interface{}, src map[string]interface{}, bodyKey, column string) {
	value, ok := src[bodyKey]
	if !ok {
		return
	}
	if num, ok := toFloat64(value); ok {
		dst[column] = num
	}
}

func assignBool(dst map[string]interface{}, src map[string]interface{}, bodyKey, column string) {
	value, ok := src[bodyKey]
	if !ok {
		return
	}
	if b, ok := value.(bool); ok {
		dst[column] = b
	}
}

func toInt(value interface{}) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int32:
		return int(v), true
	case int64:
		return int(v), true
	case float32:
		return int(v), true
	case float64:
		return int(v), true
	default:
		return 0, false
	}
}

func asInt(value interface{}) int {
	if num, ok := toInt(value); ok {
		return num
	}
	return 0
}

func toInt64(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case int:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case float32:
		return int64(v), true
	case float64:
		return int64(v), true
	default:
		return 0, false
	}
}

func toFloat64(value interface{}) (float64, bool) {
	switch v := value.(type) {
	case float32:
		return float64(v), true
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}

func countTextUnits(content string) int {
	count := 0
	for _, r := range content {
		if unicode.IsSpace(r) {
			continue
		}
		count++
	}
	return count
}

func estimateReadingMinutes(wordCount int) int {
	if wordCount <= 0 {
		return 0
	}
	return int(math.Ceil(float64(wordCount) / 400.0))
}
