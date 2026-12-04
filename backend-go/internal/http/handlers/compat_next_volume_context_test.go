package handlers

import (
	"strings"
	"testing"
)

func TestFormatNextVolumeContinuationSnapshotIncludesActualStoryState(t *testing.T) {
	snapshot := nextVolumeContinuationSnapshot{
		chapters: []map[string]any{
			{
				"chapter_number": 59,
				"title":          "旧局收束",
				"summary":        "主角拿到城防图，但尚未确认内应身份。",
				"content":        "主角把城防图藏好，决定连夜追查内应。",
			},
			{
				"chapter_number": 60,
				"title":          "城门将开",
				"summary":        "敌军提前抵达，盟友在城门前失踪。",
				"content":        "天亮前，敌军旗帜已经出现在城外，盟友却没有按约出现。",
			},
		},
		chapterOutlines: []map[string]any{
			{"chapter_in_volume": 29, "global_chapter_number": 59, "direction": "旧局收束，主角拿到城防图。", "key_plot_points": "城防图、内应线索"},
			{"chapter_in_volume": 30, "global_chapter_number": 60, "direction": "城门将开，敌军提前抵达。", "key_plot_points": "盟友失踪、城外敌军"},
		},
		characterStates: []map[string]any{
			{"character_name": "林川", "location": "北城门", "realm": "三境", "alive": true},
			{"character_name": "周策", "location": "地牢", "alive": false},
		},
		relationships: []map[string]any{
			{"character_a": "林川", "character_b": "顾青", "description": "互相试探但仍需合作"},
		},
		openQuests: []map[string]any{
			{"quest_id": "寻找内应", "description": "确认泄露城防图的内应", "status": "OPEN"},
			{"quest_id": "旧债", "description": "已经完成的旧任务", "status": "RESOLVED"},
		},
		foreshadowingRows: []map[string]any{
			{"content": "盟友失踪前留下半枚铜钱", "status": "PLANTED"},
			{"content": "已经回收的伏笔", "status": "RESOLVED"},
		},
	}

	context := formatNextVolumeContinuationSnapshot(snapshot)
	for _, expected := range []string{
		"【上一卷实际章节进展】",
		"第60章《城门将开》",
		"【上一卷最新三十章章纲（完整）】",
		"\"global_chapter_number\":60",
		"【上一卷结尾正文】",
		"林川 | 北城门 | 三境",
		"周策 | 已死亡",
		"互相试探但仍需合作",
		"确认泄露城防图的内应",
		"盟友失踪前留下半枚铜钱",
	} {
		if !strings.Contains(context, expected) {
			t.Fatalf("expected continuation context to contain %q, got:\n%s", expected, context)
		}
	}
	for _, excluded := range []string{"已经完成的旧任务", "已经回收的伏笔"} {
		if strings.Contains(context, excluded) {
			t.Fatalf("resolved item %q should not be included, got:\n%s", excluded, context)
		}
	}
	if first := strings.Index(context, "第59章《旧局收束》"); first < 0 || first > strings.Index(context, "第60章《城门将开》") {
		t.Fatalf("chapter progress should remain chronological, got:\n%s", context)
	}
}

func TestFormatNextVolumeContinuationSnapshotFallsBackWhenEmpty(t *testing.T) {
	context := formatNextVolumeContinuationSnapshot(nextVolumeContinuationSnapshot{})
	if !strings.Contains(context, "未检测到已写正文或抽取状态") {
		t.Fatalf("unexpected empty snapshot fallback: %s", context)
	}
}

func TestFormatNextVolumeContinuationSnapshotKeepsCompleteOutlineAndProse(t *testing.T) {
	fullOutline := strings.Repeat("完整章纲内容", 400)
	fullProse := strings.Repeat("完整正文内容", 400)
	context := formatNextVolumeContinuationSnapshot(nextVolumeContinuationSnapshot{
		chapters: []map[string]any{{
			"chapter_number": 30,
			"title":          "卷末",
			"content":        fullProse,
		}},
		chapterOutlines: []map[string]any{{
			"global_chapter_number": 30,
			"direction":             fullOutline,
		}},
	})
	for _, expected := range []string{fullOutline, fullProse} {
		if !strings.Contains(context, expected) {
			t.Fatalf("continuation context unexpectedly truncated")
		}
	}
}

