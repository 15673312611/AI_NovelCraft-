package handlers

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestChapterOutlineContentPreservesSelectedTemplateFormat(t *testing.T) {
	for _, content := range []string{
		"## 第3章：渡口\n【视角与欲望】苏棠想带信离开。\n【阻力与误判】船夫认出了封蜡。\n【场景节拍】\n1. 问价\n2. 试探\n3. 反问\n4. 交易\n5. 撕信\n6. 改口\n7. 登船\n8. 追船\n【承诺与代价】欠下船夫一个人情。",
		`{"chapterTitle":"渡口","视角":"苏棠","sceneCards":[{"目的":"登船","冲突":"船夫认出封蜡"}],"余波":"船夫拒收船钱"}`,
	} {
		raw, _ := json.Marshal([]any{map[string]any{"chapterInVolume": 3, "content": content, "inspirationUses": []any{map[string]any{"id": 7, "action": "ADVANCE", "detail": "以船夫认出封蜡推进信的来历"}}}})
		items, err := parseNextBatchJsonOutlines(string(raw), 3, 3)
		if err != nil || len(items) != 1 {
			t.Fatalf("custom format did not parse: %+v, %v", items, err)
		}
		if got := buildDirectionFromOutlineMap(items[0]); got != content {
			t.Fatalf("template content was rewritten: %q", got)
		}
		if err := appendOutlineInspirationDetails(items); err != nil {
			t.Fatal(err)
		}
		if got := buildDirectionFromOutlineMap(items[0]); !strings.HasPrefix(got, content) || !strings.Contains(got, "以船夫认出封蜡推进信的来历") {
			t.Fatalf("inspiration integration replaced custom format: %q", got)
		}
	}
}

func TestChapterOutlineContentStillRequiresCompleteDistinctChapterRange(t *testing.T) {
	for _, raw := range []string{
		`[{"chapterInVolume":3,"content":"甲"}]`,
		`[{"chapterInVolume":3,"content":"甲"},{"chapterInVolume":3,"content":"乙"}]`,
		`[{"chapterInVolume":3,"content":"甲"},{"chapterInVolume":5,"content":"乙"}]`,
		`[{"chapterInVolume":3,"content":"甲"},{"chapterInVolume":4,"content":" "}]`,
	} {
		if _, err := parseNextBatchJsonOutlines(raw, 3, 4); err == nil {
			t.Fatalf("invalid chapter range accepted: %s", raw)
		}
	}
	items, err := parseNextBatchJsonOutlines(`[{"chapterInVolume":4,"content":"乙"},{"chapterInVolume":3,"content":"甲"}]`, 3, 4)
	if err != nil || len(items) != 2 || !reflect.DeepEqual([]int{parseOutlineChapterInVolume(items[0]), parseOutlineChapterInVolume(items[1])}, []int{3, 4}) {
		t.Fatalf("valid content batch lost chapter ordering: %+v, %v", items, err)
	}
}

func TestChapterOutlineJSONShellDoesNotPrescribeContent(t *testing.T) {
	for _, forbidden := range []string{"plotPoints", "mainCharacters", "unitPurpose", "五条", "场景", "节拍", "格式示意"} {
		if strings.Contains(chapterOutlineOutputContract, forbidden) {
			t.Fatalf("JSON shell prescribes chapter content: %s", forbidden)
		}
	}
	for _, raw := range []string{
		`[{"chapterInVolume":3,"content":{"镜头":[{"动作":"她说：“别动。”","代价":"欠债"}],"结尾":"他答：‘好。’"}}]`,
		`[{"chapterInVolume":3,"content":[{"自定栏目":"正文里没有预定的五段式"},"余波"]}]`,
		`[{"chapterInVolume":3,"title":"渡口","plotPoints":["一","二","三"],"自定栏目":{"保留":true}}]`,
		`[{"chapterInVolume":3,"content":"他问：“谁？”","自定栏目":["补充必须保留"]}]`,
	} {
		var original []map[string]any
		if err := json.Unmarshal([]byte(raw), &original); err != nil {
			t.Fatal(err)
		}
		items, err := parseNextBatchJsonOutlines(raw, 3, 3)
		if err != nil || len(items) != 1 {
			t.Fatalf("custom JSON rejected: %+v, %v", items, err)
		}
		var actual any
		if err := json.Unmarshal([]byte(items[0]["direction"].(string)), &actual); err != nil {
			t.Fatal(err)
		}
		delete(original[0], "chapterInVolume")
		var want any = original[0]
		if len(original[0]) == 1 {
			want = original[0]["content"]
		}
		if !reflect.DeepEqual(actual, want) {
			t.Fatalf("template fields or punctuation changed: got %+v, want %+v", actual, want)
		}
	}
}

