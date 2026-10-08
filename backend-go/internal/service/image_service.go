package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"novel-backend-go/internal/model"
	"novel-backend-go/internal/store"
)

type ImageService struct {
	db        *gorm.DB
	schema    *store.SchemaInspector
	aiService *AIService
	client    *http.Client
}

func NewImageService(db *gorm.DB, schema *store.SchemaInspector, aiService *AIService) *ImageService {
	svc := &ImageService{
		db:        db,
		schema:    schema,
		aiService: aiService,
		client:    &http.Client{Timeout: 90 * time.Second},
	}
	return svc
}

type GenerateCoverRequest struct {
	NovelID          *int64 `json:"novelId"`
	NovelTitle       string `json:"novelTitle"`
	AuthorName       string `json:"authorName"`
	NovelDescription string `json:"novelDescription"`
	Prompt           string `json:"prompt"`
	ModelID          string `json:"modelId"`
	AspectRatio      string `json:"aspectRatio"` // "3:4", "9:16", "1:1", "16:9"
	Count            int    `json:"count"`       // 1 ~ 4
}

type GenerateCoverResponse struct {
	ImageURLs      []string `json:"imageUrls"`
	Prompts        []string `json:"prompts"`
	Prompt         string   `json:"prompt"`
	EnhancedPrompt string   `json:"enhancedPrompt"`
	ModelID        string   `json:"modelId"`
	ModelName      string   `json:"modelName"`
	CostCredits    float64  `json:"costCredits"`
	HistoryID      int64    `json:"historyId"`
	CreatedAt      string   `json:"createdAt"`
}

const defaultCoverPromptEnhancementTemplate = `你是一名享誉国际的顶级商业小说封面艺术总监与文生图提示词工程大师。
你的任务是：根据提供的小说书名、作者、简介与画面构想，构思并编写出一条极具商业出版级视觉震撼力、构图宏阔、光影顶级、细节极度饱满的长篇生图提示词（Prompt）。

【原则一：用户要求至高第一优先级（绝对优先，坚决执行）】
1. 若用户在【小说简介/画面构想】或【用户补充提示词】中提出了任何具体要求（如特定的角色形象、发色瞳色、服饰特征、兵刃法宝、指定场景、特定色调、招式特效或视觉风格），必须无条件以此作为最高准则！
2. 绝不允许忽略、篡改或泛化用户的任何具体要求！你的所有艺术发挥与细节扩展，必须全部围绕用户的构想进行深度丰富与戏剧化升华。

【原则二：提示词必须写长、写细、写饱满（长篇多层次细腻刻画）】
1. 提示词应充实、具体，避免空泛套话；多图生成时优先保证每一条提示词完整且差异明确。
2. 必须以电影级概念插画的标准，全面细致地描绘以下五个维度：
   - ①【核心主体】：人物的神采气度、眼神光彩、发丝在狂风中的飘动态势、精致的五官、服饰纹理与质感（如流光金丝云纹刺绣、玄铁战甲的冷冽刻痕、残破披风在狂暴能量中翻飞）；
   - ②【动作与特效】：武器法宝的实体质感与光效（如缠绕剑身的炽烈金焰、幽蓝森然的雷霆电弧、半空中若隐若现的古老阵法符文微光）；
   - ③【宏阔环境与世界观】：深邃浩瀚的纵深背景（如浮空崩碎的太古悬空神岛、无垠翻涌的雷海天穹、倾颓苍凉的巨神遗迹、极具压迫感的深渊巨构）；
   - ④【大师级光影与色彩】：极具戏剧张力的电影布光，包括强烈的丁达尔体积圣光（Volumetric Lighting）、高反差的边缘轮廓逆光（Dramatic Rim Light）、冷暖互补色彩对撞（如幽冥玄蓝与焚天耀金）；
   - ⑤【工业级渲染与质感】：8k resolution, Masterpiece, Cinematic lighting, Unreal Engine 5 / Octane Render realistic texture, Volumetric fog, Extremely detailed, Depth of field.

【原则三：文字极其克制与绝对排他（杜绝任何乱码杂字）】
1. 画面中绝对严禁生成任何多余的乱码英文字母、无意义拼音、假冒宣传口号、副标题或浮水印！
2. 若画面中呈现文字，仅允许且只能包含：小说书名《[书名]》以及作者署名「[作者名] 著」。除这两项外，整幅封面严禁出现任何多余杂字，保持画面纯粹典雅的艺术高级感。`

const coverPromptJSONSchema = `

==================================================
【输出格式绝密规则（违反将直接导致程序解析崩溃）】：
1. 你的全部输出内容必须且仅能是一个合法的标准 JSON 格式字符串，严禁输出任何 Markdown 代码块标记、开场白、思考说明或尾部解释！
2. 绝对禁止在 JSON 外部输出任何字符！直接以英文字符 "{" 开始，以 "}" 结束！
3. JSON 对象格式必须完全严格一致，prompts 数组中每个元素对应一张图片：
{
  "prompts": [
    {"index": 1, "imagePrompt": "这里输出按照上述全部要求编写的超长、精细入微、充满画面张力的商业小说封面生图提示词"}
  ]
}`

