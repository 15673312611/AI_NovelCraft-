package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/http/response"
	"novel-backend-go/internal/service"
)

// FoundationHandler owns legacy foundation assets and the active character
// archive flow. New novels use the confirmed full outline as their planning
// source; character archives remain available to volume and chapter planning.
type FoundationHandler struct {
	services *service.Services
}

func NewFoundationHandler(services *service.Services) *FoundationHandler {
	return &FoundationHandler{services: services}
}

func foundationNovelID(c *gin.Context) int64 {
	value, _ := strconv.ParseInt(c.Param("novelId"), 10, 64)
	return value
}

func (h *FoundationHandler) Get(c *gin.Context) {
	novelID := foundationNovelID(c)
	if novelID <= 0 {
		response.Error(c, http.StatusBadRequest, "小说ID无效")
		return
	}
	if _, err := h.novelRow(novelID); err != nil {
		response.Error(c, http.StatusNotFound, err.Error())
		return
	}
	if err := h.ensureFoundation(novelID); err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	payload, err := h.foundationPayloadStrict(novelID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, payload)
}

func (h *FoundationHandler) UpdateAsset(c *gin.Context) {
	novelID := foundationNovelID(c)
	asset := strings.ToLower(strings.TrimSpace(c.Param("asset")))
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	content := strings.TrimSpace(firstPayloadText(payload, "content", "worldContent", "satisfactionContent", "highlightsContent"))
	if novelID <= 0 || content == "" {
		response.Error(c, http.StatusBadRequest, "小说ID和内容不能为空")
		return
	}
	if _, err := h.novelRow(novelID); err != nil {
		response.Error(c, http.StatusNotFound, err.Error())
		return
	}
	var err error
	switch asset {
	case "world":
		err = h.saveFoundationText(novelID, "world_content", "world_status", content)
	case "satisfaction":
		err = h.saveFoundationText(novelID, "satisfaction_content", "satisfaction_status", content)
	case "highlights":
		err = h.saveStoryHighlights(novelID, content)
	default:
		response.Error(c, http.StatusBadRequest, "不支持的设定资产")
		return
	}
	if err := h.ensureFoundation(novelID); err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	result, err := h.foundationPayloadStrict(novelID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *FoundationHandler) UpdateCharacter(c *gin.Context) {
	novelID := foundationNovelID(c)
	profileID, _ := strconv.ParseInt(c.Param("profileId"), 10, 64)
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	profile := payloadMap(payload["profile"])
	if len(profile) == 0 {
		profile = payload
	}
	name := strings.TrimSpace(firstPayloadText(profile, "character_name", "characterName", "name", "姓名", "角色名"))
	if novelID <= 0 || profileID <= 0 || name == "" {
		response.Error(c, http.StatusBadRequest, "角色资料不完整")
		return
	}
	summary := strings.TrimSpace(firstPayloadText(profile, "summary", "摘要"))
	description := strings.TrimSpace(firstPayloadText(profile, "description", "描述"))
	updates := map[string]any{"character_name": name, "profile_json": description, "current_state": summary, "updated_at": time.Now()}
	if h.services.Schema.ColumnExists("novel_character_archives", "name") {
		updates["name"] = name
	}
	if h.services.Schema.ColumnExists("novel_character_archives", "summary") {
		updates["summary"] = summary
	}
	if h.services.Schema.ColumnExists("novel_character_archives", "description") {
		updates["description"] = description
	}
	result := h.services.DB.Table("novel_character_archives").Where("id = ? AND novel_id = ?", profileID, novelID).Updates(updates)
	if result.Error != nil {
		response.Error(c, http.StatusInternalServerError, result.Error.Error())
		return
	}
	if result.RowsAffected == 0 {
		response.Error(c, http.StatusNotFound, "角色档案不存在")
		return
	}
	c.JSON(http.StatusOK, h.characterPayload(novelID))
}

func (h *FoundationHandler) GenerateStream(c *gin.Context) {
	setSSEHeaders(c)
	novelID := foundationNovelID(c)
	asset := strings.ToLower(strings.TrimSpace(c.Param("asset")))
	var payload map[string]any
	_ = c.ShouldBindJSON(&payload)
	novel, err := h.novelRow(novelID)
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	if err := h.ensureFoundation(novelID); err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}

	messages, err := h.foundationMessages(asset, novel, payload)
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	var generated strings.Builder
	_, err = h.services.AI.StreamMessagesWithConfig(c.Request.Context(), middleware.CurrentUserID(c), messages, requestedModelDeep(payload), aiRequestConfig(payload), generationMaxTokens(payload), optionalFloat(payload["temperature"]), "novel_foundation_"+asset, func(chunk string) error {
		generated.WriteString(chunk)
		writeSSERaw(c, "chunk", chunk)
		c.Writer.Flush()
		return nil
	})
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}

	content := strings.TrimSpace(generated.String())
	switch asset {
	case "world":
		err = h.saveFoundationText(novelID, "world_content", "world_status", content)
	case "satisfaction":
		err = h.saveFoundationText(novelID, "satisfaction_content", "satisfaction_status", content)
	case "highlights":
		err = h.saveStoryHighlights(novelID, content)
	case "characters":
		err = h.saveCharacterArchives(novelID, content)
		if err == nil {
			err = h.saveCharactersContent(novelID, content)
		}
	default:
		err = fmt.Errorf("不支持的设定资产")
	}
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	payloadResult, err := h.foundationPayloadStrict(novelID)
	if err != nil {
		writeSSERaw(c, "error", err.Error())
		c.Writer.Flush()
		return
	}
	writeSSE(c, "result", payloadResult)
	writeSSERaw(c, "done", "completed")
	c.Writer.Flush()
}

