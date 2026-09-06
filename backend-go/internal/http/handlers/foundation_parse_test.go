package handlers

import "testing"

func TestParseCharacterProfilesAcceptsCommonModelJSONFormats(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{
			name:    "strict envelope",
			content: `{"characters":[{"name":"沈砚","summary":"冷静的调查员","description":"完整档案"}]}`,
		},
		{
			name:    "markdown fence with surrounding text",
			content: "以下是角色档案：\n```json\n{\"characters\":[{\"character_name\":\"林晚\",\"summary\":\"主角\",\"description\":\"完整档案\"}]}\n```\n",
		},
		{
			name:    "bare array with chinese keys",
			content: `[{"角色名":"顾川","摘要":"反派","描述":"完整档案"}]`,
		},
		{
			name:    "nested result envelope",
			content: `{"result":{"data":{"roles":[{"characterName":"陆遥","brief":"搭档","details":"完整档案"}]}}}`,
		},
		{
			name:    "double encoded JSON",
			content: `"{\"output\":{\"characters\":[{\"name\":\"苏青\",\"summary\":\"医师\",\"description\":\"完整档案\"}]}}"`,
		},
		{
			name:    "capitalized keys and dimensional profile",
			content: `{"Characters":[{"Name":"程野","Identity":"前线指挥官","Personality":"克制而果断"}]}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			profiles, err := parseCharacterProfiles(tt.content)
			if err != nil {
				t.Fatalf("parseCharacterProfiles() error = %v", err)
			}
			if len(profiles) != 1 || profiles[0]["name"] == "" || profiles[0]["description"] == "" {
				t.Fatalf("unexpected profiles: %#v", profiles)
			}
		})
	}
}

func TestParseCharacterProfilesReturnsActionableErrorForIncompleteJSON(t *testing.T) {
	_, err := parseCharacterProfiles(`{"characters":[{"name":"沈砚"`)
	if err == nil {
		t.Fatal("expected malformed JSON to return an error")
	}
	if got := err.Error(); got != "角色档案 JSON 格式无法识别，请重试生成或跳过此步骤" {
		t.Fatalf("unexpected error: %s", got)
	}
}
