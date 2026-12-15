package handlers

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
)

type workflowDraft struct {
	body    string
	seconds int64
	review  map[string]any
}

func (d workflowDraft) feedback() string {
	return fmt.Sprintf("评价：%s\n修改建议：%s", firstPayloadText(d.review, "comments"), firstPayloadText(d.review, "suggestions"))
}

func (h *CompatHandler) writeAndReview(ctx context.Context, id, userID int64, row map[string]any, number int, task workflowWritingTask, video bool) (string, error) {
	parent, table, filter := "short_novels", h.shortChapterTable(), "novel_id = ? AND chapter_number = ?"
	step, generate, reviewTask := "CHAPTER", "短篇第%d章生成", "short_story_chapter_review"
	limit := pickCompatInt(row["max_retry_per_chapter"], 3)
	if video {
		parent, table, filter = "video_scripts", "video_script_episodes", "script_id = ? AND episode_number = ?"
		step, generate, reviewTask = "EPISODE", "视频脚本第%d集生成", "video_script_episode_review"
		limit = pickCompatInt(row["max_retry_per_episode"], 3)
	}
	step = fmt.Sprintf("%s_%d_", step, number)
	minScore := pickCompatInt(row["min_pass_score"], 7)
	model := workflowModelID(row)
	item := func(tx *gorm.DB) *gorm.DB { return tx.Table(table).Where(filter, id, number) }
	var saved map[string]any
	if err := item(h.services.DB.WithContext(ctx)).Take(&saved).Error; err != nil {
		return "", err
	}
	var draft, best workflowDraft
	var adjustment string
	attempt := 0
	switch asString(saved["status"]) {
	case "REVIEWING", "REVISING":
		attempt = pickCompatInt(row["current_retry_count"], 0)
		adjustment = asString(saved["last_adjustment"])
		stored := workflowDraft{body: asString(saved["content"]), seconds: pickCompatInt64(saved["generation_time"], 0)}
		if asString(saved["status"]) == "REVIEWING" {
			draft = stored
		} else if review, err := parseWorkflowJSON(reviewTask, asString(saved["review_result"])); err == nil {
			stored.review = review
			best = stored
		}
	}
	bodyFields := func(d workflowDraft) map[string]any {
		fields := map[string]any{"content": d.body, "word_count": len([]rune(d.body)), "generation_time": d.seconds, "updated_at": time.Now()}
		if video {
			fields["storyboard"] = d.body
		}
		return fields
	}
	for ; attempt < limit; attempt++ {
		if draft.body == "" {
			status := "GENERATING"
			if attempt > 0 {
				status = "REVISING"
			}
			if err := h.services.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				if err := updateRunningWorkflow(tx, parent, id, map[string]any{"active_step": step + "GENERATE", "current_retry_count": attempt}); err != nil {
					return err
				}
				return item(tx).Updates(map[string]any{"status": status, "last_adjustment": nullableString(adjustment), "updated_at": time.Now()}).Error
			}); err != nil {
				return "", err
			}
			started := time.Now()
			_, err := h.callWorkflowText(ctx, userID, fmt.Sprintf(generate, number), model, task.generatePrompt(best.body, adjustment), func(tx *gorm.DB, body string) error {
				draft = workflowDraft{body: body, seconds: int64(time.Since(started).Seconds())}
				fields := bodyFields(draft)
				fields["status"], fields["review_result"] = "REVIEWING", nil
				return item(tx).Updates(fields).Error
			})
			if err != nil {
				return "", err
			}
		}
		if err := h.updateRunningWorkflow(ctx, parent, id, map[string]any{"active_step": step + "REVIEW"}); err != nil {
			return "", err
		}
		// Save the verdict and the matching draft in the review charge transaction.
		_, err := h.callWorkflowJSON(ctx, userID, reviewTask, model, task.reviewPrompt(draft.body), func(tx *gorm.DB, review map[string]any) error {
			score := review["score"].(float64)
			review["passed"] = score >= float64(minScore)
			draft.review = review
			improved := best.review == nil || score > best.review["score"].(float64)
			if improved {
				best = draft
			}
			fields := map[string]any{"review_result": jsonString(review, "{}"), "updated_at": time.Now()}
			if score < float64(minScore) {
				adjustment = best.feedback()
				if !improved {
					adjustment += "\n上次改稿没有提升，请从所附原稿另选修改方式，避免重现以下问题：" + firstPayloadText(review, "comments")
				}
				fields = bodyFields(best)
				fields["review_result"] = jsonString(best.review, "{}")
				fields["last_adjustment"] = adjustment
				fields["status"] = "REVISING"
				progress := map[string]any{"current_retry_count": attempt + 1, "active_step": step + "GENERATE"}
				if attempt+1 == limit {
					fields["status"] = "FAILED"
					progress["current_retry_count"] = attempt
					progress["active_step"] = step + "FAILED"
				}
				if err := updateRunningWorkflow(tx, parent, id, progress); err != nil {
					return err
				}
			}
			return item(tx).Updates(fields).Error
		})
		if err != nil {
			return "", err
		}
		if draft.review["passed"] == true {
			return draft.body, nil
		}
		draft = workflowDraft{}
	}
	if best.review == nil {
		return "", fmt.Errorf("%s已达到生成次数上限，请检查重试配置", task.subject)
	}
	return "", fmt.Errorf("%s共审核%d稿，最高%g分，未达到%d分。已停止自动返工，保留最高分稿和评语。%s", task.subject, limit, best.review["score"], minScore, truncateRunes(best.feedback(), 160))
}
