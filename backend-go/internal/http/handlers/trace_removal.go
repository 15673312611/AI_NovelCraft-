package handlers

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Normal mode keeps the existing prose API. Strong mode transports stable,
// one-based paragraph IDs; the client validates them before applying prose.
func traceRemovalMode(payload map[string]any) (string, error) {
	mode := strings.TrimSpace(asString(payload["traceMode"]))
	if mode == "" || mode == "normal" {
		return "normal", nil
	}
	if mode != "strong" {
		return "", fmt.Errorf("不支持的消痕模式")
	}
	return mode, nil
}

func buildTraceRemovalPrompt(template, content, mode string) (string, error) {
	if strings.TrimSpace(content) == "" {
		return "", fmt.Errorf("待消痕文本不能为空")
	}
	if mode == "normal" {
		return template + "\n\n【待处理文本】\n" + content, nil
	}
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\r", "\n"), "\n") {
		text := strings.TrimSpace(line)
		if text == "" {
			continue
		}
		encoded, err := json.Marshal(struct {
			ID   int    `json:"id"`
			Text string `json:"text"`
		}{len(lines) + 1, text})
		if err != nil {
			return "", err
		}
		lines = append(lines, string(encoded))
	}
	protocol := `【输出格式】
用户发来的是编号段落，每行形如 {"id":编号,"text":原段落}。请逐条改写，短台词、规则与已自然的短句允许保留，不得合并拆分遗漏。
输出 JSON Lines：每改完一段就输出一行 {"id":编号,"text":改写后的段落}，一行一个对象，按编号顺序，不要外层数组，不要代码块，不要任何解释。text 内部不得换行，对白引号用中文“”，text 内容不要出现半角双引号；JSON 字段名和字符串边界仍须使用合法的半角双引号。
本条规定的是当前响应的传输格式，优先于模板中的纯正文输出和排版要求。只改写下面这些编号段落，上下文资料不属于待改写正文。`
	return template + "\n\n" + protocol + "\n\n【待改写的编号段落】\n" + strings.Join(lines, "\n"), nil
}