func (s *ImageService) coverPromptOutputFormat() string {
	format := coverPromptJSONSchema
	if s != nil && s.aiService != nil {
		format = s.aiService.SystemConfig("cover_prompt_output_format", coverPromptJSONSchema)
	}
	if strings.TrimSpace(format) == "" {
		return coverPromptJSONSchema
	}
	return strings.TrimSpace(format)
}

func (s *ImageService) EnsureImageModelSchema() {
	if s.db == nil {
		return
	}

	_ = s.db.Exec(`
		CREATE TABLE IF NOT EXISTS ai_image_models (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			model_id VARCHAR(100) NOT NULL,
			display_name VARCHAR(100) NOT NULL,
			provider VARCHAR(50) NOT NULL DEFAULT 'OpenAI-Compatible',
			api_base_url VARCHAR(255) NULL,
			api_key VARCHAR(255) NULL,
			cost_credits DOUBLE NOT NULL DEFAULT 5000,
			default_size VARCHAR(50) NOT NULL DEFAULT '768x1024',
			supported_sizes TEXT NULL,
			prompt_template TEXT NULL,
			available TINYINT(1) NOT NULL DEFAULT 1,
			is_default TINYINT(1) NOT NULL DEFAULT 0,
			sort_order INT NOT NULL DEFAULT 0,
			description VARCHAR(500) NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uk_ai_image_model_model_id (model_id),
			KEY idx_image_model_available (available, sort_order)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
	`).Error

	_ = s.db.Exec(`
		CREATE TABLE IF NOT EXISTS novel_cover_history (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			user_id BIGINT NOT NULL,
			novel_id BIGINT NULL,
			novel_title VARCHAR(255) NOT NULL DEFAULT '',
			novel_description TEXT NULL,
			prompt TEXT NOT NULL,
			enhanced_prompt TEXT NULL,
			model_id VARCHAR(100) NOT NULL,
			image_urls LONGTEXT NOT NULL,
			aspect_ratio VARCHAR(50) NOT NULL DEFAULT '3:4',
			cost_credits DOUBLE NOT NULL DEFAULT 0,
			status VARCHAR(50) NOT NULL DEFAULT 'SUCCESS',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			KEY idx_cover_user_created (user_id, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
	`).Error
	_ = s.db.Exec(`
		CREATE TABLE IF NOT EXISTS novel_cover_assets (
			novel_id BIGINT NOT NULL PRIMARY KEY,
			user_id BIGINT NOT NULL,
			mime_type VARCHAR(100) NOT NULL DEFAULT 'image/png',
			image_data LONGBLOB NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			KEY idx_cover_asset_user (user_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
	`).Error

	var count int64
	_ = s.db.Raw("SELECT COUNT(*) FROM ai_image_models").Scan(&count).Error
	if count == 0 {
		defaultSizes := `["768x1024","1024x1024","720x1280","1280x720"]`
		seeds := []model.AIImageModel{
			{
				ModelID:        "black-forest-labs/FLUX.1-schnell",
				DisplayName:    "FLUX.1 极速版 (推荐)",
				Provider:       "OpenAI-Compatible",
				CostCredits:    3000,
				DefaultSize:    "768x1024",
				SupportedSizes: defaultSizes,
				PromptTemplate: "商业小说精美封面插画，高清杰作：",
				Available:      true,
				IsDefault:      true,
				SortOrder:      1,
				Description:    "新一代 FLUX.1 架构，极速生成，构图大气精美，质感极佳",
				CreatedAt:      time.Now(),
				UpdatedAt:      time.Now(),
			},
			{
				ModelID:        "dall-e-3",
				DisplayName:    "DALL-E 3 高清版",
				Provider:       "OpenAI-Compatible",
				CostCredits:    8000,
				DefaultSize:    "1024x1024",
				SupportedSizes: `["1024x1024","1024x1792","1792x1024"]`,
				PromptTemplate: "Professional novel book cover illustration, masterpiece: ",
				Available:      true,
				IsDefault:      false,
				SortOrder:      2,
				Description:    "OpenAI 顶级文生图模型，语义理解极强，创意表现力顶尖",
				CreatedAt:      time.Now(),
				UpdatedAt:      time.Now(),
			},
			{
				ModelID:        "stabilityai/stable-diffusion-3-5-large",
				DisplayName:    "SD 3.5 Large",
				Provider:       "OpenAI-Compatible",
				CostCredits:    5000,
				DefaultSize:    "768x1024",
				SupportedSizes: defaultSizes,
				PromptTemplate: "High quality novel cover art: ",
				Available:      true,
				IsDefault:      false,
				SortOrder:      3,
				Description:    "Stability AI 旗舰大模型，支持多样化艺术风格",
				CreatedAt:      time.Now(),
				UpdatedAt:      time.Now(),
			},
		}

		for _, seed := range seeds {
			_ = s.db.Create(&seed).Error
		}
	}
}

