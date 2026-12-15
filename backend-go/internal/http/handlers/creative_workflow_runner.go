package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"novel-backend-go/internal/lifecycle"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/service"
)

const workflowQueued = "WORKFLOW_QUEUED"
const workflowRunning = "WORKFLOW_RUNNING"

var errWorkflowStopped = errors.New("工作流已暂停")
var creativeWorkflowWorkers sync.Map

type creativeWorkflowKey struct {
	db    *gorm.DB
	table string
	id    int64
}

func creativeWorkflowPublicStatus(status string) string {
	if status == workflowQueued {
		return workflowRunning
	}
	return status
}

func (h *CompatHandler) startCreativeWorkflow(c *gin.Context, table string, id int64) {
	result := h.services.DB.Table(table).Where("id = ? AND user_id = ? AND status NOT IN ?", id, middleware.CurrentUserID(c), []string{workflowQueued, workflowRunning, "GENERATING_OUTLINE", "COMPLETED"}).
		Updates(map[string]any{"status": workflowQueued, "error_message": "", "updated_at": time.Now()})
	if result.Error != nil {
		response.Error(c, http.StatusInternalServerError, "启动工作流失败")
		return
	}
	if result.RowsAffected != 1 {
		response.Error(c, http.StatusConflict, "工作流已在运行或已经完成")
		return
	}
	h.launchCreativeWorkflow(table, id)
	c.Status(http.StatusOK)
}

func (h *CompatHandler) workflowStatus(c *gin.Context, table string) {
	id := paramInt64(c, "id")
	result := h.services.DB.Table(table).Where("id = ? AND status IN ?", id, []string{workflowQueued, workflowRunning, "GENERATING_OUTLINE"}).
		Updates(map[string]any{"status": "WORKFLOW_PAUSED", "updated_at": time.Now()})
	if result.Error != nil {
		response.Error(c, http.StatusInternalServerError, "暂停失败")
		return
	}
	if result.RowsAffected != 1 {
		response.Error(c, http.StatusConflict, "工作流状态已变化")
		return
	}
	if cancel, ok := creativeWorkflowWorkers.Load(creativeWorkflowKey{h.services.DB, table, id}); ok {
		cancel.(context.CancelFunc)()
	}
	c.Status(http.StatusOK)
}

func (h *CompatHandler) StartCreativeWorkflowRecovery(ctx context.Context) {
	lifecycle.Start(func() {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			for _, table := range []string{"short_novels", "video_scripts"} {
				if !h.services.Schema.TableExists(table) {
					continue
				}
				var ids []int64
				if err := h.services.DB.WithContext(ctx).Table(table).Where("status IN ?", []string{workflowQueued, workflowRunning, "GENERATING_OUTLINE"}).Pluck("id", &ids).Error; err == nil {
					for _, id := range ids {
						h.launchCreativeWorkflow(table, id)
					}
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-lifecycle.Draining():
				return
			case <-ticker.C:
			}
		}
	})
}

type workflowContextKey struct{}
type workflowSource struct {
	table string
	id    int64
}

