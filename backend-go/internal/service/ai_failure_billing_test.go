package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
)

func TestAIResponsesRejectEmptyTruncatedAndRefusedOutput(t *testing.T) {
	for _, raw := range []string{
		`{"choices":[{"message":{"content":""}}]}`,
		`{"choices":[{"message":{"content":"<think>内部推理</think>"}}]}`,
		`{"choices":[{"message":{"content":"半截结果"},"finish_reason":"length"}]}`,
		`{"choices":[{"message":{"content":"部分结果"},"finish_reason":"content_filter"}]}`,
		`{"choices":[{"message":{"content":"部分结果","refusal":"refused"}}]}`,
	} {
		if content, err := parseChatContent([]byte(raw)); err == nil {
			t.Fatalf("accepted failed response: %s => %q", raw, content)
		}
	}
}

func TestAIStreamRejectsInBandFailuresAndKeepsGatewayCompatibility(t *testing.T) {
	chunk := "data: {\"choices\":[{\"delta\":{\"content\":\"部分结果\"}}]}\n\n"
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{
		{"empty", "data: {\"choices\":[]}\n\ndata: [DONE]\n\n", false},
		{"provider_error", chunk + "data: {\"error\":{\"message\":\"upstream failed\"}}\n\n", false},
		{"truncated", chunk + "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"length\"}]}\n\n", false},
		{"filtered", chunk + "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"content_filter\"}]}\n\n", false},
		{"valid", chunk + "data: [DONE]\n\n", true},
		{"plain_gateway", "data: 兼容网关正文\n\ndata: [DONE]\n\n", true},
		{"gateway_without_finish_reason", chunk, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, tc.body)
			}))
			t.Cleanup(server.Close)
			s := &AIService{streamClient: server.Client()}
			content, err := s.doStream(context.Background(), server.URL, "local", map[string]any{}, nil)
			if (err == nil) != tc.valid || (tc.valid && strings.TrimSpace(content) == "") {
				t.Fatalf("content=%q err=%v valid=%t", content, err, tc.valid)
			}
		})
	}
}

func TestAIValidationChecksCancellationAfterValidator(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	err := validateAIOutput(ctx, "结果", func(string) error { cancel(); return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation after validation could still charge: %v", err)
	}
}

func TestAIStreamDoneDoesNotWaitForConnectionClose(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"完整结果\"}}]}\n\ndata: [DONE]\n\n")
		w.(http.Flusher).Flush()
		// Some gateways keep sending heartbeats after the completion marker.
		// The client must close its response without waiting for this handler.
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	s := &AIService{streamClient: server.Client()}
	content, err := s.doStream(ctx, server.URL, "local", map[string]any{}, nil)
	if err != nil || content != "完整结果" {
		t.Fatalf("completed stream waited for EOF: content=%q err=%v", content, err)
	}
}