func (s *ImageService) ListAvailableImageModels(ctx context.Context) ([]model.AIImageModel, error) {
	s.EnsureImageModelSchema()
	var models []model.AIImageModel
	err := s.db.WithContext(ctx).
		Where("available = ?", true).
		Order("sort_order ASC, id ASC").
		Find(&models).Error
	return models, err
}

func (s *ImageService) ResolveImageModel(ctx context.Context, modelID string) (*model.AIImageModel, error) {
	s.EnsureImageModelSchema()
	var m model.AIImageModel
	if strings.TrimSpace(modelID) != "" {
		err := s.db.WithContext(ctx).
			Where("model_id = ? AND available = ?", strings.TrimSpace(modelID), true).
			First(&m).Error
		if err == nil {
			return &m, nil
		}
	}

	// Fallback to default model
	err := s.db.WithContext(ctx).
		Where("is_default = ? AND available = ?", true, true).
		First(&m).Error
	if err == nil {
		return &m, nil
	}

	// Fallback to any available model
	err = s.db.WithContext(ctx).
		Where("available = ?", true).
		Order("sort_order ASC, id ASC").
		First(&m).Error
	if err != nil {
		return nil, errors.New("暂无可用图片生成模型，请在后台配置图片模型")
	}
	return &m, nil
}

var imageSizePattern = regexp.MustCompile(`^\s*(\d+)\s*[xX]\s*(\d+)\s*$`)

// ResolveAspectRatioSize picks the supported size whose width/height ratio is
// closest to the requested aspect ratio. When the model does not advertise
// supported sizes (or none can be parsed), the historical default mapping is
// kept.
func (s *ImageService) ResolveAspectRatioSize(aspectRatio string, supportedSizes string) string {
	if target, ok := parseAspectRatio(aspectRatio); ok {
		if size := closestSizeByRatio(supportedSizes, target); size != "" {
			return size
		}
	}
	switch strings.TrimSpace(aspectRatio) {
	case "3:4":
		return "768x1024"
	case "9:16":
		return "720x1280"
	case "1:1":
		return "1024x1024"
	case "16:9":
		return "1280x720"
	default:
		return "768x1024"
	}
}

func parseAspectRatio(aspectRatio string) (float64, bool) {
	index := strings.Index(aspectRatio, ":")
	if index <= 0 {
		return 0, false
	}
	width, err := strconv.Atoi(strings.TrimSpace(aspectRatio[:index]))
	if err != nil || width <= 0 {
		return 0, false
	}
	height, err := strconv.Atoi(strings.TrimSpace(aspectRatio[index+1:]))
	if err != nil || height <= 0 {
		return 0, false
	}
	return float64(width) / float64(height), true
}

func closestSizeByRatio(supportedSizes string, target float64) string {
	sizes := supportedSizes
	if strings.HasPrefix(strings.TrimSpace(supportedSizes), "[") {
		var list []string
		if err := json.Unmarshal([]byte(supportedSizes), &list); err == nil {
			sizes = strings.Join(list, ",")
		}
	}
	best := ""
	bestDiff := math.MaxFloat64
	for _, field := range strings.FieldsFunc(sizes, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		field = strings.TrimSpace(field)
		match := imageSizePattern.FindStringSubmatch(field)
		if match == nil {
			continue
		}
		width, _ := strconv.Atoi(match[1])
		height, _ := strconv.Atoi(match[2])
		if width <= 0 || height <= 0 {
			continue
		}
		diff := math.Abs(float64(width)/float64(height) - target)
		if diff < bestDiff {
			bestDiff = diff
			best = field
		}
	}
	return best
}

func (s *ImageService) buildCoverUserInput(req GenerateCoverRequest) string {
	var userPrompt string

	if strings.TrimSpace(req.Prompt) != "" {
		userPrompt = strings.TrimSpace(req.Prompt)
	} else {
		var parts []string
		if strings.TrimSpace(req.NovelTitle) != "" {
			parts = append(parts, fmt.Sprintf("小说《%s》封面", strings.TrimSpace(req.NovelTitle)))
		}
		if strings.TrimSpace(req.AuthorName) != "" {
			author := strings.TrimSpace(req.AuthorName)
			if !strings.HasSuffix(author, "著") {
				author = author + " 著"
			}
			parts = append(parts, fmt.Sprintf("作者署名：%s", author))
		}
		if strings.TrimSpace(req.NovelDescription) != "" {
			parts = append(parts, strings.TrimSpace(req.NovelDescription))
		}
		userPrompt = strings.Join(parts, "，")
	}

	if strings.TrimSpace(userPrompt) == "" {
		userPrompt = "精美商业小说封面插画，大气唯美史诗感"
	}

	return userPrompt
}

