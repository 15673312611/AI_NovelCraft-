package handlers

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/service"
)

type inspirationOutlineSnapshot struct {
	Revision       int64
	MemoryRevision string
	Entries        []service.InspirationEntry
}

func (h *VolumeHandler) prepareOutlineInspirations(c *gin.Context, novelID int64, start int, payload map[string]any) (*inspirationOutlineSnapshot, error) {
	compat := &CompatHandler{services: h.services}
	if err := compat.syncStoryMemoryBefore(c.Request.Context(), middleware.CurrentUserID(c), novelID, start, requestedModelDeep(payload), nil); err != nil {
		return nil, fmt.Errorf("章纲生成已暂停，前文章本必须先同步成功：%w", err)
	}
	if err := compat.consolidateInspirations(c.Request.Context(), middleware.CurrentUserID(c), novelID, start); err != nil {
		return nil, fmt.Errorf("章纲生成前灵感整合失败：%w", err)
	}
	state, err := h.services.InspirationState(novelID)
	if err != nil {
		return nil, err
	}
	if len(service.PendingInspirations(state, start, 1)) > 0 {
		return nil, fmt.Errorf("历史灵感候选较多，本次已整合45条；请在灵感池继续整合后生成章纲")
	}
	memory, err := service.StoryMemoryRevision(h.services.DB, novelID, start)
	if err != nil {
		return nil, err
	}
	return &inspirationOutlineSnapshot{Revision: state.Revision, MemoryRevision: memory, Entries: service.SelectInspirations(state, start, 12, h.previousChapterContext(novelID, start), false)}, nil
}

func outlineInspirationMessages(messages []service.AIMessage, snapshot *inspirationOutlineSnapshot, guidance string) []service.AIMessage {
	if len(messages) == 0 {
		return messages
	}
	messages[0].Content += "\n\n" + guidance
	// Only planning data is passed here; writing later receives saved outlines.
	raw, _ := json.Marshal(inspirationPromptEntries(snapshot.Entries))
	return append(messages, service.AIMessage{Role: "user", Content: "【本批可用读者灵感（猜想，不是事实）】\n" + string(raw)})
}

// Keep first appearance and recent recurrences; the stored history stays intact.
func inspirationPromptEntries(entries []service.InspirationEntry) []service.InspirationEntry {
	result := append([]service.InspirationEntry{}, entries...)
	for i := range result {
		e := &result[i]
		if len(e.Sources) > 3 {
			e.Sources = append([]service.InspirationSource{e.Sources[0]}, e.Sources[len(e.Sources)-2:]...)
		}
		e.Sources = append([]service.InspirationSource(nil), e.Sources...)
		for j := range e.Sources {
			e.Sources[j].SourceHash = ""
		}
		e.ConfirmedFingerprint = ""
		e.ObservedFingerprint = ""
	}
	return result
}

func parseOutlineInspirationUses(item map[string]any) ([]service.InspirationPlan, error) {
	if item["inspirationUses"] == nil {
		return nil, nil
	}
	raw, err := json.Marshal(item["inspirationUses"])
	if err != nil {
		return nil, err
	}
	var uses []service.InspirationPlan
	if err := json.Unmarshal(raw, &uses); err != nil {
		return nil, fmt.Errorf("inspirationUses 必须是灵感采用数组：%w", err)
	}
	if len(uses) > 6 {
		return nil, fmt.Errorf("单章采用的灵感过多")
	}
	seen := map[int64]bool{}
	for _, use := range uses {
		if seen[use.ID] {
			return nil, fmt.Errorf("同一章重复报告灵感编号")
		}
		seen[use.ID] = true
	}
	return uses, nil
}

func appendOutlineInspirationDetails(outlines []map[string]any) error {
	for _, item := range outlines {
		uses, err := parseOutlineInspirationUses(item)
		if err != nil {
			return err
		}
		details := []string{}
		for _, use := range uses {
			details = append(details, use.Detail)
		}
		if len(details) > 0 {
			item["direction"] = buildDirectionFromOutlineMap(item) + "\n本章线索安排：" + strings.Join(details, "；")
		}
	}
	return nil
}

// Check adopted IDs, actions and details before settling the outline call.
// Persistence repeats these checks with the current database revision.
func validateOutlineInspirationPlans(outlines []map[string]any, snapshot *inspirationOutlineSnapshot, volumeStart, start, end int) error {
	state := service.InspirationState{Entries: append([]service.InspirationEntry(nil), snapshot.Entries...)}
	selected := map[int64]bool{}
	for _, entry := range snapshot.Entries {
		selected[entry.ID] = true
	}
	plans := []service.InspirationPlan{}
	for _, item := range outlines {
		uses, err := parseOutlineInspirationUses(item)
		if err != nil {
			return err
		}
		for _, use := range uses {
			use.ChapterNumber = volumeStart + parseOutlineChapterInVolume(item) - 1
			plans = append(plans, use)
		}
	}
	return service.ReplaceInspirationPlans(&state, start, end, plans, selected)
}

func persistOutlineInspirations(tx *gorm.DB, novelID int64, snapshot *inspirationOutlineSnapshot, outlines, saved []map[string]any, start, end int) error {
	return service.MutateInspirationTx(tx, novelID, func(tx *gorm.DB, state *service.InspirationState) error {
		if state.Revision != snapshot.Revision {
			return errInspirationConflict
		}
		revision, err := service.StoryMemoryRevision(tx, novelID, start)
		if err != nil {
			return err
		}
		if revision != snapshot.MemoryRevision {
			return errInspirationConflict
		}
		selected := map[int64]bool{}
		for _, entry := range snapshot.Entries {
			selected[entry.ID] = true
		}
		plans := []service.InspirationPlan{}
		for _, row := range saved {
			for _, item := range outlines {
				if parseOutlineChapterInVolume(item) != pickCompatInt(row["chapter_in_volume"], 0) {
					continue
				}
				uses, err := parseOutlineInspirationUses(item)
				if err != nil {
					return err
				}
				for _, use := range uses {
					use.ChapterNumber = pickCompatInt(row["global_chapter_number"], 0)
					use.OutlineHash = service.ContentHash(asString(row["direction"]))
					plans = append(plans, use)
				}
			}
		}
		return service.ReplaceInspirationPlans(state, start, end, plans, selected)
	})
}
