package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"novel-backend-go/internal/store"
)

const (
	defaultEstimatedOutputChars = 1000
	aiConnectTimeout            = 30 * time.Second
	aiRequestTimeout            = 900 * time.Second
	aiStreamReadTimeout         = 900 * time.Second
)

var (
	regexpThinkClosed      = regexp.MustCompile(`(?s)<think>.*?</think>`)
	regexpThinkOpen        = regexp.MustCompile(`(?s)<think>.*`)
	regexpThinkClosePrefix = regexp.MustCompile(`(?s).*</think>`)
)

type AIService struct {
	haikuChannels haikuChannelCache
	db            *gorm.DB
	schema        *store.SchemaInspector
	client        *http.Client
	streamClient  *http.Client
}

type AIModelConfig struct {
	ID             int64
	ModelID        string
	DisplayName    string
	Provider       string
	APIBaseURL     string
	APIKeyRef      string
	MaxTokens      int
	CostMultiplier float64
	Temperature    *float64
}

type AICallResult struct {
	Content      string  `json:"content"`
	InputChars   int     `json:"inputChars"`
	OutputChars  int     `json:"outputChars"`
	Cost         float64 `json:"cost"`
	ModelID      string  `json:"modelId"`
	Success      bool    `json:"success"`
	ErrorMessage string  `json:"errorMessage,omitempty"`
}

type AIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type AIRequestConfig struct {
	Provider string
	APIKey   string
	BaseURL  string
	Model    string
}

func NewAIService(db *gorm.DB, schema *store.SchemaInspector) *AIService {
	return &AIService{
		db:     db,
		schema: schema,
		client: &http.Client{Timeout: aiRequestTimeout},
		streamClient: &http.Client{
			Timeout: aiRequestTimeout,
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment,
				DialContext: (&net.Dialer{
					Timeout:   aiConnectTimeout,
					KeepAlive: 30 * time.Second,
				}).DialContext,
				TLSHandshakeTimeout:   aiConnectTimeout,
				ResponseHeaderTimeout: aiStreamReadTimeout,
				ExpectContinueTimeout: 1 * time.Second,
			},
		},
	}
}

func (s *AIService) Call(ctx context.Context, userID int64, prompt, modelID string, maxTokens *int, temperature *float64, taskDescription string) (AICallResult, error) {
	return s.CallMessages(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, modelID, maxTokens, temperature, taskDescription)
}

func (s *AIService) CallWithConfig(ctx context.Context, userID int64, prompt, modelID string, requestConfig *AIRequestConfig, maxTokens *int, temperature *float64, taskDescription string) (AICallResult, error) {
	return s.CallMessagesWithConfig(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, modelID, requestConfig, maxTokens, temperature, taskDescription)
}

func (s *AIService) CallMessages(ctx context.Context, userID int64, messages []AIMessage, modelID string, maxTokens *int, temperature *float64, taskDescription string) (AICallResult, error) {
	return s.CallMessagesWithConfig(ctx, userID, messages, modelID, nil, maxTokens, temperature, taskDescription)
}

func (s *AIService) CallMessagesWithConfig(ctx context.Context, userID int64, messages []AIMessage, modelID string, requestConfig *AIRequestConfig, maxTokens *int, temperature *float64, taskDescription string) (AICallResult, error) {
	return s.CallMessagesWithValidation(ctx, userID, messages, modelID, requestConfig, maxTokens, temperature, taskDescription, nil)
}

func (s *AIService) CallMessagesWithValidation(ctx context.Context, userID int64, messages []AIMessage, modelID string, requestConfig *AIRequestConfig, maxTokens *int, temperature *float64, taskDescription string, validate func(string) error, commit ...func(*gorm.DB) error) (AICallResult, error) {
	result := AICallResult{}
	model, err := s.resolveModelForTask(modelID, requestConfig, taskDescription)
	if err != nil {
		result.ErrorMessage = err.Error()
		return result, err
	}
	if fallback, ok := s.fallbackModelForTask(taskDescription, model); ok {
		return s.callMessagesWithFallback(ctx, userID, messages, model, fallback, maxTokens, temperature, taskDescription, validate, commit...)
	}
	result.ModelID = model.ModelID
	promptText := messagesText(messages)
	inputChars := countTextUnits(promptText)
	estimatedCost := s.CalculateCost(model, inputChars, defaultEstimatedOutputChars)
	if !s.HasEnoughBalance(userID, estimatedCost) {
		err := fmt.Errorf("字数点余额不足，预估需要 %.2f 点", estimatedCost)
		result.ErrorMessage = err.Error()
		return result, err
	}
	apiKey, baseURL := s.ModelAPIConfigForRequest(model, requestConfig)
	if strings.TrimSpace(apiKey) == "" {
		err := errors.New("AI服务未配置，请联系管理员")
		result.ErrorMessage = err.Error()
		return result, err
	}
	url := normalizeChatCompletionsURL(baseURL)
	body := chatCompletionBody(model, messages, maxTokens, temperature, false)
	start := time.Now()
	responseBody, statusCode, err := s.doJSON(ctx, url, apiKey, body)
	duration := time.Since(start)
	if err != nil {
		s.recordModelCall(taskDescription, model.ModelID, false, duration, err)
		result.ErrorMessage = "AI调用失败: " + err.Error()
		return result, err
	}
	content, err := parseChatContent(responseBody)
	if err != nil {
		s.recordModelCall(taskDescription, model.ModelID, false, duration, err)
		result.ErrorMessage = fmt.Sprintf("AI服务响应错误(%d): %s", statusCode, err.Error())
		return result, err
	}
	result.Content = content
	if err := validateAIOutput(ctx, content, validate); err != nil {
		result.ErrorMessage = err.Error()
		s.recordModelCall(taskDescription, model.ModelID, false, duration, err)
		return result, err
	}
	result.InputChars = inputChars
	result.OutputChars = countTextUnits(content)
	result.Cost = s.CalculateCost(model, result.InputChars, result.OutputChars)
	result.Success = true
	if err := s.settleAIResult(ctx, userID, 0, model, taskDescription, &result, commit); err != nil {
		result.Success = false
		result.ErrorMessage = "扣费失败: " + err.Error()
		return result, &AISettlementError{Err: err}
	}
	s.recordModelCall(taskDescription, model.ModelID, true, duration, nil)
	return result, nil
}

func (s *AIService) Stream(ctx context.Context, userID int64, prompt, modelID string, maxTokens *int, temperature *float64, taskDescription string, onContent func(string) error) (AICallResult, error) {
	return s.StreamMessages(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, modelID, maxTokens, temperature, taskDescription, onContent)
}

func (s *AIService) StreamWithConfig(ctx context.Context, userID int64, prompt, modelID string, requestConfig *AIRequestConfig, maxTokens *int, temperature *float64, taskDescription string, onContent func(string) error) (AICallResult, error) {
	return s.StreamMessagesWithConfig(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, modelID, requestConfig, maxTokens, temperature, taskDescription, onContent)
}

