package service

import (
	"strings"
	"testing"

	"novel-backend-go/internal/model"
)

func TestParseCoverPromptResponse(t *testing.T) {
	prompt, err := parseCoverPromptResponse("```json\n{\"imagePrompt\":\"cinematic fantasy novel cover\"}\n```")
	if err != nil {
		t.Fatalf("parseCoverPromptResponse returned error: %v", err)
	}
	if len(prompt) != 1 || prompt[0] != "cinematic fantasy novel cover" {
		t.Fatalf("unexpected prompts: %q", prompt)
	}
}

func TestParseCoverPromptResponseRejectsInvalidOutput(t *testing.T) {
	if _, err := parseCoverPromptResponse("A cinematic fantasy novel cover"); err == nil {
		t.Fatal("expected invalid non-JSON output to be rejected")
	}
}

func TestCoverPromptEnhancementRequestContainsFixedJSONSchema(t *testing.T) {
	svc := &ImageService{}
	request := svc.buildCoverPromptEnhancementRequest(
		GenerateCoverRequest{NovelTitle: "星海长明", NovelDescription: "少女穿越星海", AspectRatio: "3:4", Count: 2},
		&model.AIImageModel{DisplayName: "测试图片模型"},
	)
	for _, value := range []string{"星海长明", "少女穿越星海", "需要生成的图片数量：2 张", `"imagePrompt"`} {
		if !strings.Contains(request, value) {
			t.Fatalf("enhancement request is missing %q", value)
		}
	}
}

func TestParseCoverPromptResponseWithThinkTagsAndMarkdown(t *testing.T) {
	content := `<think>用户想生成星海长明的封面，构思宏大的宇宙星空...</think>
好的，为您生成如下封面提示词：
` + "```json\n" + `{"imagePrompt": "8k resolution, cinematic lighting, 少女穿越璀璨星海，身着流光织锦长裙，背景星云绚丽"}` + "\n```"

	prompt, err := parseCoverPromptResponse(content)
	if err != nil {
		t.Fatalf("failed to parse: %v", err)
	}
	if len(prompt) != 1 || !strings.Contains(prompt[0], "少女穿越璀璨星海") {
		t.Fatalf("expected prompt containing '少女穿越璀璨星海', got: %q", prompt)
	}
}

func TestParseCoverPromptResponseFallbackForLongPrompt(t *testing.T) {
	content := "好的，为您生成的封面提示词如下：\n8k resolution, Masterpiece, 史诗级东方玄幻小说封面，白发仙尊踏立于九天雷海之上，手持太古纯阳龙魂古剑，剑身缭绕万丈金色神雷，远景为崩塌的星辰天穹与悬空仙岛，电影级丁达尔体积圣光，极致光影对撞，无任何多余文字"

	prompt, err := parseCoverPromptResponse(content)
	if err != nil {
		t.Fatalf("failed to parse fallback prompt: %v", err)
	}
	if len(prompt) != 1 || !strings.Contains(prompt[0], "史诗级东方玄幻小说封面") {
		t.Fatalf("expected fallback prompt, got: %q", prompt)
	}
}

func TestParseCoverPromptResponseArray(t *testing.T) {
	prompts, err := parseCoverPromptResponse(`[{"imagePrompt":"第一张封面提示词"},{"imagePrompt":"第二张封面提示词"}]`)
	if err != nil {
		t.Fatalf("failed to parse prompt array: %v", err)
	}
	if len(prompts) != 2 || prompts[0] != "第一张封面提示词" || prompts[1] != "第二张封面提示词" {
		t.Fatalf("unexpected prompt array: %#v", prompts)
	}
}

func TestParseCoverPromptResponseWrappedArray(t *testing.T) {
	prompts, err := parseCoverPromptResponse(`{"prompts":[{"index":1,"imagePrompt":"第一张封面提示词"},{"index":2,"imagePrompt":"第二张封面提示词"}]}`)
	if err != nil {
		t.Fatalf("failed to parse wrapped prompt array: %v", err)
	}
	if len(prompts) != 2 || prompts[0] != "第一张封面提示词" || prompts[1] != "第二张封面提示词" {
		t.Fatalf("unexpected wrapped prompt array: %#v", prompts)
	}
}

func TestParseCoverPromptResponseExtractsCompletePromptsFromTruncatedJSON(t *testing.T) {
	content := `{"prompts":[{"index":1,"imagePrompt":"第一张完整提示词"},{"index":2,"imagePrompt":"第二张完整提示词"},{"index":3,"imagePrompt":"第三张被截断`
	prompts, err := parseCoverPromptResponse(content)
	if err != nil {
		t.Fatalf("failed to parse truncated prompt response: %v", err)
	}
	if len(prompts) != 2 || prompts[0] != "第一张完整提示词" || prompts[1] != "第二张完整提示词" {
		t.Fatalf("unexpected prompts from truncated JSON: %#v", prompts)
	}
}