func TestChapterOutlineSelectedTemplatesSurvivePromptAssembly(t *testing.T) {
	s := inspirationTestServices(t)
	if err := s.DB.Exec(`CREATE TABLE prompt_templates (id BIGINT PRIMARY KEY, content TEXT, category VARCHAR(100), type VARCHAR(20), is_active BOOL, is_default BOOL, sort_order INT, prompt_key VARCHAR(100))`).Error; err != nil {
		t.Fatal(err)
	}
	templates := map[int]string{
		1: "模板甲：按【目标】【阻力】【行动】【代价】输出，不限节拍数。",
		2: "模板乙：按【审稿诊断】【八个场景节拍】【情绪余波】输出。",
	}
	for id, content := range templates {
		if err := s.DB.Table("prompt_templates").Create(map[string]any{"id": id, "content": content, "category": "chapter_outline", "type": "official", "is_active": true, "is_default": id == 1, "sort_order": id}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []map[string]any{
		{"id": 3, "content": "开篇设计补充", "category": "volume_planning", "type": "official", "is_active": true, "prompt_key": "volume.chapter_outline.opening_three.v1"},
		{"id": 4, "content": "灵感采用补充", "category": "inspiration_outline", "type": "official", "is_active": true, "is_default": true},
	} {
		if err := s.DB.Table("prompt_templates").Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	h := &VolumeHandler{services: s}
	novel := map[string]any{"id": 1, "title": "信"}
	outline := map[string]any{"plot_structure": "已确认世界设定"}
	volume := map[string]any{"id": 0, "novel_id": 1, "volume_number": 1, "chapter_start": 1, "chapter_end": 30, "content_outline": "卷蓝图", "_inspiration_snapshot": &inspirationOutlineSnapshot{}}
	for _, id := range []int{1, 2, 0} {
		messages, err := h.buildVolumeOutlineMessages(novel, volume, outline, map[string]any{"outlinePromptTemplateId": id}, nil, 1, 5, 1, 5)
		if err != nil || len(messages) < 2 {
			t.Fatalf("template %d failed: %+v, %v", id, messages, err)
		}
		want := id
		if want == 0 {
			want = 1
		}
		other := 3 - want
		system := messages[0].Content
		if !strings.HasPrefix(system, templates[want]) || strings.Contains(system, templates[other]) {
			t.Fatalf("template %d was replaced by another selection: %s", id, system)
		}
		if strings.Contains(system, "plotPoints（恰好五条完整句子）") || !strings.HasSuffix(system, chapterOutlineOutputContract) || !strings.Contains(system, "开篇设计补充") || !strings.Contains(system, "灵感采用补充") {
			t.Fatalf("supplemental prompts override template output: %s", system)
		}
	}
	if _, err := h.buildVolumeOutlineMessages(novel, volume, outline, map[string]any{"outlinePromptTemplateId": 999}, nil, 1, 5, 1, 5); err == nil {
		t.Fatal("invalid explicit template silently fell back to default")
	}
	if err := s.DB.Exec("UPDATE prompt_templates SET is_default = (id = 2) WHERE category = 'chapter_outline'").Error; err != nil {
		t.Fatal(err)
	}
	messages, err := h.buildVolumeOutlineMessages(novel, volume, outline, map[string]any{}, nil, 1, 5, 1, 5)
	if err != nil || !strings.HasPrefix(messages[0].Content, templates[2]) {
		t.Fatalf("changed admin default not honored: %+v, %v", messages, err)
	}
}

func TestChapterOutlineCustomContentPersistsWithoutOldFormatting(t *testing.T) {
	s := inspirationTestServices(t)
	h := &VolumeHandler{services: s}
	content := "# 第1章\n【冲突装置】信封上的蜡印不该存在。\n【八个节拍】一、二、三、四、五、六、七、八。\n【兑现】船夫把渡钱退了回来。"
	raw, _ := json.Marshal([]any{map[string]any{"chapterInVolume": 1, "content": content}})
	items, err := parseNextBatchJsonOutlines(string(raw), 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	volume := map[string]any{"id": 1, "novel_id": 1, "volume_number": 1, "chapter_start": 1}
	for i := 0; i < 2; i++ {
		saved, err := h.persistBatchOutlines(volume, items, 1, 1)
		if err != nil || len(saved) != 1 || saved[0]["direction"] != content {
			t.Fatalf("custom content changed during save %d: %+v, %v", i, saved, err)
		}
		var stored string
		if err := s.DB.Table("volume_chapter_outlines").Select("direction").Where("volume_id = 1 AND chapter_in_volume = 1").Scan(&stored).Error; err != nil || stored != content {
			t.Fatalf("custom content changed in storage: %q, %v", stored, err)
		}
	}
}