func (s *AIService) StreamMessages(ctx context.Context, userID int64, messages []AIMessage, modelID string, maxTokens *int, temperature *float64, taskDescription string, onContent func(string) error) (AICallResult, error) {
	return s.StreamMessagesWithConfig(ctx, userID, messages, modelID, nil, maxTokens, temperature, taskDescription, onContent)
}

func (s *AIService) StreamMessagesWithConfig(ctx context.Context, userID int64, messages []AIMessage, modelID string, requestConfig *AIRequestConfig, maxTokens *int, temperature *float64, taskDescription string, onContent func(string) error) (AICallResult, error) {
	return s.StreamMessagesWithValidation(ctx, userID, messages, modelID, requestConfig, maxTokens, temperature, taskDescription, onContent, nil)
}

// StreamMessagesWithValidation settles credits only after the complete output
// passes the caller's format and content checks. Rejected attempts release the
// reservation and never consume either daily or purchased credits.
func (s *AIService) StreamMessagesWithValidation(ctx context.Context, userID int64, messages []AIMessage, modelID string, requestConfig *AIRequestConfig, maxTokens *int, temperature *float64, taskDescription string, onContent func(string) error, validate func(string) error, commit ...func(*gorm.DB) error) (AICallResult, error) {
	result := AICallResult{}
	model, err := s.resolveModelForTask(modelID, requestConfig, taskDescription)
	if err != nil {
		result.ErrorMessage = err.Error()
		return result, err
	}
	if fallback, ok := s.fallbackModelForTask(taskDescription, model); ok {
		return s.streamMessagesWithFallback(ctx, userID, messages, model, fallback, maxTokens, temperature, taskDescription, onContent, validate, commit...)
	}
	result.ModelID = model.ModelID
	inputChars := countTextUnits(messagesText(messages))
	estimatedCost := s.CalculateCost(model, inputChars, defaultEstimatedOutputChars)
	if !s.HasEnoughBalance(userID, estimatedCost) {
		err := errors.New("字数点余额不足")
		result.ErrorMessage = err.Error()
		return result, err
	}
	if err := s.Freeze(userID, estimatedCost); err != nil {
		result.ErrorMessage = err.Error()
		return result, err
	}
	apiKey, baseURL := s.ModelAPIConfigForRequest(model, requestConfig)
	if strings.TrimSpace(apiKey) == "" {
		_ = s.CancelFreeze(userID, estimatedCost)
		err := errors.New("AI服务未配置")
		result.ErrorMessage = err.Error()
		return result, err
	}
	url := normalizeChatCompletionsURL(baseURL)
	body := chatCompletionBody(model, messages, maxTokens, temperature, true)
	start := time.Now()
	fullContent, err := s.doStream(ctx, url, apiKey, body, onContent)
	if err == nil {
		err = ctx.Err()
	}
	duration := time.Since(start)
	if err != nil {
		_ = s.CancelFreeze(userID, estimatedCost)
		s.recordModelCall(taskDescription, model.ModelID, false, duration, err)
		result.ErrorMessage = "AI调用失败: " + err.Error()
		return result, err
	}
	result.Content = fullContent
	if err := s.validateStreamOutput(ctx, userID, estimatedCost, fullContent, validate); err != nil {
		result.ErrorMessage = err.Error()
		s.recordModelCall(taskDescription, model.ModelID, false, duration, err)
		return result, err
	}
	result.InputChars = inputChars
	result.OutputChars = countTextUnits(fullContent)
	result.Cost = s.CalculateCost(model, result.InputChars, result.OutputChars)
	result.Success = true
	if err := s.settleAIResult(ctx, userID, estimatedCost, model, taskDescription, &result, commit); err != nil {
		result.Success = false
		result.ErrorMessage = "扣费失败: " + err.Error()
		if cancelErr := s.CancelFreeze(userID, estimatedCost); cancelErr != nil {
			fmt.Printf("[AIService] CancelFreeze after confirm failure error: %v\n", cancelErr)
		}
		return result, err
	}
	s.recordModelCall(taskDescription, model.ModelID, true, duration, nil)
	return result, nil
}

// fallbackModelForTask is deliberately opt-in. An empty setting leaves the
// existing request path untouched, while a configured model is tried only
// after the primary provider returns a request or response error.
func (s *AIService) fallbackModelForTask(taskDescription string, primary AIModelConfig) (AIModelConfig, bool) {
	routeKey := fallbackRouteKey(taskDescription)
	if routeKey == "" {
		return AIModelConfig{}, false
	}
	fallbackID := strings.TrimSpace(s.SystemConfig(routeKey, ""))
	if fallbackID == "" && routeKey != "ai_fallback_model" && postProcessingRoute(taskDescription) == "" {
		fallbackID = strings.TrimSpace(s.SystemConfig("ai_fallback_model", ""))
	}
	if fallbackID == "" || strings.EqualFold(fallbackID, primary.ModelID) {
		return AIModelConfig{}, false
	}
	if fallback, err := s.ResolveModel(fallbackID); err == nil {
		// ResolveModel intentionally falls back to the default model when an
		// ID is unknown. Do not mistake that compatibility behavior for an
		// exact match here: route-only model IDs must be sent as entered.
		exact := strings.EqualFold(fallback.ModelID, fallbackID)
		if !exact {
			if numericID, parseErr := strconv.ParseInt(fallbackID, 10, 64); parseErr == nil {
				exact = fallback.ID == numericID
			}
		}
		if exact {
			if strings.EqualFold(fallback.ModelID, primary.ModelID) {
				return AIModelConfig{}, false
			}
			return fallback, true
		}
	}
	// Route-only models do not need to be added to the user-facing model list.
	// Reuse the primary model's billing/provider settings for this endpoint.
	fallback := primary
	fallback.ModelID = fallbackID
	fallback.DisplayName = fallbackID
	return fallback, true
}

func fallbackRouteKey(taskDescription string) string {
	if route := postProcessingRoute(taskDescription); route != "" {
		return "ai_route." + route + ".fallback_model"
	}
	switch strings.ToLower(strings.TrimSpace(taskDescription)) {
	case "chapter_summary", "chapter-summary":
		return "ai_route.chapter_summary.fallback_model"
	case "chapter_memory_extraction", "chapter-memory-extraction":
		return "ai_route.chapter_memory_extraction.fallback_model"
	case "core_state_extraction", "core_settings_extraction", "core-state-extraction", "core-settings-extraction":
		return "ai_route.core_state_extraction.fallback_model"
	case "entity_extraction", "entity-extraction":
		return "ai_route.entity_extraction.fallback_model"
	case "trace_removal_strong":
		return "ai_route.trace_removal_strong.fallback_model"
	default:
		// Optional global fallback covers user-facing writing and any future AI
		// task without changing behavior when the setting is empty.
		return "ai_fallback_model"
	}
}

