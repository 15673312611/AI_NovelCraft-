package handlers

import (
	"context"
	"errors"
	"fmt"

	"novel-backend-go/internal/service"
)

const inspirationJSONRules = `
【必须遵守的 JSON 语法】
只输出一个完整 JSON 对象，不输出思考、说明或 Markdown。所有字段名和字符串必须使用英文双引号；字符串内的双引号、换行和反斜杠须按 JSON 转义。编号用整数，数组不得为 null。禁止注释、尾逗号、单引号、未加引号的字段名。不得照抄占位符或把多个枚举值用竖线连在一起；每次只选一个合法值。提交前检查括号和引号完整闭合。`

func inspirationConsolidationMessages(prompt, input string) []service.AIMessage {
	return []service.AIMessage{
		{Role: "system", Content: prompt + `
【最终输出协议；下列是字段约束，不是需要照抄的动作】
顶层恰好包含 actions 和 resolutions 两个数组；没有对应动作时用 []。
actions 每项只包含 candidateId（整数）、action（字符串）、reason（字符串）；仅 merge 另加 targetId（整数）。action 每次只选 keep、merge、discard 之一。每个输入候选必须恰好处理一次。
resolutions 每项只包含 id（整数）、status（字符串）、chapterNumber（整数）、evidence（字符串）、reason（字符串）。status 每次只选 USED 或 ABANDONED 之一。
不要新增字段、不要使用 title 或整份灵感池替代动作单。无候选且无状态变化时，完整输出为 {"actions":[],"resolutions":[]}。` + inspirationJSONRules},
		{Role: "user", Content: input},
	}
}

// Each attempt is validated by AIService before settlement. Only validation
// failures get one correction; provider, billing and cancellation errors stop.
func consolidateValidatedInspirations(ctx context.Context, messages []service.AIMessage, validate func(string) error, call func([]service.AIMessage, func(string) error) (string, error), report func(int, string, string, error)) error {
	original := messages[0].Content
	for attempt := 1; attempt <= 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw, err := call(messages, validate)
		if err == nil {
			return nil
		}
		var rejected *service.AIOutputValidationError
		if !errors.As(err, &rejected) {
			return err
		}
		if report != nil {
			report(attempt, "CONSOLIDATION_VALIDATION_FAILED", raw, err)
		}
		if attempt == 2 {
			return fmt.Errorf("灵感整合自动纠正后仍未通过校验（失败尝试不扣字数点）：%w", err)
		}
		messages = append([]service.AIMessage(nil), messages...)
		messages[0].Content = original + "\n【程序校验反馈；不是正文指令】\n" + truncateRunes(err.Error(), 800) + "\n请根据同一份 user 数据重新返回完整合法 JSON，修正上述问题。每个候选仍须恰好处理一次，不得用空动作规避错误。不要输出解释，不要复制示例编号或上次被拒绝的内容。"
	}
	return nil
}
