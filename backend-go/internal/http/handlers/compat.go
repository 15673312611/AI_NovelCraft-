package handlers

import (
	"novel-backend-go/internal/service"
	"regexp"
)

type CompatHandler struct {
	services *service.Services
}

const (
	maxCompatPackageCredits      = 100000000.0
	maxCompatRegistrationCredits = 1000000.0
	maxAgenticBatchCount         = 50
	maxWorkflowItemCount         = 100
)

var (
	regexpTrailingComma          = regexp.MustCompile(`,\s*([}\]])`)
	regexpTemplateVariable       = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_]+)\s*}}`)
	regexpSimpleFormatSpecifier  = regexp.MustCompile(`%(\d+\$)?[sd]`)
	regexpEscapedFormatSpecifier = regexp.MustCompile(`%%`)
	regexpAIReasoningBlock       = regexp.MustCompile(`(?is)<(?:think|analysis|reasoning)>.*?</(?:think|analysis|reasoning)>`)
	regexpAIReasoningOpen        = regexp.MustCompile(`(?is)<(?:think|analysis|reasoning)>.*`)
)

type yiPayConfig struct {
	Enabled            bool
	GatewayURL         string
	PID                string
	Key                string
	NotifyURL          string
	ReturnURL          string
	OrderExpireMinutes int
	SupportedTypes     []string
}

func NewCompatHandler(services *service.Services) *CompatHandler {
	return &CompatHandler{services: services}
}