func (s *AIService) callMessagesWithFallback(ctx context.Context, userID int64, messages []AIMessage, primary, fallback AIModelConfig, maxTokens *int, temperature *float64, taskDescription string, validate func(string) error, commit ...func(*gorm.DB) error) (AICallResult, error) {
	inputChars := countTextUnits(messagesText(messages))
	if !s.HasEnoughBalance(userID, s.CalculateCost(primary, inputChars, defaultEstimatedOutputChars)) {
		err := fmt.Errorf("字数点余额不足，预估需要 %.2f 点", s.CalculateCost(primary, inputChars, defaultEstimatedOutputChars))
		return AICallResult{ModelID: primary.ModelID, ErrorMessage: err.Error()}, err
	}
	call := func(model AIModelConfig) (string, int, time.Duration, error) {
		apiKey, baseURL := s.ModelAPIConfig(model)
		if strings.TrimSpace(apiKey) == "" {
			return "", 0, 0, errors.New("AI服务未配置，请联系管理员")
		}
		url := normalizeChatCompletionsURL(baseURL)
		body := chatCompletionBody(model, messages, maxTokens, temperature, false)
		start := time.Now()
		responseBody, statusCode, err := s.doJSON(ctx, url, apiKey, body)
		duration := time.Since(start)
		if err != nil {
			return "", statusCode, duration, err
		}
		content, err := parseChatContent(responseBody)
		if err == nil && strings.TrimSpace(content) == "" {
			err = errors.New("AI服务返回空内容")
		}
		return content, statusCode, duration, err
	}

	content, statusCode, duration, primaryErr := call(primary)
	if primaryErr == nil {
		if err := validateAIOutput(ctx, content, validate); err != nil {
			s.recordModelCallAttempt(taskDescription, primary.ModelID, false, duration, err, "PRIMARY")
			return AICallResult{Content: content, ModelID: primary.ModelID, ErrorMessage: err.Error()}, err
		}
		result := AICallResult{Content: content, InputChars: inputChars, OutputChars: countTextUnits(content), ModelID: primary.ModelID, Success: true}
		result.Cost = s.CalculateCost(primary, result.InputChars, result.OutputChars)
		if err := s.settleAIResult(ctx, userID, 0, primary, taskDescription, &result, commit); err != nil {
			result.Success = false
			result.ErrorMessage = "扣费失败: " + err.Error()
			return result, &AISettlementError{Err: err}
		}
		s.recordModelCallAttempt(taskDescription, primary.ModelID, true, duration, nil, "PRIMARY")
		return result, nil
	}
	s.recordModelCallAttempt(taskDescription, primary.ModelID, false, duration, primaryErr, "PRIMARY")
	if !canTryFallback(ctx, primaryErr) {
		return AICallResult{ModelID: primary.ModelID, ErrorMessage: callErrorMessage(statusCode, primaryErr)}, primaryErr
	}

	fallbackEstimate := s.CalculateCost(fallback, inputChars, defaultEstimatedOutputChars)
	if !s.HasEnoughBalance(userID, fallbackEstimate) {
		return AICallResult{ModelID: primary.ModelID, ErrorMessage: callErrorMessage(statusCode, primaryErr)}, primaryErr
	}
	content, fallbackStatus, fallbackDuration, fallbackErr := call(fallback)
	if fallbackErr != nil {
		s.recordModelCallAttempt(taskDescription, fallback.ModelID, false, fallbackDuration, fallbackErr, "FALLBACK")
		return AICallResult{ModelID: fallback.ModelID, ErrorMessage: callErrorMessage(fallbackStatus, fallbackErr)}, fallbackErr
	}
	result := AICallResult{Content: content, InputChars: inputChars, OutputChars: countTextUnits(content), ModelID: fallback.ModelID, Success: true}
	if err := validateAIOutput(ctx, content, validate); err != nil {
		s.recordModelCallAttempt(taskDescription, fallback.ModelID, false, fallbackDuration, err, "FALLBACK")
		return AICallResult{Content: content, ModelID: fallback.ModelID, ErrorMessage: err.Error()}, err
	}
	result.Cost = s.CalculateCost(fallback, result.InputChars, result.OutputChars)
	if err := s.settleAIResult(ctx, userID, 0, fallback, taskDescription, &result, commit); err != nil {
		result.Success = false
		result.ErrorMessage = "扣费失败: " + err.Error()
		return result, &AISettlementError{Err: err}
	}
	s.recordModelCallAttempt(taskDescription, fallback.ModelID, true, fallbackDuration, nil, "FALLBACK")
	return result, nil
}