func TestBuildNextVolumeBlueprintPromptPrioritizesWrittenFacts(t *testing.T) {
	handler := &CompatHandler{}
	prompt := handler.buildNextVolumeBlueprintPrompt(
		map[string]any{"id": int64(1), "title": "测试小说", "description": "测试简介", "outline": "全书方向"},
		map[string]any{"plot_structure": "全书方向"},
		[]map[string]any{{
			"volume_number":   1,
			"title":           "第一卷",
			"chapter_start":   1,
			"chapter_end":     30,
			"content_outline": "旧卷蓝图",
		}},
		map[string]any{"nextVolumeIdea": "进入新地图"},
		2,
		31,
		30,
	)

	for _, expected := range []string{
		"上一卷实际写作结果（优先级高于原蓝图）",
		"已写正文及从正文提取的人物状态、关系、未完成任务和未回收伏笔属于既成事实",
		"进入新地图",
		"只生成下一卷",
	} {
		if !strings.Contains(prompt, expected) {
			t.Fatalf("expected prompt to contain %q, got:\n%s", expected, prompt)
		}
	}
}

func TestNextVolumeBlueprintUsesEarlyHandoffInsteadOfPlannedEnd(t *testing.T) {
	handler := &CompatHandler{}
	unexecutedPlan := "旧卷从81章开始的未写剧情和原定卷末高潮"
	messages := handler.buildNextVolumeBlueprintMessages(
		map[string]any{"id": int64(1), "title": "测试小说", "description": "测试简介", "outline": "全书方向"},
		map[string]any{"plot_structure": "全书方向"},
		[]map[string]any{{"volume_number": 1, "title": "第一卷", "chapter_start": 1, "chapter_end": 100, "content_outline": unexecutedPlan}},
		map[string]any{}, 2, 81, 30,
	)
	if len(messages) != 2 {
		t.Fatalf("expected two prompt messages, got %d", len(messages))
	}
	for _, expected := range []string{"章节：1-80", "提前结束上一卷（原计划到第100章）", "未自动发生", "已解决冲突"} {
		if !strings.Contains(messages[1].Content+messages[0].Content, expected) {
			t.Fatalf("handoff prompt missing %q:\n%s\n%s", expected, messages[0].Content, messages[1].Content)
		}
	}
	if strings.Contains(messages[1].Content, "章节：1-100") {
		t.Fatalf("old planned boundary leaked as the active handoff: %s", messages[1].Content)
	}
	if strings.Contains(messages[1].Content, unexecutedPlan) {
		t.Fatalf("unexecuted old-volume blueprint leaked into the next-volume prompt: %s", messages[1].Content)
	}
	if !strings.Contains(messages[1].Content, "未执行计划不作为下一卷剧情依据") {
		t.Fatalf("early handoff must explain why the old plan is omitted: %s", messages[1].Content)
	}
}

func TestNextVolumeBlueprintOmitsUnexecutedPlanAfterVolumeAlreadyClosed(t *testing.T) {
	handler := &CompatHandler{}
	unexecutedPlan := "旧卷未执行的后续剧情"
	messages := handler.buildNextVolumeBlueprintMessages(
		map[string]any{"id": int64(1), "title": "测试小说", "description": "测试简介", "outline": "全书方向"},
		map[string]any{"plot_structure": "全书方向"},
		[]map[string]any{{"id": int64(10), "volume_number": 1, "title": "第一卷", "chapter_start": 1, "chapter_end": 80, "content_outline": unexecutedPlan}},
		map[string]any{"forceCloseCurrentVolume": true, "forceCloseVolumeId": int64(10)}, 2, 81, 30,
	)
	if len(messages) != 2 {
		t.Fatalf("expected two prompt messages, got %d", len(messages))
	}
	if strings.Contains(messages[1].Content, unexecutedPlan) {
		t.Fatalf("closed volume's unexecuted plan leaked into the next-volume prompt: %s", messages[1].Content)
	}
	if !strings.Contains(messages[1].Content, "本次按提前结束本卷处理") {
		t.Fatalf("explicit early-close request was not reflected in the handoff: %s", messages[1].Content)
	}
}