func TestValidatedBillingAtomicSavePrimaryAndFallback(t *testing.T) {
	for _, stream := range []bool{false, true} {
		for _, fallback := range []bool{false, true} {
			for _, mode := range []string{"valid", "invalid", "save_failure", "daily_log_failure", "package_log_failure", "cancel_during_save"} {
				t.Run(fmt.Sprintf("stream=%t/fallback=%t/%s", stream, fallback, mode), func(t *testing.T) {
					s := memoryTestServices(t)
					attempts := 0
					server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						attempts++
						if fallback && attempts == 1 {
							http.Error(w, "synthetic provider failure", 503)
							return
						}
						if stream {
							w.Header().Set("Content-Type", "text/event-stream")
							fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"结果\"}}]}\n\ndata: [DONE]\n\n")
						} else {
							_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": "结果"}}}})
						}
					}))
					t.Cleanup(server.Close)
					for _, query := range []string{
						`CREATE TABLE ai_model (id BIGINT PRIMARY KEY, model_id VARCHAR(100), display_name VARCHAR(100), provider VARCHAR(40), api_base_url TEXT, api_key_ref TEXT, max_tokens INT, cost_multiplier DOUBLE, temperature DOUBLE NULL, available BOOL, is_default BOOL, sort_order INT)`,
						`CREATE TABLE system_ai_config (config_key VARCHAR(100) PRIMARY KEY, config_value TEXT)`,
						`CREATE TABLE user_credits (user_id BIGINT PRIMARY KEY, balance DOUBLE, daily_free_balance DOUBLE, daily_free_last_reset DATE, total_consumed DOUBLE DEFAULT 0, total_gifted DOUBLE DEFAULT 0, frozen_amount DOUBLE DEFAULT 0, created_at DATETIME, updated_at DATETIME)`,
						`CREATE TABLE credit_transactions (id BIGINT AUTO_INCREMENT PRIMARY KEY, user_id BIGINT, type VARCHAR(30), amount DOUBLE, balance_before DOUBLE, balance_after DOUBLE, model_id VARCHAR(100), input_tokens INT, output_tokens INT, description TEXT, credit_source VARCHAR(30), created_at DATETIME)`,
						`CREATE TABLE billing_test_outputs (id INT PRIMARY KEY)`,
						`INSERT INTO user_credits (user_id,balance,daily_free_balance,daily_free_last_reset) VALUES (1,10000000,1,CURDATE())`,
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
					for _, table := range []string{"ai_model", "system_ai_config", "user_credits", "credit_transactions"} {
						s.Schema.MarkTableExists(table)
					}
					if mode == "daily_log_failure" || mode == "package_log_failure" {
						source := "DAILY_FREE"
						if mode == "package_log_failure" {
							source = "PACKAGE"
						}
						if err := s.DB.Exec(`CREATE TRIGGER billing_log_failure BEFORE INSERT ON credit_transactions FOR EACH ROW BEGIN IF NEW.credit_source = '` + source + `' THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'synthetic transaction log failure'; END IF; END`).Error; err != nil {
							t.Fatal(err)
						}
					}
					ctx, cancel := context.WithCancel(context.Background())
					t.Cleanup(cancel)
					checks, saves := 0, 0
					validate := func(raw string) error {
						checks++
						if raw != "结果" {
							t.Errorf("unexpected validator input %q", raw)
						}
						if mode == "invalid" {
							return errors.New("invalid schema")
						}
						return nil
					}
					commit := func(tx *gorm.DB) error {
						saves++
						if err := tx.Exec(`INSERT INTO billing_test_outputs VALUES (1)`).Error; err != nil {
							return err
						}
						if mode == "save_failure" {
							return errors.New("synthetic revision conflict")
						}
						if mode == "cancel_during_save" {
							cancel()
						}
						return nil
					}
					messages := []AIMessage{{Role: "user", Content: "输入"}}
					var result AICallResult
					var err error
					if stream {
						result, err = s.AI.StreamMessagesWithValidation(ctx, 1, messages, "base-model", nil, nil, nil, "inspiration_consolidate", nil, validate, commit)
					} else {
						result, err = s.AI.CallMessagesWithValidation(ctx, 1, messages, "base-model", nil, nil, nil, "inspiration_consolidate", validate, commit)
					}
					valid := mode == "valid"
					shouldSave := mode == "valid" || mode == "save_failure" || mode == "cancel_during_save"
					if checks != 1 || result.Success != valid || (err == nil) != valid || saves != boolInt(shouldSave) || attempts != 1+boolInt(fallback) {
						t.Fatalf("checks=%d saves=%d attempts=%d result=%+v err=%v", checks, saves, attempts, result, err)
					}
					var credit struct{ Balance, DailyFreeBalance, FrozenAmount, TotalConsumed float64 }
					if err := s.DB.Table("user_credits").Where("user_id = 1").Take(&credit).Error; err != nil {
						t.Fatal(err)
					}
					var transactions, outputs int64
					s.DB.Table("credit_transactions").Count(&transactions)
					s.DB.Table("billing_test_outputs").Count(&outputs)
					cost, daily := 0.0, 1.0
					if valid {
						cost, daily = 2.2, 0
					}
					if math.Abs(credit.Balance-(10000001-cost-daily)) > 0.000001 || credit.DailyFreeBalance != daily || credit.FrozenAmount != 0 || math.Abs(credit.TotalConsumed-cost) > 0.000001 || transactions != int64(2*boolInt(valid)) || outputs != int64(boolInt(valid)) {
						t.Fatalf("unexpected billing: %+v transactions=%d outputs=%d", credit, transactions, outputs)
					}
				})
			}
		}
	}
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func TestTracePlainBillingRejectionKeepsBoundedParagraphRecovery(t *testing.T) {
	source := []TraceParagraph{{ID: 1, Text: "第一段。"}, {ID: 2, Text: "第二段。"}}
	calls := 0
	rows, err := RewriteTracePlainBatch(context.Background(), source, func(_ context.Context, input []TraceParagraph, _ string) (string, error) {
		calls++
		if len(input) > 1 {
			return "模型把两段合并。", &AIOutputValidationError{Err: errors.New("paragraph count mismatch")}
		}
		return "改写" + input[0].Text, nil
	})
	if err != nil || calls != 3 || len(rows) != 2 || rows[0].ID != 1 || rows[1].ID != 2 {
		t.Fatalf("billing validation broke existing recovery: calls=%d rows=%+v err=%v", calls, rows, err)
	}
}
