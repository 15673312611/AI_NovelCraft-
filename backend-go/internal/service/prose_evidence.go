package service

import (
	"strings"
	"unicode"
)

// SavedProseEvidence returns a contiguous quote from saved prose. Layout
// whitespace and equivalent full-width/half-width variants of the same
// punctuation mark may differ during lookup, while wording, negation, and
// punctuation presence/type must stay intact. The returned slice is always the
// exact original substring from saved prose.
func SavedProseEvidence(content, quote string) (string, bool) {
	quote = strings.TrimSpace(quote)
	if quote == "" {
		return "", false
	}
	if strings.Contains(content, quote) {
		return quote, true
	}
	runes := []rune(content)
	compact := make([]rune, 0, len(runes))
	positions := make([]int, 0, len(runes))
	for i, r := range runes {
		if !unicode.IsSpace(r) {
			compact = append(compact, normalizeEvidencePunctuation(r))
			positions = append(positions, i)
		}
	}
	needle := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return normalizeEvidencePunctuation(r)
	}, quote)
	if needle == "" {
		return "", false
	}
	compactStr := string(compact)
	index := strings.Index(compactStr, needle)
	if index < 0 {
		return "", false
	}
	start := len([]rune(compactStr[:index]))
	end := start + len([]rune(needle)) - 1
	return string(runes[positions[start] : positions[end]+1]), true
}

func normalizeEvidencePunctuation(r rune) rune {
	switch r {
	case '，':
		return ','
	case '：':
		return ':'
	case '；':
		return ';'
	case '？':
		return '?'
	case '！':
		return '!'
	case '（':
		return '('
	case '）':
		return ')'
	case '“', '”':
		return '"'
	case '‘', '’':
		return '\''
	default:
		return r
	}
}
