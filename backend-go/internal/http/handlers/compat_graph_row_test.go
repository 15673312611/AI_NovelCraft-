package handlers

import "testing"

func TestNormalizeGraphRowMapsCharacterName(t *testing.T) {
	row := map[string]any{
		"character_name":       "苏时柒",
		"location":             "京城",
		"realm":                "凡人",
		"character_info":       "女主",
		"last_updated_chapter": int64(12),
	}
	normalizeGraphRow(row)
	if got := asString(row["name"]); got != "苏时柒" {
		t.Fatalf("expected name 苏时柒, got %q", got)
	}
	if got := asString(row["characterName"]); got != "苏时柒" {
		t.Fatalf("expected characterName 苏时柒, got %q", got)
	}
	if got := asString(row["characterInfo"]); got != "女主" {
		t.Fatalf("expected characterInfo 女主, got %q", got)
	}
	if got := asString(row["chapter"]); got != "12" {
		t.Fatalf("expected chapter 12, got %q", got)
	}
}

func TestNormalizeGraphRowHandlesRawBytesName(t *testing.T) {
	row := map[string]any{
		"character_name": []byte("谢倦"),
	}
	normalizeGraphRow(row)
	if got := asString(row["name"]); got != "谢倦" {
		t.Fatalf("expected name 谢倦, got %q", got)
	}
}

func TestNormalizeGraphRowMapsRelationshipFields(t *testing.T) {
	row := map[string]any{
		"character_a":          "苏时柒",
		"character_b":          "谢倦",
		"last_updated_chapter": int64(8),
		"public_status":        "公开",
	}
	normalizeGraphRow(row)
	if got := asString(row["a"]); got != "苏时柒" {
		t.Fatalf("expected a 苏时柒, got %q", got)
	}
	if got := asString(row["b"]); got != "谢倦" {
		t.Fatalf("expected b 谢倦, got %q", got)
	}
	if got := asString(row["publicStatus"]); got != "公开" {
		t.Fatalf("expected publicStatus 公开, got %q", got)
	}
}