func (s *ImageService) buildCoverPromptEnhancementRequest(req GenerateCoverRequest, imgModel *model.AIImageModel) string {
	template := defaultCoverPromptEnhancementTemplate
	if s != nil && s.aiService != nil {
		template = s.aiService.SystemConfig("cover_prompt_enhancement_template", defaultCoverPromptEnhancementTemplate)
	}
	template = strings.TrimSpace(template)
	authorText := strings.TrimSpace(req.AuthorName)
	if authorText == "" {
		authorText = "暂无署名"
	} else if !strings.HasSuffix(authorText, "著") {
		authorText = authorText + " 著"
	}

	return fmt.Sprintf(`%s

用户输入的小说封面信息：
- 小说名称：《%s》
- 作者署名：%s
- 小说简介/画面构想：%s
- 用户补充提示词：%s
- 用户需求摘要：%s
- 封面画面比例：%s
- 需要生成的图片数量：%d 张
- 目标生图模型：%s

【多图输出硬性要求】：
1. prompts 数组必须恰好包含 %d 个完整元素，index 从 1 连续编号到 %d，不能遗漏、截断或合并。
2. 每条 imagePrompt 控制在约 120 至 180 个中文字符，保留核心人物、场景、构图、光影和风格；各方案构图应有差异。
3. 必须先保证 JSON 完整闭合，再结束输出。

%s`, template, strings.TrimSpace(req.NovelTitle), authorText, strings.TrimSpace(req.NovelDescription), strings.TrimSpace(req.Prompt), s.buildCoverUserInput(req), strings.TrimSpace(req.AspectRatio), req.Count, imgModel.DisplayName, req.Count, req.Count, s.coverPromptOutputFormat())
}

func (s *ImageService) resolveCoverPromptModelID() (string, error) {
	if s == nil || s.db == nil || s.schema == nil || !s.schema.TableExists("ai_model") {
		return "", errors.New("基础模型未配置，无法优化封面提示词")
	}

	var modelID string
	err := s.db.Raw(`
		SELECT model_id
		FROM ai_model
		WHERE available = 1
		  AND (display_name = '基础模型' OR model_id = 'doubao-seed-1-8-251228')
		ORDER BY
		  CASE
		    WHEN display_name = '基础模型' THEN 0
		    WHEN model_id = 'doubao-seed-1-8-251228' THEN 1
		    ELSE 2
		  END,
		  sort_order ASC,
		  id ASC
		LIMIT 1
	`).Scan(&modelID).Error
	if err != nil || strings.TrimSpace(modelID) == "" {
		return "", errors.New("未找到可用的基础模型，无法优化封面提示词")
	}
	return strings.TrimSpace(modelID), nil
}

func parseCoverPromptResponse(content string) ([]string, error) {
	raw := strings.TrimSpace(content)
	if raw == "" {
		return nil, errors.New("基础模型返回内容为空")
	}
	for {
		startThink, endThink := strings.Index(raw, "<think>"), strings.Index(raw, "</think>")
		if startThink >= 0 && endThink > startThink {
			raw = strings.TrimSpace(raw[:startThink] + raw[endThink+8:])
			continue
		}
		break
	}
	trimmed := raw
	if startCode := strings.Index(trimmed, "```"); startCode >= 0 {
		sub := trimmed[startCode+3:]
		if strings.HasPrefix(strings.ToLower(sub), "json") {
			sub = sub[4:]
		}
		if endCode := strings.Index(sub, "```"); endCode >= 0 {
			sub = sub[:endCode]
		}
		trimmed = strings.TrimSpace(sub)
	}

	// 优先解析数组，每个元素对应一张图片的独立提示词。
	if start, end := strings.Index(trimmed, "["), strings.LastIndex(trimmed, "]"); start >= 0 && end > start {
		var items []map[string]any
		if err := json.Unmarshal([]byte(trimmed[start:end+1]), &items); err == nil {
			prompts := extractCoverPromptValues(items)
			if len(prompts) > 0 {
				return prompts, nil
			}
		}
	}

	if start, end := strings.Index(trimmed, "{"), strings.LastIndex(trimmed, "}"); start >= 0 && end > start {
		var payload map[string]any
		if err := json.Unmarshal([]byte(trimmed[start:end+1]), &payload); err == nil {
			prompts := make([]string, 0)
			for _, key := range []string{"imagePrompts", "prompts"} {
				if values, ok := payload[key].([]any); ok {
					for _, value := range values {
						if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
							prompts = append(prompts, strings.TrimSpace(text))
						} else if item, ok := value.(map[string]any); ok {
							prompts = append(prompts, extractCoverPromptValues([]map[string]any{item})...)
						}
					}
				}
			}
			prompts = append(prompts, extractCoverPromptValues([]map[string]any{payload})...)
			if len(prompts) > 0 {
				return prompts, nil
			}
		}
	}

	// 模型在末尾被截断时，仍可安全提取已经完整闭合的前几条提示词，
	// 而不是把未完成的 JSON 原文传给图片模型。
	partialPrompts := extractPartialCoverPrompts(trimmed)
	if len(partialPrompts) > 0 {
		return partialPrompts, nil
	}
	if strings.ContainsAny(trimmed, "{[") {
		return nil, errors.New("基础模型返回的封面提示词 JSON 不完整")
	}

	cleanPrompt := strings.TrimSpace(trimmed)
	for _, prefix := range []string{"好的，为您生成的封面提示词如下：", "好的，为您生成的生图提示词如下：", "为您生成的封面提示词：", "小说封面提示词：", "生成的提示词如下：", "封面生图提示词：", "提示词：", "Prompt:", "prompt:"} {
		cleanPrompt = strings.TrimSpace(strings.TrimPrefix(cleanPrompt, prefix))
	}
	if len([]rune(cleanPrompt)) >= 60 {
		return []string{cleanPrompt}, nil
	}
	return nil, errors.New("基础模型未按 JSON 格式返回封面提示词")
}

