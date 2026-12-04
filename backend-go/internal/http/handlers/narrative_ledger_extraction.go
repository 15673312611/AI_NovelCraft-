package handlers

import (
	"context"
	"errors"
	"fmt"

	"novel-backend-go/internal/service"
)

// A malformed extraction is not a failed prose generation. Give the model
// one bounded correction attempt against the same immutable chapter and
// previous checkpoint. Stale fact replacements are skipped by the reducer.
func extractValidatedNarrativeLedger(ctx context.Context, previous NarrativeLedger, chapter int, title, content, prompt string, call func(attempt int, prompt string) (string, error), diagnostics ...func(int, string, string, error)) (NarrativeLedger, error) {
	return extractValidatedNarrativeLedgerWithIDMap(ctx, previous, chapter, title, content, prompt, nil, call, diagnostics...)
}

func extractValidatedNarrativeLedgerWithIDMap(ctx context.Context, previous NarrativeLedger, chapter int, title, content, prompt string, shortIDMap map[string]string, call func(attempt int, prompt string) (string, error), diagnostics ...func(int, string, string, error)) (NarrativeLedger, error) {
	report := func(attempt int, code, raw string, err error) {
		for _, diagnostic := range diagnostics {
			diagnostic(attempt+1, code, raw, err)
		}
	}
	const evidenceRules = "\n\n【账本提取精简与依据规则】根据历史活账本索引和本章正文提取实际发生的持久变化，不推测未来。普通剧情经过写入 chapterSummary，不必拆成碎 fact；单章 changes 聚焦影响后文的关键变更（通常2～10条，无变化返回[]）。change.evidence 是可选的辅助摘录，不是更新条件，简短概括（≤50字）或省略即可，不必重抄大段正文。来源章号与正文版本由程序记录。"
	// Apply even to customized templates already stored in the admin database.
	const formatRules = `
【程序字段契约】
增量格式顶层含 schemaVersion(必须为2)、chapterSummary(非空)、changes(数组)，可选 entities、endScenes。旧版自定义完整模板仍兼容。
每项 change 必填 type、scene(PRESENT/MENTIONED/FLASHBACK/DREAM)、certainty(explicit/claim/inferred)，可选 evidence、action，及唯一载荷：character/protagonist/fact/crisis/seed 对应同名对象，anchor 或 milestone -> text 字符串（不要写 "milestone":{...} 或顶层 milestone）。
正确示例：{"type":"milestone","scene":"PRESENT","certainty":"explicit","text":"第N章：实际结果"}；说法/推测/回忆/梦境只能用 fact 并填写 fact.perspective，例如 {"type":"fact","scene":"PRESENT","certainty":"claim","fact":{"entity":"对象","kind":"属性","value":"说法内容","perspective":"说话人"}}，不能直接改人物当前状态，也不能为过校验把 claim/inferred 改成 explicit。
`
	// Runtime rules also reach already customized/admin-managed templates.
	basePrompt := prompt + evidenceRules + formatRules + ledgerMemoryAdmissionRules
	basePrompt += ledgerJSONOutputRules
	nextPrompt := basePrompt
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return NarrativeLedger{}, err
		}
		raw, err := call(attempt, nextPrompt)
		var rejected *service.AIOutputValidationError
		if errors.As(err, &rejected) {
			// The billing layer rejected this raw output before charging. Run
			// the existing reducer below for identical correction diagnostics.
			err = nil
		}
		if err != nil {
			var settlement *service.AISettlementError
			if errors.As(err, &settlement) {
				report(attempt, "LEDGER_COMMIT_FAILED", "", err)
				return NarrativeLedger{}, err
			}
			report(attempt, "MODEL_CALL_FAILED", "", err)
			if ctx.Err() != nil {
				return NarrativeLedger{}, err
			}
			lastErr = err
			if attempt == 1 {
				return NarrativeLedger{}, fmt.Errorf("账本同步重试仍失败：%w", err)
			}
			nextPrompt = basePrompt + "\n\n【上次模型调用失败】\n" + truncateRunes(err.Error(), 800) + "\n请重新分析本章并只返回完整 JSON。"
			continue
		}
		ledger, err := reduceNarrativeLedgerResultWithIDMap(previous, raw, chapter, title, content, shortIDMap)
		if err == nil {
			return ledger, nil
		}
		report(attempt, "LEDGER_VALIDATION_FAILED", raw, err)
		if attempt == 1 {
			return NarrativeLedger{}, fmt.Errorf("账本提取自动纠正后仍未通过校验，正文已保留，可重试记忆同步：%w", err)
		}
		// Feedback is diagnostic text, not story evidence. Re-extract a full
		// batch from the original inputs; do not carry rejected state forward.
		nextPrompt = basePrompt + "\n\n【上次未通过校验的模型输出（不是正文，不是已提交账本）】\n" + truncateRunes(raw, 6000) + "\n\n【上次提取的程序校验反馈（不是正文）】\n" + truncateRunes(err.Error(), 800) + "\n请定位上次输出中对应的变化，对照原始正文和历史记忆修正，返回完整 JSON。字符串内部的英文双引号必须转义为 \\\" 或改用中文弯引号“”，不得遗漏逗号或未闭合括号。如果校验报告 unknown field \"milestone\" 或 \"anchor\"，请改用同一 change 的 text 字符串。说法、推测、梦境必须改为带 fact.perspective 的 fact，不能通过直接改为 explicit 来掩盖未证实信息。保留其他有依据的变化，不能为消除报错而漏记重要信息。只返回 JSON。"
	}
	return NarrativeLedger{}, fmt.Errorf("账本同步重试仍失败：%w", lastErr)
}

const ledgerJSONOutputRules = `
【JSON 传输与短编号规则】
只输出一个完整 JSON 对象，不输出思考过程、说明、Markdown 围栏或注释；字符串内英文双引号须转义为 \"，括号引号完整闭合。
修改或更新已有记录时，直接复用输入索引中的短编号（如 C1、E1、F1、R1、S1）；新增对象省略 id 并提供名称/描述，不要自造 ID。
增量格式下无需重复输出未变化的主角或历史记录；旧完整账本格式若已有主角可省略继承。
`
