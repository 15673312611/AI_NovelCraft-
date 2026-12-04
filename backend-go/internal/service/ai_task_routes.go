package service

import (
	"strconv"
	"strings"
)

// Post-processing has dedicated admin routes. An empty route preserves the
// base-model policy and never inherits the writing model or global fallback.
func postProcessingRoute(task string) string {
	switch strings.ToLower(strings.TrimSpace(task)) {
	case "narrative_ledger_roll", "import_story_memory":
		return "narrative_ledger_roll"
	case "ledger_consolidate", "inspiration_read", "inspiration_consolidate":
		return strings.ToLower(strings.TrimSpace(task))
	default:
		return ""
	}
}

func (s *AIService) TaskModelID(task, baseModel string) string {
	route := postProcessingRoute(task)
	if route == "" {
		return strings.TrimSpace(baseModel)
	}
	configured := s.SystemConfig("ai_route."+route+".primary_model", "")
	if strings.TrimSpace(configured) == "" {
		configured = s.SystemConfig("ai_route."+route+".model", baseModel)
	}
	return strings.TrimSpace(configured)
}

// TaskFallbackModelID returns the explicitly configured private-route backup.
// It is also used by bounded output-correction retries, where the caller needs
// to make the backup model the next primary attempt.
func (s *AIService) TaskFallbackModelID(task string) string {
	route := postProcessingRoute(task)
	if route == "" {
		return ""
	}
	return strings.TrimSpace(s.SystemConfig("ai_route."+route+".fallback_model", ""))
}

func matchesAIModel(model AIModelConfig, id string) bool {
	if strings.EqualFold(model.ModelID, id) {
		return true
	}
	numericID, err := strconv.ParseInt(id, 10, 64)
	return err == nil && model.ID > 0 && model.ID == numericID
}

func (s *AIService) resolveModelForTask(modelID string, config *AIRequestConfig, task string) (AIModelConfig, error) {
	model, err := s.resolveModelForRequest(modelID, config)
	// Only an explicitly configured private route may supply an unlisted ID.
	// Keep the model table's provider/billing defaults for the shared endpoint.
	route := postProcessingRoute(task)
	configuredPrimary := s.TaskModelID(task, "")
	configuredFallback := s.TaskFallbackModelID(task)
	if config != nil || route == "" || strings.TrimSpace(modelID) == "" || (configuredPrimary != strings.TrimSpace(modelID) && configuredFallback != strings.TrimSpace(modelID)) {
		return model, err
	}
	if err != nil {
		model = AIModelConfig{Provider: "openai", MaxTokens: 8192, CostMultiplier: 1}
	}
	if !matchesAIModel(model, strings.TrimSpace(modelID)) {
		model.ID = 0
		model.ModelID = strings.TrimSpace(modelID)
		model.DisplayName = model.ModelID
	}
	return model, nil
}