func (s *AIService) streamMessagesWithFallback(ctx context.Context, userID int64, messages []AIMessage, primary, fallback AIModelConfig, maxTokens *int, temperature *float64, taskDescription string, onContent func(string) error, validate func(string) error, commit ...func(*gorm.DB) error) (AICallResult, error) {
	inputChars := countTextUnits(messagesText(messages))
	primaryEstimate := s.CalculateCost(primary, inputChars, defaultEstimatedOutputChars)
	if !s.HasEnoughBalance(userID, primaryEstimate) {
		err := errors.New("字数点余额不足")
		return AICallResult{ModelID: primary.ModelID, ErrorMessage: err.Error()}, err
	}
	if err := s.Freeze(userID, primaryEstimate); err != nil {
		return AICallResult{ModelID: primary.ModelID, ErrorMessage: err.Error()}, err
	}
	stream := func(model AIModelConfig) (string, []string, time.Duration, error) {
		apiKey, baseURL := s.ModelAPIConfig(model)
		if strings.TrimSpace(apiKey) == "" {
			return "", nil, 0, errors.New("AI服务未配置")
		}
		url := normalizeChatCompletionsURL(baseURL)
		body := chatCompletionBody(model, messages, maxTokens, temperature, true)
		chunks := make([]string, 0, 16)
		start := time.Now()
		content, err := s.doStream(ctx, url, apiKey, body, func(chunk string) error { chunks = append(chunks, chunk); return nil })
		if err == nil {
			err = ctx.Err()
		}
		if err == nil && strings.TrimSpace(content) == "" {
			err = errors.New("AI服务返回空内容")
		}
		return content, chunks, time.Since(start), err
	}
	emit := func(chunks []string) error {
		if onContent == nil {
			return nil
		}
		for _, chunk := range chunks {
			if err := onContent(chunk); err != nil {
				return err
			}
		}
		return nil
	}

	content, chunks, duration, primaryErr := stream(primary)
	if primaryErr == nil {
		if err := emit(chunks); err != nil {
			_ = s.CancelFreeze(userID, primaryEstimate)
			return AICallResult{ModelID: primary.ModelID, ErrorMessage: err.Error()}, err
		}
		if err := ctx.Err(); err != nil {
			_ = s.CancelFreeze(userID, primaryEstimate)
			return AICallResult{ModelID: primary.ModelID, ErrorMessage: err.Error()}, err
		}
		if err := s.validateStreamOutput(ctx, userID, primaryEstimate, content, validate); err != nil {
			s.recordModelCallAttempt(taskDescription, primary.ModelID, false, duration, err, "PRIMARY")
			return AICallResult{Content: content, ModelID: primary.ModelID, ErrorMessage: err.Error()}, err
		}
		result := AICallResult{Content: content, InputChars: inputChars, OutputChars: countTextUnits(content), ModelID: primary.ModelID, Success: true}
		result.Cost = s.CalculateCost(primary, result.InputChars, result.OutputChars)
		if err := s.settleAIResult(ctx, userID, primaryEstimate, primary, taskDescription, &result, commit); err != nil {
			result.Success = false
			result.ErrorMessage = "扣费失败: " + err.Error()
			if cancelErr := s.CancelFreeze(userID, primaryEstimate); cancelErr != nil {
				fmt.Printf("[AIService] CancelFreeze after confirm failure error: %v\n", cancelErr)
			}
			return result, err
		}
		s.recordModelCallAttempt(taskDescription, primary.ModelID, true, duration, nil, "PRIMARY")
		return result, nil
	}
	_ = s.CancelFreeze(userID, primaryEstimate)
	s.recordModelCallAttempt(taskDescription, primary.ModelID, false, duration, primaryErr, "PRIMARY")
	if !canTryFallback(ctx, primaryErr) {
		return AICallResult{ModelID: primary.ModelID, ErrorMessage: "AI调用失败: " + primaryErr.Error()}, primaryErr
	}
	fallbackEstimate := s.CalculateCost(fallback, inputChars, defaultEstimatedOutputChars)
	if !s.HasEnoughBalance(userID, fallbackEstimate) {
		return AICallResult{ModelID: primary.ModelID, ErrorMessage: "AI调用失败: " + primaryErr.Error()}, primaryErr
	}
	if err := s.Freeze(userID, fallbackEstimate); err != nil {
		return AICallResult{ModelID: primary.ModelID, ErrorMessage: "AI调用失败: " + primaryErr.Error()}, primaryErr
	}
	content, chunks, duration, fallbackErr := stream(fallback)
	if fallbackErr != nil {
		_ = s.CancelFreeze(userID, fallbackEstimate)
		s.recordModelCallAttempt(taskDescription, fallback.ModelID, false, duration, fallbackErr, "FALLBACK")
		return AICallResult{ModelID: fallback.ModelID, ErrorMessage: "AI调用失败: " + fallbackErr.Error()}, fallbackErr
	}
	if err := emit(chunks); err != nil {
		_ = s.CancelFreeze(userID, fallbackEstimate)
		return AICallResult{ModelID: fallback.ModelID, ErrorMessage: err.Error()}, err
	}
	if err := ctx.Err(); err != nil {
		_ = s.CancelFreeze(userID, fallbackEstimate)
		return AICallResult{ModelID: fallback.ModelID, ErrorMessage: err.Error()}, err
	}
	if err := s.validateStreamOutput(ctx, userID, fallbackEstimate, content, validate); err != nil {
		s.recordModelCallAttempt(taskDescription, fallback.ModelID, false, duration, err, "FALLBACK")
		return AICallResult{Content: content, ModelID: fallback.ModelID, ErrorMessage: err.Error()}, err
	}
	result := AICallResult{Content: content, InputChars: inputChars, OutputChars: countTextUnits(content), ModelID: fallback.ModelID, Success: true}
	result.Cost = s.CalculateCost(fallback, result.InputChars, result.OutputChars)
	if err := s.settleAIResult(ctx, userID, fallbackEstimate, fallback, taskDescription, &result, commit); err != nil {
		result.Success = false
		result.ErrorMessage = "扣费失败: " + err.Error()
		if cancelErr := s.CancelFreeze(userID, fallbackEstimate); cancelErr != nil {
			fmt.Printf("[AIService] CancelFreeze after confirm failure error: %v\n", cancelErr)
		}
		return result, err
	}
	s.recordModelCallAttempt(taskDescription, fallback.ModelID, true, duration, nil, "FALLBACK")
	return result, nil
}

func canTryFallback(ctx context.Context, err error) bool {
	if err == nil || ctx == nil {
		return false
	}
	// A client-side timeout is a provider failure and should be retried. Only
	// stop when the caller's context itself has been canceled or timed out.
	return ctx.Err() == nil
}

func callErrorMessage(statusCode int, err error) string {
	if statusCode > 0 {
		return fmt.Sprintf("AI服务响应错误(%d): %s", statusCode, err.Error())
	}
	return "AI调用失败: " + err.Error()
}

func (s *AIService) resolveModelForRequest(modelID string, requestConfig *AIRequestConfig) (AIModelConfig, error) {
	resolvedID := strings.TrimSpace(modelID)
	if requestConfig != nil && strings.TrimSpace(requestConfig.Model) != "" {
		resolvedID = strings.TrimSpace(requestConfig.Model)
	}
	model, err := s.ResolveModel(resolvedID)
	if err == nil {
		return model, nil
	}
	return model, err
}

func (s *AIService) ResolveModel(modelID string) (AIModelConfig, error) {
	model := AIModelConfig{}
	if !s.schema.TableExists("ai_model") {
		return model, errors.New("AI模型表未初始化")
	}
	if strings.TrimSpace(modelID) != "" {
		query := `
			SELECT id, model_id, display_name, provider, COALESCE(api_base_url, '') AS api_base_url,
			       COALESCE(api_key_ref, '') AS api_key_ref, COALESCE(max_tokens, 8192) AS max_tokens,
			       COALESCE(cost_multiplier, 1) AS cost_multiplier, temperature
			FROM ai_model
			WHERE available = 1 AND (model_id = ? OR id = ?)
			LIMIT 1
		`
		_ = s.db.Raw(query, strings.TrimSpace(modelID), strings.TrimSpace(modelID)).Scan(&model).Error
	}
	if model.ModelID == "" {
		_ = s.db.Raw(`
			SELECT id, model_id, display_name, provider, COALESCE(api_base_url, '') AS api_base_url,
			       COALESCE(api_key_ref, '') AS api_key_ref, COALESCE(max_tokens, 8192) AS max_tokens,
			       COALESCE(cost_multiplier, 1) AS cost_multiplier, temperature
			FROM ai_model
			WHERE available = 1
			ORDER BY is_default DESC, sort_order ASC, id ASC
			LIMIT 1
		`).Scan(&model).Error
	}
	if model.ModelID == "" {
		return model, errors.New("模型不可用")
	}
	if model.MaxTokens <= 0 {
		model.MaxTokens = 8192
	}
	if model.CostMultiplier <= 0 {
		model.CostMultiplier = 1
	}
	return model, nil
}

func (s *AIService) ModelAPIConfig(model AIModelConfig) (string, string) {
	return s.ModelAPIConfigForRequest(model, nil)
}

func (s *AIService) ModelAPIConfigForRequest(model AIModelConfig, requestConfig *AIRequestConfig) (string, string) {
	apiKey := s.SystemConfig("ai_api_key", "")
	baseURL := s.SystemConfig("ai_api_base_url", "")
	if strings.TrimSpace(apiKey) == "" && strings.TrimSpace(model.APIKeyRef) != "" {
		apiKey = s.SystemConfig(model.APIKeyRef, "")
	}
	if strings.TrimSpace(apiKey) == "" {
		provider := strings.ToLower(valueOrDefault(model.Provider, "openai"))
		apiKey = s.SystemConfig(provider+"_api_key", "")
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = model.APIBaseURL
	}
	if strings.TrimSpace(baseURL) == "" {
		provider := strings.ToLower(valueOrDefault(model.Provider, "openai"))
		baseURL = s.SystemConfig(provider+"_base_url", "")
	}
	return apiKey, baseURL
}

