package http

import (
	"regexp"
	"testing"

	"novel-backend-go/internal/config"
	"novel-backend-go/internal/service"
)

func TestNewRouterRegistersWithoutPanic(t *testing.T) {
	cfg := &config.Config{}
	cfg.Server.APIPrefix = "/api"

	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("router registration panicked: %v", recovered)
		}
	}()

	router := NewRouter(cfg, &service.Services{})
	if router == nil {
		t.Fatal("router is nil")
	}
}

func TestRouterMatchesJavaClientRoutes(t *testing.T) {
	cfg := &config.Config{}
	cfg.Server.APIPrefix = "/api"

	router := NewRouter(cfg, &service.Services{})
	registered := map[string]bool{}
	for _, route := range router.Routes() {
		path := route.Path
		if len(path) >= len(cfg.Server.APIPrefix) && path[:len(cfg.Server.APIPrefix)] == cfg.Server.APIPrefix {
			path = path[len(cfg.Server.APIPrefix):]
			if path == "" {
				path = "/"
			}
		}
		registered[route.Method+" "+canonicalRoutePath(path)] = true
	}

	javaRoutes := []string{
		"GET /admin/credits/config/registration-bonus",
		"PUT /admin/credits/config/registration-bonus",
		"GET /admin/credits/packages",
		"POST /admin/credits/packages",
		"DELETE /admin/credits/packages/:id",
		"PUT /admin/credits/packages/:id",
		"GET /agent-runs",
		"POST /agent-runs",
		"GET /agent-runs/:id",
		"POST /agent-runs/:id/cancel",
		"GET /agent-runs/:id/events",
		"POST /agent-runs/:id/execution",
		"POST /agent-runs/:id/start",
		"GET /agent-skills",
		"POST /agent-skills",
		"POST /agent-skills/draft",
		"DELETE /agent-skills/:id",
		"GET /agent-skills/:id",
		"PUT /agent-skills/:id",
		"POST /agentic/generate-chapters-stream",
		"DELETE /agentic/graph/character-state",
		"PUT /agentic/graph/character-state",
		"GET /agentic/graph/data/:novelId",
		"DELETE /agentic/graph/open-quest",
		"PUT /agentic/graph/open-quest",
		"DELETE /agentic/graph/relationship-state",
		"PUT /agentic/graph/relationship-state",
		"GET /agentic/narrative-ledger/:novelId",
		"PUT /agentic/narrative-ledger/:novelId",
		"GET /ai-generator",
		"GET /ai-generator/:id",
		"GET /ai-tasks",
		"POST /ai-tasks",
		"POST /ai-tasks/estimate-cost",
		"GET /ai-tasks/models",
		"GET /ai-tasks/statistics",
		"DELETE /ai-tasks/:id",
		"GET /ai-tasks/:id",
		"GET /ai-tasks/:id/progress",
		"POST /ai-tasks/:id/retry",
		"POST /ai-tasks/:id/stop",
		"POST /ai/chat-stream",
		"POST /ai/generate-chapter-titles",
		"POST /ai/generate-novel-creation-field",
		"POST /ai/polish-selection",
		"POST /ai/proofread",
		"POST /ai/remove-trace-stream",
		"POST /ai/review-manuscript-stream",
		"POST /ai/smart-suggestions",
		"GET /announcement",
		"PUT /auth/change-password",
		"POST /auth/email/captcha/token",
		"POST /auth/email/captcha/verify",
		"POST /auth/email/send-code",
		"POST /auth/login",
		"POST /auth/logout",
		"GET /auth/pay/yipay/notify",
		"POST /auth/pay/yipay/notify",
		"GET /auth/pay/yipay/return",
		"POST /auth/pay/yipay/return",
		"GET /auth/profile",
		"POST /auth/register",
		"GET /auth/statistics",
		"GET /auth/wechat/auth-url",
		"GET /auth/wechat/callback",
		"GET /auth/wechat/config",
		"POST /auth/wechat/login",
		"POST /chapters",
		"GET /chapters/novel/:novelId",
		"POST /chapters/novel/:novelId/import",
		"POST /chapters/novel/:novelId/import/post-process",
		"POST /chapters/novel/:novelId/import/preview",
		"GET /chapters/:chapterId/history",
		"DELETE /chapters/:chapterId",
		"GET /chapters/:chapterId",
		"PUT /chapters/:chapterId",
		"POST /chapters/:chapterId/publish",
		"POST /chapters/:chapterId/summarize",
		"GET /chapters/:chapterId/summary",
		"GET /credits/balance",
		"GET /credits/models",
		"GET /credits/packages",
		"GET /credits/recharge/config",
		"POST /credits/recharge/orders",
		"GET /credits/recharge/orders/:orderNo",
		"POST /credits/redeem",
		"GET /credits/transactions",
		"GET /documents/:documentId/history",
		"DELETE /documents/:documentId",
		"GET /documents/:documentId",
		"PUT /documents/:documentId",
		"POST /documents/:documentId/auto-save",
		"GET /folders/:folderId/documents",
		"POST /folders/:folderId/documents",
		"GET /notifications",
		"POST /notifications/read-all",
		"GET /notifications/unread-count",
		"GET /notifications/:id",
		"POST /notifications/:id/read",
		"POST /novel-craft/:novelId/dialogue",
		"POST /novel-craft/:novelId/continue-chapter-stream",
		"GET /novels",
		"POST /novels/import/preview",
		"POST /novels/simple",
		"GET /novels/writable",
		"DELETE /novels/:novelId",
		"GET /novels/:novelId",
		"PUT /novels/:novelId",
		"GET /novels/:novelId/chapters",
		"DELETE /novels/:novelId/ai-history",
		"GET /novels/:novelId/ai-history",
		"DELETE /novels/:novelId/ai-history/:id",
		"GET /novels/:novelId/documents/search",
		"GET /novels/:novelId/folders",
		"POST /novels/:novelId/folders",
		"DELETE /novels/:novelId/folders/:folderId",
		"PUT /novels/:novelId/folders/:folderId",
		"POST /novels/:novelId/import/finalize",
		"POST /novels/:novelId/init-folders",
		"GET /novels/:novelId/outline",
		"GET /novels/:novelId/references",
		"POST /novels/:novelId/references/upload",
		"DELETE /novels/:novelId/references/:id",
		"GET /novels/:novelId/references/:id",
		"POST /novels/:novelId/rewrite/stream",
		"POST /outline/generate-stream",
		"GET /outline/novel/:novelId",
		"PUT /outline/novel/:novelId",
		"POST /outline/optimize-stream",
		"PUT /outline/:outlineId/confirm",
		"POST /prompt-templates",
		"GET /prompt-templates/custom",
		"GET /prompt-templates/favorites",
		"GET /prompt-templates/public",
		"DELETE /prompt-templates/:id",
		"GET /prompt-templates/:id",
		"PUT /prompt-templates/:id",
		"DELETE /prompt-templates/:id/favorite",
		"POST /prompt-templates/:id/favorite",
		"GET /short-stories",
		"POST /short-stories",
		"GET /short-stories/:id",
		"GET /short-stories/:id/chapters",
		"PUT /short-stories/:id/chapters/:chapterNumber/content",
		"PUT /short-stories/:id/config",
		"GET /short-stories/:id/logs",
		"POST /short-stories/:id/pause",
		"POST /short-stories/:id/retry/:chapterNumber",
		"POST /short-stories/:id/start",
		"GET /short-stories/:id/workflow/state",
		"GET /video-scripts",
		"POST /video-scripts",
		"GET /video-scripts/:id",
		"PUT /video-scripts/:id/config",
		"GET /video-scripts/:id/episodes",
		"PUT /video-scripts/:id/episodes/:episodeNumber/content",
		"GET /video-scripts/:id/logs",
		"POST /video-scripts/:id/pause",
		"POST /video-scripts/:id/retry/:episodeNumber",
		"POST /video-scripts/:id/start",
		"GET /video-scripts/:id/workflow/state",
		"GET /volumes/chapter-outline",
		"POST /volumes/chapter-outline",
		"PUT /volumes/chapter-outline/:outlineId",
		"DELETE /volumes/character-profiles/:profileId",
		"PUT /volumes/character-profiles/:profileId",
		"GET /volumes/detail/:volumeId",
		"GET /volumes/novel/:novelId",
		"POST /volumes/:novelId/generate-from-outline",
		"PUT /volumes/:volumeId",
		"GET /volumes/:volumeId/chapter-outlines",
		"POST /volumes/:volumeId/chapter-outlines/generate",
		"POST /volumes/:volumeId/chapter-outlines/regenerate",
		"GET /volumes/:volumeId/character-profiles",
		"POST /volumes/:volumeId/character-profiles",
		"POST /volumes/:volumeId/character-profiles/generate",
		"POST /volumes/:volumeId/optimize-outline-stream",
	}

	for _, route := range javaRoutes {
		if !registered[route] {
			t.Errorf("missing Java-compatible route: %s", route)
		}
	}
}

var numericRouteParamPattern = regexp.MustCompile(`:[^/]+`)

func canonicalRoutePath(path string) string {
	if path == "/volumes/:volumeId/generate-from-outline" {
		return "/volumes/:novelId/generate-from-outline"
	}
	return numericRouteParamPattern.ReplaceAllStringFunc(path, func(param string) string {
		switch param {
		case ":chapterId":
			return ":chapterId"
		case ":documentId":
			return ":documentId"
		case ":folderId":
			return ":folderId"
		case ":novelId":
			return ":novelId"
		case ":outlineId":
			return ":outlineId"
		case ":orderNo":
			return ":orderNo"
		case ":profileId":
			return ":profileId"
		case ":taskId":
			return ":taskId"
		case ":volumeId":
			return ":volumeId"
		default:
			return param
		}
	})
}
