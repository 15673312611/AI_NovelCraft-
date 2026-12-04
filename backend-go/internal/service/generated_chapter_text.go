package service

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var generatedChapterHeading = regexp.MustCompile(`^第[[:space:]　]*(?:[0-9]+|[零〇一二两三四五六七八九十百千万]+)[[:space:]　]*章(?:[[:space:]　]*[：:·—-][[:space:]　]*|[[:space:]　]+)(.+)$`)
var generatedInlineBody = regexp.MustCompile(`[[:space:]　]{2,}|[[:space:]　]+[“‘「『"']`)

// Split a leading generated heading before persistence. Refreshing the editor
// must never perform this transformation after memory has been committed.
func SplitGeneratedChapterHeading(content string) (string, string) {
	normalized := strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\r", "\n")
	normalized = strings.TrimLeft(normalized, " \t\n\u3000\ufeff")
	line, rest, _ := strings.Cut(normalized, "\n")
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "#") {
		line = strings.TrimSpace(strings.TrimLeft(line, "#"))
	}
	line = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "**"), "**"))
	match := generatedChapterHeading.FindStringSubmatch(line)
	if match == nil {
		return "", content
	}
	title := strings.TrimSpace(match[1])
	if boundary := generatedInlineBody.FindStringIndex(title); boundary != nil {
		inlineBody := strings.TrimSpace(title[boundary[0]:])
		title = strings.TrimSpace(title[:boundary[0]])
		rest = inlineBody + "\n" + rest
	}
	if title == "" || utf8.RuneCountInString(title) > 40 {
		return "", content
	}
	return title, strings.TrimLeft(rest, " \t\n\u3000")
}