func (h *CompatHandler) launchCreativeWorkflow(table string, id int64) {
	key := creativeWorkflowKey{h.services.DB, table, id}
	ctx, cancel := context.WithCancel(context.Background())
	if _, already := creativeWorkflowWorkers.LoadOrStore(key, cancel); already {
		cancel()
		return
	}
	lifecycle.Start(func() {
		defer creativeWorkflowWorkers.Delete(key)
		defer cancel()
		_, _ = service.WithAIWorkLock(ctx, h.services.DB, fmt.Sprintf("workflow:%s:%d", table, id), func() error {
			row := map[string]any{}
			err := h.services.DB.WithContext(ctx).Table(table).Where("id = ? AND status IN ?", id, []string{workflowQueued, workflowRunning, "GENERATING_OUTLINE"}).Take(&row).Error
			if err != nil {
				return err
			}
			result := h.services.DB.WithContext(ctx).Table(table).Where("id = ? AND status IN ?", id, []string{workflowQueued, workflowRunning, "GENERATING_OUTLINE"}).Update("status", workflowRunning)
			if result.Error != nil || ctx.Err() != nil {
				return result.Error
			}
			userID := pickCompatInt64(row["user_id"], 0)
			runCtx := context.WithValue(ctx, workflowContextKey{}, workflowSource{table, id})
			if table == "short_novels" {
				err = h.runShortStoryWorkflowCore(runCtx, id, userID, row)
			} else {
				err = h.runVideoScriptWorkflowCore(runCtx, id, userID, row)
			}
			if err != nil && ctx.Err() == nil && !errors.Is(err, errWorkflowStopped) {
				logTable, foreign := "workflow_logs", "novel_id"
				if table == "video_scripts" {
					logTable, foreign = "video_script_logs", "script_id"
				}
				h.insertWorkflowLog(logTable, map[string]any{foreign: id, "type": "ERROR", "content": service.SanitizeErrorLog(err.Error(), 2000)})
				_ = h.services.DB.Table(table).Where("id = ? AND status = ?", id, workflowRunning).Updates(map[string]any{"status": "FAILED", "error_message": err.Error(), "updated_at": time.Now()}).Error
			}
			return err
		})
	})
}

func updateRunningWorkflow(tx *gorm.DB, table string, id int64, updates map[string]any) error {
	var row struct{ ID int64 }
	err := tx.Table(table).Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ? AND status = ?", id, workflowRunning).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errWorkflowStopped
	}
	if err != nil {
		return err
	}
	updates["updated_at"] = time.Now()
	return tx.Table(table).Where("id = ?", id).Updates(updates).Error
}

func (h *CompatHandler) updateRunningWorkflow(ctx context.Context, table string, id int64, updates map[string]any) error {
	return h.services.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return updateRunningWorkflow(tx, table, id, updates) })
}

func (h *CompatHandler) checkCreativeWorkflow(ctx context.Context, tx *gorm.DB) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if source, ok := ctx.Value(workflowContextKey{}).(workflowSource); ok {
		var row struct{ ID int64 }
		err := tx.Table(source.table).Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ? AND status = ?", source.id, workflowRunning).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errWorkflowStopped
		}
		return err
	}
	return nil
}

func (h *CompatHandler) callWorkflowText(ctx context.Context, userID int64, task, model, prompt string, save ...func(*gorm.DB, string) error) (string, error) {
	if err := h.checkCreativeWorkflow(ctx, h.services.DB.WithContext(ctx)); err != nil {
		return "", err
	}
	var content string
	_, err := h.services.AI.CallWithValidation(ctx, userID, prompt, model, nil, nil, nil, task, func(raw string) error { content = raw; return nil }, func(tx *gorm.DB) error {
		if err := h.checkCreativeWorkflow(ctx, tx); err != nil {
			return err
		}
		for _, commit := range save {
			if err := commit(tx, content); err != nil {
				return err
			}
		}
		return nil
	})
	return content, err
}

func (h *CompatHandler) callWorkflowJSON(ctx context.Context, userID int64, task, model, prompt string, save ...func(*gorm.DB, map[string]any) error) (map[string]any, error) {
	for attempt := 0; ; attempt++ {
		if err := h.checkCreativeWorkflow(ctx, h.services.DB.WithContext(ctx)); err != nil {
			return nil, err
		}
		var value map[string]any
		_, err := h.services.AI.CallWithValidation(ctx, userID, prompt, model, nil, nil, nil, task, func(raw string) error {
			var parseErr error
			value, parseErr = parseWorkflowJSON(task, raw)
			return parseErr
		}, func(tx *gorm.DB) error {
			if err := h.checkCreativeWorkflow(ctx, tx); err != nil {
				return err
			}
			for _, commit := range save {
				if err := commit(tx, value); err != nil {
					return err
				}
			}
			return nil
		})
		if err == nil {
			return value, nil
		}
		var invalid *service.AIOutputValidationError
		if !errors.As(err, &invalid) {
			return nil, err
		}
		if attempt > 0 {
			return nil, fmt.Errorf("自动重试后仍未获得有效结果（%w）。已保留生成内容，可点击“继续生成”", err)
		}
		prompt += "\n\n上次输出格式有误（" + invalid.Error() + "）。请按要求重新输出一个完整的 JSON 对象，不要附加解释或代码块。"
	}
}