func TestNextVolumeOutlineSnapshotLabelsPlansAsNonFacts(t *testing.T) {
	context := formatNextVolumeContinuationSnapshot(nextVolumeContinuationSnapshot{
		chapterOutlines: []map[string]any{{"global_chapter_number": 80, "direction": "正文实际走向"}},
	})
	if !strings.Contains(context, "规划参考") || !strings.Contains(context, "以实际正文为准") {
		t.Fatalf("written outlines must be labeled as plans, got: %s", context)
	}
}

func TestNextVolumeDoesNotReintroduceOlderUnexecutedBlueprints(t *testing.T) {
	handler := &CompatHandler{}
	for _, forceClose := range []bool{false, true} {
		messages := handler.buildNextVolumeBlueprintMessages(
			map[string]any{"id": int64(1)}, nil,
			[]map[string]any{
				{"id": int64(10), "volume_number": 1, "chapter_start": 1, "chapter_end": 40, "content_outline": "第一卷原计划第41-100章的未执行高潮"},
				{"id": int64(20), "volume_number": 2, "chapter_start": 41, "chapter_end": 70, "content_outline": "第二卷蓝图"},
			},
			map[string]any{"forceCloseCurrentVolume": forceClose, "forceCloseVolumeId": int64(20)},
			3, 71, 30,
		)
		if strings.Contains(messages[1].Content, "第一卷原计划第41-100章的未执行高潮") {
			t.Fatal("an older volume's abandoned ending returned to the planning context")
		}
		if !forceClose && !strings.Contains(messages[1].Content, "第二卷蓝图") {
			t.Fatal("ordinary handoff should retain the immediate previous blueprint as planning reference")
		}
	}
}

func TestBuildNextVolumeBlueprintMessagesSeparatesSystemAndRuntimeContext(t *testing.T) {
	handler := &CompatHandler{}
	messages := handler.buildNextVolumeBlueprintMessages(
		map[string]any{"id": int64(1), "title": "测试小说", "description": "测试简介", "outline": "全书方向"},
		map[string]any{"plot_structure": "全书方向"},
		[]map[string]any{{"volume_number": 1, "title": "第一卷", "chapter_start": 1, "chapter_end": 30, "content_outline": "旧卷蓝图"}},
		map[string]any{"nextVolumeIdea": "进入新地图"},
		2, 31, 30,
	)
	if len(messages) != 2 || messages[0].Role != "system" || messages[1].Role != "user" {
		t.Fatalf("expected system and user messages, got %#v", messages)
	}
	if strings.Contains(messages[0].Content, "测试小说") || strings.Contains(messages[0].Content, "进入新地图") {
		t.Fatalf("system message should not contain runtime data: %s", messages[0].Content)
	}
	for _, expected := range []string{"测试小说", "全书方向", "旧卷蓝图", "进入新地图", "下一卷：第2卷"} {
		if !strings.Contains(messages[1].Content, expected) {
			t.Fatalf("runtime context missing %q: %s", expected, messages[1].Content)
		}
	}
}

func TestAgenticContinuationInstructionIncludesPrefixAndRequirement(t *testing.T) {
	handler := &CompatHandler{}
	prompt := handler.agenticContinuationInstruction(12, "林川推开城门，发现门后没有守军。", "先让主角确认城内异常，再引出新的追兵。")

	for _, expected := range []string{
		"【局部续写任务】",
		"这是第12章的局部续写",
		"林川推开城门，发现门后没有守军。",
		"先让主角确认城内异常，再引出新的追兵。",
		"只输出新增的后续小说正文",
	} {
		if !strings.Contains(prompt, expected) {
			t.Fatalf("continuation instruction missing %q: %s", expected, prompt)
		}
	}
}

func TestAgenticContinuationInstructionAllowsEmptyPrefix(t *testing.T) {
	handler := &CompatHandler{}
	prompt := handler.agenticContinuationInstruction(1, "", "")

	if !strings.Contains(prompt, "【当前章节已写正文（续写起点之前）】") {
		t.Fatalf("empty prefix should still be labeled in continuation prompt: %s", prompt)
	}
	if strings.Contains(prompt, "【本次续写要求】") {
		t.Fatalf("empty requirement should not add an empty requirement block: %s", prompt)
	}
}