func (h *FoundationHandler) foundationMessages(asset string, novel, payload map[string]any) ([]service.AIMessage, error) {
	switch asset {
	case "highlights":
		return h.storyHighlightsMessages(novel, payload)
	case "characters":
		return h.characterArchiveMessages(novel, payload)
	default:
		prompt, err := h.foundationPrompt(asset, novel, payload)
		if err != nil {
			return nil, err
		}
		return []service.AIMessage{{Role: "user", Content: prompt}}, nil
	}
}

func (h *FoundationHandler) storyHighlightsMessages(novel, payload map[string]any) ([]service.AIMessage, error) {
	novelID := pickCompatInt64(novel["id"], 0)
	fullOutline := strings.TrimSpace(fullOutlineContext(h.services.DB, novelID))
	if fullOutline == "" {
		return nil, fmt.Errorf("请先生成并确认全书大纲")
	}
	foundation := h.foundationPayload(novelID)
	foundationRow := payloadMap(foundation["foundation"])
	currentHighlights := strings.TrimSpace(firstPayloadText(foundationRow, "highlightsContent"))
	requirement := strings.TrimSpace(firstPayloadText(payload, "userRequirement", "requirement"))
	refine := isRefineRegeneration(payload)
	if refine {
		if requirement == "" {
			return nil, fmt.Errorf("基于当前看点调整时必须填写调整要求")
		}
		if currentHighlights == "" {
			return nil, fmt.Errorf("没有可供调整的当前看点预测")
		}
	}

	// The prompt template is message 1. Story data is always sent separately as
	// message 2, so no template placeholders leak into the model request.
	template := h.selectedPromptTemplate(pickCompatInt64(payload["promptTemplateId"], 0), "foundation.story_highlights.v1")
	template = strings.TrimSpace(stripStoryHighlightsTemplateInput(renderPromptTemplate(template, map[string]any{})))
	if template == "" {
		return nil, fmt.Errorf("缺少数据库提示词模板: foundation.story_highlights.v1")
	}

	context := fmt.Sprintf(`【作品名】：%s
【题材/频道】：%s
【小说简介】：%s

【已确认的全书大纲】
%s

【当前看点预测】
%s

【目标读者额外偏好/本次补充要求】
%s`,
		firstPayloadText(novel, "title"),
		firstPayloadText(novel, "genre"),
		firstPayloadText(novel, "description"),
		fullOutline,
		firstNonBlankString(currentHighlights, "暂无"),
		firstNonBlankString(requirement, "暂无"),
	)
	if refine {
		context += "\n\n本次为基于当前看点调整：保留未被要求修改的核心内容，只按补充要求输出完整的新看点预测。"
	}
	return []service.AIMessage{
		{Role: "system", Content: template},
		{Role: "user", Content: context},
	}, nil
}

func (h *FoundationHandler) characterArchiveMessages(novel, payload map[string]any) ([]service.AIMessage, error) {
	novelID := pickCompatInt64(novel["id"], 0)
	fullOutline := strings.TrimSpace(fullOutlineContext(h.services.DB, novelID))
	if fullOutline == "" {
		return nil, fmt.Errorf("请先生成并确认全书大纲")
	}
	foundation := h.foundationPayload(novelID)
	foundationRow := payloadMap(foundation["foundation"])
	highlights := strings.TrimSpace(firstPayloadText(foundationRow, "highlightsContent"))
	if highlights == "" {
		return nil, fmt.Errorf("请先生成看点预测")
	}
	currentCharacters := strings.TrimSpace(firstPayloadText(foundationRow, "charactersContent"))
	requirement := strings.TrimSpace(firstPayloadText(payload, "userRequirement", "requirement"))
	refine := isRefineRegeneration(payload)
	if refine {
		if requirement == "" {
			return nil, fmt.Errorf("基于当前角色调整时必须填写调整要求")
		}
		if currentCharacters == "" {
			return nil, fmt.Errorf("没有可供调整的当前角色档案")
		}
	}

	// Message 1 contains only the role-generation instructions. All novel data is
	// supplied as message 2, so prompt-template placeholders never reach the AI.
	template := h.selectedPromptTemplate(pickCompatInt64(payload["promptTemplateId"], 0), "foundation.characters.v1")
	template = strings.TrimSpace(renderPromptTemplate(template, map[string]any{}))
	if template == "" {
		return nil, fmt.Errorf("缺少数据库提示词模板: foundation.characters.v1")
	}

	context := fmt.Sprintf(`【作品名】：%s
【题材】：%s
【小说简介】：%s

【已确认的全书大纲】
%s

【看点预测】
%s

【当前角色档案】
%s

【本次补充要求】
%s`,
		firstPayloadText(novel, "title"),
		firstPayloadText(novel, "genre"),
		firstPayloadText(novel, "description"),
		fullOutline,
		highlights,
		firstNonBlankString(currentCharacters, "暂无"),
		firstNonBlankString(requirement, "暂无"),
	)
	if refine {
		context += "\n\n本次为基于当前角色档案调整：保留未被要求修改的核心设定，只按补充要求输出完整的新角色档案。"
	}
	return []service.AIMessage{
		{Role: "system", Content: template},
		{Role: "user", Content: context},
	}, nil
}

func stripStoryHighlightsTemplateInput(template string) string {
	markers := []string{"# 七、本次实际输入", "# 七. 本次实际输入", "# 七、本次输入"}
	for _, marker := range markers {
		if index := strings.Index(template, marker); index >= 0 {
			return strings.TrimSpace(template[:index])
		}
	}
	return template
}