var partialCoverPromptPattern = regexp.MustCompile(`(?s)"(?:imagePrompt|prompt|coverPrompt|image_prompt|cover_prompt)"\s*:\s*"((?:\\.|[^"\\])*)"`)

func extractPartialCoverPrompts(content string) []string {
	matches := partialCoverPromptPattern.FindAllStringSubmatch(content, -1)
	prompts := make([]string, 0, len(matches))
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		var prompt string
		if err := json.Unmarshal([]byte(`"`+match[1]+`"`), &prompt); err != nil {
			continue
		}
		if prompt = strings.TrimSpace(prompt); prompt != "" {
			prompts = append(prompts, prompt)
		}
	}
	return prompts
}

func extractCoverPromptValues(items []map[string]any) []string {
	prompts := make([]string, 0, len(items))
	for _, item := range items {
		for _, key := range []string{"imagePrompt", "prompt", "coverPrompt", "image_prompt", "cover_prompt", "result", "content"} {
			if value, ok := item[key].(string); ok && strings.TrimSpace(value) != "" {
				prompts = append(prompts, strings.TrimSpace(value))
				break
			}
		}
	}
	return prompts
}

func (s *ImageService) enhanceCoverPrompt(ctx context.Context, userID int64, req GenerateCoverRequest, imgModel *model.AIImageModel) ([]string, error) {
	baseModelID, err := s.resolveCoverPromptModelID()
	if err != nil {
		return nil, err
	}
	maxTokens := 1200 + req.Count*600
	temperature := 0.7
	result, err := s.aiService.Call(ctx, userID, s.buildCoverPromptEnhancementRequest(req, imgModel), baseModelID, &maxTokens, &temperature, "cover_prompt_enhancement")
	if err != nil {
		return nil, fmt.Errorf("封面提示词优化失败: %w", err)
	}
	return parseCoverPromptResponse(result.Content)
}

// TestCoverPrompt runs the cover prompt enhancement model and returns its raw output.
// It intentionally does not call the image generation API or persist a cover history record.
func (s *ImageService) TestCoverPrompt(ctx context.Context, userID int64, req GenerateCoverRequest) (string, error) {
	if strings.TrimSpace(req.NovelTitle) == "" && strings.TrimSpace(req.Prompt) == "" && strings.TrimSpace(req.NovelDescription) == "" {
		return "", errors.New("请输入小说名称或画面描述")
	}
	if req.Count < 1 {
		req.Count = 1
	} else if req.Count > 4 {
		req.Count = 4
	}

	imgModel, err := s.ResolveImageModel(ctx, req.ModelID)
	if err != nil {
		return "", err
	}
	baseModelID, err := s.resolveCoverPromptModelID()
	if err != nil {
		return "", err
	}
	// Leave enough output budget for inspecting verbose multi-image JSON in full.
	maxTokens := 8000
	temperature := 0.7
	result, err := s.aiService.Call(ctx, userID, s.buildCoverPromptEnhancementRequest(req, imgModel), baseModelID, &maxTokens, &temperature, "cover_prompt_enhancement_test")
	if err != nil {
		return "", fmt.Errorf("封面提示词测试失败: %w", err)
	}
	return result.Content, nil
}

