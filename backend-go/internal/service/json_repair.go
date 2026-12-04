package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

type jsonContainerFrame struct {
	kind      byte // '{' or '['
	expectKey bool
}

// RepairJSONSyntax conservatively repairs unambiguous LLM JSON syntax glitches
// (unescaped ASCII double quotes inside string values, literal control chars
// inside strings, and trailing commas). It never fabricates missing braces or
// accepts truncated JSON: a repair is returned only when the result is valid JSON.
func RepairJSONSyntax(raw string) (string, bool) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
	if trimmed == "" || json.Valid([]byte(trimmed)) {
		return trimmed, false
	}

	var out strings.Builder
	out.Grow(len(trimmed) + 32)

	var stack []jsonContainerFrame
	inString := false
	isKey := false
	repaired := false

	for i := 0; i < len(trimmed); {
		b := trimmed[i]
		if inString {
			if b == '\\' {
				if i+1 < len(trimmed) {
					out.WriteByte(b)
					out.WriteByte(trimmed[i+1])
					i += 2
					continue
				}
				out.WriteByte(b)
				i++
				continue
			}
			switch b {
			case '\n':
				out.WriteString(`\n`)
				repaired = true
				i++
				continue
			case '\r':
				out.WriteString(`\r`)
				repaired = true
				i++
				continue
			case '\t':
				out.WriteString(`\t`)
				repaired = true
				i++
				continue
			case '"':
				if canCloseJSONString(trimmed, i+1, stack, isKey) {
					out.WriteByte('"')
					inString = false
					isKey = false
				} else {
					out.WriteString(`\"`)
					repaired = true
				}
				i++
				continue
			}
			out.WriteByte(b)
			i++
			continue
		}

		switch b {
		case '"':
			inString = true
			isKey = len(stack) > 0 && stack[len(stack)-1].kind == '{' && stack[len(stack)-1].expectKey
			out.WriteByte(b)
		case '{':
			stack = append(stack, jsonContainerFrame{kind: '{', expectKey: true})
			out.WriteByte(b)
		case '[':
			stack = append(stack, jsonContainerFrame{kind: '['})
			out.WriteByte(b)
		case ':':
			if len(stack) > 0 && stack[len(stack)-1].kind == '{' {
				stack[len(stack)-1].expectKey = false
			}
			out.WriteByte(b)
		case ',':
			next := skipJSONSpace(trimmed, i+1)
			if next < len(trimmed) && (trimmed[next] == '}' || trimmed[next] == ']') {
				repaired = true
				i++
				continue
			}
			if len(stack) > 0 && stack[len(stack)-1].kind == '{' {
				stack[len(stack)-1].expectKey = true
			}
			out.WriteByte(b)
		case '}':
			if len(stack) > 0 && stack[len(stack)-1].kind == '{' {
				stack = stack[:len(stack)-1]
			}
			out.WriteByte(b)
		case ']':
			if len(stack) > 0 && stack[len(stack)-1].kind == '[' {
				stack = stack[:len(stack)-1]
			}
			out.WriteByte(b)
		default:
			out.WriteByte(b)
		}
		i++
	}

	if !repaired {
		return trimmed, false
	}
	candidate := out.String()
	if !json.Valid([]byte(candidate)) {
		return trimmed, false
	}
	return candidate, true
}

func skipJSONSpace(s string, pos int) int {
	for pos < len(s) {
		switch s[pos] {
		case ' ', '\t', '\r', '\n':
			pos++
		default:
			return pos
		}
	}
	return pos
}

func canCloseJSONString(s string, afterQuote int, stack []jsonContainerFrame, isKey bool) bool {
	next := skipJSONSpace(s, afterQuote)
	if isKey {
		return next < len(s) && s[next] == ':'
	}
	if len(stack) == 0 {
		return next >= len(s)
	}
	top := stack[len(stack)-1]
	if next >= len(s) {
		return true
	}
	switch top.kind {
	case '{':
		if s[next] == '}' {
			return true
		}
		if s[next] == ',' {
			return looksLikeNextObjectMember(s, next+1)
		}
		return false
	case '[':
		if s[next] == ']' {
			return true
		}
		if s[next] == ',' {
			return looksLikeNextArrayElement(s, next+1)
		}
		return false
	default:
		return false
	}
}

func looksLikeNextObjectMember(s string, pos int) bool {
	k := skipJSONSpace(s, pos)
	if k >= len(s) {
		return false
	}
	if s[k] == '}' {
		return true
	}
	if s[k] != '"' {
		return false
	}
	// Scan candidate key string up to its closing quote; keys must be single-line
	// and immediately followed by ':'.
	for i := k + 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '\n', '\r':
			return false
		case '"':
			after := skipJSONSpace(s, i+1)
			return after < len(s) && s[after] == ':'
		}
	}
	return false
}

func looksLikeNextArrayElement(s string, pos int) bool {
	k := skipJSONSpace(s, pos)
	if k >= len(s) {
		return false
	}
	switch s[k] {
	case ']', '"', '{', '[', '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return true
	case 't':
		return strings.HasPrefix(s[k:], "true")
	case 'f':
		return strings.HasPrefix(s[k:], "false")
	case 'n':
		return strings.HasPrefix(s[k:], "null")
	default:
		return false
	}
}

// FormatJSONSyntaxError enriches cryptic Go byte-level JSON errors (such as
// "invalid character 'å' after object key:value pair", caused by UTF-8 lead
// byte 0xE5 following an unescaped ASCII quote) with human- and model-readable
// location context while preserving the original error message.
func FormatJSONSyntaxError(raw string, err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) || strings.Contains(msg, "unexpected EOF") {
		return msg + "（JSON 输出被截断或括号引号未闭合）"
	}
	var syntaxErr *json.SyntaxError
	if !errors.As(err, &syntaxErr) {
		return msg
	}
	snippet := jsonSyntaxSnippet(raw, int(syntaxErr.Offset))
	if hasNonASCIIInvalidChar(msg) {
		if snippet != "" {
			return fmt.Sprintf("%s（中文处语法中断，常见原因是字符串内的英文双引号 \" 未转义为 \\\"，或字段间缺少逗号；出错附近：%s）", msg, snippet)
		}
		return msg + "（中文处语法中断，常见原因是字符串内的英文双引号 \" 未转义为 \\\"，或字段间缺少逗号）"
	}
	if snippet != "" {
		return fmt.Sprintf("%s（出错附近：%s）", msg, snippet)
	}
	return msg
}

func hasNonASCIIInvalidChar(msg string) bool {
	const prefix = "invalid character '"
	idx := strings.Index(msg, prefix)
	if idx < 0 {
		return false
	}
	rest := msg[idx+len(prefix):]
	r, _ := utf8.DecodeRuneInString(rest)
	return r != utf8.RuneError && r >= 0x80
}

func jsonSyntaxSnippet(raw string, offset int) string {
	if raw == "" || offset < 0 {
		return ""
	}
	if offset > len(raw) {
		offset = len(raw)
	}
	// Align byte offset to a valid UTF-8 rune boundary.
	for offset > 0 && offset < len(raw) && !utf8.RuneStart(raw[offset]) {
		offset--
	}
	before := []rune(raw[:offset])
	after := []rune(raw[offset:])
	if len(before) > 24 {
		before = before[len(before)-24:]
	}
	if len(after) > 24 {
		after = after[:24]
	}
	snippet := string(before) + "<<<" + string(after)
	snippet = strings.ReplaceAll(snippet, "\r", "")
	snippet = strings.ReplaceAll(snippet, "\n", `\n`)
	return snippet
}