func TestParseNextVolumeBlueprintUsesFirstVolumeMarkdownFormat(t *testing.T) {
	response := `# 第2卷蓝图：暗潮

## 一、卷概览
- 本卷阶段目标：进入新地图

## 三、结构与节奏图（含事件构思）
### 起（第31章—第35章）
- 事件构思：盟友和主角目标发生碰撞

## 十四、卷末钩子
新的规则门在远方开启。`
	plans, err := parseConfirmedVolumePlans(response, 1)
	if err != nil || len(plans) != 1 {
		t.Fatalf("unexpected markdown blueprint parse result: %v %#v", err, plans)
	}
	content := asString(plans[0]["contentOutline"])
	for _, expected := range []string{"# 第2卷蓝图：暗潮", "盟友和主角目标发生碰撞", "新的规则门在远方开启"} {
		if !strings.Contains(content, expected) {
			t.Fatalf("markdown blueprint content lost %q: %s", expected, content)
		}
	}
}

func TestParseNextVolumeBlueprintAcceptsMarkdownWithoutVolumeHeading(t *testing.T) {
	response := `## 一、卷概览
- 本卷阶段目标：进入新地图并查清盟友失踪的原因。

## 三、结构与节奏图（含事件构思）
### 起（第31章—第35章）
- 事件构思：盟友和主角的目标发生碰撞。

## 十四、卷末钩子
新的规则门在远方开启。`

	plans, err := parseConfirmedVolumePlans(response, 1)
	if err != nil || len(plans) != 1 {
		t.Fatalf("markdown without a volume heading should still produce one plan: %v %#v", err, plans)
	}
	content := asString(plans[0]["contentOutline"])
	for _, expected := range []string{"## 一、卷概览", "盟友和主角的目标发生碰撞", "新的规则门在远方开启"} {
		if !strings.Contains(content, expected) {
			t.Fatalf("markdown fallback lost %q: %s", expected, content)
		}
	}
}

func TestParseNextVolumeBlueprintIgnoresReasoningBeforeMarkdown(t *testing.T) {
	response := `<think>先分析输出格式：{"draft": true，不能把这段分析当成结果。</think>
# 下一卷蓝图：暗潮

## 一、卷概览
本卷承接城门失守后的真实局面。

## 十四、卷末钩子
敌军真正的目标浮出水面。`

	plans, err := parseConfirmedVolumePlans(response, 1)
	if err != nil || len(plans) != 1 {
		t.Fatalf("reasoning-prefixed markdown should produce one plan: %v %#v", err, plans)
	}
	content := asString(plans[0]["contentOutline"])
	if strings.Contains(content, "draft") || !strings.Contains(content, "敌军真正的目标浮出水面") {
		t.Fatalf("reasoning text should be removed from the saved blueprint: %s", content)
	}
}

func TestParseNextVolumeBlueprintAcceptsLegacyIdeaFrameworkMarkdown(t *testing.T) {
	response := `# 第__卷构思框架

## 二、下一卷框架
### 卷基本信息
- 建议卷名：暗潮
- 章节范围：第16章—第30章

### 卷主题
主角必须在真相和盟友之间做出选择。

### 卷核心冲突
多方目标发生碰撞，上一卷的选择开始反噬。

### 卷末状态
旧问题没有消失，新的敌人已经现身。`

	plans, err := parseConfirmedVolumePlans(response, 1)
	if err != nil || len(plans) != 1 {
		t.Fatalf("legacy idea-framework markdown should produce one plan: %v %#v", err, plans)
	}
	if !strings.Contains(asString(plans[0]["contentOutline"]), "上一卷的选择开始反噬") {
		t.Fatalf("legacy markdown content was not preserved: %#v", plans[0])
	}
}

func TestParseNextVolumeBlueprintMarkdownAllowsUnnamedContent(t *testing.T) {
	response := "```markdown\n## 卷概览\n主角接住上一卷结尾的真实局面。\n\n## 卷末钩子\n新的敌人已经出现。\n```"
	plan, err := parseNextVolumeBlueprintMarkdown(response, 2)
	if err != nil {
		t.Fatalf("unnamed Markdown blueprint should parse: %v", err)
	}
	if got := asString(plan["title"]); got != "第2卷" {
		t.Fatalf("unnamed blueprint should use the volume number, got %q", got)
	}
	content := asString(plan["contentOutline"])
	if strings.Contains(content, "```") || !strings.Contains(content, "新的敌人已经出现") {
		t.Fatalf("Markdown content should be stored without wrapper fences: %s", content)
	}
}

