package handler

import "novel-admin/model"

// foreshadowingTable returns the storage used by the current graph-based
// writing flow. The legacy table is only a compatibility fallback because
// counting both tables would double-count the same domain asset.
func (h *NovelHandler) foreshadowingTable() string {
	if h.schema.TableExists("graph_foreshadowing") {
		return "graph_foreshadowing"
	}
	if h.schema.TableExists("novel_foreshadowing") {
		return "novel_foreshadowing"
	}
	return ""
}

func foreshadowingSelectColumns(table string) string {
	if table == "graph_foreshadowing" {
		return `
			id,
			novel_id,
			COALESCE(content, '') AS content,
			COALESCE(introduced_chapter, 0) AS planted_chapter,
			COALESCE(resolved_chapter, 0) AS resolved_chapter,
			COALESCE(status, '') AS status,
			'' AS type,
			CASE UPPER(COALESCE(importance, ''))
				WHEN 'CRITICAL' THEN 10
				WHEN 'HIGH' THEN 8
				WHEN 'MEDIUM' THEN 5
				WHEN 'LOW' THEN 2
				ELSE 0
			END AS priority,
			'' AS context_info,
			created_at AS created_time,
			NULL AS resolved_time`
	}
	return `
		id,
		novel_id,
		COALESCE(content, '') AS content,
		COALESCE(planted_chapter, 0) AS planted_chapter,
		COALESCE(resolved_chapter, 0) AS resolved_chapter,
		COALESCE(status, '') AS status,
		COALESCE(type, '') AS type,
		COALESCE(priority, 0) AS priority,
		COALESCE(context_info, '') AS context_info,
		created_time,
		resolved_time`
}

func foreshadowingOrderBy(table string) string {
	if table == "graph_foreshadowing" {
		return "introduced_chapter ASC, id ASC"
	}
	return "priority DESC, planted_chapter ASC, id ASC"
}

func (h *NovelHandler) loadForeshadowingByID(novelID, itemID string) (model.ForeshadowingDetail, bool) {
	var item model.ForeshadowingDetail
	table := h.foreshadowingTable()
	if table == "" {
		return item, false
	}
	h.db.Raw(`
		SELECT `+foreshadowingSelectColumns(table)+`
		FROM `+table+`
		WHERE novel_id = ? AND id = ?
		LIMIT 1
	`, novelID, itemID).Scan(&item)
	return item, item.ID != 0
}
