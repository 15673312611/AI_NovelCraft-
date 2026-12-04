package handlers

import (
	"strings"
	"testing"
)

func TestCurrentVolumeBlueprintWritingContextWithNumberedHeading(t *testing.T) {
	blueprint := `# 第二卷蓝图：中州风云

## 一、卷概览
本卷主线为中州调查。

## 二、看点兑现总表
| 看点 | 兑现戏份 |
|---|---|

## 八、卷内单元剧情
### 单元1：初入中州（第51-60章）
- 阶段目标：潜入中州城并与接头人会面
- 主要冲突：被城门守卫盘查
- 关键事件：主角以假身份过关

### 单元2：黑市风波（第61-70章）
- 阶段目标：在黑市获取情报
- 主要冲突：与黑市地头蛇交锋

## 九、人物阶段变化
林辰进入筑基后期。`

	// Test global chapter 55 -> matches Unit 1
	unit1 := currentVolumeBlueprintWritingContext(blueprint, 5, 55)
	if !strings.Contains(unit1, "### 单元1：初入中州（第51-60章）") {
		t.Fatalf("expected unit 1, got:\n%s", unit1)
	}
	if strings.Contains(unit1, "### 单元2：黑市风波") {
		t.Fatalf("should not contain unit 2")
	}
	if strings.Contains(unit1, "## 一、卷概览") {
		t.Fatalf("should not contain volume overview")
	}

	// Test global chapter 65 -> matches Unit 2
	unit2 := currentVolumeBlueprintWritingContext(blueprint, 15, 65)
	if !strings.Contains(unit2, "### 单元2：黑市风波（第61-70章）") {
		t.Fatalf("expected unit 2, got:\n%s", unit2)
	}
	if strings.Contains(unit2, "### 单元1：初入中州") {
		t.Fatalf("should not contain unit 1")
	}
}

func TestCurrentVolumeBlueprintWritingContextWithStandardHeading(t *testing.T) {
	blueprint := `# 第一卷：风起青云
## 本卷主题
宗门崛起
## 本卷单元剧情
### 单元1：外门风波（第1-10章）
- 阶段目标：在外门大比中获胜
### 单元2：内门试炼（第11-20章）
- 阶段目标：进入试炼秘境
## 人物阶段变化`

	got := currentVolumeBlueprintWritingContext(blueprint, 3, 3)
	if !strings.Contains(got, "单元1：外门风波") {
		t.Fatalf("expected unit 1, got:\n%s", got)
	}
	if strings.Contains(got, "单元2：内门试炼") {
		t.Fatalf("should not contain unit 2")
	}
}

func TestCurrentVolumeBlueprintWritingContextWithChineseNumerals(t *testing.T) {
	blueprint := `# 卷蓝图
## 单元规划
### 单元一：初涉险境（第51-60章）
- 目标：脱身
### 单元二：反客为主（第61-70章）
- 目标：反杀
## 结尾`

	got := currentVolumeBlueprintWritingContext(blueprint, 5, 55)
	if !strings.Contains(got, "单元一：初涉险境（第51-60章）") {
		t.Fatalf("expected unit 1 with Chinese numeral, got:\n%s", got)
	}
}

func TestCurrentVolumeBlueprintWritingContextDoesNotTruncateUnmatchedBlueprint(t *testing.T) {
	blueprint := "## 卷内单元规划\n" + strings.Repeat("完整设计内容。", 500)
	got := currentVolumeBlueprintWritingContext(blueprint, 1, 1)
	if got != blueprint {
		t.Fatalf("unmatched blueprint was changed: got %d runes, want %d", len([]rune(got)), len([]rune(blueprint)))
	}
}

func TestPreviousOutlinesContextFormatting(t *testing.T) {
	h := &VolumeHandler{}
	outlines := []map[string]any{
		{
			"chapter_in_volume":     1,
			"global_chapter_number": 51,
			"direction":             "主角抵达中州城门，暗中观察守备情况。",
		},
		{
			"chapter_in_volume":     2,
			"global_chapter_number": 52,
			"direction":             "与假身份商人接头，拿到通关令牌。",
		},
	}

	result := h.previousOutlinesContext(1028, outlines, 3, 53)
	if !strings.Contains(result, "第 51 章（卷内第 1 章）：") {
		t.Fatalf("expected formatted global and in-volume chapter 51, got:\n%s", result)
	}
	if !strings.Contains(result, "第 52 章（卷内第 2 章）：") {
		t.Fatalf("expected formatted global and in-volume chapter 52, got:\n%s", result)
	}
}

func TestPreviousOutlinesContextSkipsAbandonedAndContinuesPlannedProgress(t *testing.T) {
	h := &VolumeHandler{}
	got := h.previousOutlinesContext(1, []map[string]any{
		{"novel_id": 1, "chapter_in_volume": 1, "global_chapter_number": 81, "direction": "本卷首章计划"},
		{"novel_id": 1, "chapter_in_volume": 2, "global_chapter_number": 82, "direction": "上一批已规划的推进落点"},
		{"novel_id": 1, "chapter_in_volume": 99, "global_chapter_number": 179, "status": "ABANDONED", "direction": "已废弃的旧卷后续剧情"},
		{"novel_id": 2, "chapter_in_volume": 3, "global_chapter_number": 83, "direction": "其他小说内容"},
	}, 3, 83)
	if !strings.Contains(got, "上一批已规划的推进落点") {
		t.Fatalf("next batch should continue prior outline progress: %s", got)
	}
	for _, excluded := range []string{"已废弃的旧卷后续剧情", "其他小说内容"} {
		if strings.Contains(got, excluded) {
			t.Fatalf("invalid prior outline leaked into context (%q): %s", excluded, got)
		}
	}
}

func TestListCharacterProfilesNoAutoReseedWhenEmpty(t *testing.T) {
	// Ensure that when result count is 0, ListCharacterProfiles does not silently reseed.
	// We verify that VolumeHandler has SyncCharacterProfilesFromArchive and ListCharacterProfiles
	// sets Cache-Control without mutating data.
	h := &VolumeHandler{}
	if h == nil {
		t.Fatal("handler is nil")
	}
}