func (s *AIService) SystemConfig(key, fallback string) string {
	if !s.schema.TableExists("system_ai_config") {
		return fallback
	}
	var value string
	_ = s.db.Raw(`SELECT COALESCE(config_value, '') FROM system_ai_config WHERE config_key = ? LIMIT 1`, key).Scan(&value).Error
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func (s *AIService) CalculateCost(model AIModelConfig, inputChars, outputChars int) float64 {
	adjustedInput := float64(inputChars) / 10.0
	cost := (adjustedInput + float64(outputChars)) * model.CostMultiplier
	return math.Round(cost*100) / 100
}

func (s *AIService) HasEnoughBalance(userID int64, amount float64) bool {
	if amount <= 0 {
		return true
	}
	s.ensureCreditAccount(userID)
	var total float64
	_ = s.db.Raw(`
		SELECT `+s.creditAvailableExpr()+`
		FROM user_credits
		WHERE user_id = ?
	`, userID).Scan(&total).Error
	return total >= amount
}

func (s *AIService) Freeze(userID int64, amount float64) error {
	if amount <= 0 {
		return nil
	}
	s.ensureCreditAccount(userID)
	setClause := "updated_at = NOW()"
	if s.schema.ColumnExists("user_credits", "frozen_amount") {
		setClause = "frozen_amount = COALESCE(frozen_amount, 0) + ?, updated_at = NOW()"
	} else {
		setClause = "updated_at = NOW()"
	}
	args := []any{}
	if s.schema.ColumnExists("user_credits", "frozen_amount") {
		args = append(args, amount)
	}
	args = append(args, userID, amount)
	result := s.db.Exec(`
		UPDATE user_credits
		SET `+setClause+`
		WHERE user_id = ? AND `+s.creditAvailableExpr()+` >= ?
	`, args...)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("字数点余额不足")
	}
	return nil
}

func (s *AIService) CancelFreeze(userID int64, amount float64) error {
	if amount <= 0 {
		return nil
	}
	if !s.schema.ColumnExists("user_credits", "frozen_amount") {
		return nil
	}
	return s.db.Exec(`
		UPDATE user_credits
		SET frozen_amount = GREATEST(0, frozen_amount - ?), updated_at = NOW()
		WHERE user_id = ?
	`, amount, userID).Error
}

func (s *AIService) frozenCreditSelectExpr() string {
	if s.schema.ColumnExists("user_credits", "frozen_amount") {
		return "COALESCE(frozen_amount,0)"
	}
	return "0"
}

func (s *AIService) ConfirmConsumption(userID int64, frozenAmount, actualAmount float64, modelID string, inputChars, outputChars int, description string, commit ...func(*gorm.DB) error) error {
	return s.settleConsumption(userID, frozenAmount, actualAmount, modelID, inputChars, outputChars, description, nil, commit...)
}

func (s *AIService) Consume(userID int64, amount float64, modelID string, inputChars, outputChars int, description string, commit ...func(*gorm.DB) error) error {
	s.ensureCreditAccount(userID)
	return s.settleConsumption(userID, 0, amount, modelID, inputChars, outputChars, description, nil, commit...)
}

func (s *AIService) settleAIResult(ctx context.Context, userID int64, reserved float64, model AIModelConfig, description string, result *AICallResult, commit []func(*gorm.DB) error) error {
	err := s.settleConsumption(userID, reserved, result.Cost, model.DisplayNameOrID(), result.InputChars, result.OutputChars, description, &result.Cost,
		aiOutputCommit(ctx, result, commit))
	if err != nil {
		result.Cost = 0
	}
	return err
}