func (s *ImageService) GenerateCover(ctx context.Context, userID int64, req GenerateCoverRequest) (*GenerateCoverResponse, error) {
	s.EnsureImageModelSchema()

	if strings.TrimSpace(req.NovelTitle) == "" && strings.TrimSpace(req.Prompt) == "" && strings.TrimSpace(req.NovelDescription) == "" {
		return nil, errors.New("请输入小说名称或画面描述")
	}

	count := req.Count
	if count < 1 {
		count = 1
	} else if count > 4 {
		count = 4
	}
	// Pass the normalized quantity to the prompt model as well as the image API.
	req.Count = count

	imgModel, err := s.ResolveImageModel(ctx, req.ModelID)
	if err != nil {
		return nil, err
	}

	costPerImage := imgModel.CostCredits
	if costPerImage <= 0 {
		costPerImage = 5000
	}
	totalCost := costPerImage * float64(count)

	// Check balance
	if !s.aiService.HasEnoughBalance(userID, totalCost) {
		return nil, fmt.Errorf("字数点余额不足，生成 %d 张封面需要 %.0f 字数点", count, totalCost)
	}

	resolvedSize := s.ResolveAspectRatioSize(req.AspectRatio, imgModel.SupportedSizes)
	prompts, err := s.enhanceCoverPrompt(ctx, userID, req, imgModel)
	if err != nil {
		return nil, err
	}
	if prefix := strings.TrimSpace(imgModel.PromptTemplate); prefix != "" {
		for i := range prompts {
			prompts[i] = prefix + " " + prompts[i]
		}
	}
	finalPrompt := strings.Join(prompts, "\n\n")

	apiKey, baseURL := s.resolveModelAPI(imgModel)
	if strings.TrimSpace(apiKey) == "" {
		return nil, errors.New("图片生成服务未配置 API Key，请在管理后台配置")
	}

	// Perform image generation
	imageURLs, err := s.callImageGenerationForPrompts(ctx, imgModel, baseURL, apiKey, prompts, resolvedSize, count)
	if err != nil {
		return nil, fmt.Errorf("图片生成失败: %w", err)
	}

	if len(imageURLs) == 0 {
		return nil, errors.New("模型未返回有效图片结果")
	}
	displayPrompts := make([]string, len(imageURLs))
	for i := range displayPrompts {
		displayPrompts[i] = prompts[i%len(prompts)]
	}

	// 部分子请求失败时只返回少于 count 的 URL，按实际成功数量计费，
	// 全部失败时已在上方走错误路径，不会扣费。
	totalCost = costPerImage * float64(len(imageURLs))

	// Deduct user credits
	taskName := fmt.Sprintf("AI小说封面生成: 《%s》 (x%d张)", req.NovelTitle, len(imageURLs))
	if err := s.aiService.Consume(userID, totalCost, imgModel.DisplayName, 0, 0, taskName); err != nil {
		fmt.Printf("[ImageService] Deduct credit error: %v\n", err)
	}

	// Generation history retains the returned image URLs for revisiting results.
	// It does not create a local cover asset; that only happens after ApplyCoverToNovel.
	urlsJSON, _ := json.Marshal(imageURLs)
	history := model.NovelCoverHistory{
		UserID:           userID,
		NovelID:          req.NovelID,
		NovelTitle:       req.NovelTitle,
		NovelDescription: req.NovelDescription,
		Prompt:           req.Prompt,
		EnhancedPrompt:   finalPrompt,
		ModelID:          imgModel.ModelID,
		ImageURLs:        string(urlsJSON),
		AspectRatio:      req.AspectRatio,
		CostCredits:      totalCost,
		Status:           "SUCCESS",
		CreatedAt:        time.Now(),
	}
	_ = s.db.Create(&history).Error

	return &GenerateCoverResponse{
		ImageURLs:      imageURLs,
		Prompts:        displayPrompts,
		Prompt:         req.Prompt,
		EnhancedPrompt: finalPrompt,
		ModelID:        imgModel.ModelID,
		ModelName:      imgModel.DisplayName,
		CostCredits:    totalCost,
		HistoryID:      history.ID,
		CreatedAt:      history.CreatedAt.Format("2006-01-02 15:04:05"),
	}, nil
}

func (s *ImageService) resolveModelAPI(m *model.AIImageModel) (string, string) {
	apiKey := strings.TrimSpace(m.APIKey)
	baseURL := strings.TrimSpace(m.APIBaseURL)

	if apiKey == "" {
		apiKey = strings.TrimSpace(s.aiService.SystemConfig("ai_api_key", ""))
	}
	if baseURL == "" {
		baseURL = strings.TrimSpace(s.aiService.SystemConfig("ai_api_base_url", "https://api.siliconflow.cn/v1"))
	}
	return apiKey, baseURL
}

func (s *ImageService) callImageGenerationForPrompts(ctx context.Context, m *model.AIImageModel, baseURL, apiKey string, prompts []string, size string, count int) ([]string, error) {
	if len(prompts) == 0 {
		return nil, errors.New("未获取到有效的封面提示词")
	}
	if len(prompts) == 1 {
		return s.callImageGeneration(ctx, m, baseURL, apiKey, prompts[0], size, count)
	}

	// 多条提示词按图片顺序各生成一张；数量不足时循环复用提示词。
	results := make([]string, count)
	var wg sync.WaitGroup
	var firstErr error
	var errMu sync.Mutex
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			urls, err := s.callImageGeneration(ctx, m, baseURL, apiKey, prompts[index%len(prompts)], size, 1)
			if err != nil {
				errMu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				errMu.Unlock()
				return
			}
			if len(urls) > 0 {
				results[index] = urls[0]
			}
		}(i)
	}
	wg.Wait()
	collected := make([]string, 0, count)
	for _, url := range results {
		if strings.TrimSpace(url) != "" {
			collected = append(collected, url)
		}
	}
	if len(collected) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return collected, nil
}