func (h *FoundationHandler) novelRow(novelID int64) (map[string]any, error) {
	if novelID <= 0 {
		return nil, fmt.Errorf("小说ID无效")
	}
	novel := map[string]any{}
	_ = h.services.DB.Raw(`
		SELECT id, COALESCE(title, '') AS title, COALESCE(description, '') AS description,
		       COALESCE(genre, '') AS genre
		FROM novels WHERE id = ? LIMIT 1
	`, novelID).Scan(&novel).Error
	if len(novel) == 0 {
		return nil, fmt.Errorf("小说不存在")
	}
	return novel, nil
}

func (h *FoundationHandler) ensureFoundation(novelID int64) error {
	if !h.services.Schema.TableExists("novel_foundations") {
		return fmt.Errorf("设定资产表未初始化，请先执行 20260715_create_novel_foundation_assets.sql")
	}
	if !h.services.Schema.ColumnExists("novel_foundations", "characters_content") {
		if err := h.services.DB.Exec("ALTER TABLE novel_foundations ADD COLUMN characters_content LONGTEXT NULL AFTER satisfaction_status").Error; err != nil {
			return err
		}
		h.services.Schema.MarkColumnExists("novel_foundations", "characters_content")
	}
	return h.services.DB.Exec(`
		INSERT INTO novel_foundations (novel_id, world_status, satisfaction_status, created_at, updated_at)
		VALUES (?, 'EMPTY', 'EMPTY', NOW(), NOW())
		ON DUPLICATE KEY UPDATE updated_at = updated_at
	`, novelID).Error
}

func (h *FoundationHandler) foundationPayload(novelID int64) map[string]any {
	foundation := map[string]any{}
	charactersContentSelect := "'' AS charactersContent"
	if h.services.Schema.ColumnExists("novel_foundations", "characters_content") {
		charactersContentSelect = "COALESCE(characters_content, '') AS charactersContent"
	}
	query := `SELECT id, novel_id AS novelId, COALESCE(world_content, '') AS worldContent, world_status AS worldStatus, COALESCE(satisfaction_content, '') AS satisfactionContent, satisfaction_status AS satisfactionStatus, CASE WHEN satisfaction_status = 'HIGHLIGHTS_CONFIRMED' THEN COALESCE(satisfaction_content, '') ELSE '' END AS highlightsContent, CASE WHEN satisfaction_status = 'HIGHLIGHTS_CONFIRMED' THEN satisfaction_status ELSE 'EMPTY' END AS highlightsStatus, ` + charactersContentSelect + `, created_at AS createdAt, updated_at AS updatedAt FROM novel_foundations WHERE novel_id = ? LIMIT 1`
	_ = h.services.DB.Raw(query, novelID).Scan(&foundation).Error
	// Keep an empty legacy key so older clients do not crash; active workflow
	// reads and writes only foundation.charactersContent.
	return map[string]any{"foundation": foundation, "characters": h.characterArchives(novelID)}
}

// foundationPayloadStrict is used for HTTP responses after a write. A failed
// SELECT must never look like a successful empty foundation: clients otherwise
// replace their streamed text with foundation:{} and make generated content
// appear to disappear.
func (h *FoundationHandler) foundationPayloadStrict(novelID int64) (map[string]any, error) {
	if novelID <= 0 {
		return nil, fmt.Errorf("小说ID无效")
	}
	if h.services == nil || h.services.DB == nil || h.services.Schema == nil {
		return nil, fmt.Errorf("设定服务未初始化")
	}
	if !h.services.Schema.TableExists("novel_foundations") {
		return nil, fmt.Errorf("设定资产表未初始化，请先执行 20260715_create_novel_foundation_assets.sql")
	}

	charactersContentSelect := "'' AS charactersContent"
	if h.services.Schema.ColumnExists("novel_foundations", "characters_content") {
		charactersContentSelect = "COALESCE(characters_content, '') AS charactersContent"
	}
	foundation := map[string]any{}
	query := `SELECT id, novel_id AS novelId, COALESCE(world_content, '') AS worldContent, world_status AS worldStatus, COALESCE(satisfaction_content, '') AS satisfactionContent, satisfaction_status AS satisfactionStatus, CASE WHEN satisfaction_status = 'HIGHLIGHTS_CONFIRMED' THEN COALESCE(satisfaction_content, '') ELSE '' END AS highlightsContent, CASE WHEN satisfaction_status = 'HIGHLIGHTS_CONFIRMED' THEN satisfaction_status ELSE 'EMPTY' END AS highlightsStatus, ` + charactersContentSelect + `, created_at AS createdAt, updated_at AS updatedAt FROM novel_foundations WHERE novel_id = ? LIMIT 1`
	result := h.services.DB.Raw(query, novelID).Scan(&foundation)
	if result.Error != nil {
		return nil, fmt.Errorf("读取设定资产失败: %w", result.Error)
	}
	if len(foundation) == 0 || pickCompatInt64(foundation["id"], 0) <= 0 {
		return nil, fmt.Errorf("设定资产保存后未找到小说 %d 的记录", novelID)
	}

	characters := make([]map[string]any, 0)
	if h.services.Schema.TableExists("novel_character_archives") {
		nameColumn, summaryColumn, descriptionColumn := "character_name", "current_state", "profile_json"
		if h.services.Schema.ColumnExists("novel_character_archives", "name") {
			nameColumn = "name"
		}
		if h.services.Schema.ColumnExists("novel_character_archives", "summary") {
			summaryColumn = "summary"
		}
		if h.services.Schema.ColumnExists("novel_character_archives", "description") {
			descriptionColumn = "description"
		}
		query := `SELECT id, ` + nameColumn + ` AS name, ` + summaryColumn + ` AS summary, ` + descriptionColumn + ` AS description FROM novel_character_archives WHERE novel_id = ? ORDER BY introduced_volume_number ASC, id ASC`
		if result := h.services.DB.Raw(query, novelID).Scan(&characters); result.Error != nil {
			return nil, fmt.Errorf("读取角色档案失败: %w", result.Error)
		}
	}
	return map[string]any{"foundation": foundation, "characters": characters}, nil
}

