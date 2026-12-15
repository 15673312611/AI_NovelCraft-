package service

import (
	"encoding/json"
	"regexp"
	"strings"
)

func applyAITemperature(body map[string]any, model AIModelConfig, requested *float64) {
	// Haiku 5.5 requires the provider default, even when a task overrides the model setting.
	if isHaiku55(model.ModelID) {
		return
	}
	if requested != nil {
		body["temperature"] = *requested
	} else if model.Temperature != nil {
		body["temperature"] = *model.Temperature
	}
}

var (
	temperatureFieldPath = regexp.MustCompile(`^temperature$`)
	temperatureFieldText = regexp.MustCompile(
		requestFieldRejectionPattern(`["'\x60]?\b(?:non[- ]default |custom )?temperature\b["'\x60]?`) +
			`|\btemperature\b["'\x60]?\s*(?:[:：]\s*)?(?:may only be set to|can only be set to|only supports? (?:the )?default|does not support (?:non[- ]default|custom)|is only supported at|cannot be (?:set|specified|changed)|must (?:use|equal|remain|be omitted)|只能|仅支持)`,
	)
)

func rejectsTemperature(response []byte) bool {
	return rejectsAIRequestField(response, temperatureFieldPath, temperatureFieldText)
}

// Some gateways carry upstream validation errors inside an HTTP 2xx response.
func isTemperatureErrorResponse(response []byte) bool {
	return isProviderErrorResponse(response) && rejectsTemperature(response)
}

func isProviderErrorResponse(response []byte) bool {
	var frame struct {
		Error json.RawMessage `json:"error"`
		Type  string          `json:"type"`
	}
	if json.Unmarshal(response, &frame) != nil {
		return false
	}
	return (len(frame.Error) > 0 && string(frame.Error) != "null") || strings.EqualFold(strings.TrimSpace(frame.Type), "error")
}

type temperatureRejection struct{ error }

func (err temperatureRejection) Unwrap() error { return err.error }