func (s *AIService) settleConsumption(userID int64, reserved, amount float64, modelID string, inputChars, outputChars int, description string, actual *float64, commit ...func(*gorm.DB) error) error {
	useDaily := s.dailyFreeColumnsAvailable() && strings.EqualFold(s.SystemConfig("daily_free_credits_enabled", "true"), "true")
	return s.db.Transaction(func(tx *gorm.DB) error {
		var credit struct {
			Balance          float64
			DailyFreeBalance float64
			FrozenAmount     float64
		}
		daily := "0"
		if useDaily {
			daily = s.dailyFreeSelectExpr()
		}
		err := tx.Raw(`SELECT COALESCE(balance,0) AS balance, `+daily+` AS daily_free_balance, `+s.frozenCreditSelectExpr()+` AS frozen_amount FROM user_credits WHERE user_id = ? FOR UPDATE`, userID).Scan(&credit).Error
		if err != nil {
			return err
		}
		otherReservations := math.Max(0, credit.FrozenAmount-reserved)
		if reserved > 0 && s.schema.ColumnExists("user_credits", "frozen_amount") {
			if err := tx.Exec(`UPDATE user_credits SET frozen_amount = ?, updated_at = NOW() WHERE user_id = ?`, otherReservations, userID).Error; err != nil {
				return err
			}
		}
		available := math.Max(0, credit.Balance+credit.DailyFreeBalance-otherReservations)
		charged := math.Min(amount, available)
		if err := s.consumeWithTx(tx, userID, charged, credit.Balance, credit.DailyFreeBalance, modelID, inputChars, outputChars, description); err != nil {
			return err
		}
		if actual != nil {
			*actual = charged
		}
		for _, save := range commit {
			if err := save(tx); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *AIService) consumeWithTx(tx *gorm.DB, userID int64, amount, packageBalance, dailyBalance float64, modelID string, inputChars, outputChars int, description string) error {
	remaining := amount
	if dailyBalance > 0 {
		deduct := math.Min(dailyBalance, remaining)
		if deduct > 0 {
			if err := tx.Exec(`UPDATE user_credits SET daily_free_balance = daily_free_balance - ?, total_consumed = total_consumed + ?, updated_at = NOW() WHERE user_id = ?`, deduct, deduct, userID).Error; err != nil {
				return err
			}
			if err := s.recordCreditTransaction(tx, userID, -deduct, dailyBalance, dailyBalance-deduct, modelID, inputChars, outputChars, description, "DAILY_FREE"); err != nil {
				return err
			}
			remaining -= deduct
		}
	}
	if remaining > 0 {
		actualDeduct := math.Min(packageBalance, remaining)
		if err := tx.Exec(`UPDATE user_credits SET balance = GREATEST(0, balance - ?), total_consumed = total_consumed + ?, updated_at = NOW() WHERE user_id = ?`, remaining, actualDeduct, userID).Error; err != nil {
			return err
		}
		if err := s.recordCreditTransaction(tx, userID, -actualDeduct, packageBalance, math.Max(0, packageBalance-actualDeduct), modelID, inputChars, outputChars, description, "PACKAGE"); err != nil {
			return err
		}
	}
	return nil
}

func (s *AIService) EnsureCreditAccount(userID int64) {
	s.ensureCreditAccount(userID)
}

func (s *AIService) ensureCreditAccount(userID int64) {
	if !s.schema.TableExists("user_credits") || userID <= 0 {
		return
	}
	gift := safeInitialGiftCredits(s.SystemConfig("new_user_gift_credits", "100"), 100)
	_ = s.db.Exec(`
		INSERT IGNORE INTO user_credits (user_id, balance, total_gifted, created_at, updated_at)
		VALUES (?, ?, ?, NOW(), NOW())
	`, userID, gift, gift).Error
	if s.dailyFreeColumnsAvailable() && strings.EqualFold(s.SystemConfig("daily_free_credits_enabled", "true"), "true") {
		daily, _ := strconv.ParseFloat(s.SystemConfig("daily_free_credits_amount", "50000"), 64)
		_ = s.db.Exec(`
			UPDATE user_credits
			SET daily_free_balance = ?, daily_free_last_reset = CURDATE(), updated_at = NOW()
			WHERE user_id = ? AND (daily_free_last_reset IS NULL OR daily_free_last_reset < CURDATE())
		`, daily, userID).Error
	}
}

func (s *AIService) creditAvailableExpr() string {
	expr := "COALESCE(balance, 0)"
	if s.schema.ColumnExists("user_credits", "frozen_amount") {
		expr += " - COALESCE(frozen_amount, 0)"
	}
	if s.schema.ColumnExists("user_credits", "daily_free_balance") {
		expr += " + COALESCE(daily_free_balance, 0)"
	}
	return expr
}

func (s *AIService) dailyFreeSelectExpr() string {
	if s.schema.ColumnExists("user_credits", "daily_free_balance") {
		return "COALESCE(daily_free_balance, 0)"
	}
	return "0"
}

func (s *AIService) dailyFreeColumnsAvailable() bool {
	return s.schema.ColumnExists("user_credits", "daily_free_balance") && s.schema.ColumnExists("user_credits", "daily_free_last_reset")
}

func (s *AIService) recordCreditTransaction(tx *gorm.DB, userID int64, amount, before, after float64, modelID string, inputChars, outputChars int, description, source string) error {
	if !s.schema.TableExists("credit_transactions") {
		return nil
	}
	return tx.Exec(`
		INSERT INTO credit_transactions (user_id, type, amount, balance_before, balance_after, model_id, input_tokens, output_tokens, description, credit_source, created_at)
		VALUES (?, 'CONSUME', ?, ?, ?, ?, ?, ?, ?, ?, NOW())
	`, userID, amount, before, after, modelID, inputChars, outputChars, CreditTransactionDescription(description), source).Error
}

func (s *AIService) recordModelCall(taskType, requestedModel string, success bool, duration time.Duration, err error) {
	s.recordModelCallAttempt(taskType, requestedModel, success, duration, err, "PRIMARY")
}

func (s *AIService) recordModelCallAttempt(taskType, requestedModel string, success bool, duration time.Duration, err error, attemptType string) {
	if success || !s.schema.TableExists("ai_model_call_logs") || strings.TrimSpace(requestedModel) == "" {
		return
	}
	var errorMessage any
	var errorType any
	if err != nil {
		errorMessage = SanitizeErrorLog(err.Error(), 500)
		errorType = "ERROR"
	}
	_ = s.db.Table("ai_model_call_logs").Create(map[string]any{
		"task_type":       taskType,
		"requested_model": requestedModel,
		"attempt_type":    attemptType,
		"success":         success,
		"error_type":      errorType,
		"error_message":   errorMessage,
		"duration_ms":     duration.Milliseconds(),
		"created_at":      time.Now(),
	}).Error
}

func (s *AIService) postChatCompletion(ctx context.Context, url, apiKey string, body map[string]any, stream bool, readResponse func(*http.Response, bool, bool, bool) (retryTemperature bool, err error)) (int, error) {
	client := s.client
	if stream && s.streamClient != nil {
		client = s.streamClient
	}
	if client == nil {
		client = &http.Client{Timeout: aiRequestTimeout}
	}
	send := func(body map[string]any) (*http.Response, error) {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+apiKey)
		if stream {
			req.Header.Set("Accept", "text/event-stream")
		}
		return client.Do(req)
	}
	// Each rejected optional field can be removed only once per request.
	body = maps.Clone(body)
	modelID, _ := body["model"].(string)
	var optionalReasoningField string
	// Gemini requests keep their thinking budget even when a gateway rejects it.
	if !isGeminiModel(modelID) {
		optionalReasoningField = reasoningField(body)
	}
	channel, haiku := haikuChannel(modelID, url, apiKey)
	if haiku && s.haikuChannels.disabled(channel, time.Now()) {
		delete(body, "reasoning_effort")
		optionalReasoningField = reasoningField(body)
	}
	learnChannel := false
	for {
		checkHaiku := haiku && optionalReasoningField == "reasoning_effort"
		resp, err := send(body)
		if err != nil {
			return 0, err
		}
		_, hasTemperature := body["temperature"]
		validationError := resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnprocessableEntity
		// Some gateways wrap upstream validation errors in a 500 or 502.
		gatewayError := resp.StatusCode == http.StatusInternalServerError || resp.StatusCode == http.StatusBadGateway
		if (validationError && (hasTemperature || optionalReasoningField != "")) || (gatewayError && hasTemperature) {
			rejection, err := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if err != nil {
				return 0, err
			}
			if ctx.Err() == nil {
				switch {
				case hasTemperature && (validationError || isProviderErrorResponse(rejection)) && rejectsTemperature(rejection):
					delete(body, "temperature")
					continue
				case validationError && optionalReasoningField != "" && rejectsOptionalReasoning(rejection, optionalReasoningField, checkHaiku):
					learnChannel = checkHaiku
					delete(body, optionalReasoningField)
					optionalReasoningField = ""
					continue
				}
			}
			resp.Body = io.NopCloser(bytes.NewReader(rejection))
		}
		retryTemperature, err := readResponse(resp, hasTemperature, checkHaiku, learnChannel)
		_ = resp.Body.Close()
		var rejected haikuThinkingRejection
		if checkHaiku && ctx.Err() == nil && errors.As(err, &rejected) {
			delete(body, optionalReasoningField)
			optionalReasoningField = ""
			learnChannel = true
			continue
		}
		if !hasTemperature || !retryTemperature || ctx.Err() != nil {
			if learnChannel && err == nil && !retryTemperature && ctx.Err() == nil && resp.StatusCode >= 200 && resp.StatusCode < 300 {
				s.haikuChannels.remember(channel, time.Now())
			}
			return resp.StatusCode, err
		}
		delete(body, "temperature")
	}
}

func (s *AIService) doJSON(ctx context.Context, url, apiKey string, body map[string]any) ([]byte, int, error) {
	var responseBody []byte
	statusCode, err := s.postChatCompletion(ctx, url, apiKey, body, false, func(resp *http.Response, hasTemperature, checkHaiku, validateRetry bool) (bool, error) {
		data, err := io.ReadAll(resp.Body)
		responseBody = nil
		if err != nil {
			return false, err
		}
		responseBody = data
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return false, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateString(string(data), 500))
		}
		if hasTemperature && isTemperatureErrorResponse(data) {
			return true, nil
		}
		if checkHaiku && isProviderErrorResponse(data) && rejectsHaikuThinking(data) {
			return false, haikuThinkingRejection{fmt.Errorf("AI服务错误: %s", truncateString(string(data), 500))}
		}
		if validateRetry {
			_, parseErr := parseChatContent(data)
			return false, parseErr
		}
		return false, nil
	})
	if statusCode == 0 {
		return nil, 0, err
	}
	return responseBody, statusCode, err
}

