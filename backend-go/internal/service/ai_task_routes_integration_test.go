package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestPostProcessingPrivateModelsReachProvider(t *testing.T) {
	s := memoryTestServices(t)
	requests := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model  string `json:"model"`
			Stream bool   `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		requests <- request.Model
		if strings.HasSuffix(request.Model, "-fail") {
			http.Error(w, "synthetic provider failure", 503)
			return
		}
		if request.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"有效结果\"}}]}\n\ndata: [DONE]\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"有效结果"}}]}`)
	}))
	t.Cleanup(server.Close)
	for _, query := range []string{
		`CREATE TABLE ai_model (id BIGINT PRIMARY KEY, model_id VARCHAR(100), display_name VARCHAR(100), provider VARCHAR(40), api_base_url TEXT, api_key_ref TEXT, max_tokens INT, cost_multiplier DOUBLE, temperature DOUBLE NULL, available BOOL, is_default BOOL, sort_order INT)`,
		`CREATE TABLE system_ai_config (config_key VARCHAR(100) PRIMARY KEY, config_value TEXT)`,
		`CREATE TABLE user_credits (user_id BIGINT PRIMARY KEY, balance DOUBLE, total_consumed DOUBLE DEFAULT 0, total_gifted DOUBLE DEFAULT 0, frozen_amount DOUBLE DEFAULT 0, created_at DATETIME, updated_at DATETIME)`,
		`INSERT INTO user_credits (user_id,balance) VALUES (1,10000000)`,
		`INSERT INTO system_ai_config VALUES ('ai_api_key','local-key'),('ai_fallback_model','writing-fallback')`,
	} {
		if err := s.DB.Exec(query).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DB.Exec(`INSERT INTO system_ai_config VALUES ('ai_api_base_url', ?)`, server.URL).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec(`INSERT INTO ai_model VALUES (1,'base-model','基础模型','openai',?,'',16384,1,NULL,1,1,0)`, server.URL).Error; err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"ai_model", "system_ai_config", "user_credits"} {
		s.Schema.MarkTableExists(table)
	}
	for _, task := range []string{"narrative_ledger_roll", "import_story_memory", "ledger_consolidate", "inspiration_read", "inspiration_consolidate"} {
		for _, stream := range []bool{false, true} {
			for _, tc := range []struct {
				name, primary, backup, base string
				legacy, unavailable, fail   bool
				want                        []string
			}{
				{name: "default", base: "base-model", want: []string{"base-model"}},
				{name: "private", primary: "private-model", base: "base-model", want: []string{"private-model"}},
				{name: "numeric", primary: "1", base: "base-model", want: []string{"base-model"}},
				{name: "legacy", primary: "private-legacy", legacy: true, base: "base-model", want: []string{"private-legacy"}},
				{name: "backup", primary: "private-fail", backup: "private-backup", base: "base-model", want: []string{"private-fail", "private-backup"}},
				{name: "no_global_backup", primary: "private-fail", base: "base-model", fail: true, want: []string{"private-fail"}},
				{name: "without_base", primary: "private-model", unavailable: true, want: []string{"private-model"}},
			} {
				t.Run(fmt.Sprintf("%s/stream=%t/%s", task, stream, tc.name), func(t *testing.T) {
					if err := s.DB.Exec(`DELETE FROM system_ai_config WHERE config_key LIKE 'ai_route.%'`).Error; err != nil {
						t.Fatal(err)
					}
					if err := s.DB.Exec(`UPDATE ai_model SET available = ?`, !tc.unavailable).Error; err != nil {
						t.Fatal(err)
					}
					route := "ai_route." + postProcessingRoute(task)
					primaryKey := route + ".primary_model"
					if tc.legacy {
						primaryKey = route + ".model"
					}
					if err := s.DB.Exec(`INSERT INTO system_ai_config VALUES (?, ?), (?, ?)`, primaryKey, tc.primary, route+".fallback_model", tc.backup).Error; err != nil {
						t.Fatal(err)
					}
					model := s.AI.TaskModelID(task, tc.base)
					var result AICallResult
					var err error
					output := ""
					if stream {
						result, err = s.AI.Stream(context.Background(), 1, "提取正文", model, nil, nil, task, func(chunk string) error { output += chunk; return nil })
					} else {
						result, err = s.AI.Call(context.Background(), 1, "提取正文", model, nil, nil, task)
					}
					if (err != nil) != tc.fail {
						t.Fatalf("result=%+v error=%v, want failure=%t", result, err, tc.fail)
					}
					if !tc.fail && (result.ModelID != tc.want[len(tc.want)-1] || result.Content != "有效结果" || (stream && output != result.Content)) {
						t.Fatalf("unexpected model/output: %+v, stream=%q", result, output)
					}
					var got []string
					for len(requests) > 0 {
						got = append(got, <-requests)
					}
					if !reflect.DeepEqual(got, tc.want) {
						t.Fatalf("provider models = %v, want %v", got, tc.want)
					}
				})
			}
		}
	}
}