func (h *FoundationHandler) characterPayload(novelID int64) map[string]any {
	return map[string]any{"characters": h.characterArchives(novelID)}
}

func (h *FoundationHandler) characterArchives(novelID int64) []map[string]any {
	rows := make([]map[string]any, 0)
	nameColumn, summaryColumn, descriptionColumn := "character_name", "current_state", "profile_json"
	if h.services.Schema.ColumnExists("novel_character_archives", "name") {
		nameColumn = "name"
	}
	if h.services.Schema.ColumnExists("novel_character_archives", "summary") {
		summaryColumn = "summary"
	}
	if h.services.Schema.ColumnExists("novel_character_archives", "description") {
		descriptionColumn = "description"
	}
	query := `SELECT id, ` + nameColumn + ` AS name, ` + summaryColumn + ` AS summary, ` + descriptionColumn + ` AS description, character_name AS characterName, profile_json AS profileJson, COALESCE(current_state, '') AS currentState, introduced_volume_number AS introducedVolumeNumber, retired_volume_number AS retiredVolumeNumber, is_active AS isActive, created_at AS createdAt, updated_at AS updatedAt FROM novel_character_archives WHERE novel_id = ? ORDER BY introduced_volume_number ASC, id ASC`
	_ = h.services.DB.Raw(query, novelID).Scan(&rows).Error
	for _, row := range rows {
		if strings.TrimSpace(asString(row["name"])) == "" {
			row["name"] = row["characterName"]
		}
		if strings.TrimSpace(asString(row["description"])) == "" {
			row["description"] = row["profileJson"]
		}
		delete(row, "profileJson")
		delete(row, "characterName")
		delete(row, "currentState")
		delete(row, "introducedVolumeNumber")
		delete(row, "retiredVolumeNumber")
		delete(row, "isActive")
		delete(row, "createdAt")
		delete(row, "updatedAt")
		delete(row, "profile")
	}
	return rows
}

func (h *FoundationHandler) saveFoundationText(novelID int64, contentColumn, statusColumn, content string) error {
	if content == "" {
		return fmt.Errorf("AI返回为空")
	}
	if contentColumn == "world_content" && statusColumn == "world_status" {
		return h.services.DB.Exec(`
			INSERT INTO novel_foundations (novel_id, world_content, world_status, satisfaction_status, created_at, updated_at)
			VALUES (?, ?, 'CONFIRMED', 'EMPTY', NOW(), NOW())
			ON DUPLICATE KEY UPDATE world_content = VALUES(world_content), world_status = VALUES(world_status), updated_at = NOW()
		`, novelID, content).Error
	}
	if contentColumn == "satisfaction_content" && statusColumn == "satisfaction_status" {
		return h.services.DB.Exec(`
			INSERT INTO novel_foundations (novel_id, satisfaction_content, satisfaction_status, world_status, created_at, updated_at)
			VALUES (?, ?, 'CONFIRMED', 'EMPTY', NOW(), NOW())
			ON DUPLICATE KEY UPDATE satisfaction_content = VALUES(satisfaction_content), satisfaction_status = VALUES(satisfaction_status), updated_at = NOW()
		`, novelID, content).Error
	}
	return fmt.Errorf("不支持的设定资产")
}

func (h *FoundationHandler) saveStoryHighlights(novelID int64, content string) error {
	if content == "" {
		return fmt.Errorf("AI返回为空")
	}
	return h.services.DB.Exec(`
		INSERT INTO novel_foundations (novel_id, satisfaction_content, satisfaction_status, world_status, created_at, updated_at)
		VALUES (?, ?, 'HIGHLIGHTS_CONFIRMED', 'EMPTY', NOW(), NOW())
		ON DUPLICATE KEY UPDATE satisfaction_content = VALUES(satisfaction_content), satisfaction_status = VALUES(satisfaction_status), updated_at = NOW()
	`, novelID, content).Error
}

func (h *FoundationHandler) saveCharactersContent(novelID int64, content string) error {
	items, err := parseCharacterProfiles(content)
	if err != nil || len(items) == 0 {
		return fmt.Errorf("AI返回为空")
	}
	canonical, _ := json.Marshal(map[string]any{"characters": items})
	return h.services.DB.Exec(`
		INSERT INTO novel_foundations (novel_id, characters_content, world_status, satisfaction_status, created_at, updated_at)
		VALUES (?, ?, 'EMPTY', 'EMPTY', NOW(), NOW())
		ON DUPLICATE KEY UPDATE characters_content = VALUES(characters_content), updated_at = NOW()
	`, novelID, string(canonical)).Error
}

