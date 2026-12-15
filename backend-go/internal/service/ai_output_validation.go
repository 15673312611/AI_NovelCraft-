package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// AIOutputValidationError distinguishes a rejected model result from provider
// and billing failures, so only a rejected result gets a correction attempt.
type AIOutputValidationError struct{ Err error }

func (e *AIOutputValidationError) Error() string { return e.Err.Error() }
func (e *AIOutputValidationError) Unwrap() error { return e.Err }

// AISettlementError must not trigger another provider call: the output was
// valid, but billing or its associated database commit failed.
type AISettlementError struct{ Err error }

func (e *AISettlementError) Error() string { return e.Err.Error() }
func (e *AISettlementError) Unwrap() error { return e.Err }

func validateAIOutput(ctx context.Context, content string, validate func(string) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(content) == "" {
		return errors.New("AI服务返回空内容")
	}
	if validate != nil {
		if err := validate(content); err != nil {
			return &AIOutputValidationError{Err: err}
		}
	}
	return ctx.Err()
}

// Cancellation may arrive while waiting for the credit lock or saving output,
// after validation has passed. Check inside the same settlement transaction so
// both the charge and any saves roll back before returning cancellation.
type aiResultCommitKey struct{}

// A background task can checkpoint its item and actual charge in the output transaction.
func withAIResultCommit(ctx context.Context, commit func(*gorm.DB, AICallResult) error) context.Context {
	return context.WithValue(ctx, aiResultCommitKey{}, commit)
}

func aiOutputCommit(ctx context.Context, result *AICallResult, saves []func(*gorm.DB) error) func(*gorm.DB) error {
	return func(tx *gorm.DB) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if commit, ok := ctx.Value(aiResultCommitKey{}).(func(*gorm.DB, AICallResult) error); ok {
			if err := commit(tx, *result); err != nil {
				return err
			}
		}
		for _, save := range saves {
			if err := save(tx); err != nil {
				return err
			}
		}
		return ctx.Err()
	}
}

// CallWithValidation preserves the non-streaming provider protocol. Validation
// runs before charging; optional saves share the billing transaction, without
// holding a database transaction open during the provider request.
func (s *AIService) CallWithValidation(ctx context.Context, userID int64, prompt, modelID string, requestConfig *AIRequestConfig, maxTokens *int, temperature *float64, taskDescription string, validate func(string) error, commit ...func(*gorm.DB) error) (AICallResult, error) {
	return s.CallMessagesWithValidation(ctx, userID, []AIMessage{{Role: "user", Content: prompt}}, modelID, requestConfig, maxTokens, temperature, taskDescription, validate, commit...)
}

func (s *AIService) validateStreamOutput(ctx context.Context, userID int64, reserved float64, content string, validate func(string) error) error {
	if err := validateAIOutput(ctx, content, validate); err != nil {
		if releaseErr := s.CancelFreeze(userID, reserved); releaseErr != nil {
			// Do not retry and reserve again when releasing the previous
			// reservation failed. Preserve both errors for diagnostics.
			var rejected *AIOutputValidationError
			if errors.As(err, &rejected) {
				err = rejected.Err
			}
			return errors.Join(err, fmt.Errorf("释放字数点冻结失败：%w", releaseErr))
		}
		return err
	}
	return nil
}