func (s *ImageService) callImageGeneration(ctx context.Context, m *model.AIImageModel, baseURL, apiKey, prompt, size string, count int) ([]string, error) {
	endpoint := strings.TrimRight(baseURL, "/")
	if !strings.HasSuffix(endpoint, "/images/generations") {
		if !strings.Contains(endpoint, "/v1") && !strings.Contains(endpoint, "/api") {
			endpoint += "/v1"
		}
		endpoint += "/images/generations"
	}

	// Try single batch request first
	payload := map[string]any{
		"model":           m.ModelID,
		"prompt":          prompt,
		"n":               count,
		"size":            size,
		"response_format": "url",
	}

	resUrls, err := s.doImageRequest(ctx, endpoint, apiKey, payload)
	if err == nil && len(resUrls) == count {
		return resUrls, nil
	}

	// Fallback to concurrent requests if batch failed or returned fewer images
	if count > 1 && (err != nil || len(resUrls) < count) {
		var wg sync.WaitGroup
		results := make([]string, count)
		errs := make([]error, count)

		for i := 0; i < count; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				singlePayload := map[string]any{
					"model":           m.ModelID,
					"prompt":          prompt,
					"n":               1,
					"size":            size,
					"response_format": "url",
				}
				singleUrls, singleErr := s.doImageRequest(ctx, endpoint, apiKey, singlePayload)
				if singleErr != nil {
					errs[idx] = singleErr
				} else if len(singleUrls) > 0 {
					results[idx] = singleUrls[0]
				}
			}(i)
		}
		wg.Wait()

		collected := make([]string, 0, count)
		for _, u := range results {
			if strings.TrimSpace(u) != "" {
				collected = append(collected, u)
			}
		}
		if len(collected) > 0 {
			return collected, nil
		}
		if err != nil {
			return nil, err
		}
		if errs[0] != nil {
			return nil, errs[0]
		}
	}

	if err != nil {
		return nil, err
	}
	return resUrls, nil
}