func (s *AIService) doStream(ctx context.Context, url, apiKey string, body map[string]any, onContent func(string) error) (string, error) {
	var content string
	_, err := s.postChatCompletion(ctx, url, apiKey, body, true, func(resp *http.Response, hasTemperature, checkHaiku, _ bool) (bool, error) {
		var err error
		content, err = readChatStream(ctx, resp, hasTemperature, checkHaiku, onContent)
		var rejection temperatureRejection
		return errors.As(err, &rejection), err
	})
	return content, err
}

func readChatStream(ctx context.Context, resp *http.Response, hasTemperature, checkHaiku bool, onContent func(string) error) (string, error) {
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		responseBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateString(string(responseBody), 500))
	}
	if !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		responseBody, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			return "", readErr
		}
		content, parseErr := parseChatContent(responseBody)
		if parseErr != nil {
			if hasTemperature && isTemperatureErrorResponse(responseBody) {
				return "", temperatureRejection{parseErr}
			}
			if checkHaiku && isProviderErrorResponse(responseBody) && rejectsHaikuThinking(responseBody) {
				return "", haikuThinkingRejection{parseErr}
			}
			return "", parseErr
		}
		content = sanitizeThinkBlocks(content)
		if content == "" {
			return "", errors.New("AI服务返回空内容")
		}
		if onContent != nil {
			if callbackErr := onContent(content); callbackErr != nil {
				return content, callbackErr
			}
		}
		return content, nil
	}
	var builder strings.Builder
	var nonSSE strings.Builder
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	// A think block can be split across stream chunks, so per-chunk regex
	// sanitizing is not enough: the filter keeps state across chunks and
	// withholds a trailing partial tag until the next chunk arrives.
	thinkFilter := newStreamThinkFilter()
	var eventType string
	var dataLines []string
	sawData := false
	providerError := func(err error, payload string, explicitErrorEvent bool) error {
		if hasTemperature && builder.Len() == 0 {
			data := []byte(payload)
			if (explicitErrorEvent && rejectsTemperature(data)) || (!explicitErrorEvent && isTemperatureErrorResponse(data)) {
				return temperatureRejection{err}
			}
		}
		if checkHaiku && builder.Len() == 0 && (explicitErrorEvent || isProviderErrorResponse([]byte(payload))) && rejectsHaikuThinking([]byte(payload)) {
			return haikuThinkingRejection{err}
		}
		return err
	}
	processEvent := func(evType, payload string) error {
		payload = strings.TrimSpace(payload)
		if payload == "" {
			return nil
		}
		var frame map[string]any
		if json.Unmarshal([]byte(payload), &frame) == nil {
			if err := aiResponseFailure(frame); err != nil {
				return providerError(err, payload, strings.EqualFold(evType, "error"))
			}
		}
		if strings.EqualFold(evType, "error") {
			return providerError(fmt.Errorf("AI服务错误: %s", truncateString(payload, 500)), payload, true)
		}
		chunk := parseStreamChunk(payload)
		if chunk == "" {
			return nil
		}
		chunk = thinkFilter.feed(chunk)
		if chunk == "" {
			return nil
		}
		builder.WriteString(chunk)
		if onContent != nil {
			if err := onContent(chunk); err != nil {
				return err
			}
		}
		return nil
	}
	flushEvent := func() error {
		if len(dataLines) == 0 {
			eventType = ""
			return nil
		}
		joined := strings.Join(dataLines, "\n")
		ev := eventType
		dataLines = nil
		eventType = ""
		return processEvent(ev, joined)
	}
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			if err := flushEvent(); err != nil {
				return builder.String(), err
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "event:") {
			if err := flushEvent(); err != nil {
				return builder.String(), err
			}
			eventType = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(line, "event:")))
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			if !sawData && nonSSE.Len() < 8192 {
				nonSSE.WriteString(line)
				nonSSE.WriteByte('\n')
			}
			continue
		}
		sawData = true
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			if err := flushEvent(); err != nil {
				return builder.String(), err
			}
			break
		}
		if payload == "" {
			continue
		}
		if len(dataLines) == 0 && !strings.EqualFold(eventType, "error") && json.Valid([]byte(payload)) {
			ev := eventType
			eventType = ""
			if err := processEvent(ev, payload); err != nil {
				return builder.String(), err
			}
			continue
		}
		dataLines = append(dataLines, payload)
		if joined := strings.Join(dataLines, "\n"); json.Valid([]byte(joined)) {
			if err := flushEvent(); err != nil {
				return builder.String(), err
			}
		}
	}
	if err := flushEvent(); err != nil {
		return builder.String(), err
	}
	if err := scanner.Err(); err != nil {
		return builder.String(), err
	}
	if err := ctx.Err(); err != nil {
		return builder.String(), err
	}
	if tail := thinkFilter.flush(); tail != "" {
		builder.WriteString(tail)
		if onContent != nil {
			if err := onContent(tail); err != nil {
				return builder.String(), err
			}
		}
	}
	if !sawData && nonSSE.Len() > 0 {
		var rawFrame map[string]any
		payload := strings.TrimSpace(nonSSE.String())
		if json.Unmarshal([]byte(payload), &rawFrame) == nil {
			if err := aiResponseFailure(rawFrame); err != nil {
				return "", providerError(err, payload, false)
			}
		}
	}
	if strings.TrimSpace(builder.String()) == "" {
		return "", errors.New("AI服务返回空内容")
	}
	return builder.String(), nil
}

func normalizeChatCompletionsURL(baseURL string) string {
	value := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if value == "" {
		value = "https://api.openai.com/v1"
	}
	if strings.HasSuffix(value, "/chat/completions") {
		return value
	}
	// Only treat a trailing "/v1" path segment as an already-versioned base.
	// strings.Contains(value, "/v1") would misjudge "/v10" or "/v1beta".
	if !strings.HasSuffix(value, "/v1") {
		value += "/v1"
	}
	return value + "/chat/completions"
}

func parseChatContent(data []byte) (string, error) {
	text := strings.TrimSpace(string(data))
	if strings.HasPrefix(text, "<") || strings.Contains(strings.ToLower(text), "<html") {
		return "", errors.New("AI服务返回异常（HTML响应），请检查API配置")
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", fmt.Errorf("AI服务响应格式错误: %w", err)
	}
	if err := aiResponseFailure(payload); err != nil {
		return "", err
	}
	choices, _ := payload["choices"].([]any)
	if len(choices) == 0 {
		return "", errors.New("AI服务返回空 choices")
	}
	choice, _ := choices[0].(map[string]any)
	message, _ := choice["message"].(map[string]any)
	content := streamTextValue(message["content"])
	content = sanitizeThinkBlocks(content)
	if strings.TrimSpace(content) == "" {
		return "", errors.New("AI服务返回空内容")
	}
	return content, nil
}

