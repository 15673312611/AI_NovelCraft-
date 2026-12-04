package handler

import (
	"math"
	"testing"
)

func TestInviteConfigValidation(t *testing.T) {
	valid := map[string]interface{}{"enabled": true, "rewardMode": "BOTH", "registerInviterCredits": float64(100000), "rebatePercent": 10.0, "maxBindPerIPPerDay": 0.0}
	values, err := validateInviteConfig(valid)
	if err != nil || values["invite_register_inviter_credits"] != "100000" || values["invite_recharge_rebate_percent"] != "10" {
		t.Fatalf("valid config rejected: %v %v", values, err)
	}
	for _, invalid := range []map[string]interface{}{
		{"rebatePercent": -1.0}, {"rebatePercent": 101.0}, {"rebatePercent": math.NaN()}, {"rebatePercent": math.Inf(1)},
		{"enabled": "true"}, {"registerInviterCredits": nil}, {"maxRewardedInvitees": 1.5}, {"rebatePercent": 1.234},
		{"rewardMode": "CASH"}, {"cashbackEnabled": true}, {"dailyRewardCap": 100000001.0},
	} {
		if _, err := validateInviteConfig(invalid); err == nil {
			t.Fatalf("invalid config accepted: %v", invalid)
		}
	}
}