// Each foundation result is saved together with its charge and reused on resume.
func (h *CompatHandler) prepareCreativeWorkflow(ctx context.Context, userID int64, table string, id int64, row map[string]any, model, settingKey, subject, settingLabel, unit string) (string, string, string, error) {
	setting := asString(row[settingKey])
	outline := asString(row["outline"])
	hooks := asString(row["hooks_json"])
	prologue := asString(row["prologue"])
	load := func(field, step, task, prompt string, value *string) error {
		if strings.TrimSpace(*value) != "" {
			return nil
		}
		if err := h.updateRunningWorkflow(ctx, table, id, map[string]any{"active_step": step}); err != nil {
			return err
		}
		result, err := h.callWorkflowText(ctx, userID, task, model, prompt, func(tx *gorm.DB, text string) error {
			return updateRunningWorkflow(tx, table, id, map[string]any{field: text})
		})
		if err == nil {
			*value = result
		}
		return err
	}
	if err := load(settingKey, "STORY_SETTING", subject+settingLabel, "请生成"+subject+settingLabel+"，包含世界观、人物、风格、核心冲突。\n\n"+workflowContext(row), &setting); err != nil {
		return "", "", "", err
	}
	if err := load("outline", "OUTLINE", subject+"大纲", "请生成"+subject+"完整大纲和走向。\n\n"+setting+"\n\n"+workflowContext(row), &outline); err != nil {
		return "", "", "", err
	}
	if err := load("hooks_json", "HOOKS", subject+"看点", "请为每一"+unit+"生成标题和一句话剧情核心。\n\n"+outline, &hooks); err != nil {
		return "", "", "", err
	}
	if err := load("prologue", "PROLOGUE", subject+"导语", "请生成黄金开头导语。\n\n"+outline, &prologue); err != nil {
		return "", "", "", err
	}
	return setting, outline, hooks, nil
}

func (h *CompatHandler) finishCreativeWorkflow(ctx context.Context, table string, id int64, itemTable, foreign string) error {
	return h.services.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{"status": "COMPLETED", "active_step": "COMPLETED", "error_message": ""}
		if table == "short_novels" {
			var total int
			if err := tx.Table(itemTable).Where(foreign+" = ? AND status = 'COMPLETED'", id).Select("COALESCE(SUM(word_count),0)").Scan(&total).Error; err != nil {
				return err
			}
			updates["total_words"] = total
		}
		return updateRunningWorkflow(tx, table, id, updates)
	})
}

func (h *CompatHandler) retryCreativeWorkflowItem(c *gin.Context, table, itemTable, foreign, number, current, param, prefix string) {
	id, num := paramInt64(c, "id"), paramInt64(c, param)
	err := h.services.DB.Transaction(func(tx *gorm.DB) error {
		var row map[string]any
		if err := tx.Table(table).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&row).Error; err != nil {
			return err
		}
		status := asString(row["status"])
		if status == workflowRunning || status == workflowQueued || status == "GENERATING_OUTLINE" {
			return errors.New("请先暂停工作流")
		}
		var existing struct{ ID int64 }
		if err := tx.Table(itemTable).Select("id").Where(foreign+" = ? AND "+number+" = ?", id, num).Take(&existing).Error; err != nil {
			return err
		}
		if err := tx.Table(itemTable).Where(foreign+" = ? AND "+number+" >= ?", id, num).Updates(map[string]any{"status": "PENDING", "review_result": nil, "analysis_result": nil, "last_adjustment": nil, "updated_at": time.Now()}).Error; err != nil {
			return err
		}
		return tx.Table(table).Where("id = ?", id).Updates(map[string]any{current: num - 1, "current_retry_count": 0, "active_step": fmt.Sprintf("%s_%d_GENERATE", prefix, num), "status": "WORKFLOW_PAUSED", "updated_at": time.Now()}).Error
	})
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	c.Status(http.StatusOK)
}