// Reject explicit provider failures even when they arrive with HTTP 200 or
// after partial streaming output. Do not require vendor-specific success fields.
func aiResponseFailure(payload map[string]any) error {
	if errorObj, ok := payload["error"]; ok && errorObj != nil {
		return fmt.Errorf("AI服务错误: %v", errorObj)
	}
	if frameType, ok := payload["type"].(string); ok && strings.EqualFold(strings.TrimSpace(frameType), "error") {
		return fmt.Errorf("AI服务错误: %v", payload)
	}
	if choices, _ := payload["choices"].([]any); len(choices) > 0 {
		choice, _ := choices[0].(map[string]any)
		if err := finishReasonFailure(choice["finish_reason"]); err != nil {
			return err
		}
		for _, key := range []string{"message", "delta"} {
			message, _ := choice[key].(map[string]any)
			if refusal, _ := message["refusal"].(string); strings.TrimSpace(refusal) != "" {
				return errors.New("AI服务拒绝生成本次内容，请调整输入后重试")
			}
		}
	}
	if candidates, _ := payload["candidates"].([]any); len(candidates) > 0 {
		if candidate, ok := candidates[0].(map[string]any); ok {
			if err := finishReasonFailure(candidate["finishReason"]); err != nil {
				return err
			}
			if err := finishReasonFailure(candidate["finish_reason"]); err != nil {
				return err
			}
		}
	}
	return nil
}

func finishReasonFailure(value any) error {
	reason, _ := value.(string)
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case "length", "max_tokens":
		return errors.New("AI输出达到长度上限，结果不完整，请调整输出上限后重试")
	case "content_filter", "safety", "recitation", "prohibited_content", "blocklist":
		return errors.New("AI输出被服务商安全策略中止，请调整输入后重试")
	default:
		return nil
	}
}

func parseStreamChunk(payload string) string {
	var data map[string]any
	if json.Unmarshal([]byte(payload), &data) != nil {
		if looksLikeBrokenJSONFragment(payload) {
			return ""
		}
		// A few OpenAI-compatible gateways send plain text in a data line.
		return payload
	}
	if content := streamTextValue(data["content"]); content != "" {
		return content
	}
	choices, _ := data["choices"].([]any)
	var choice map[string]any
	if len(choices) > 0 {
		choice, _ = choices[0].(map[string]any)
	}
	if text := streamTextValue(choice["text"]); text != "" {
		return text
	}
	delta, _ := choice["delta"].(map[string]any)
	if content := streamTextValue(delta["content"]); content != "" {
		return content
	}
	if text := streamTextValue(delta["text"]); text != "" {
		return text
	}
	message, _ := choice["message"].(map[string]any)
	if content := streamTextValue(message["content"]); content != "" {
		return content
	}
	if text := streamTextValue(message["text"]); text != "" {
		return text
	}
	if candidates, ok := data["candidates"].([]any); ok && len(candidates) > 0 {
		if candidate, ok := candidates[0].(map[string]any); ok {
			if content, ok := candidate["content"].(map[string]any); ok {
				if text := streamTextValue(content["parts"]); text != "" {
					return text
				}
			}
			if text := streamTextValue(candidate["text"]); text != "" {
				return text
			}
		}
	}
	return streamTextValue(choice["content"])
}

func streamTextValue(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case []any:
		var builder strings.Builder
		for _, item := range typed {
			switch part := item.(type) {
			case string:
				builder.WriteString(part)
			case map[string]any:
				if text, ok := part["text"].(string); ok {
					builder.WriteString(text)
				} else if content, ok := part["content"].(string); ok {
					builder.WriteString(content)
				}
			}
		}
		return builder.String()
	default:
		return ""
	}
}

func sanitizeThinkBlocks(text string) string {
	if text == "" {
		return ""
	}
	text = regexpThinkClosed.ReplaceAllString(text, "")
	text = regexpThinkOpen.ReplaceAllString(text, "")
	text = regexpThinkClosePrefix.ReplaceAllString(text, "")
	return text
}

// streamThinkFilter removes <think>...</think> blocks from a token stream
// where the opening and closing tags may arrive in different chunks. It keeps
// the content before an opening tag, drops everything between the tags, and
// holds back a trailing partial tag so it can be matched against the next
// chunk.
type streamThinkFilter struct {
	inThink bool
	carry   string
}

func newStreamThinkFilter() *streamThinkFilter {
	return &streamThinkFilter{}
}

var (
	thinkOpenTag  = "<" + "think" + ">"
	thinkCloseTag = "<" + "/" + "think" + ">"
)

func (f *streamThinkFilter) feed(chunk string) string {
	data := f.carry + chunk
	f.carry = ""
	var out strings.Builder
	for {
		if f.inThink {
			idx := strings.Index(data, thinkCloseTag)
			if idx < 0 {
				f.carry = partialTagSuffix(data, thinkCloseTag)
				return out.String()
			}
			data = data[idx+len(thinkCloseTag):]
			f.inThink = false
			continue
		}
		idx := strings.Index(data, thinkOpenTag)
		closeIdx := strings.Index(data, thinkCloseTag)
		if closeIdx >= 0 && (idx < 0 || closeIdx < idx) {
			// A close tag without a preceding open tag: everything before it
			// is think content whose open tag was never emitted (same behavior
			// as the whole-text sanitizer).
			data = data[closeIdx+len(thinkCloseTag):]
			continue
		}
		if idx < 0 {
			keep := len(data) - maxInt(partialTagSuffixLen(data, thinkOpenTag), partialTagSuffixLen(data, thinkCloseTag))
			out.WriteString(data[:keep])
			f.carry = data[keep:]
			return out.String()
		}
		out.WriteString(data[:idx])
		data = data[idx+len(thinkOpenTag):]
		f.inThink = true
	}
}

func looksLikeBrokenJSONFragment(payload string) bool {
	trimmed := strings.TrimSpace(payload)
	if trimmed == "" {
		return true
	}
	if trimmed == "{" || trimmed == "}" || trimmed == "[" || trimmed == "]" {
		return true
	}
	return strings.HasPrefix(trimmed, "{") && strings.Contains(trimmed, `"error"`)
}

func (f *streamThinkFilter) flush() string {
	if f.inThink || f.carry == "" {
		f.carry = ""
		return ""
	}
	tail := f.carry
	f.carry = ""
	return tail
}

// partialTagSuffixLen returns the length of the longest suffix of data that is
// a proper prefix of tag, so a tag split across chunks is held back instead of
// being emitted as plain text.
func partialTagSuffixLen(data, tag string) int {
	max := len(tag) - 1
	if max > len(data) {
		max = len(data)
	}
	for n := max; n > 0; n-- {
		if data[len(data)-n:] == tag[:n] {
			return n
		}
	}
	return 0
}

func partialTagSuffix(data, tag string) string {
	return data[len(data)-partialTagSuffixLen(data, tag):]
}

func messagesText(messages []AIMessage) string {
	parts := make([]string, 0, len(messages))
	for _, msg := range messages {
		parts = append(parts, msg.Content)
	}
	return strings.Join(parts, "\n")
}

func (m AIModelConfig) DisplayNameOrID() string {
	if strings.TrimSpace(m.DisplayName) != "" {
		return m.DisplayName
	}
	return m.ModelID
}

func truncateString(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
