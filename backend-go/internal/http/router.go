package http

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"novel-backend-go/internal/config"
	"novel-backend-go/internal/http/handlers"
	"novel-backend-go/internal/http/middleware"
	"novel-backend-go/internal/service"
	"novel-backend-go/internal/web"
)

func NewRouter(cfg *config.Config, services *service.Services) *gin.Engine {
	router := gin.New()
	router.Use(ApplicationErrorLogger(services), middleware.Recovery(), middleware.CORS(), middleware.SecurityRequestLogger(services.DB, cfg.Server.APIPrefix))

	api := router.Group(cfg.Server.APIPrefix)
	api.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	authHandler := handlers.NewAuthHandler(services)
	novelHandler := handlers.NewNovelHandler(services)
	chapterHandler := handlers.NewChapterHandler(services)
	folderHandler := handlers.NewFolderHandler(services)
	documentHandler := handlers.NewDocumentHandler(services)
	outlineHandler := handlers.NewOutlineHandler(services)
	volumeHandler := handlers.NewVolumeHandler(services)
	foundationHandler := handlers.NewFoundationHandler(services)
	referenceHandler := handlers.NewReferenceHandler(services)
	historyHandler := handlers.NewHistoryHandler(services)
	imageHandler := handlers.NewImageHandler(services)
	bookDissectionHandler := handlers.NewBookDissectionHandler(services)
	compatHandler := handlers.NewCompatHandler(services)
	frontendHandler := web.NewHandler()
	api.GET("/novels/:novelId/cover-image", imageHandler.GetNovelCoverPublic)

	auth := api.Group("/auth")
	{
		auth.POST("/login", authHandler.Login)
		auth.POST("/register", authHandler.Register)
		auth.POST("/logout", authHandler.Logout)
		auth.GET("/profile", middleware.AuthRequired(), authHandler.Profile)
		auth.PUT("/change-password", middleware.AuthRequired(), authHandler.ChangePassword)
		auth.GET("/statistics", middleware.AuthRequired(), compatHandler.AuthStatistics)
		auth.Any("/pay/yipay/notify", compatHandler.YiPayNotify)
		auth.Any("/pay/yipay/return", compatHandler.YiPayReturn)

		email := auth.Group("/email")
		{
			email.POST("/captcha/token", compatHandler.EmailCaptchaToken)
			email.POST("/captcha/verify", compatHandler.EmailCaptchaVerify)
			email.POST("/send-code", compatHandler.SendEmailCode)
		}

		wechat := auth.Group("/wechat")
		{
			wechat.GET("/config", compatHandler.WechatConfig)
			wechat.GET("/auth-url", compatHandler.WechatAuthURL)
			wechat.POST("/login", compatHandler.WechatLogin)
			wechat.GET("/callback", compatHandler.WechatCallback)
		}
	}

	protected := api.Group("/")
	protected.Use(middleware.AuthRequired())
	{
		protected.GET("/novels", novelHandler.List)
		protected.GET("/novels/:novelId", novelHandler.Get)
		protected.POST("/novels/simple", novelHandler.Create)
		protected.POST("/novels/import/preview", compatHandler.ImportPreview)
		protected.GET("/novels/writable", compatHandler.WritableNovels)
		protected.PUT("/novels/:novelId", novelHandler.Update)
		protected.DELETE("/novels/:novelId", novelHandler.Delete)
		protected.GET("/novels/:novelId/outline", novelHandler.GetOutlineText)
		protected.GET("/novels/:novelId/foundation", foundationHandler.Get)
		protected.PUT("/novels/:novelId/foundation/:asset", foundationHandler.UpdateAsset)
		protected.PUT("/novels/:novelId/foundation/characters/:profileId", foundationHandler.UpdateCharacter)
		protected.POST("/novels/:novelId/import/finalize", compatHandler.FinalizeImportedNovel)
		protected.POST("/novels/:novelId/import/finalize-stream", compatHandler.FinalizeImportedNovelStream)
		protected.POST("/novels/:novelId/import/prepare", compatHandler.PrepareImportedNovel)
		protected.GET("/novels/:novelId/import/status", compatHandler.ImportedNovelStatus)
		protected.GET("/novels/:novelId/ai-history", compatHandler.AIHistoryList)
		protected.DELETE("/novels/:novelId/ai-history/:id", compatHandler.AIHistoryDelete)
		protected.DELETE("/novels/:novelId/ai-history", compatHandler.AIHistoryClear)

		protected.GET("/novels/:novelId/chapters", novelHandler.ListNovelChapters)
		protected.GET("/chapters/:chapterId", chapterHandler.Get)
		protected.GET("/chapters/:chapterId/summary", chapterHandler.GetSummary)
		protected.GET("/chapters/novel/:novelId", chapterHandler.ListByNovel)
		protected.POST("/chapters/novel/:novelId/import/preview", compatHandler.ImportPreview)
		protected.POST("/chapters/novel/:novelId/import", compatHandler.ImportChapters)
		protected.POST("/chapters/novel/:novelId/import/post-process", compatHandler.ImportPostProcess)
		protected.POST("/chapters", chapterHandler.Create)
		protected.PUT("/chapters/:chapterId", chapterHandler.Update)
		protected.DELETE("/chapters/:chapterId", chapterHandler.Delete)
		protected.POST("/chapters/:chapterId/publish", compatHandler.ChapterPublish)
		protected.POST("/chapters/:chapterId/summarize", compatHandler.ChapterSummarize)

		protected.GET("/novels/:novelId/folders", folderHandler.List)
		protected.POST("/novels/:novelId/folders", folderHandler.Create)
		protected.PUT("/novels/:novelId/folders/:folderId", folderHandler.Update)
		protected.DELETE("/novels/:novelId/folders/:folderId", folderHandler.Delete)

		protected.GET("/folders/:folderId/documents", documentHandler.ListByFolder)
		protected.GET("/documents/:documentId", documentHandler.Get)
		protected.POST("/folders/:folderId/documents", documentHandler.Create)
		protected.PUT("/documents/:documentId", documentHandler.Update)
		protected.POST("/documents/:documentId/auto-save", documentHandler.AutoSave)
		protected.DELETE("/documents/:documentId", documentHandler.Delete)
		protected.GET("/novels/:novelId/documents/search", documentHandler.Search)
		protected.GET("/novels/:novelId/writing/search", documentHandler.SearchWriting)
		protected.POST("/novels/:novelId/writing/replace-all", documentHandler.ReplaceWriting)
		protected.POST("/novels/:novelId/init-folders", documentHandler.InitDefaultFolders)

		protected.GET("/outline/novel/:novelId", outlineHandler.GetByNovelID)
		protected.PUT("/outline/novel/:novelId", outlineHandler.UpdateByNovelID)

		protected.GET("/volumes/novel/:novelId", volumeHandler.ListByNovel)
		protected.GET("/volumes/detail/:volumeId", volumeHandler.GetDetail)
		protected.PUT("/volumes/:volumeId", volumeHandler.Update)
		protected.POST("/volumes/:volumeId/next-guidance", compatHandler.VolumeNextGuidance)
		protected.POST("/volumes/:volumeId/generate-from-outline", compatHandler.GenerateVolumesFromOutline)
		protected.POST("/volumes/:volumeId/confirm-current-blueprint", compatHandler.ConfirmCurrentVolumeBlueprint)
		protected.POST("/novels/:novelId/confirm-next-volume-blueprint", compatHandler.ConfirmNextVolumeBlueprint)
		protected.GET("/volumes/chapter-outline", volumeHandler.GetChapterOutline)
		protected.GET("/volumes/:volumeId/chapter-outlines", volumeHandler.ListChapterOutlines)
		protected.PUT("/volumes/chapter-outline/:outlineId", volumeHandler.UpdateChapterOutline)
		protected.DELETE("/volumes/chapter-outline/:outlineId", volumeHandler.DeleteChapterOutline)
		protected.POST("/volumes/chapter-outline", volumeHandler.CreateChapterOutline)
		protected.POST("/volumes/:volumeId/chapter-outlines/generate", volumeHandler.GenerateChapterOutlines)
		protected.POST("/volumes/:volumeId/chapter-outlines/regenerate", volumeHandler.RegenerateChapterOutlines)
		protected.GET("/volumes/:volumeId/character-profiles", volumeHandler.ListCharacterProfiles)
		protected.POST("/volumes/:volumeId/character-profiles/generate", volumeHandler.GenerateCharacterProfiles)
		protected.POST("/volumes/:volumeId/character-profiles/sync", volumeHandler.SyncCharacterProfilesFromArchive)
		protected.POST("/volumes/:volumeId/character-profiles", volumeHandler.CreateCharacterProfile)
		protected.PUT("/volumes/character-profiles/:profileId", volumeHandler.UpdateCharacterProfile)
		protected.DELETE("/volumes/character-profiles/:profileId", volumeHandler.DeleteCharacterProfile)

		protected.GET("/novels/:novelId/references", referenceHandler.List)
		protected.POST("/novels/:novelId/references/upload", referenceHandler.Upload)
		protected.GET("/novels/:novelId/references/:id", referenceHandler.Get)
		protected.DELETE("/novels/:novelId/references/:id", referenceHandler.Delete)

		protected.GET("/chapters/:chapterId/history", historyHandler.ChapterHistory)
		protected.GET("/documents/:documentId/history", historyHandler.DocumentHistory)

		protected.GET("/announcement", compatHandler.Announcement)

		protected.GET("/credits/balance", compatHandler.CreditBalance)
		protected.GET("/credits/transactions", compatHandler.CreditTransactions)
		protected.GET("/credits/models", compatHandler.CreditModels)
		protected.GET("/credits/packages", compatHandler.CreditPackages)
		protected.GET("/credits/recharge/config", compatHandler.RechargeConfig)
		protected.POST("/credits/recharge/orders", compatHandler.CreateRechargeOrder)
		protected.GET("/credits/recharge/orders/:orderNo", compatHandler.GetRechargeOrder)
		protected.POST("/credits/redeem", compatHandler.RedeemCode)
		protected.GET("/invites/info", compatHandler.InviteInfo)
		protected.GET("/invites/records", compatHandler.InviteRecords)

		adminCredits := protected.Group("/admin/credits", middleware.AdminRequired(services.DB))
		{
			adminCredits.GET("/packages", compatHandler.AdminCreditPackages)
			adminCredits.POST("/packages", compatHandler.AdminCreditPackageCreate)
			adminCredits.PUT("/packages/:id", compatHandler.AdminCreditPackageUpdate)
			adminCredits.DELETE("/packages/:id", compatHandler.AdminCreditPackageDelete)
			adminCredits.GET("/config/registration-bonus", compatHandler.RegistrationBonusGet)
			adminCredits.PUT("/config/registration-bonus", compatHandler.RegistrationBonusUpdate)
		}

		protected.GET("/prompt-templates/public", compatHandler.PromptPublic)
		protected.GET("/prompt-templates/custom", compatHandler.PromptCustom)
		protected.GET("/prompt-templates/favorites", compatHandler.PromptFavorites)
		protected.GET("/prompt-templates/:id", compatHandler.PromptGet)
		protected.POST("/prompt-templates", compatHandler.PromptCreate)
		protected.PUT("/prompt-templates/:id", compatHandler.PromptUpdate)
		protected.DELETE("/prompt-templates/:id", compatHandler.PromptDelete)
		protected.POST("/prompt-templates/:id/favorite", compatHandler.PromptFavorite)
		protected.DELETE("/prompt-templates/:id/favorite", compatHandler.PromptUnfavorite)

		protected.GET("/notifications/unread-count", compatHandler.NotificationUnreadCount)
		protected.GET("/notifications", compatHandler.NotificationList)
		protected.GET("/notifications/:id", compatHandler.NotificationGet)
		protected.POST("/notifications/:id/read", compatHandler.NotificationRead)
		protected.POST("/notifications/read-all", compatHandler.NotificationReadAll)

		protected.GET("/ai-tasks", compatHandler.AITaskList)
		protected.GET("/ai-tasks/statistics", compatHandler.AITaskStats)
		protected.GET("/ai-tasks/models", compatHandler.AITaskModels)
		protected.POST("/ai-tasks/estimate-cost", compatHandler.AITaskEstimate)
		protected.GET("/ai-tasks/:id", compatHandler.AITaskGet)
		protected.POST("/ai-tasks", compatHandler.AITaskCreate)
		protected.DELETE("/ai-tasks/:id", compatHandler.AITaskDelete)
		protected.POST("/ai-tasks/:id/stop", compatHandler.AITaskStop)
		protected.POST("/ai-tasks/:id/retry", compatHandler.AITaskRetry)
		protected.GET("/ai-tasks/:id/progress", compatHandler.AITaskProgress)

		protected.GET("/ai-generator", compatHandler.AIGenerators)
		protected.GET("/ai-generator/:id", compatHandler.AIGeneratorGet)
		protected.GET("/ai/image-models/available", imageHandler.ListAvailableImageModels)
		protected.POST("/ai/cover/generate", imageHandler.GenerateCover)
		protected.POST("/ai/cover/test-prompt", imageHandler.TestCoverPrompt)
		protected.GET("/ai/cover/history", imageHandler.GetCoverHistory)
		protected.POST("/novels/:novelId/apply-cover", imageHandler.ApplyCoverToNovel)
		protected.POST("/ai/polish-selection", compatHandler.AIText)
		protected.POST("/ai/proofread", compatHandler.AIText)
		protected.POST("/ai/generate-novel-creation-field", compatHandler.AIText)
		protected.POST("/ai/generate-chapter-titles", compatHandler.GenerateChapterTitles)
		protected.POST("/ai/smart-suggestions", compatHandler.SmartSuggestions)

		protected.GET("/agent-skills", compatHandler.AgentSkillList)
		protected.GET("/agent-skills/:id", compatHandler.AgentSkillGet)
		protected.POST("/agent-skills", compatHandler.AgentSkillCreate)
		protected.PUT("/agent-skills/:id", compatHandler.AgentSkillUpdate)
		protected.DELETE("/agent-skills/:id", compatHandler.AgentSkillDelete)
		protected.POST("/agent-skills/draft", compatHandler.AgentSkillDraft)

		protected.GET("/agent-runs", compatHandler.AgentRunList)
		protected.GET("/agent-runs/:id", compatHandler.AgentRunGet)
		protected.POST("/agent-runs", compatHandler.AgentRunCreate)
		protected.POST("/agent-runs/:id/start", compatHandler.AgentRunStart)
		protected.POST("/agent-runs/:id/execution", compatHandler.AgentRunExecution)
		protected.POST("/agent-runs/:id/cancel", compatHandler.AgentRunCancel)
		protected.GET("/agent-runs/:id/events", compatHandler.AgentRunEvents)

		protected.POST("/outline/:outlineId/confirm", compatHandler.ConfirmOutline)
		protected.PUT("/outline/:outlineId/confirm", compatHandler.ConfirmOutline)
		protected.POST("/novel-craft/:novelId/dialogue", compatHandler.NovelCraftDialogue)
		protected.POST("/async-task/:endpoint", compatHandler.AsyncTaskCreate)
		protected.GET("/async-task/status/:taskId", compatHandler.AsyncTaskStatus)

		protected.POST("/short-stories", compatHandler.ShortStoryCreate)
		protected.GET("/short-stories", compatHandler.ShortStoryList)
		protected.GET("/short-stories/:id", compatHandler.ShortStoryGet)
		protected.GET("/short-stories/:id/chapters", compatHandler.ShortStoryChapters)
		protected.PUT("/short-stories/:id/chapters/:chapterNumber/content", compatHandler.ShortStoryUpdateChapter)
		protected.POST("/short-stories/:id/start", compatHandler.ShortStoryAction)
		protected.POST("/short-stories/:id/pause", compatHandler.ShortStoryAction)
		protected.POST("/short-stories/:id/retry/:chapterNumber", compatHandler.ShortStoryAction)
		protected.GET("/short-stories/:id/logs", compatHandler.ShortStoryLogs)
		protected.GET("/short-stories/:id/workflow/state", compatHandler.ShortStoryWorkflowState)
		protected.PUT("/short-stories/:id/config", compatHandler.ShortStoryAction)

		protected.POST("/video-scripts", compatHandler.VideoScriptCreate)
		protected.GET("/video-scripts", compatHandler.VideoScriptList)
		protected.GET("/video-scripts/:id", compatHandler.VideoScriptGet)
		protected.POST("/video-scripts/:id/start", compatHandler.VideoScriptAction)
		protected.POST("/video-scripts/:id/pause", compatHandler.VideoScriptAction)
		protected.GET("/video-scripts/:id/episodes", compatHandler.VideoScriptEpisodes)
		protected.PUT("/video-scripts/:id/episodes/:episodeNumber/content", compatHandler.VideoScriptUpdateEpisode)
		protected.POST("/video-scripts/:id/retry/:episodeNumber", compatHandler.VideoScriptAction)
		protected.GET("/video-scripts/:id/logs", compatHandler.VideoScriptLogs)
		protected.GET("/video-scripts/:id/workflow/state", compatHandler.VideoScriptWorkflowState)
		protected.PUT("/video-scripts/:id/config", compatHandler.VideoScriptAction)

		protected.GET("/novels/:novelId/memory/status", compatHandler.StoryMemoryStatus)
		protected.POST("/novels/:novelId/memory/migrate", compatHandler.MigrateLegacyGraphMemory)
		protected.GET("/novels/:novelId/inspirations", compatHandler.GetInspirationPool)
		protected.PATCH("/novels/:novelId/inspirations/:entryId", compatHandler.UpdateInspiration)
		protected.POST("/novels/:novelId/inspirations/read", compatHandler.ReadInspirationChapter)
		protected.POST("/novels/:novelId/inspirations/consolidate", compatHandler.ConsolidateInspirationPool)
		protected.GET("/novels/:novelId/writing-extraction-settings", compatHandler.GetWritingExtractionSettings)
		protected.PUT("/novels/:novelId/writing-extraction-settings", compatHandler.SaveWritingExtractionSettings)
		protected.POST("/novels/:novelId/memory/rebuild", compatHandler.RebuildStoryMemory)
		protected.POST("/novels/:novelId/context-preview", compatHandler.StoryContextPreview)
		protected.POST("/novels/:novelId/continuity-check", compatHandler.StoryContinuityCheck)

		// 叙事状态账本（单章事实审计与连续性状态管理）
		protected.GET("/agentic/narrative-ledger/:novelId", compatHandler.GetNarrativeLedger)
		protected.PUT("/agentic/narrative-ledger/:novelId", compatHandler.SaveNarrativeLedger)

		// Deprecated: 旧版离散知识图谱接口已弃用，全面迁移为单章叙事状态账本 (/agentic/narrative-ledger/:novelId)。保留路由仅供旧客户端兼容。
		protected.GET("/agentic/graph/data/:novelId", compatHandler.GraphData)
		protected.PUT("/agentic/graph/character-state", compatHandler.GraphUpdate)
		protected.DELETE("/agentic/graph/character-state", compatHandler.GraphDelete)
		protected.PUT("/agentic/graph/relationship-state", compatHandler.GraphUpdate)
		protected.DELETE("/agentic/graph/relationship-state", compatHandler.GraphDelete)
		protected.PUT("/agentic/graph/open-quest", compatHandler.GraphUpdate)
		protected.DELETE("/agentic/graph/open-quest", compatHandler.GraphDelete)

		// 拆书系统 V2（朱批）
		bd := protected.Group("/book-dissection")
		{
			bd.POST("/import/preview", bookDissectionHandler.ImportPreview)
			bd.POST("/books", bookDissectionHandler.CreateBook)
			bd.GET("/books", bookDissectionHandler.ListBooks)
			bd.GET("/books/:id", bookDissectionHandler.GetBook)
			bd.PATCH("/books/:id", bookDissectionHandler.PatchBook)
			bd.DELETE("/books/:id", bookDissectionHandler.DeleteBook)

			bd.POST("/books/:id/jobs/estimate", bookDissectionHandler.EstimateJob)
			bd.POST("/books/:id/jobs", bookDissectionHandler.CreateJob)
			bd.GET("/jobs/:jobId", bookDissectionHandler.GetJob)
			bd.GET("/jobs/:jobId/events", bookDissectionHandler.JobEventsSSE)
			bd.POST("/jobs/:jobId/pause", bookDissectionHandler.PauseJob)
			bd.POST("/jobs/:jobId/resume", bookDissectionHandler.ResumeJob)
			bd.POST("/jobs/:jobId/cancel", bookDissectionHandler.CancelJob)
			bd.POST("/jobs/:jobId/retry", bookDissectionHandler.RetryJob)

			bd.GET("/books/:id/overview", bookDissectionHandler.GetOverview)
			bd.GET("/books/:id/structure", bookDissectionHandler.GetStructure)
			bd.PATCH("/books/:id/arcs/:arcId", bookDissectionHandler.UpdateArc)
			bd.POST("/books/:id/arcs/:arcId/review-stream", bookDissectionHandler.ReviewArcStream)
			bd.GET("/books/:id/cast", bookDissectionHandler.GetCast)
			bd.GET("/books/:id/threads", bookDissectionHandler.GetThreads)

			bd.GET("/books/:id/chapters", bookDissectionHandler.ListChapters)
			bd.GET("/books/:id/chapters/:no", bookDissectionHandler.GetChapterDetail)
			bd.PATCH("/books/:id/chapters/:no/card", bookDissectionHandler.UpdateChapterCard)
			bd.POST("/books/:id/chapters/:no/notes", bookDissectionHandler.SaveChapterNotes)
			bd.POST("/books/:id/chapters/:no/annotate-stream", bookDissectionHandler.AnnotateChapterStream)
			bd.POST("/books/:id/chapters/:no/ask-stream", bookDissectionHandler.AskPassageStream)

			bd.GET("/books/:id/reports", bookDissectionHandler.ListReports)
			bd.POST("/books/:id/reports/generate-stream", bookDissectionHandler.GenerateReportStream)
			bd.PATCH("/books/:id/reports/:reportId", bookDissectionHandler.PatchReport)
			bd.DELETE("/books/:id/reports/:reportId", bookDissectionHandler.DeleteReport)

			bd.GET("/templates", bookDissectionHandler.ListTemplates)
			bd.POST("/books/:id/templates/extract", bookDissectionHandler.ExtractTemplate)
			bd.PATCH("/templates/:tplId", bookDissectionHandler.PatchTemplate)
			bd.DELETE("/templates/:tplId", bookDissectionHandler.DeleteTemplate)
			bd.POST("/templates/:tplId/deorig", bookDissectionHandler.ReDeorigTemplate)
			bd.POST("/templates/attach-novel", bookDissectionHandler.AttachTemplatesToNovel)

			bd.GET("/books/:id/fork-sessions", bookDissectionHandler.ListForkSessions)
			bd.POST("/books/:id/fork-sessions", bookDissectionHandler.SaveForkSession)
			bd.DELETE("/books/:id/fork-sessions/:sessionId", bookDissectionHandler.DeleteForkSession)
			bd.POST("/books/:id/fork-stream", bookDissectionHandler.ForkStream)
			bd.POST("/books/:id/export", bookDissectionHandler.ExportBook)

			bd.POST("/migrate-local", bookDissectionHandler.MigrateLocal)
		}
	}

	api.POST("/ai/chat-stream", middleware.AuthRequired(), compatHandler.AIStream)
	api.POST("/ai/remove-trace-stream", middleware.AuthRequired(), compatHandler.AIStream)
	api.POST("/ai/review-manuscript-stream", middleware.AuthRequired(), compatHandler.AIStream)
	api.POST("/outline/generate-stream", middleware.AuthRequired(), compatHandler.AIStream)
	api.POST("/outline/optimize-stream", middleware.AuthRequired(), compatHandler.AIStream)
	api.POST("/volumes/:volumeId/optimize-outline-stream", middleware.AuthRequired(), compatHandler.AIStream)
	api.POST("/volumes/:volumeId/current-blueprint-stream", middleware.AuthRequired(), compatHandler.AIStream)
	api.POST("/novels/:novelId/next-volume-blueprint-stream", middleware.AuthRequired(), compatHandler.NextVolumeBlueprintStream)
	api.POST("/novels/:novelId/foundation/:asset/stream", middleware.AuthRequired(), foundationHandler.GenerateStream)
	api.POST("/novels/:novelId/rewrite/stream", middleware.AuthRequired(), compatHandler.AIStream)
	api.POST("/novel-craft/:novelId/write-chapter-stream", middleware.AuthRequired(), compatHandler.AIStream)
	api.POST("/novel-craft/:novelId/continue-chapter-stream", middleware.AuthRequired(), compatHandler.AIStream)
	api.POST("/agentic/generate-chapters-stream", middleware.AuthRequired(), compatHandler.AIStream)

	router.NoRoute(func(c *gin.Context) {
		if isAPIRoute(c.Request.URL.Path, cfg.Server.APIPrefix) ||
			(c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead) {
			c.JSON(http.StatusNotFound, gin.H{"message": "route not found", "path": c.Request.URL.Path})
			return
		}

		frontendHandler.ServeHTTP(c.Writer, c.Request)
	})

	return router
}

func isAPIRoute(requestPath, apiPrefix string) bool {
	prefix := strings.TrimRight(strings.TrimSpace(apiPrefix), "/")
	if prefix == "" || prefix == "/" {
		return true
	}
	return requestPath == prefix || strings.HasPrefix(requestPath, prefix+"/")
}

func parseID(c *gin.Context, key string) (int64, error) {
	return strconv.ParseInt(c.Param(key), 10, 64)
}
