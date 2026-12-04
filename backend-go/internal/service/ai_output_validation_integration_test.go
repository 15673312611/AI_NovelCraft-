package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestValidatedStreamBillingPrimaryAndFallback(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		for _, valid := range []bool{false, true} {
			t.Run(fmt.Sprintf("fallback=%t/valid=%t", fallback, valid), func(t *testing.T) {
				s := memoryTestServices(t)
				attempts := 0
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					attempts++
					if fallback && attempts == 1 {
						http.Error(w, "synthetic primary failure", 503)
						return
					}
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"结果\"}}]}\n\ndata: [DONE]\n\n")
				}))
				t.Cleanup(server.Close)
				for _, query := range []string{
					`CREATE TABLE ai_model (id BIGINT PRIMARY KEY, model_id VARCHAR(100), display_name VARCHAR(100), provider VARCHAR(40), api_base_url TEXT, api_key_ref TEXT, max_tokens INT, cost_multiplier DOUBLE, temperature DOUBLE NULL, available BOOL, is_default BOOL, sort_order INT)`,
					`CREATE TABLE system_ai_config (config_key VARCHAR(100) PRIMARY KEY, config_value TEXT)`,
					`CREATE TABLE user_credits (user_id BIGINT PRIMARY KEY, balance DOUBLE, total_consumed DOUBLE DEFAULT 0, total_gifted DOUBLE DEFAULT 0, frozen_amount DOUBLE DEFAULT 0, created_at DATETIME, updated_at DATETIME)`,
					`INSERT INTO user_credits (user_id,balance) VALUES (1,10000000)`,
					`INSERT INTO system_ai_config VALUES ('ai_api_key','local-key')`,
				} {
					if err := s.DB.Exec(query).Error; err != nil {
						t.Fatal(err)
					}
				}
				if err := s.DB.Exec(`INSERT INTO ai_model VALUES (1,'base-model','基础模型','openai',?,'',16384,1,NULL,1,1,0)`, server.URL).Error; err != nil {
					t.Fatal(err)
				}
				if fallback {
					if err := s.DB.Exec(`INSERT INTO system_ai_config VALUES ('ai_route.inspiration_consolidate.fallback_model','backup')`).Error; err != nil {
						t.Fatal(err)
					}
				}
				for _, table := range []string{"ai_model", "system_ai_config", "user_credits"} {
					s.Schema.MarkTableExists(table)
				}
				checks := 0
				result, err := s.AI.StreamMessagesWithValidation(context.Background(), 1, []AIMessage{{Role: "user", Content: "输入"}}, "base-model", nil, nil, nil, "inspiration_consolidate", nil, func(raw string) error {
					checks++
					if raw != "结果" {
						t.Errorf("validator content=%q", raw)
					}
					if !valid {
						return errors.New("invalid output")
					}
					return nil
				})
				var rejected *AIOutputValidationError
				if checks != 1 || result.Success != valid || (!valid && !errors.As(err, &rejected)) || (valid && err != nil) {
					t.Fatalf("checks=%d result=%+v err=%v", checks, result, err)
				}
				var credit struct{ Balance, FrozenAmount, TotalConsumed float64 }
				if err := s.DB.Table("user_credits").Where("user_id = 1").Take(&credit).Error; err != nil {
					t.Fatal(err)
				}
				wantCost := 0.0
				if valid {
					wantCost = 2.2
				}
				if credit.Balance != 10000000-wantCost || credit.FrozenAmount != 0 || credit.TotalConsumed != wantCost {
					t.Fatalf("billing=%+v, want cost=%v", credit, wantCost)
				}
			})
		}
	}
}
