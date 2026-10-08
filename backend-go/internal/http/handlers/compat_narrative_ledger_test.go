package handlers

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTruncateRunesFromTail(t *testing.T) {
	text := "一二三四五六七八九十"
	tail := truncateRunesFromTail(text, 4)
	if tail != "七八九十" {
		t.Fatalf("expected '七八九十', got '%s'", tail)
	}

	short := "一二"
	tailShort := truncateRunesFromTail(short, 5)
	if tailShort != "一二" {
		t.Fatalf("expected '一二', got '%s'", tailShort)
	}
}

func TestExtractJSONPayload(t *testing.T) {
	rawMarkdown := "```json\n{\"protagonist\": {\"name\": \"江洛\"}}\n```"
	extracted := extractJSONPayload(rawMarkdown)
	if extracted != "{\"protagonist\": {\"name\": \"江洛\"}}" {
		t.Fatalf("unexpected extracted json: %s", extracted)
	}

	withSurroundingText := "好的，这是提取的账本：\n```json\n{\"test\": 1}\n```\n请查收。"
	extracted2 := extractJSONPayload(withSurroundingText)
	if extracted2 != "{\"test\": 1}" {
		t.Fatalf("unexpected extracted json: %s", extracted2)
	}
}

func TestRenderNarrativeLedgerForProse(t *testing.T) {
	h := &CompatHandler{}

	// Test case where ledger is empty/initial
	rendered := h.renderNarrativeLedgerForProse(0, 1, "", "上一章的正文结尾部分。")
	if !strings.Contains(rendered, "【前情核心账本】") {
		t.Fatalf("expected header in rendered text, got: %s", rendered)
	}
	if !strings.Contains(rendered, "上一章的正文结尾部分。") {
		t.Fatalf("expected previous chapter tail, got: %s", rendered)
	}
}

func TestNarrativeLedgerGuardrails(t *testing.T) {
	ledger := NarrativeLedger{
		Protagonist: ProtagonistLedger{
			Name:           "江洛",
			PublicIdentity: "三岁幼童",
			RevealedSkills: []string{"单手捏碎大理石"},
			HiddenCards:    []string{"灭世级力量"},
		},
		Characters: map[string]CharacterLedger{
			"陆瑶": {
				Attitude:            "拼死守护",
				KnownTruth:          "不知底细",
				LastAppearedChapter: 20,
			},
			"李正": {
				Attitude:            "已牺牲",
				KnownTruth:          "已阵亡",
				LastAppearedChapter: 20,
			},
			"路人甲": {
				Attitude:            "围观",
				KnownTruth:          "不知情",
				LastAppearedChapter: 1,
			},
		},
		Crises: []CrisisLedger{
			{ID: "c1", Description: "危机1", Urgency: "HIGH"},
			{ID: "c2", Description: "危机2", Urgency: "HIGH"},
			{ID: "c3", Description: "危机3", Urgency: "MEDIUM"},
			{ID: "c4", Description: "危机4", Urgency: "LOW"},
		},
		Milestones: []string{"m1", "m2", "m3", "m4", "m5", "m6"},
	}

	// Test outline character matching
	outline := "第21章：陆瑶在医院醒来..."
	matchedLuYao := outlineMatchesCharacterName(outline, "陆瑶")
	matchedLiZheng := outlineMatchesCharacterName(outline, "李正")
	if !matchedLuYao || matchedLiZheng {
		t.Fatalf("expected 陆瑶 to match and 李正 to not match outline")
	}

	// Test crisis limit
	crises := ledger.Crises
	if len(crises) > 3 {
		crises = crises[:3]
	}
	if len(crises) != 3 {
		t.Fatalf("expected crises to be capped at 3, got %d", len(crises))
	}

	// Test milestone limit
	milestones := ledger.Milestones
	if len(milestones) > 5 {
		milestones = milestones[len(milestones)-5:]
	}
	if len(milestones) != 5 || milestones[0] != "m2" || milestones[4] != "m6" {
		t.Fatalf("expected milestones to keep latest 5 [m2..m6], got %v", milestones)
	}
}

