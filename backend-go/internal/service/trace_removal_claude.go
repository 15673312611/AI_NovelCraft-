package service

import (
	"bufio"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Model diagnostics remain internal; the browser still receives id/text.
type traceClaudeRewrite struct {
	I    int               `json:"i"`
	Src  string            `json:"src"`
	Kind []json.RawMessage `json:"kind"`
	Keep []string          `json:"keep"`
	Out  string            `json:"out"`
}

type traceClaudeReview struct {
	I    int      `json:"i"`
	Type []string `json:"type"`
	Cut  []string `json:"cut"`
	Out  string   `json:"out"`
	None bool     `json:"none,omitempty"`
}

func traceJSONLines(raw string) ([]string, error) {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
	fence := strings.Repeat(string(rune(96)), 3)
	if strings.HasPrefix(raw, fence) {
		first := strings.Index(raw, "\n")
		if first < 0 || !strings.HasSuffix(raw, fence) {
			return nil, fmt.Errorf("JSONL 代码块不完整")
		}
		raw = strings.TrimSpace(raw[first+1 : len(raw)-len(fence)])
	}
	scanner := bufio.NewScanner(strings.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), 2*1024*1024)
	var lines []string
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" {
			lines = append(lines, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("模型未返回 JSONL")
	}
	return lines, nil
}

func ParseTraceClaudeBatch(raw string, source []TraceParagraph) ([]TraceParagraph, error) {
	lines, err := traceJSONLines(raw)
	if err != nil {
		return nil, err
	}
	if len(lines) != len(source) {
		return nil, fmt.Errorf("本批应返回 %d 行，实际 %d 行", len(source), len(lines))
	}
	expected := make(map[int]TraceParagraph, len(source))
	for _, row := range source {
		expected[row.ID] = row
	}
	seen := make(map[int]bool, len(source))
	rows := make([]TraceParagraph, 0, len(source))
	for _, line := range lines {
		var row traceClaudeRewrite
		if err := decodeTraceJSON(line, &row); err != nil {
			return nil, err
		}
		original, ok := expected[row.I]
		if !ok || seen[row.I] {
			return nil, fmt.Errorf("改写行号不属于本批或重复: %d", row.I)
		}
		if row.Src != original.Text {
			return nil, fmt.Errorf("第 %d 行 src 与原文不一致", row.I)
		}
		if !traceSingleLine(row.Out) {
			return nil, fmt.Errorf("第 %d 行 out 为空或包含换行", row.I)
		}
		if len(row.Kind) == 0 || row.Keep == nil {
			return nil, fmt.Errorf("第 %d 行缺少 kind 或 keep 字段", row.I)
		}
		for _, value := range row.Kind {
			kind := strings.Trim(string(value), "\"")
			n, err := strconv.Atoi(kind)
			if err != nil || n < 1 || n > 7 {
				return nil, fmt.Errorf("第 %d 行句型编号无效", row.I)
			}
		}
		for _, word := range row.Keep {
			if strings.TrimSpace(word) == "" || !strings.Contains(row.Src, word) || !strings.Contains(row.Out, word) {
				return nil, fmt.Errorf("第 %d 行保护词没有保留或不是本行原词: %s", row.I, word)
			}
		}
		seen[row.I] = true
		rows = append(rows, TraceParagraph{ID: row.I, Text: strings.TrimSpace(row.Out)})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	for i, row := range rows {
		if row.ID != source[i].ID {
			return nil, fmt.Errorf("本批返回行号不完整")
		}
	}
	return rows, nil
}

// Convert sparse i/out JSONL into the existing atomic patch format.
// Optional type/cut diagnostics from older customized prompts remain supported.
// before is taken from the immutable draft to prevent copy/version mismatches.
func TraceClaudeReviewPatches(raw string, draft []TraceParagraph) (string, error) {
	lines, err := traceJSONLines(raw)
	if err != nil {
		return "", err
	}
	seen := make(map[int]bool)
	patches := make([]TracePatch, 0, len(lines))
	for _, line := range lines {
		if repaired, ok := RepairJSONSyntax(line); ok {
			line = repaired
		}
		if errMsg, isErrObj := traceErrorObjectMessage(line); isErrObj {
			return "", fmt.Errorf("上游或模型返回了错误对象: %s", errMsg)
		}
		var row traceClaudeReview
		if err := decodeTraceJSON(line, &row); err != nil {
			return "", err
		}
		if row.None {
			var fields map[string]json.RawMessage
			_ = json.Unmarshal([]byte(line), &fields)
			if len(lines) != 1 || len(fields) != 1 {
				return "", fmt.Errorf("none 不能与修改行混用")
			}
			return "{\"patches\":[]}", nil
		}
		if row.I < 1 || row.I > len(draft) || draft[row.I-1].ID != row.I || seen[row.I] {
			return "", fmt.Errorf("精修行号无效或重复: %d", row.I)
		}
		if !traceSingleLine(row.Out) {
			return "", fmt.Errorf("第 %d 行精修正文为空或包含换行", row.I)
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal([]byte(line), &fields)
		_, hasType := fields["type"]
		_, hasCut := fields["cut"]
		if (hasType || hasCut) && (len(row.Type) == 0 || row.Cut == nil) {
			return "", fmt.Errorf("第 %d 行旧版精修诊断缺少有效 type/cut", row.I)
		}
		for _, kind := range row.Type {
			if len(kind) != 1 || !strings.Contains("ABCDEFGH", kind) {
				return "", fmt.Errorf("第 %d 行精修类别无效", row.I)
			}
		}
		seen[row.I] = true
		patches = append(patches, TracePatch{ID: row.I, Before: draft[row.I-1].Text, After: strings.TrimSpace(row.Out)})
	}
	encoded, err := json.Marshal(struct {
		Patches []TracePatch `json:"patches"`
	}{patches})
	if err != nil {
		return "", err
	}
	normalized := string(encoded)
	if _, _, err := ApplyTraceReview(normalized, draft); err != nil {
		return "", err
	}
	return normalized, nil
}

func traceErrorObjectMessage(line string) (string, bool) {
	var fields map[string]any
	if err := json.Unmarshal([]byte(line), &fields); err != nil {
		return "", false
	}
	errVal, hasErr := fields["error"]
	if !hasErr || errVal == nil {
		return "", false
	}
	if _, hasI := fields["i"]; hasI {
		return "", false
	}
	if _, hasOut := fields["out"]; hasOut {
		return "", false
	}
	if _, hasNone := fields["none"]; hasNone {
		return "", false
	}
	return truncateString(fmt.Sprintf("%v", errVal), 300), true
}
