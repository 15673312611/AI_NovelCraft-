package handlers

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func (h *CompatHandler) novelFolderTable() string {
	if h.services.Schema.TableExists("novel_folder") {
		return "novel_folder"
	}
	if h.services.Schema.TableExists("novel_folders") {
		return "novel_folders"
	}
	return ""
}

func stringListFromArgs(args map[string]any, keys ...string) []string {
	values := make([]string, 0)
	seen := map[string]bool{}
	for _, key := range keys {
		appendStringsFromAny(args[key], &values, seen)
	}
	return values
}

func appendStringsFromAny(value any, out *[]string, seen map[string]bool) {
	switch typed := value.(type) {
	case nil:
		return
	case []string:
		for _, item := range typed {
			appendUniqueString(strings.TrimSpace(item), out, seen)
		}
	case []any:
		for _, item := range typed {
			appendStringsFromAny(item, out, seen)
		}
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return
		}
		var parsed []any
		if strings.HasPrefix(text, "[") && json.Unmarshal([]byte(text), &parsed) == nil {
			appendStringsFromAny(parsed, out, seen)
			return
		}
		for _, part := range strings.FieldsFunc(text, func(r rune) bool {
			return r == ',' || r == '，' || r == '\n' || r == ';' || r == '；'
		}) {
			appendUniqueString(strings.TrimSpace(part), out, seen)
		}
	default:
		appendUniqueString(strings.TrimSpace(asString(typed)), out, seen)
	}
}

func appendUniqueString(value string, out *[]string, seen map[string]bool) {
	if value == "" || seen[value] {
		return
	}
	seen[value] = true
	*out = append(*out, value)
}

func intListFromAny(value any) []int {
	result := make([]int, 0)
	switch typed := value.(type) {
	case nil:
		return result
	case []int:
		return typed
	case []int64:
		for _, item := range typed {
			result = append(result, int(item))
		}
	case []float64:
		for _, item := range typed {
			result = append(result, int(item))
		}
	case []any:
		for _, item := range typed {
			result = append(result, intListFromAny(item)...)
		}
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return result
		}
		var parsed []any
		if strings.HasPrefix(text, "[") && json.Unmarshal([]byte(text), &parsed) == nil {
			return intListFromAny(parsed)
		}
		for _, part := range strings.FieldsFunc(text, func(r rune) bool {
			return r == ',' || r == '，' || r == '\n' || r == ';' || r == '；'
		}) {
			if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
				result = append(result, n)
			}
		}
	default:
		if n := pickCompatInt(typed, 0); n > 0 {
			result = append(result, n)
		}
	}
	return uniquePositiveInts(result)
}