func (s *ImageService) doImageRequest(ctx context.Context, endpoint, apiKey string, payload map[string]any) ([]string, error) {
	data, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errObj struct {
			Error struct {
				Message string `json:"message"`
				Type    string `json:"type"`
			} `json:"error"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &errObj)
		msg := errObj.Error.Message
		if msg == "" {
			msg = errObj.Message
		}
		if msg == "" {
			msg = string(body)
			if len(msg) > 300 {
				msg = msg[:300]
			}
		}
		return nil, fmt.Errorf("API 错误 (HTTP %d): %s", resp.StatusCode, msg)
	}

	var parsed struct {
		Data []struct {
			URL     string `json:"url"`
			B64JSON string `json:"b64_json"`
		} `json:"data"`
	}

	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("解析图片结果失败: %w", err)
	}

	var urls []string
	for _, item := range parsed.Data {
		if strings.TrimSpace(item.URL) != "" {
			urls = append(urls, strings.TrimSpace(item.URL))
		} else if strings.TrimSpace(item.B64JSON) != "" {
			urls = append(urls, "data:image/png;base64,"+strings.TrimSpace(item.B64JSON))
		}
	}

	return urls, nil
}

func (s *ImageService) GetCoverHistory(ctx context.Context, userID int64, page, size int) ([]model.NovelCoverHistory, int64, error) {
	s.EnsureImageModelSchema()
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 50 {
		size = 20
	}
	offset := (page - 1) * size

	var list []model.NovelCoverHistory
	var total int64

	db := s.db.WithContext(ctx).Model(&model.NovelCoverHistory{}).Where("user_id = ?", userID)
	db.Count(&total)

	err := db.Order("created_at DESC").Offset(offset).Limit(size).Find(&list).Error
	return list, total, err
}

func (s *ImageService) ApplyCoverToNovel(ctx context.Context, userID int64, novelID int64, imageURL string) error {
	s.EnsureImageModelSchema()
	if strings.TrimSpace(imageURL) == "" {
		return errors.New("封面图片地址不能为空")
	}

	var count int64
	err := s.db.WithContext(ctx).
		Table("novels").
		Where("id = ? AND (author_id = ? OR created_by = ?)", novelID, userID, userID).
		Count(&count).Error
	if err != nil || count == 0 {
		return errors.New("小说不存在或无权操作该小说")
	}

	imageData, mimeType, err := s.downloadCoverImage(ctx, imageURL)
	if err != nil {
		return err
	}
	asset := map[string]any{
		"novel_id":   novelID,
		"user_id":    userID,
		"mime_type":  mimeType,
		"image_data": imageData,
		"updated_at": time.Now(),
	}
	if err := s.db.WithContext(ctx).Table("novel_cover_assets").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "novel_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"user_id", "mime_type", "image_data", "updated_at"}),
	}).Create(asset).Error; err != nil {
		return err
	}
	return s.db.WithContext(ctx).Table("novels").Where("id = ?", novelID).
		Update("cover_image_url", fmt.Sprintf("/api/novels/%d/cover-image", novelID)).Error
}

func (s *ImageService) downloadCoverImage(ctx context.Context, imageURL string) ([]byte, string, error) {
	raw := strings.TrimSpace(imageURL)
	if strings.HasPrefix(raw, "data:") {
		comma := strings.IndexByte(raw, ',')
		if comma < 0 {
			return nil, "", errors.New("封面图片数据格式无效")
		}
		meta, encoded := raw[5:comma], raw[comma+1:]
		if !strings.Contains(meta, ";base64") {
			return nil, "", errors.New("封面图片数据必须为 base64 格式")
		}
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, "", errors.New("封面图片数据解码失败")
		}
		if len(data) == 0 || len(data) > 20*1024*1024 {
			return nil, "", errors.New("封面图片大小无效")
		}
		mimeType := strings.Split(meta, ";")[0]
		if mimeType == "" {
			mimeType = http.DetectContentType(data)
		}
		return data, mimeType, nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, "", errors.New("封面图片地址无效")
	}
	if err := validatePublicImageHost(u.Hostname()); err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", errors.New("封面图片请求失败")
	}
	client := *s.client
	client.Transport = pinnedPublicImageTransport()
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if err := validatePublicImageHost(next.URL.Hostname()); err != nil {
			return err
		}
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("下载封面图片失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("下载封面图片失败: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 20*1024*1024+1))
	if err != nil || len(data) == 0 {
		return nil, "", errors.New("读取封面图片失败")
	}
	if len(data) > 20*1024*1024 {
		return nil, "", errors.New("封面图片不能超过 20MB")
	}
	mimeType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if strings.Contains(mimeType, ";") {
		mimeType = strings.Split(mimeType, ";")[0]
	}
	if !strings.HasPrefix(mimeType, "image/") {
		mimeType = http.DetectContentType(data)
	}
	return data, mimeType, nil
}

func validatePublicImageHost(host string) error {
	_, err := resolvePublicImageHost(host)
	return err
}

// resolvePublicImageHost validates that host is (or resolves only to) a public
// IP and returns the IP to connect to, so the checked address and the dialed
// address are the same.
func resolvePublicImageHost(host string) (net.IP, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return nil, errors.New("封面图片地址无效")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedImageIP(ip) {
			return nil, errors.New("不允许访问内网或本机地址")
		}
		return ip, nil
	}
	resolved, err := net.LookupIP(host)
	if err != nil || len(resolved) == 0 {
		return nil, errors.New("封面图片地址无法解析")
	}
	for _, candidate := range resolved {
		if isBlockedImageIP(candidate) {
			return nil, errors.New("不允许访问内网或本机地址")
		}
	}
	return resolved[0], nil
}

// pinnedPublicImageTransport guards against DNS rebinding: every TCP dial
// re-resolves the target host and connects to a validated public IP directly.
// TLS SNI and certificate verification still use the original URL hostname.
func pinnedPublicImageTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DisableKeepAlives = true
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		dialHost := host
		if ip := net.ParseIP(host); ip != nil {
			if isBlockedImageIP(ip) {
				return nil, errors.New("不允许访问内网或本机地址")
			}
		} else {
			ip, err := resolvePublicImageHost(host)
			if err != nil {
				return nil, err
			}
			dialHost = ip.String()
		}
		dialer := &net.Dialer{Timeout: 30 * time.Second}
		return dialer.DialContext(ctx, network, net.JoinHostPort(dialHost, port))
	}
	return transport
}

func isBlockedImageIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

func (s *ImageService) GetNovelCover(ctx context.Context, userID, novelID int64) ([]byte, string, error) {
	s.EnsureImageModelSchema()
	var asset struct {
		UserID    int64
		MimeType  string
		ImageData []byte
	}
	err := s.db.WithContext(ctx).Table("novel_cover_assets").
		Select("user_id, mime_type, image_data").Where("novel_id = ?", novelID).Take(&asset).Error
	if err != nil || asset.UserID != userID {
		return nil, "", errors.New("封面不存在或无权访问")
	}
	return asset.ImageData, asset.MimeType, nil
}

func (s *ImageService) GetNovelCoverPublic(ctx context.Context, novelID int64) ([]byte, string, error) {
	s.EnsureImageModelSchema()
	var asset struct {
		MimeType  string
		ImageData []byte
	}
	query := s.db.WithContext(ctx).Table("novel_cover_assets a").
		Select("a.mime_type, a.image_data").Where("a.novel_id = ?", novelID)
	if s.schema.ColumnExists("novels", "is_public") {
		query = query.Joins("JOIN novels n ON n.id = a.novel_id").Where("COALESCE(n.is_public, 0) = 1")
	}
	err := query.Take(&asset).Error
	if err != nil {
		return nil, "", errors.New("封面不存在")
	}
	return asset.ImageData, asset.MimeType, nil
}
