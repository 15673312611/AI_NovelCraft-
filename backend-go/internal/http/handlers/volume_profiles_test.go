package handlers

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestVolumeCharacterProfilesModelFormats(t *testing.T) {
	for _, raw := range []string{
		`{"characters":[{"name":"沈砚","summary":"调查员","description":"他说：“别动。”"}]}`,
		`{"Characters":[{"Name":"沈砚","Summary":"调查员","Description":"完整档案"}]}`,
		`{"result":{"data":{"roles":[{"name":"沈砚","description":"完整档案"}]}}}`,
		`"{\"characters\":[{\"name\":\"沈砚\",\"description\":\"完整档案\"}]}"`,
		`{"characters":[{"name":"沈砚","description":"他说："别动。"然后离开。"}]}`,
		`[{"character_name":"沈砚","current_persona":"调查员","core_motivation":"查明真相","behavior_bottom_line":"不出卖同伴"}]`,
		`{"volume_character_profiles":[{"角色名称":"沈砚","描述":"完整档案"}]}`,
		"```json\n{\"characters\":[{\"name\":\"沈砚\",\"description\":\"第一行\n第二行\"}]}\n```",
	} {
		if items, err := parseVolumeCharacterProfileItems(raw); err != nil || len(items) != 1 {
			t.Errorf("valid model format was mistaken for empty profiles: %s; %v", raw, err)
		}
	}
}

func TestVolumeProfilesRejectBrokenOutputAndAcceptExplicitEmpty(t *testing.T) {
	for _, raw := range []string{"", "没有需要新增的角色", `{"characters":[{"name":"沈砚"`, `{"characters":[{"description":"缺少姓名"}]}`} {
		if _, err := parseVolumeCharacterProfileItems(raw); err == nil {
			t.Errorf("invalid output was treated as a successful empty list: %s", raw)
		}
	}
	for _, raw := range []string{`[1,2]`, `{"characters":["沈砚"]}`} {
		if _, err := parseVolumeCharacterProfileItems(raw); err == nil {
			t.Errorf("scalar array was treated as a valid empty profile list: %s", raw)
		}
	}
	for _, raw := range []string{`[]`, `{"characters":[]}`, `{"result":{"profiles":[]}}`} {
		items, err := parseVolumeCharacterProfileItems(raw)
		if err != nil || len(items) != 0 {
			t.Errorf("explicit empty list rejected: %s; %v", raw, err)
		}
	}
}

func TestCharacterProfileDecoderPreservesValidJSONText(t *testing.T) {
	want := "他说：“别动。”她答：‘好。’\n档案路径 C:\\"
	raw, _ := json.Marshal(map[string]any{"characters": []any{map[string]any{"name": "沈砚", "description": want}}})
	profiles, err := parseCharacterProfiles(string(raw))
	if err != nil || len(profiles) != 1 || profiles[0]["description"] != want {
		t.Fatalf("valid character text was changed or rejected: %+v, %v", profiles, err)
	}
}

func TestVolumeProfilesFallbackPromptContainsJSONContract(t *testing.T) {
	messages := buildVolumeProfilesMessages(nil, nil, map[string]any{"content_outline": "本卷蓝图"}, map[string]any{"plot_structure": "大纲"}, nil)
	if !strings.HasSuffix(messages[0].Content, volumeProfilesOutputContract) {
		t.Fatal("profile generation prompt does not specify the expected JSON envelope")
	}
}

func TestVolumeProfilesUseConfiguredCharacterTemplate(t *testing.T) {
	s := ledgerTestServices(t)
	if err := s.DB.Exec(`CREATE TABLE prompt_templates (id BIGINT PRIMARY KEY, content TEXT, type VARCHAR(20), is_active BOOL, prompt_key VARCHAR(100))`).Error; err != nil {
		t.Fatal(err)
	}
	const configured = "角色自定义规则：保留【身份】【关系】【动机】栏目。"
	for _, row := range []map[string]any{
		{"id": 1, "content": configured, "type": "official", "is_active": true, "prompt_key": "foundation.characters.v1"},
		{"id": 2, "content": "旧版人设模板不应使用", "type": "official", "is_active": true, "prompt_key": "volume.character.profile"},
	} {
		if err := s.DB.Table("prompt_templates").Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, payload := range []map[string]any{nil, {"appendOnly": true, "appendCount": 2}} {
		messages := buildVolumeProfilesMessages(s, nil, map[string]any{"content_outline": "指定卷蓝图"}, map[string]any{"plot_structure": "确认全书大纲"}, payload)
		if !strings.HasPrefix(messages[0].Content, configured) || !strings.HasSuffix(messages[0].Content, volumeProfilesOutputContract) || strings.Contains(messages[0].Content, "旧版") {
			t.Fatalf("configured template or JSON contract was replaced: %s", messages[0].Content)
		}
		var context strings.Builder
		for _, message := range messages[1:] {
			context.WriteString(message.Content)
		}
		if !strings.Contains(context.String(), "指定卷蓝图") || !strings.Contains(context.String(), "确认全书大纲") {
			t.Fatal("profile generation lost its runtime context")
		}
	}
}