func (h *FoundationHandler) foundationPrompt(asset string, novel, payload map[string]any) (string, error) {
	novelID := pickCompatInt64(novel["id"], 0)
	idea := firstNonBlankString(firstPayloadText(payload, "userRequirement", "requirement"), firstPayloadText(novel, "description"))
	foundation := h.foundationPayload(novelID)
	foundationRow := payloadMap(foundation["foundation"])
	world := firstPayloadText(foundationRow, "worldContent")
	highlights := firstPayloadText(foundationRow, "highlightsContent")
	characters := foundationCharactersText(foundation["characters"])
	refine := isRefineRegeneration(payload)
	requirement := strings.TrimSpace(firstPayloadText(payload, "userRequirement", "requirement"))
	fullOutline := fullOutlineContext(h.services.DB, novelID)
	characterContext := world
	if asset == "characters" && strings.TrimSpace(fullOutline) != "" {
		characterContext = fullOutline
		if refine {
			if requirement == "" {
				return "", fmt.Errorf("基于当前角色调整时必须填写调整要求")
			}
			if strings.TrimSpace(characters) == "" {
				return "", fmt.Errorf("没有可供调整的当前角色档案")
			}
		} else {
			// Fresh regeneration intentionally excludes old role archives.
			characters = ""
		}
	}
	if asset == "highlights" {
		if strings.TrimSpace(fullOutline) == "" {
			return "", fmt.Errorf("请先生成并确认全书大纲")
		}
		if refine {
			if requirement == "" {
				return "", fmt.Errorf("基于当前看点调整时必须填写调整要求")
			}
			if strings.TrimSpace(highlights) == "" {
				return "", fmt.Errorf("没有可供调整的当前看点预测")
			}
		} else {
			highlights = ""
		}
	}
	templateRequirement := idea
	if asset == "highlights" {
		templateRequirement = requirement
	}
	templateKey := ""
	switch asset {
	case "world":
		templateKey = "foundation.world.v1"
	case "characters":
		templateKey = "foundation.characters.v1"
	case "satisfaction":
		templateKey = "foundation.satisfaction.v1"
	case "highlights":
		templateKey = "foundation.story_highlights.v1"
	}
	variables := map[string]any{
		"novel_title":         firstPayloadText(novel, "title"),
		"novel_description":   firstPayloadText(novel, "description"),
		"novel_genre":         firstPayloadText(novel, "genre"),
		"user_requirement":    templateRequirement,
		"world_content":       characterContext,
		"outline_content":     fullOutline,
		"existing_characters": firstNonBlankString(characters, "暂无"),
		"current_characters":  characters,
		"regeneration_mode":   firstPayloadText(payload, "regenerationMode", "regeneration_mode"),
		"current_highlights":  highlights,
	}
	if template := h.selectedPromptTemplate(pickCompatInt64(payload["promptTemplateId"], 0), templateKey); template != "" {
		rendered := renderPromptTemplate(template, variables)
		if asset == "characters" {
			return appendVersionRefinement(rendered, "角色档案", characters, requirement), nil
		}
		if asset == "highlights" {
			return appendVersionRefinement(rendered, "看点预测", highlights, requirement), nil
		}
		return rendered, nil
	}

	switch asset {
	case "world":
		return fmt.Sprintf(`你是长篇网络小说的世界观设定师。请只为这部小说建立可长期使用、但不会替代卷规划的世界观资产。

小说标题：%s
创作构思：%s

只输出中文 Markdown，不要 HTML、JSON、代码块或解释。必须包含：
# 世界观
## 故事基调与题材边界
## 时空与社会秩序
## 力量/能力/资源规则
## 势力与地域层级
## 关键禁忌与代价
## 可逐卷展开的未知区

规则必须服务写作，避免一次写死最终剧情；每条规则要明确限制、代价或可制造冲突的方式。`, firstPayloadText(novel, "title"), idea), nil
	case "characters":
		return "", fmt.Errorf("缺少数据库提示词模板: foundation.characters.v1")
	case "highlights":
		return "", fmt.Errorf("缺少数据库提示词模板: foundation.story_highlights.v1")
	case "satisfaction":
		if strings.TrimSpace(world) == "" || strings.TrimSpace(characters) == "" {
			return "", fmt.Errorf("请先生成世界观和第一卷角色档案")
		}
		return fmt.Sprintf(`你是网络小说节奏策划。请建立这部小说可反复调用的爽点体系，不要输出整本大纲，不要写死后续卷剧情。

小说标题：%s
创作构思：%s

【世界观】
%s

【第一卷角色档案】
%s

只输出中文 Markdown，不要 HTML、JSON、代码块或解释。必须包含：
# 爽点体系
## 核心承诺
## 压迫到兑现链
## 第一卷爽点节奏
## 常用反转与代价规则
## 不可重复的禁区
## 不同类型场景的兑现方式

每条都要可供卷蓝图、章纲和正文直接执行。`, firstPayloadText(novel, "title"), idea, world, characters), nil
	default:
		return "", fmt.Errorf("不支持的设定资产")
	}
}

func (h *FoundationHandler) selectedPromptTemplate(templateID int64, fallbackKey string) string {
	if templateID > 0 {
		var content string
		_ = h.services.DB.Raw(`SELECT COALESCE(content, '') FROM prompt_templates WHERE id = ? AND is_active = 1 LIMIT 1`, templateID).Scan(&content).Error
		if strings.TrimSpace(content) != "" {
			return content
		}
	}
	return managedPromptContent(h.services, fallbackKey)
}

