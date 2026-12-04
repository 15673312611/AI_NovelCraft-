package handler

import "testing"

func TestSensitiveConfigKeyDetection(t *testing.T) {
	sensitive := []string{
		"ai_api_key",
		"payment_yipay_key",
		"wechat_open_app_secret",
		"email_smtp_password",
		"access_token",
	}
	for _, key := range sensitive {
		if !isSensitiveConfigKey(key) {
			t.Fatalf("expected %q to be sensitive", key)
		}
	}

	if isSensitiveConfigKey("ai_api_base_url") {
		t.Fatal("base URL should not be treated as sensitive")
	}
}

func TestNormalizeSystemSettingValueRejectsOversizedCredits(t *testing.T) {
	if _, err := normalizeSystemSettingValue("new_user_gift_credits", "99999999"); err == nil {
		t.Fatal("expected oversized registration bonus to be rejected")
	}

	value, err := normalizeSystemSettingValue("new_user_gift_credits", "1000000")
	if err != nil {
		t.Fatalf("expected max registration bonus to be accepted: %v", err)
	}
	if value != "1000000" {
		t.Fatalf("unexpected normalized value %q", value)
	}
}

func TestAllowedSystemSettingKeysRejectsArbitraryConfigWrites(t *testing.T) {
	if !isAllowedSystemSettingKey("ai_api_key") {
		t.Fatal("expected ai_api_key to be allowed")
	}
	if isAllowedSystemSettingKey("payment_yipay_key") {
		t.Fatal("payment key should not be writable through AI system settings")
	}
}

func TestPostProcessingModelSettings(t *testing.T) {
	for _, route := range []string{"narrative_ledger_roll", "ledger_consolidate", "inspiration_read", "inspiration_consolidate"} {
		for _, field := range []string{"primary_model", "fallback_model", "model"} {
			key := "ai_route." + route + "." + field
			if !isAllowedSystemSettingKey(key) {
				t.Errorf("cannot save post-processing setting %q", key)
			}
		}
		if got := legacyRouteKey("ai_route." + route + ".primary_model"); got != "ai_route."+route+".model" {
			t.Errorf("primary compatibility key for %s: %q", route, got)
		}
	}
	for _, route := range []string{"chapter_memory_extraction", "core_state_extraction", "entity_extraction"} {
		if isAllowedSystemSettingKey("ai_route." + route + ".primary_model") {
			t.Errorf("obsolete route %s is still writable", route)
		}
	}
}
