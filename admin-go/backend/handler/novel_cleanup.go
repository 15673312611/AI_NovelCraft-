package handler

import (
	"fmt"

	"gorm.io/gorm"
)

// These tables are all scoped by novel_id. Deleting them explicitly keeps the
// admin delete operation consistent on installations where foreign keys were
// created without ON DELETE CASCADE. The order also respects the known
// document/folder, volume/outline, and conversation/document dependencies.
var novelChildTables = []string{
	"ledger_compactions",
	"novel_imported_memories",
	"legacy_graph_migrations",
	"novel_inspiration_pools",
	"ai_conversation",
	"ai_tasks",
	"agent_runs",
	"writing_version_history",
	"chapter_analysis",
	"chapter_summaries",
	"foreshadow_lifecycle_log",
	"volume_chapter_outlines",
	"volume_character_profiles",
	"volume_anchors",
	"narrative_states",
	"graph_event",
	"graph_event_causal",
	"graph_character_state_history",
	"graph_relationship_state_history",
	"graph_open_quest_history",
	"graph_summary_signal",
	"graph_perspective_usage",
	"graph_character_arc",
	"graph_character_profile",
	"graph_character_state",
	"graph_conflict_arc",
	"graph_foreshadowing",
	"graph_open_quest",
	"graph_plotline",
	"graph_relationship_state",
	"graph_world_rule",
	"novel_character_profiles",
	"novel_chronicle",
	"novel_world_dictionary",
	"novel_foreshadowing",
	"reference_file",
	"novel_document",
	"novel_folder",
	"novel_template_progress",
	"rolling_outlines",
	"chapters",
	"novel_volumes",
	"novel_outlines",
}

func (h *NovelHandler) deleteNovelData(novelID string) error {
	return h.db.Transaction(func(tx *gorm.DB) error {
		if h.schema.TableExists("agent_run_events") && h.schema.TableExists("agent_runs") {
			if err := tx.Exec(`
				DELETE are
				FROM agent_run_events are
				INNER JOIN agent_runs ar ON ar.id = are.run_id
				WHERE ar.novel_id = ?
			`, novelID).Error; err != nil {
				return fmt.Errorf("清理agent_run_events失败: %w", err)
			}
		}
		if h.schema.TableExists("graph_event_participant") && h.schema.TableExists("graph_event") {
			if err := tx.Exec(`
				DELETE gep
				FROM graph_event_participant gep
				INNER JOIN graph_event ge ON ge.id = gep.event_id
				WHERE ge.novel_id = ?
			`, novelID).Error; err != nil {
				return fmt.Errorf("清理graph_event_participant失败: %w", err)
			}
		}
		if h.schema.TableExists("graph_plotline_event") && h.schema.TableExists("graph_plotline") && h.schema.TableExists("graph_event") {
			if err := tx.Exec(`
				DELETE gpe
				FROM graph_plotline_event gpe
				LEFT JOIN graph_plotline gp ON gp.id = gpe.plotline_id
				LEFT JOIN graph_event ge ON ge.id = gpe.event_id
				WHERE gp.novel_id = ? OR ge.novel_id = ?
			`, novelID, novelID).Error; err != nil {
				return fmt.Errorf("清理graph_plotline_event失败: %w", err)
			}
		}
		for _, table := range novelChildTables {
			if !h.schema.TableExists(table) || !h.schema.ColumnExists(table, "novel_id") {
				continue
			}
			if err := tx.Table(table).Where("novel_id = ?", novelID).Delete(nil).Error; err != nil {
				return fmt.Errorf("清理%s失败: %w", table, err)
			}
		}

		result := tx.Table("novels").Where("id = ?", novelID).Delete(nil)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return fmt.Errorf("小说不存在")
		}
		return nil
	})
}