func (h *FoundationHandler) saveCharacterArchives(novelID int64, content string) error {
	items, err := parseCharacterProfiles(content)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return fmt.Errorf("AI未返回有效角色档案")
	}
	return h.services.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("novel_character_archives").Where("novel_id = ? AND introduced_volume_number = ?", novelID, 1).Delete(nil).Error; err != nil {
			return err
		}
		for _, profile := range items {
			name := firstPayloadText(profile, "name")
			summary := firstPayloadText(profile, "summary")
			description := firstPayloadText(profile, "description")
			record := map[string]any{
				"novel_id": novelID, "character_name": name, "profile_json": description, "current_state": summary,
				"introduced_volume_number": 1, "is_active": true, "updated_at": time.Now(),
			}
			if h.services.Schema.ColumnExists("novel_character_archives", "name") {
				record["name"] = name
			}
			if h.services.Schema.ColumnExists("novel_character_archives", "summary") {
				record["summary"] = summary
			}
			if h.services.Schema.ColumnExists("novel_character_archives", "description") {
				record["description"] = description
			}
			var existingID int64
			_ = tx.Raw(`SELECT id FROM novel_character_archives WHERE novel_id = ? AND character_name = ? LIMIT 1`, novelID, name).Scan(&existingID).Error
			if existingID > 0 {
				if err := tx.Table("novel_character_archives").Where("id = ?", existingID).Updates(record).Error; err != nil {
					return err
				}
				continue
			}
			record["created_at"] = time.Now()
			if err := tx.Table("novel_character_archives").Create(record).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func parseCharacterProfiles(content string) ([]map[string]any, error) {
	items, err := decodeCharacterProfileItems(content, 0)
	if err != nil {
		return nil, fmt.Errorf("角色档案 JSON 格式无法识别，请重试生成或跳过此步骤")
	}
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		profile := normalizeCharacterProfile(item)
		if profile != nil {
			result = append(result, profile)
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("角色档案 JSON 中没有可用角色，请重试生成或跳过此步骤")
	}
	return result, nil
}

// decodeCharacterProfileItems accepts the common response envelopes produced
// by chat models: a bare array, {"characters": [...]}, nested result/data
// envelopes, and JSON serialized once more as a string.
func decodeCharacterProfileItems(content string, depth int) ([]map[string]any, error) {
	if depth > 3 {
		return nil, fmt.Errorf("JSON 嵌套层级过深")
	}
	text := strings.TrimSpace(content)
	if text == "" {
		return nil, fmt.Errorf("JSON 为空")
	}
	candidates := []string{text}
	if extracted := extractJSONObjectContent(text); extracted != "" && extracted != text {
		candidates = append(candidates, extracted)
	}
	if extracted := extractJSONArrayContent(text); extracted != "" && extracted != text {
		candidates = append(candidates, extracted)
	}
	for _, candidate := range candidates {
		var value any
		// Decode valid JSON before repairing loose model output. Global quote
		// replacement corrupts punctuation and JSON serialized inside a string.
		if err := json.Unmarshal([]byte(candidate), &value); err != nil {
			cleaned := sanitizeAIJSONText(candidate)
			if err = json.Unmarshal([]byte(cleaned), &value); err != nil {
				if err = json.Unmarshal([]byte(repairLooseJSONStringQuotes(cleaned)), &value); err != nil {
					continue
				}
			}
		}
		if items := characterProfileItemsFromValue(value, depth); items != nil {
			return items, nil
		}
	}
	return nil, fmt.Errorf("JSON 解析失败")
}

func characterProfileItemsFromValue(value any, depth int) []map[string]any {
	if depth > 8 {
		return nil
	}
	switch typed := value.(type) {
	case string:
		items, _ := decodeCharacterProfileItems(typed, depth+1)
		return items
	case []any:
		items := make([]map[string]any, 0, len(typed))
		for _, value := range typed {
			if profile, ok := value.(map[string]any); ok {
				items = append(items, profile)
				continue
			}
			// An explicit empty array is a valid append-mode response, but a
			// non-empty array containing scalars is malformed model output.
			return nil
		}
		return items
	case map[string]any:
		for _, key := range []string{"characters", "profiles", "characterprofile", "characterprofiles", "volumecharacterprofiles", "characterprofileslist", "characterarchives", "roles", "roleprofiles", "items", "list", "data", "result", "output", "response", "payload", "content", "角色", "角色档案", "人物", "人物档案", "本卷人设卡", "人设卡", "角色人设", "角色列表", "人物列表"} {
			if nested, exists := characterEnvelopeValue(typed, key); exists {
				if items := characterProfileItemsFromValue(nested, depth+1); items != nil {
					return items
				}
			}
		}
		if firstCharacterText(typed, "name", "character_name", "characterName", "character", "角色名", "角色名称", "姓名") != "" {
			return []map[string]any{typed}
		}
	}
	return nil
}

func characterEnvelopeValue(value map[string]any, wanted string) (any, bool) {
	wanted = strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(wanted))
	for key, nested := range value {
		normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(key))
		if normalized == wanted {
			return nested, true
		}
	}
	return nil, false
}

func normalizeCharacterProfile(item map[string]any) map[string]any {
	name := firstCharacterText(item, "name", "character_name", "characterName", "character", "角色名", "角色名称", "姓名")
	summary := firstCharacterText(item, "summary", "brief", "overview", "摘要", "简介", "概述")
	description := firstCharacterText(item, "description", "profile", "character_profile", "details", "档案", "角色档案", "描述", "详情")
	if description == "" {
		for _, key := range []string{"profile", "character_profile", "details", "档案", "角色档案", "详情"} {
			if raw, exists := characterEnvelopeValue(item, key); exists {
				nested, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				description = firstCharacterText(nested, "description", "content", "text", "描述", "内容")
				if description == "" {
					description = characterProfileFieldsText(nested)
				}
				if summary == "" {
					summary = firstCharacterText(nested, "summary", "brief", "摘要", "简介")
				}
				break
			}
		}
	}
	if description == "" {
		description = characterProfileFieldsText(item)
	}
	if name == "" || description == "" {
		return nil
	}
	return map[string]any{"name": name, "summary": summary, "description": description}
}

func firstCharacterText(value map[string]any, keys ...string) string {
	for _, key := range keys {
		if raw, exists := characterEnvelopeValue(value, key); exists {
			text, ok := raw.(string)
			if !ok || strings.TrimSpace(text) == "" {
				continue
			}
			return strings.TrimSpace(text)
		}
	}
	return ""
}

func characterProfileFieldsText(value map[string]any) string {
	ignored := map[string]bool{
		"name": true, "character_name": true, "characterName": true, "character": true, "角色名": true, "姓名": true,
		"summary": true, "brief": true, "overview": true, "摘要": true, "简介": true, "概述": true,
	}
	parts := make([]string, 0, len(value))
	for key, raw := range value {
		if ignored[key] {
			continue
		}
		text := strings.TrimSpace(characterProfileValueText(raw))
		if text != "" {
			parts = append(parts, "## "+key+"\n"+text)
		}
	}
	return strings.Join(parts, "\n\n")
}

