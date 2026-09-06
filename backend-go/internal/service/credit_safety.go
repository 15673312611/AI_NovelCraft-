package service

import (
	"math"
	"strconv"
	"strings"
)

const maxInitialGiftCredits = 1000000.0

func safeInitialGiftCredits(raw string, fallback float64) float64 {
	gift, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(gift) || math.IsInf(gift, 0) || gift < 0 {
		return fallback
	}
	if gift > maxInitialGiftCredits {
		return maxInitialGiftCredits
	}
	return gift
}

func configBool(raw string, fallback bool) bool {
	value := strings.ToLower(strings.TrimSpace(raw))
	switch value {
	case "1", "true", "yes", "on", "enabled":
		return true
	case "0", "false", "no", "off", "disabled":
		return false
	default:
		return fallback
	}
}
