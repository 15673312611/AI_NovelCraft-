package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/service"
)

func traceJSON(value any) string { data, _ := json.Marshal(value); return string(data) }

const traceRewriteBatchSize = 10

func traceBatchPrompt(template string, rows []service.TraceParagraph) string {
	var b strings.Builder
	b.WriteString(template)
	b.WriteString("\n【当前接口输出约定】\n严格一一对应，只输出 JSON Lines，每行一个对象：{\"id\":编号,\"text\":\"改写后正文\"}。text 内部不得换行，不得合并拆分遗漏段落，不加代码块或解释。此约定取代模板中其他输出格式，编辑规则仍按模板执行。\n")
	b.WriteString("\n【待改写的编号段落】\n")
	for _, row := range rows {
		b.WriteString(traceJSON(row))
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

func traceReviewPrompt(template string, source, draft []service.TraceParagraph) string {
	var b strings.Builder
	b.WriteString(template)
	b.WriteString("\n【当前接口输出约定】\n以下全部 i/src/out 记录共同组成完整稿子：src 是原稿，out 是初改稿，i 是原自然段编号。通读全文，按模板规则校准原意、清除空套话与重复，保留通顺白话。仅输出发生修改的自然段 JSONL：{\"i\":原自然段编号,\"out\":精修后的完整自然段}。out 非空且不换行，不合并、拆分、移动或删除自然段；未返回的段落保留初改稿；全文无修改仅输出 {\"none\":true}。不输出分类、删改清单、解释、代码块、patches 或 id/text。此约定仅适配格式，取代模板中其他输出格式；编辑规则仍按模板执行。\n")
	b.WriteString("\n<待精修的行>\n")
	for i, row := range source {
		b.WriteString(traceJSON(map[string]any{"i": row.ID, "src": row.Text, "out": draft[i].Text}))
		b.WriteByte('\n')
	}
	b.WriteString("</待精修的行>")
	return b.String()
}

func traceJSONL(rows []service.TraceParagraph) string {
	var b strings.Builder
	for _, row := range rows {
		b.WriteString(traceJSON(row))
		b.WriteByte('\n')
	}
	return b.String()
}

func validateStrongTraceSource(source []service.TraceParagraph) error {
	if len(source) == 0 {
		return fmt.Errorf("待消痕文本不能为空")
	}
	if len(source) > 500 {
		return fmt.Errorf("强力消痕单次最多处理 500 段，请分章提交")
	}
	total := 0
	for _, row := range source {
		count := utf8.RuneCountInString(row.Text)
		total += count
		if count > 4000 {
			return fmt.Errorf("第 %d 段超过 4000 字，请先按自然段拆分", row.ID)
		}
	}
	if total > 20000 {
		return fmt.Errorf("强力消痕单次最多处理 20000 字，请分章提交")
	}
	return nil
}

func (h *CompatHandler) strongTraceRemovalStream(c *gin.Context, payload map[string]any, rewriteTemplate string) {
	fail := func(err error) {
		if c.Request.Context().Err() == nil {
			writeSSE(c, "error", gin.H{"message": err.Error()})
			c.Writer.Flush()
		}
	}
	source := service.SplitTraceParagraphs(firstPayloadText(payload, "content", "chapterContent"))
	if err := validateStrongTraceSource(source); err != nil {
		fail(err)
		return
	}
	// Preserve the existing ownership/context validation, but do not inject
	// extra novel context: the supplied prompts require batch/line isolation.
	_, err := h.taskStoryPrompt(c, payload, "")
	if err != nil {
		if !c.Writer.Written() {
			fail(err)
		}
		return
	}
	reviewTemplate, err := taskTemplateContent(h.services, 0, "remove_strong_review", "editing.trace_removal.review.v1")
	if err != nil {
		fail(err)
		return
	}
	reviewTemplate = service.CurrentTraceRemovalPrompt("editing.trace_removal.review.v1", reviewTemplate)
	rewriteTemplate = service.CurrentTraceRemovalPrompt("editing.trace_removal.strong.v1", rewriteTemplate)
	rewriteTemplate = renderPromptTemplate(rewriteTemplate, map[string]any{})
	reviewTemplate = renderPromptTemplate(reviewTemplate, map[string]any{})
	configured := h.services.AI.SystemConfig("ai_route.trace_removal_strong.primary_model", "")
	modelID := traceRemovalModelOverride("strong", configured, requestedModel(payload))
	requestConfig := aiRequestConfig(payload)
	if strings.TrimSpace(configured) != "" {
		requestConfig = &service.AIRequestConfig{Model: modelID}
	}
	concurrency, _ := strconv.Atoi(h.services.AI.SystemConfig("trace_removal_strong.concurrency", "6"))
	if concurrency < 1 {
		concurrency = 6
	}
	if concurrency > 16 {
		concurrency = 16
	}
	userID := middleware.CurrentUserID(c)
	fallbackModel := strings.TrimSpace(h.services.AI.SystemConfig("ai_route.trace_removal_strong.fallback_model", ""))
	if fallbackModel == "" {
		fallbackModel = strings.TrimSpace(h.services.AI.SystemConfig("ai_fallback_model", ""))
	}
	callWithModel := func(ctx context.Context, targetModel string, targetConfig *service.AIRequestConfig, prompt string, tokens int, temperature *float64, validate func(string) error) (string, error) {
		// The existing streaming service provides credit reservation, model
		// fallback and cancellation. Only complete batches are published to the client.
		result, callErr := h.services.AI.StreamMessagesWithValidation(ctx, userID, []service.AIMessage{{Role: "user", Content: prompt}}, targetModel, targetConfig, &tokens, temperature, "trace_removal_strong", func(string) error { return ctx.Err() }, validate)
		return result.Content, callErr
	}
	call := func(ctx context.Context, prompt string, tokens int, temperature *float64, validate func(string) error) (string, error) {
		return callWithModel(ctx, modelID, requestConfig, prompt, tokens, temperature, validate)
	}
	reviewRepair := func(prompt, raw string, invalid error) string {
		return prompt + "\n【上次输出未通过程序校验】\n" + invalid.Error() + "\n请重新输出本次完整精修 JSONL：每行只允许 {\"i\":原自然段编号,\"out\":\"精修后的完整自然段\"}，全文无需修改时只输出一行 {\"none\":true}；严禁输出 error、reason、explanation、src 等额外字段，out 内的英文双引号须转义为 \\\"，不要代码块或解释。\n【上次无效输出（可能截断，仅用于定位格式错误）】\n" + truncateRunes(raw, 6000)
	}
	rewrite := func(ctx context.Context, batch []service.TraceParagraph) ([]service.TraceParagraph, error) {
		return service.RewriteTraceJSONLBatch(ctx, batch, func(ctx context.Context, originals []service.TraceParagraph, hint string) (string, error) {
			prompt := traceBatchPrompt(rewriteTemplate, originals) + hint
			chars := 0
			for _, row := range originals {
				chars += utf8.RuneCountInString(row.Text)
			}
			tokens := chars*3 + 512
			if tokens < 2048 {
				tokens = 2048
			}
			if tokens > 32768 {
				tokens = 32768
			}
			return call(ctx, prompt, tokens, optionalFloat(payload["temperature"]), func(raw string) error {
				_, err := service.ParseTraceJSONLBatch(raw, originals)
				return err
			})
		})
	}
	review := func(ctx context.Context, originals, draft []service.TraceParagraph) (patches string, reviewErr error) {
		trace := h.services.BeginErrorTrace(service.ApplicationErrorLog{
			Module:        "trace_removal",
			Operation:     "trace_removal_strong_review",
			UserID:        userID,
			NovelID:       pickCompatInt64(firstNonNil(payload, "novelId", "novel_id"), 0),
			ChapterNumber: pickCompatInt(firstNonNil(payload, "chapterNumber", "chapter_number"), 0),
			Model:         modelID,
		}, ctx)
		defer func() { trace.Finish(reviewErr) }()
		prompt := traceReviewPrompt(reviewTemplate, originals, draft)
		for attempt := 0; attempt < 2; attempt++ {
			targetModel, targetConfig := modelID, requestConfig
			if attempt > 0 && fallbackModel != "" && !strings.EqualFold(fallbackModel, modelID) {
				targetModel, targetConfig = fallbackModel, nil
			}
			trace.SetModel(targetModel)
			raw, callErr := callWithModel(ctx, targetModel, targetConfig, prompt, 32768, nil, func(raw string) error {
				_, err := service.TraceClaudeReviewPatches(raw, draft)
				return err
			})
			var rejected *service.AIOutputValidationError
			if callErr != nil && !errors.As(callErr, &rejected) {
				trace.Record(attempt+1, "REVIEW_MODEL_CALL_FAILED", raw, callErr)
				return "", callErr
			}
			patches, parseErr := service.TraceClaudeReviewPatches(raw, draft)
			if parseErr != nil {
				trace.Record(attempt+1, "REVIEW_VALIDATION_FAILED", raw, parseErr)
				if attempt == 1 {
					return "", parseErr
				}
				prompt = reviewRepair(prompt, raw, parseErr)
				continue
			}
			return patches, nil
		}
		return "", fmt.Errorf("全文精修未完成")
	}
	promptHashes := gin.H{
		"rewrite": fmt.Sprintf("%x", sha256.Sum256([]byte(rewriteTemplate))),
		"review":  fmt.Sprintf("%x", sha256.Sum256([]byte(reviewTemplate))),
	}
	rewriteChanged := 0
	_, err = service.RunStrongTraceRemovalBatches(c.Request.Context(), source, concurrency, traceRewriteBatchSize, rewrite, review, func(event service.TraceEvent) error {
		if err := c.Request.Context().Err(); err != nil {
			return err
		}
		switch event.Type {
		case "paragraphs":
			for _, row := range event.Paragraphs {
				if row.Text != source[row.ID-1].Text {
					rewriteChanged++
				}
			}
			writeSSE(c, "message", gin.H{"content": traceJSONL(event.Paragraphs)})
		case "snapshot":
			writeSSE(c, "replace", gin.H{"content": traceJSONL(event.Paragraphs)})
		}
		if event.Type != "paragraphs" {
			writeSSE(c, "progress", gin.H{"phase": event.Phase, "done": event.Done, "total": event.Total, "changes": len(event.Changes), "rewriteChanged": rewriteChanged, "pipelineVersion": "plain-targeted-v5", "promptHashes": promptHashes})
		}
		c.Writer.Flush()
		return c.Request.Context().Err()
	})
	if err != nil {
		fail(err)
		return
	}
	_, _ = c.Writer.WriteString("data: [DONE]\n\n")
	c.Writer.Flush()
}