func characterProfileValueText(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case []any:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := strings.TrimSpace(characterProfileValueText(item)); text != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, "\n")
	case map[string]any:
		return characterProfileFieldsText(typed)
	default:
		return asString(value)
	}
}

func foundationCharactersText(value any) string {
	rows, ok := value.([]map[string]any)
	if !ok {
		return ""
	}
	parts := make([]string, 0, len(rows))
	for _, row := range rows {
		name := firstNonBlankString(firstPayloadText(row, "name"), firstPayloadText(row, "characterName"))
		if name == "" {
			continue
		}
		parts = append(parts, name+"："+firstPayloadText(row, "summary"))
	}
	return strings.Join(parts, "\n")
}

func firstVolumeCharacterArchiveContext(services *service.Services, novelID int64) string {
	if services == nil || services.DB == nil || services.Schema == nil || novelID <= 0 {
		return ""
	}
	if !services.Schema.TableExists("novel_foundations") || !services.Schema.ColumnExists("novel_foundations", "characters_content") {
		return ""
	}
	var content string
	_ = services.DB.Raw(`SELECT COALESCE(characters_content, '') FROM novel_foundations WHERE novel_id = ? LIMIT 1`, novelID).Scan(&content).Error
	return strings.TrimSpace(content)
}

func foundationContext(db *gorm.DB, novelID int64) string {
	if db == nil || novelID <= 0 {
		return ""
	}
	// This context intentionally contains only the two outline replacements.
	// Character data is read separately from the current volume profile table.
	row := map[string]any{}
	_ = db.Raw(`SELECT COALESCE(world_content, '') AS world_content, COALESCE(satisfaction_content, '') AS satisfaction_content, COALESCE(satisfaction_status, 'EMPTY') AS satisfaction_status FROM novel_foundations WHERE novel_id = ? LIMIT 1`, novelID).Scan(&row).Error
	world := strings.TrimSpace(asString(row["world_content"]))
	satisfaction := strings.TrimSpace(asString(row["satisfaction_content"]))
	if world == "" && satisfaction == "" {
		return ""
	}
	parts := make([]string, 0, 2)
	// Chapter-outline generation receives the complete world and satisfaction
	// assets. Its only bounded historical context is the previous outlines.
	if world != "" {
		parts = append(parts, "【世界观与规则】\n"+world)
	}
	if satisfaction != "" {
		label := "【爽点体系】"
		if strings.EqualFold(strings.TrimSpace(asString(row["satisfaction_status"])), "HIGHLIGHTS_CONFIRMED") {
			label = "【看点预测】"
		}
		parts = append(parts, label+"\n"+satisfaction)
	}
	return strings.Join(parts, "\n\n")
}

func storyHighlightsContext(db *gorm.DB, novelID int64) string {
	if db == nil || novelID <= 0 {
		return ""
	}
	var content string
	_ = db.Raw(`SELECT COALESCE(satisfaction_content, '') FROM novel_foundations WHERE novel_id = ? AND satisfaction_status = 'HIGHLIGHTS_CONFIRMED' LIMIT 1`, novelID).Scan(&content).Error
	return strings.TrimSpace(content)
}

// fullOutlineContext is the active planning source for new writing flows.
// 项目里的全书大纲主要描述世界观、核心卖点和故事框架，并非后续各章的具体剧情表。
// plot_structure 是存储字段名；具体情节看卷蓝图和章纲，已发生的事实以正文为准。
// Foundation assets are retained only so existing novels can still be opened.
func fullOutlineContext(db *gorm.DB, novelID int64) string {
	if db == nil || novelID <= 0 {
		return ""
	}
	outline := map[string]any{}
	_ = db.Raw(`
		SELECT COALESCE(plot_structure, '') AS plot_structure
		FROM novel_outlines
		WHERE novel_id = ?
		ORDER BY CASE WHEN status = 'CONFIRMED' THEN 0 ELSE 1 END, id DESC
		LIMIT 1
	`, novelID).Scan(&outline).Error
	if content := strings.TrimSpace(asString(outline["plot_structure"])); content != "" {
		return content
	}
	novel := map[string]any{}
	_ = db.Raw(`SELECT COALESCE(outline, '') AS outline FROM novels WHERE id = ? LIMIT 1`, novelID).Scan(&novel).Error
	return strings.TrimSpace(asString(novel["outline"]))
}

// foundationBlueprintContext is intentionally used only for initial volume
// planning. Chapter planning receives the smaller foundation context plus its
// own volume-character snapshots instead.
func foundationBlueprintContext(db *gorm.DB, novelID int64) string {
	base := foundationContext(db, novelID)
	if base == "" || db == nil || novelID <= 0 {
		return ""
	}
	rows := make([]map[string]any, 0)
	_ = db.Raw(`SELECT COALESCE(name, character_name) AS name, COALESCE(summary, '') AS summary, COALESCE(description, profile_json) AS description FROM novel_character_archives WHERE novel_id = ? AND is_active = 1 AND introduced_volume_number <= 1 ORDER BY id ASC`, novelID).Scan(&rows).Error
	if len(rows) == 0 {
		return ""
	}
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		name := firstNonBlankString(asString(row["name"]), asString(row["character_name"]))
		if name == "" {
			continue
		}
		parts := []string{name}
		if value := strings.TrimSpace(asString(row["summary"])); value != "" {
			parts = append(parts, "summary："+value)
		}
		if value := strings.TrimSpace(asString(row["description"])); value != "" {
			parts = append(parts, "description："+value)
		}
		lines = append(lines, strings.Join(parts, "\n"))
	}
	if len(lines) == 0 {
		return ""
	}
	return base + "\n\n【第一卷十维角色档案】\n" + strings.Join(lines, "\n\n")
}