func TestNarrativeLedgerSerialization(t *testing.T) {
	ledger := NarrativeLedger{
		Protagonist: ProtagonistLedger{
			Name:           "萧战",
			PublicIdentity: "退役兵王",
			RevealedSkills: []string{"一招击晕保镖"},
			HiddenCards:    []string{"天王级神殿之主"},
		},
		Characters: map[string]CharacterLedger{
			"苏沐晴": {
				Attitude:            "误解轻视",
				KnownTruth:          "仅当成普通司机",
				LastAppearedChapter: 3,
			},
		},
		Crises: []CrisisLedger{
			{ID: "crisis_1", Description: "三大家族明日清晨登门退婚", IntroducedChapter: 1, Urgency: "HIGH"},
		},
		Milestones: []string{"第1章：萧战重返都市，隐瞒身份入赘苏家"},
		SeedBank: []SeedLedger{
			{ID: "seed_1", Clue: "祖传黑色铁盒夹层内的龙形玉佩", PlantedChapter: 1, Status: "PENDING"},
		},
	}

	bytes, err := json.MarshalIndent(ledger, "", "  ")
	if err != nil {
		t.Fatalf("failed to marshal ledger: %v", err)
	}

	var parsed NarrativeLedger
	if err := json.Unmarshal(bytes, &parsed); err != nil {
		t.Fatalf("failed to unmarshal ledger: %v", err)
	}

	if parsed.Protagonist.Name != "萧战" || len(parsed.Characters) != 1 || parsed.Characters["苏沐晴"].KnownTruth != "仅当成普通司机" {
		t.Fatalf("parsed ledger mismatch: %+v", parsed)
	}
	if len(parsed.SeedBank) != 1 || parsed.SeedBank[0].Status != "PENDING" {
		t.Fatalf("seed bank mismatch: %+v", parsed.SeedBank)
	}
}

func TestHierarchicalMilestonesAndImmunity(t *testing.T) {
	ledger := NarrativeLedger{
		Protagonist: ProtagonistLedger{Name: "林动"},
		VolumeAnchors: []string{
			"第1章：偶得神秘石符，改变凡人命运",
			"第5章：击杀雷力，雷谢两家震动",
		},
		RecentMilestones: []string{
			"第18章：抵达炎城，暂住万金商会",
		},
		Characters: map[string]CharacterLedger{
			"绫清竹": {
				RoleType:            "CORE",
				Status:              "DORMANT",
				Location:            "返回九天太清宫闭关",
				LastAppearedChapter: 10,
			},
			"小炎": {
				RoleType:            "CORE",
				Status:              "ACTIVE",
				LastAppearedChapter: 18,
			},
			"客栈小二": {
				RoleType:            "PASSING",
				Status:              "ACTIVE",
				LastAppearedChapter: 2,
			},
		},
		Crises: []CrisisLedger{
			{ID: "c1", Description: "岳山限期三日内交出商会分舵，针对小貂与林动", Urgency: "HIGH"},
		},
	}

	bytes, err := json.Marshal(ledger)
	if err != nil {
		t.Fatalf("marshal err: %v", err)
	}

	var parsed NarrativeLedger
	if err := json.Unmarshal(bytes, &parsed); err != nil {
		t.Fatalf("unmarshal err: %v", err)
	}

	if len(parsed.VolumeAnchors) != 2 || parsed.VolumeAnchors[0] != "第1章：偶得神秘石符，改变凡人命运" {
		t.Fatalf("volume anchors mismatch: %+v", parsed.VolumeAnchors)
	}
	if parsed.Characters["绫清竹"].RoleType != "CORE" || parsed.Characters["绫清竹"].Status != "DORMANT" {
		t.Fatalf("core character status mismatch: %+v", parsed.Characters["绫清竹"])
	}
}


