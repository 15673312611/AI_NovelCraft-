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