func uniquePositiveInts(values []int) []int {
	result := make([]int, 0, len(values))
	seen := map[int]bool{}
	for _, value := range values {
		if value <= 0 || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Ints(result)
	return result
}

func textSnippet(text, query string, contextChars int) string {
	text = strings.TrimSpace(text)
	query = strings.TrimSpace(query)
	if text == "" {
		return ""
	}
	runes := []rune(text)
	if query == "" {
		if len(runes) <= contextChars*2 {
			return text
		}
		return string(runes[:contextChars*2]) + "..."
	}
	// strings.ToLower can change byte offsets when case folding changes byte
	// length; locate the match on the original text with a case-insensitive
	// regex so the slice indices are valid for the original string.
	match := regexp.MustCompile("(?i)" + regexp.QuoteMeta(query)).FindStringIndex(text)
	if match == nil {
		if len(runes) <= contextChars*2 {
			return text
		}
		return string(runes[:contextChars*2]) + "..."
	}
	prefixRunes := []rune(text[:match[0]])
	queryRunes := []rune(text[match[0]:match[1]])
	start := len(prefixRunes) - contextChars
	if start < 0 {
		start = 0
	}
	end := len(prefixRunes) + len(queryRunes) + contextChars
	if end > len(runes) {
		end = len(runes)
	}
	snippet := string(runes[start:end])
	if start > 0 {
		snippet = "..." + snippet
	}
	if end < len(runes) {
		snippet += "..."
	}
	return snippet
}

func containsFold(text, query string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(query))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (h *CompatHandler) agentRunUserColumn() string {
	if h.services.Schema.ColumnExists("agent_runs", "initiated_by_user_id") {
		return "initiated_by_user_id"
	}
	if h.services.Schema.ColumnExists("agent_runs", "created_by") {
		return "created_by"
	}
	return "initiated_by_user_id"
}

func (h *CompatHandler) ownsAgentRun(run map[string]any, userID int64) bool {
	ownerID := pickCompatInt64(run["initiatedByUserId"], 0)
	// An unset owner cannot be verified; treat it as not owned rather than
	// allowing access for everyone. Runs created through this backend always
	// record the initiating user.
	return ownerID != 0 && ownerID == userID
}

func (h *CompatHandler) buildAgentRunPlan(title string, payload map[string]any) map[string]any {
	selectedSkills := make([]string, 0)
	ids := parseIDArray(payload["selectedSkillIds"])
	if len(ids) > 0 && h.services.Schema.TableExists("agent_skills") {
		idValues := make([]int64, 0, len(ids))
		for _, value := range ids {
			if id := pickCompatInt64(value, 0); id > 0 {
				idValues = append(idValues, id)
			}
		}
		if len(idValues) > 0 {
			rows := make([]map[string]any, 0)
			_ = h.services.DB.Table("agent_skills").Select("name").Where("id IN ?", idValues).Scan(&rows).Error
			for _, row := range rows {
				if name := strings.TrimSpace(asString(row["name"])); name != "" {
					selectedSkills = append(selectedSkills, name)
				}
			}
		}
	}
	plan := map[string]any{
		"goal":           valueOr(title, "小说写作助手对话"),
		"intent":         "model_decides",
		"selectedSkills": selectedSkills,
		"availableTools": []string{
			"inspect_workspace",
			"read_current_target",
			"read_linked_documents",
			"search_workspace",
			"read_graph_snapshot",
			"derive_outline",
			"generate_chapter",
			"review_report",
			"write_workspace_artifact",
		},
		"principles": []string{
			"普通聊天直接回复",
			"只有缺少小说上下文或需要项目数据时才调用工具",
			"工具由模型逐步选择，不预设固定流程",
			"不假装读过未调用工具的数据",
			"角色/情感线/片段问题先定位章节，再读取证据片段，最后按章节顺序综合",
			"写作和审稿任务优先读取小说创作规则",
			"章节正文生成、续写、重写必须走专业章节生成链路，不由Agent聊天模型直接自由创作",
			"覆盖正文、批量修改大纲、删除资料等高风险操作必须先请求确认",
		},
	}
	if linked := parseIDArray(payload["linkedDocumentIds"]); len(linked) > 0 {
		plan["linkedDocumentIds"] = linked
	}
	return plan
}

func buildAgentRunTitle(userRequest string) string {
	request := strings.TrimSpace(userRequest)
	if request == "" {
		return "Agent 写作任务"
	}
	runes := []rune(request)
	if len(runes) > 40 {
		return string(runes[:40])
	}
	return request
}

func buildAgentRunContextSummary(payload map[string]any) string {
	parts := make([]string, 0, 4)
	if pickCompatInt64(payload["chapterId"], 0) > 0 {
		parts = append(parts, "当前目标为章节内容")
	}
	if pickCompatInt64(payload["documentId"], 0) > 0 {
		parts = append(parts, "当前目标为工作区文档")
	}
	if len(parseIDArray(payload["selectedSkillIds"])) > 0 {
		parts = append(parts, "已附带用户选择的 skills")
	}
	if linked := parseIDArray(payload["linkedDocumentIds"]); len(linked) > 0 {
		parts = append(parts, fmt.Sprintf("已关联 %d 个文档", len(linked)))
	}
	return strings.Join(parts, "；")
}

func agentRunSkillIDString(value any) string {
	ids := parseIDArray(value)
	if len(ids) == 0 {
		return ""
	}
	parts := make([]string, 0, len(ids))
	for _, item := range ids {
		id := pickCompatInt64(item, 0)
		if id > 0 {
			parts = append(parts, strconv.FormatInt(id, 10))
		}
	}
	return strings.Join(parts, ",")
}

func (h *CompatHandler) promptTimeColumn(kind string) string {
	return h.promptTimeColumnName(kind)
}

func (h *CompatHandler) columnExpr(table, column, fallback, alias string) string {
	if h.services.Schema.ColumnExists(table, column) {
		return fmt.Sprintf("COALESCE(%s, %s) AS %s", column, fallback, alias)
	}
	return fmt.Sprintf("%s AS %s", fallback, alias)
}

func (h *CompatHandler) aiModelDisplayNameExpr() string {
	if h.services.Schema.ColumnExists("ai_model", "display_name") {
		if h.services.Schema.ColumnExists("ai_model", "model_id") {
			return "COALESCE(display_name, model_id, '') AS displayName"
		}
		return "COALESCE(display_name, '') AS displayName"
	}
	if h.services.Schema.ColumnExists("ai_model", "model_id") {
		return "COALESCE(model_id, '') AS displayName"
	}
	return "'' AS displayName"
}

func (h *CompatHandler) promptContentExpr() string {
	if h.services.Schema.ColumnExists("prompt_templates", "content") {
		return "COALESCE(content, '') AS content"
	}
	if h.services.Schema.ColumnExists("prompt_templates", "template_content") {
		return "COALESCE(template_content, '') AS content"
	}
	return "'' AS content"
}

func (h *CompatHandler) promptFavoriteTableUsable() bool {
	return h.services.Schema.TableExists("prompt_template_favorites") &&
		h.services.Schema.ColumnExists("prompt_template_favorites", "template_id") &&
		h.services.Schema.ColumnExists("prompt_template_favorites", "user_id")
}

func (h *CompatHandler) promptTimeColumnName(kind string) string {
	preferred := kind + "_time"
	if h.services.Schema.ColumnExists("prompt_templates", preferred) {
		return preferred
	}
	fallback := kind + "_at"
	if h.services.Schema.ColumnExists("prompt_templates", fallback) {
		return fallback
	}
	return "NULL"
}

func (h *CompatHandler) promptFavoriteTimeColumnName() string {
	if h.services.Schema.ColumnExists("prompt_template_favorites", "created_time") {
		return "created_time"
	}
	return "created_at"
}

func (h *CompatHandler) novelDocumentTable() string {
	if h.services.Schema.TableExists("novel_document") {
		return "novel_document"
	}
	if h.services.Schema.TableExists("novel_documents") {
		return "novel_documents"
	}
	return ""
}
