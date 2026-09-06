package handlers

import "testing"

func TestCurrentVolumeChapterCountHonorsPlannedVolumeCount(t *testing.T) {
	got := currentVolumeChapterCount(
		map[string]any{"planned_volume_count": 3},
		nil,
		nil,
		300,
	)
	if got != 100 {
		t.Fatalf("expected 100 chapters per planned volume, got %d", got)
	}
}

func TestParseConfirmedVolumePlansRepairsLooseQuotes(t *testing.T) {
	input := `[
  {
    "title": "第1卷：月薪三千的司机男友",
    "theme": "女主以月薪三千"包养"男主，信息差拉满。",
    "contentOutline": "苏时柒提出月薪三千"包养"谢倦作挡箭牌。本卷主线推进度约10%。"
  }
]`

	plans, err := parseConfirmedVolumePlans(input, 1)
	if err != nil {
		t.Fatalf("parseConfirmedVolumePlans returned error: %v", err)
	}
	if len(plans) != 1 {
		t.Fatalf("expected 1 plan, got %d", len(plans))
	}
	if got := plans[0]["title"]; got != "第1卷：月薪三千的司机男友" {
		t.Fatalf("unexpected title: %v", got)
	}
	if got := plans[0]["contentOutline"]; got == "" {
		t.Fatalf("contentOutline should not be empty")
	}
}

func TestParseConfirmedVolumePlansMarkdownJSON(t *testing.T) {
	input := "```json\n[{\"title\":\"第1卷\",\"theme\":\"开局\",\"contentOutline\":\"大纲\"}]\n```"
	plans, err := parseConfirmedVolumePlans(input, 2)
	if err != nil {
		t.Fatalf("parseConfirmedVolumePlans returned error: %v", err)
	}
	if len(plans) != 2 {
		t.Fatalf("expected adjusted 2 plans, got %d", len(plans))
	}
	if got := plans[1]["title"]; got != "第2卷" {
		t.Fatalf("unexpected padded title: %v", got)
	}
}

func TestParseConfirmedVolumePlansMissingComma(t *testing.T) {
	// 模拟线上 "invalid character 'ä' after object key:value pair"：字段间缺逗号，
	// 后面紧跟中文键，标准 json.Unmarshal 会失败，需走 loose 兜底。
	input := `[
  {
    "title": "第1卷：开局"
    "theme": "信息差对决"
    "contentOutline": "本卷推进度约10%。"
  }
]`
	plans, err := parseConfirmedVolumePlans(input, 1)
	if err != nil {
		t.Fatalf("parseConfirmedVolumePlans returned error: %v", err)
	}
	if len(plans) != 1 {
		t.Fatalf("expected 1 plan, got %d", len(plans))
	}
	if got := plans[0]["title"]; got != "第1卷：开局" {
		t.Fatalf("unexpected title: %v", got)
	}
	if got := plans[0]["theme"]; got != "信息差对决" {
		t.Fatalf("unexpected theme: %v", got)
	}
}