func TestParseNextVolumeBlueprintMarkdownReadsOptionalTitleWithoutJSON(t *testing.T) {
	response := "卷名：暗潮\n\n## 卷主题：真相与代价。\n\n## 卷内容\n主角进入新地图。"
	plan, err := parseNextVolumeBlueprintMarkdown(response, 2)
	if err != nil {
		t.Fatalf("Markdown blueprint with optional title should parse: %v", err)
	}
	if got := asString(plan["title"]); got != "暗潮" {
		t.Fatalf("unexpected optional Markdown title: %q", got)
	}
	if got := asString(plan["theme"]); got != "真相与代价。" {
		t.Fatalf("unexpected Markdown theme: %q", got)
	}
}

func TestParseFirstVolumeBlueprintUsesMarkdownWithoutAName(t *testing.T) {
	response := "```markdown\n# 第1卷蓝图：[卷名]\n\n## 一、卷概览\n本卷从主角被迫接手旧案开始。\n\n## 八、卷末钩子\n旧案背后出现新的问题。\n```"
	plan, err := parseMarkdownVolumeBlueprint(response, 1)
	if err != nil {
		t.Fatalf("first-volume Markdown blueprint should parse: %v", err)
	}
	if got := asString(plan["title"]); got != "第1卷" {
		t.Fatalf("unnamed first volume should use the volume number, got %q", got)
	}
	content := asString(plan["contentOutline"])
	if strings.Contains(content, "```") || !strings.Contains(content, "旧案背后出现新的问题") {
		t.Fatalf("first-volume Markdown content should be preserved without fences: %s", content)
	}
}

func TestBuildCurrentVolumeRegenerationPromptKeepsSpecifiedVolumeScope(t *testing.T) {
	handler := &CompatHandler{}
	prompt := handler.buildConfirmedOutlineVolumePrompt(
		map[string]any{"title": "测试小说", "description": "测试简介", "outline": "全书方向"},
		map[string]any{"plot_structure": "全书方向"},
		map[string]any{
			"currentVolumeOnly":            true,
			"generationMode":               "current_volume",
			"currentVolumeNumber":          3,
			"currentVolumeChapterCount":    40,
			"existingVolumeWritingContext": "第81章已经发生的事实",
		},
		1,
		0,
	)

	for _, expected := range []string{
		"当前卷：第3卷",
		`"title": "第3卷：卷名"`,
		"当前卷已经写出的既成事实",
		"第81章已经发生的事实",
		"卷号和章节范围保持不变",
		"已写正文、人物状态、关系、任务和伏笔均不可推翻",
	} {
		if !strings.Contains(prompt, expected) {
			t.Fatalf("expected regeneration prompt to contain %q, got:\n%s", expected, prompt)
		}
	}
}

func TestBuildCurrentVolumePreviewMessagesSeparateInstructionsFromContext(t *testing.T) {
	handler := &CompatHandler{}
	messages := handler.buildCurrentVolumePreviewMessages(
		map[string]any{
			"title":                 "测试小说",
			"description":           "测试简介",
			"target_total_chapters": 30,
		},
		"完整全书大纲",
		"看点预测内容",
		"第一卷角色档案内容",
		"原第一卷蓝图",
		map[string]any{"userRequirement": "加强开篇冲突"},
	)

	if len(messages) != 2 {
		t.Fatalf("expected two messages, got %d", len(messages))
	}
	if messages[0].Role != "system" || messages[1].Role != "user" {
		t.Fatalf("expected system instruction then user context, got %#v", messages)
	}
	for _, unexpected := range []string{"测试小说", "完整全书大纲", "{{"} {
		if strings.Contains(messages[0].Content, unexpected) {
			t.Fatalf("instruction message should not contain %q, got:\n%s", unexpected, messages[0].Content)
		}
	}
	for _, expected := range []string{"测试小说", "测试简介", "完整全书大纲", "看点预测内容", "第一卷角色档案内容", "原第一卷蓝图", "加强开篇冲突"} {
		if !strings.Contains(messages[1].Content, expected) {
			t.Fatalf("context message should contain %q, got:\n%s", expected, messages[1].Content)
		}
	}
}
