package service

const MaxAIOutputTokens = 25000

func applyAIMaxTokens(body map[string]any, requested *int) {
	limit := MaxAIOutputTokens
	if requested != nil && *requested > 0 && *requested < limit {
		limit = *requested
	}
	body["max_tokens"] = limit
}
