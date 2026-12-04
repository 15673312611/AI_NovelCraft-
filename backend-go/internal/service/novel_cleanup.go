package service

import (
	"fmt"

	"gorm.io/gorm"
)

var novelRelatedTables = []string{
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
	"graph_event",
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

func (s *NovelService) deleteRelatedNovelData(tx *gorm.DB, novelID int64) error {
	// These tables do not carry novel_id, so remove their rows through the
	// parent records before deleting the graph and agent-run parents.
	if s.schema.TableExists("agent_run_events") && s.schema.TableExists("agent_runs") {
		if err := tx.Exec(`
			DELETE are
			FROM agent_run_events are
			INNER JOIN agent_runs ar ON ar.id = are.run_id
			WHERE ar.novel_id = ?
		`, novelID).Error; err != nil {
			return fmt.Errorf("清理agent_run_events失败: %w", err)
		}
	}
	if s.schema.TableExists("graph_event_participant") && s.schema.TableExists("graph_event") {
		if err := tx.Exec(`
			DELETE gep
			FROM graph_event_participant gep
			INNER JOIN graph_event ge ON ge.id = gep.event_id
			WHERE ge.novel_id = ?
		`, novelID).Error; err != nil {
			return fmt.Errorf("清理graph_event_participant失败: %w", err)
		}
	}
	if s.schema.TableExists("graph_plotline_event") && s.schema.TableExists("graph_plotline") && s.schema.TableExists("graph_event") {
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

	for _, table := range novelRelatedTables {
		if !s.schema.TableExists(table) || !s.schema.ColumnExists(table, "novel_id") {
			continue
		}
		if err := tx.Table(table).Where("novel_id = ?", novelID).Delete(nil).Error; err != nil {
			return fmt.Errorf("清理%s失败: %w", table, err)
		}
	}
	return nil
}
