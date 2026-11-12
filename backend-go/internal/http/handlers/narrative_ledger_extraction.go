package handlers

import (
	"context"
	"fmt"
)

// A malformed extraction is not a failed prose generation. Give the model
// one bounded correction attempt against the same immutable chapter and
// previous checkpoint. Never accept a batch with invalid fields or operations.
func extractValidatedNarrativeLedger(ctx context.Context, previous NarrativeLedger, chapter int, title, content, prompt string, call func(attempt int, prompt string) (string, error), diagnostics ...func(int, string, string, error)) (NarrativeLedger, error) {
	report := func(attempt int, code, raw string, err error) {
		for _, diagnostic := range diagnostics {
			diagnostic(attempt+1, code, raw, err)
		}
	}
	const evidenceRules = "\n\n【账本依据摘录规则；优先于模板中逐字引用的格式要求】根据历史账本和本章正文提取实际发生的变化，不推测未来。change.evidence 是可选的辅助摘录，不是更新条件；尽量简短、忠实保留主语、动作和否定，可以用省略号摘录多处相关内容，不必为逐字连续匹配重抄大段正文。程序不会因摘录与正文的标点、措辞或省略差异拒绝更新。没有摘录时省略 evidence 或填空字符串，不得编造依据，也不要因无法提供连续引句而丢弃有正文依据的变化。fact 的摘录同样放在 change.evidence。来源章号和正文版本由程序记录。"
	// Apply even to customized templates already stored in the admin database.
	const formatRules = `
【程序字段契约；格式示例不是本章事实】
当模板使用增量 changes 格式时，顶层字段为 schemaVersion、chapterSummary、changes，可选 entities、endScenes，schemaVersion 必须为2。旧版自定义完整账本模板仍可返回原有结构，新增字段允许省略。以下 change 字段契约只适用于增量格式。
每个 change 的必填公共字段是 type、scene、certainty，可选 evidence（辅助摘录）、action。
perspective 是 fact 对象的字段，表示谁的说法、推测、回忆或梦境；请放在 fact.perspective，不要放在 change 外层。certainty 为 claim/inferred 或 scene 为 DREAM/FLASHBACK 时必须提供。
格式示例：{"type":"fact","scene":"PRESENT","certainty":"claim","fact":{"entity":"玉佩","kind":"持有者","value":"敌人","perspective":"说话人姓名"}}。此例仅说明位置，不是本章事实。
载荷对应关系：character -> character 对象；protagonist -> protagonist 对象；fact -> fact 对象；crisis -> crisis 对象；seed -> seed 对象；anchor 或 milestone -> text 字符串。每项恰好一个载荷。
只有 fact 可以使用 certainty:claim/inferred 或 scene:DREAM。character、protagonist、crisis、seed、anchor、milestone 必须为 certainty:explicit；人物说的或推测的事情不能直接写入人物生死、位置、认知等当前状态。
例如：正文是“老汉说秦家妹子被抓了”，应输出 {"type":"fact","scene":"PRESENT","certainty":"claim","fact":{"entity":"秦家妹子","kind":"遭遇","value":"被抓","perspective":"老汉"}}，不能输出 certainty:claim 的 character。只有正文另行确认该事件真实发生时才更新人物当前状态；不要仅为通过校验把 claim/inferred 改成 explicit。
注意 milestone 和 anchor 是 type 的取值，不是 JSON 字段名。不要生成 "milestone":{...}、"anchor":{...}，也不要在顶层写 milestone/anchor。
正确的里程碑格式：{"type":"milestone","scene":"PRESENT","certainty":"explicit","text":"第N章：此处替换为已经发生的结果"}，可选 evidence 辅助摘录。
正确的锚点格式：{"type":"anchor","scene":"PRESENT","certainty":"explicit","text":"第N章：此处替换为已经落定的重大事实"}，可选 evidence 辅助摘录。
如果校验报告 unknown field "milestone" 或 "anchor"，请把对应内容改为同一 change 的 text 字符串，同时保留真实 evidence、scene 和 certainty。不要为消除格式错误而删除有依据的重要变化。
`
	// Runtime rules also reach already customized/admin-managed templates.
	basePrompt := prompt + evidenceRules + formatRules + ledgerMemoryAdmissionRules
	nextPrompt := basePrompt
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return NarrativeLedger{}, err
		}
		raw, err := call(attempt, nextPrompt)
		if err != nil {
			report(attempt, "MODEL_CALL_FAILED", "", err)
			lastErr = err
			if attempt == 1 {
				return NarrativeLedger{}, fmt.Errorf("账本同步重试仍失败：%w", err)
			}
			nextPrompt = basePrompt + "\n\n【上次模型调用失败】\n" + truncateRunes(err.Error(), 800) + "\n请重新分析本章并只返回完整 JSON。"
			continue
		}
		ledger, err := reduceNarrativeLedgerResult(previous, raw, chapter, title, content)
		if err == nil {
			return ledger, nil
		}
		report(attempt, "LEDGER_VALIDATION_FAILED", raw, err)
		if attempt == 1 {
			return NarrativeLedger{}, fmt.Errorf("账本提取自动纠正后仍未通过校验，正文已保留，可重试记忆同步：%w", err)
		}
		// Feedback is diagnostic text, not story evidence. Re-extract a full
		// batch from the original inputs; do not carry rejected state forward.
		nextPrompt = basePrompt + "\n\n【上次未通过校验的模型输出（不是正文，不是已提交账本）】\n" + raw + "\n\n【上次提取的程序校验反馈（不是正文）】\n" + truncateRunes(err.Error(), 800) + "\n请定位上次输出中对应的变化，对照原始正文和历史记忆修正，返回完整 JSON。说法、推测、梦境必须改为带 fact.perspective 的 fact，不能通过直接改为 explicit 来掩盖未证实信息。保留其他有依据的变化，不能为消除报错而漏记重要信息。只返回 JSON。"
	}
	return NarrativeLedger{}, fmt.Errorf("账本同步重试仍失败：%w", lastErr)
}
