package handlers

import "testing"

func TestAIRequestConfigIgnoresClientSuppliedCredentials(t *testing.T) {
	cfg := aiRequestConfig(map[string]any{
		"model":    "allowed-model",
		"apiKey":   "should-not-be-used",
		"baseUrl":  "https://attacker.example/v1",
		"provider": "attacker",
		"aiConfig": map[string]any{
			"apiKey":  "nested-should-not-be-used",
			"baseUrl": "https://nested.example/v1",
		},
	})

	if cfg == nil {
		t.Fatal("expected model-only AI request config")
	}
	if cfg.Model != "allowed-model" {
		t.Fatalf("expected model to be preserved, got %q", cfg.Model)
	}
	if cfg.APIKey != "" || cfg.BaseURL != "" || cfg.Provider != "" {
		t.Fatalf("client credentials should be ignored, got provider=%q apiKey=%q baseURL=%q", cfg.Provider, cfg.APIKey, cfg.BaseURL)
	}
}