func seedFirstVolumeProfiles(tx *gorm.DB, novelID, volumeID int64, volumeNumber int) error {
	if tx == nil || novelID <= 0 || volumeID <= 0 {
		return nil
	}
	// 兼容新旧表结构：name/summary/description 列可能不存在（由迁移按需添加）。
	selectCols := "character_name, profile_json, COALESCE(current_state, '') AS current_state"
	if tableColumnExists(tx, "novel_character_archives", "name") {
		selectCols += ", COALESCE(name, '') AS name"
	}
	if tableColumnExists(tx, "novel_character_archives", "summary") {
		selectCols += ", COALESCE(summary, '') AS summary"
	}
	if tableColumnExists(tx, "novel_character_archives", "description") {
		selectCols += ", COALESCE(description, '') AS description"
	}
	rows := make([]map[string]any, 0)
	if err := tx.Raw(`SELECT `+selectCols+` FROM novel_character_archives WHERE novel_id = ? AND is_active = 1 AND introduced_volume_number <= ? ORDER BY id ASC`, novelID, volumeNumber).Scan(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		profile := map[string]any{}
		isJSON := json.Unmarshal([]byte(asString(row["profile_json"])), &profile) == nil
		name := ""
		if isJSON {
			name = firstPayloadText(profile, "character_name")
		}
		if name == "" {
			name = firstNonBlankString(asString(row["name"]), asString(row["character_name"]))
		}
		if name == "" {
			continue
		}
		raw, _ := json.Marshal(profile)
		currentPersona := ""
		if isJSON {
			currentPersona = firstPayloadText(profile, "external_persona")
			if currentState := strings.TrimSpace(asString(row["current_state"])); currentState != "" {
				currentPersona = firstNonBlankString(currentPersona+"；当前状态："+currentState, currentState)
			}
		}
		// 新版角色档案把 profile_json 直接存为纯文本描述（非 JSON）。
		// 此时回退到 name/summary/description 列，保证卷规划能继承角色。
		summary := asString(row["summary"])
		if summary == "" {
			summary = firstPayloadText(profile, "summary")
		}
		description := asString(row["description"])
		if description == "" {
			description = firstPayloadText(profile, "description")
		}
		if !isJSON && description == "" {
			description = strings.TrimSpace(asString(row["profile_json"]))
		}
		if description == "" {
			description = summary
		}
		record := map[string]any{
			"novel_id": novelID, "volume_id": volumeID, "volume_number": volumeNumber, "character_name": name,
			"name":                     name,
			"summary":                  summary,
			"description":              description,
			"role_function_in_volume":  firstPayloadText(profile, "story_function"),
			"current_persona":          currentPersona,
			"core_motivation":          firstPayloadText(profile, "inner_desire"),
			"hidden_trump_card":        firstPayloadText(profile, "secret_trump_card"),
			"stance_relationships":     firstPayloadText(profile, "relationship_network"),
			"irreconcilable_conflicts": firstPayloadText(profile, "weakness_trigger"),
			"unfinished_goals":         firstPayloadText(profile, "first_volume_arc"),
			"behavior_bottom_line":     firstPayloadText(profile, "behavior_pattern"),
			"raw_profile":              string(raw), "created_at": time.Now(), "updated_at": time.Now(),
		}
		var existingID int64
		_ = tx.Raw(`SELECT id FROM volume_character_profiles WHERE volume_id = ? AND character_name = ? LIMIT 1`, volumeID, name).Scan(&existingID).Error
		if existingID > 0 {
			if err := tx.Table("volume_character_profiles").Where("id = ?", existingID).Updates(record).Error; err != nil {
				return err
			}
		} else if err := tx.Table("volume_character_profiles").Create(record).Error; err != nil {
			return err
		}
	}
	return nil
}

// tableColumnExists reports whether a column exists in the current schema,
// mirroring SchemaInspector.ColumnExists for code that only has a *gorm.DB.
func tableColumnExists(db *gorm.DB, table, column string) bool {
	if db == nil {
		return false
	}
	var count int64
	_ = db.Raw(`SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`, table, column).Scan(&count).Error
	return count > 0
}

// syncNewVolumeProfilesToArchives promotes genuinely new per-volume roles to
// the durable archive so a later volume can inherit them as a snapshot.
func syncNewVolumeProfilesToArchives(tx *gorm.DB, novelID int64, volumeNumber int, profiles []map[string]any) error {
	if tx == nil || novelID <= 0 || volumeNumber <= 0 {
		return nil
	}
	for _, row := range profiles {
		name := strings.TrimSpace(firstPayloadText(row, "character_name", "characterName", "name"))
		if name == "" {
			continue
		}
		var existingID int64
		_ = tx.Raw(`SELECT id FROM novel_character_archives WHERE novel_id = ? AND character_name = ? LIMIT 1`, novelID, name).Scan(&existingID).Error
		if existingID > 0 {
			continue
		}
		summary := firstPayloadText(row, "summary")
		description := firstPayloadText(row, "description", "raw_profile")
		record := map[string]any{
			"novel_id": novelID, "character_name": name, "name": name, "summary": summary, "description": description,
			"profile_json": description, "current_state": summary,
			"introduced_volume_number": volumeNumber, "is_active": true,
			"created_at": time.Now(), "updated_at": time.Now(),
		}
		if err := tx.Table("novel_character_archives").Create(record).Error; err != nil {
			return err
		}
	}
	return nil
}
