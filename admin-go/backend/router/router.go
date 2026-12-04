package router

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-admin/handler"
	"novel-admin/middleware"
	"novel-admin/webui"
)

func Setup(db *gorm.DB, jwtExpMs int64) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORS())

	registerRouteSet(r, "/admin", db, jwtExpMs)
	webui.Mount(r)

	return r
}

func registerRouteSet(r *gin.Engine, prefix string, db *gorm.DB, jwtExpMs int64) {
	root := r.Group(prefix)

	authH := handler.NewAuthHandler(db, jwtExpMs)
	dashH := handler.NewDashboardHandler(db)
	userH := handler.NewUserHandler(db)
	novelH := handler.NewNovelHandler(db)
	aiTaskH := handler.NewAITaskHandler(db)
	aiModelH := handler.NewAIModelHandler(db)
	aiImageModelH := handler.NewAIImageModelHandler(db)
	creditH := handler.NewCreditHandler(db)
	templateH := handler.NewTemplateHandler(db)
	generatorH := handler.NewGeneratorHandler(db)
	agentSkillH := handler.NewAgentSkillHandler(db)
	sysH := handler.NewSystemConfigHandler(db)
	errorLogH := handler.NewErrorLogHandler(db)
	qimaoH := handler.NewQimaoHandler(db)
	notificationH := handler.NewNotificationHandler(db)

	auth := root.Group("/auth")
	{
		auth.POST("/login", authH.Login)
		auth.POST("/logout", authH.Logout)
		auth.GET("/current", middleware.Auth(db), authH.Current)
	}

	api := root.Group("/", middleware.Auth(db), middleware.OperationLogger(db))
	{
		api.GET("/error-logs", errorLogH.List)
		api.GET("/error-logs/stats", errorLogH.Stats)
		api.GET("/error-logs/:id", errorLogH.Get)
		dash := api.Group("/dashboard")
		{
			dash.GET("/stats", dashH.Stats)
			dash.GET("/user-trend", dashH.UserTrend)
			dash.GET("/ai-task-stats", dashH.AITaskStats)
			dash.GET("/recent-tasks", dashH.RecentTasks)
		}

		users := api.Group("/users")
		{
			users.GET("", userH.List)
			users.GET("/device-clusters", userH.DeviceClusters)
			users.GET("/summary", userH.Summary)
			users.POST("/batch-status", userH.BatchStatus)
			users.POST("/batch-gift", userH.BatchGift)
			users.POST("/batch-delete", userH.BatchDelete)
			users.GET("/:id", userH.Get)
			users.GET("/:id/detail", userH.Detail)
			users.POST("", userH.Create)
			users.PUT("/:id", userH.Update)
			users.PUT("/:id/password", userH.UpdatePassword)
			users.PUT("/:id/status", userH.UpdateStatus)
			users.DELETE("/:id", userH.Delete)
			users.GET("/:id/stats", userH.Stats)
		}

		novels := api.Group("/novels")
		{
			novels.GET("", novelH.List)
			novels.POST("/batch-status", novelH.BatchStatus)
			novels.POST("/batch-delete", novelH.BatchDelete)
			novels.GET("/:id", novelH.Get)
			novels.GET("/:id/outline", novelH.GetNovelOutlineText)
			novels.PUT("/:id", novelH.Update)
			novels.PUT("/:id/status", novelH.QuickUpdateStatus)
			novels.DELETE("/:id", novelH.Delete)
			novels.GET("/:id/stats", novelH.Stats)
			novels.GET("/:id/graph", novelH.GraphData)
			novels.GET("/:id/detail", novelH.Detail)
			novels.PUT("/:id/outline", novelH.UpdateOutline)
			novels.PUT("/:id/volumes/:volumeId", novelH.UpdateVolume)
			novels.GET("/:id/chapters/:chapterId", novelH.GetChapter)
			novels.PUT("/:id/chapters/:chapterId", novelH.UpdateChapter)
			novels.PUT("/:id/character-profiles/:profileId", novelH.UpdateCharacterProfile)
			novels.PUT("/:id/foreshadowing/:foreshadowingId", novelH.UpdateForeshadowing)
			novels.PUT("/:id/chronicles/:chronicleId", novelH.UpdateChronicle)
			novels.PUT("/:id/world-dictionary/:entryId", novelH.UpdateWorldDictionary)
		}

		aiTasks := api.Group("/ai-tasks")
		{
			aiTasks.GET("", aiTaskH.List)
			aiTasks.GET("/stats", aiTaskH.Stats)
			aiTasks.GET("/statistics", aiTaskH.Stats)
			aiTasks.POST("/batch-retry", aiTaskH.BatchRetry)
			aiTasks.POST("/batch-delete", aiTaskH.BatchDelete)
			aiTasks.GET("/:id", aiTaskH.Get)
			aiTasks.GET("/:id/progress", aiTaskH.Progress)
			aiTasks.POST("/:id/stop", aiTaskH.Stop)
			aiTasks.POST("/:id/retry", aiTaskH.Retry)
			aiTasks.DELETE("/:id", aiTaskH.Delete)
		}

		aiModels := api.Group("/ai-models")
		{
			aiModels.GET("", aiModelH.List)
			aiModels.GET("/available", aiModelH.Available)
			aiModels.GET("/configs", aiModelH.GetConfigs)
			aiModels.GET("/api-configs", aiModelH.GetAPIConfigs)
			aiModels.POST("/api-configs/:provider", aiModelH.UpdateAPIConfig)
			aiModels.GET("/system-settings", aiModelH.GetSystemSettings)
			aiModels.POST("/system-settings", aiModelH.UpdateSystemSettings)
			aiModels.GET("/health", aiModelH.GetHealthOverview)
			aiModels.GET("/:id", aiModelH.Get)
			aiModels.POST("", aiModelH.Create)
			aiModels.PUT("/:id", aiModelH.Update)
			aiModels.DELETE("/:id", aiModelH.Delete)
			aiModels.POST("/:id/set-default", aiModelH.SetDefault)
			aiModels.POST("/:id/toggle-available", aiModelH.ToggleAvailable)
			aiModels.POST("/:id/test-connection", aiModelH.TestConnectivity)
		}

		aiImageModels := api.Group("/ai-image-models")
		{
			aiImageModels.GET("", aiImageModelH.List)
			aiImageModels.GET("/:id", aiImageModelH.Get)
			aiImageModels.POST("", aiImageModelH.Create)
			aiImageModels.PUT("/:id", aiImageModelH.Update)
			aiImageModels.DELETE("/:id", aiImageModelH.Delete)
			aiImageModels.POST("/:id/set-default", aiImageModelH.SetDefault)
			aiImageModels.POST("/:id/toggle-available", aiImageModelH.ToggleAvailable)
			aiImageModels.POST("/:id/test-connection", aiImageModelH.TestConnection)
		}

		credits := api.Group("/credits")
		{
			credits.GET("/users", creditH.GetUsers)
			credits.GET("/users/:userId", creditH.GetUser)
			credits.POST("/users/:userId/recharge", creditH.Recharge)
			credits.POST("/users/:userId/gift", creditH.Gift)
			credits.POST("/users/:userId/adjust", creditH.Adjust)
			credits.GET("/transactions", creditH.GetTransactions)
			credits.GET("/statistics", creditH.Statistics)
			credits.GET("/model-usage", creditH.ModelUsage)
			credits.GET("/packages", creditH.GetPackages)
			credits.POST("/packages", creditH.CreatePackage)
			credits.PUT("/packages/:id", creditH.UpdatePackage)
			credits.DELETE("/packages/:id", creditH.DeletePackage)
			credits.GET("/redeem-codes", creditH.GetRedeemCodes)
			credits.POST("/redeem-codes", creditH.CreateRedeemCodes)
			credits.PUT("/redeem-codes/:id", creditH.UpdateRedeemCode)
			credits.DELETE("/redeem-codes/:id", creditH.DeleteRedeemCode)
			credits.POST("/redeem-codes/:id/toggle-status", creditH.ToggleRedeemCodeStatus)
			credits.GET("/config/registration-bonus", creditH.GetRegistrationBonus)
			credits.PUT("/config/registration-bonus", creditH.UpdateRegistrationBonus)
			credits.GET("/config/invite", creditH.GetInviteConfig)
			credits.PUT("/config/invite", creditH.UpdateInviteConfig)
			credits.GET("/invite-records", creditH.GetInviteRecords)
			credits.PUT("/invite-records/:id/block", creditH.BlockInviteRelation)
			credits.GET("/config/payment", creditH.GetPaymentConfig)
			credits.PUT("/config/payment", creditH.UpdatePaymentConfig)
			credits.POST("/config/payment/verify", creditH.VerifyPaymentConfig)
		}

		templates := api.Group("/templates")
		{
			templates.GET("", templateH.List)
			templates.GET("/:id", templateH.Get)
			templates.GET("/:id/stats", templateH.Stats)
			templates.POST("", templateH.Create)
			templates.PUT("/:id", templateH.Update)
			templates.DELETE("/:id", templateH.Delete)
			templates.POST("/:id/set-default", templateH.SetDefault)
			templates.PUT("/:id/sort-order", templateH.UpdateSortOrder)
			templates.POST("/sort-order", templateH.BatchSortOrder)
		}

		generators := api.Group("/generators")
		{
			generators.GET("", generatorH.List)
			generators.GET("/:id", generatorH.Get)
			generators.POST("", generatorH.Create)
			generators.PUT("/:id", generatorH.Update)
			generators.DELETE("/:id", generatorH.Delete)
		}

		agentSkills := api.Group("/agent-skills")
		{
			agentSkills.GET("", agentSkillH.List)
			agentSkills.GET("/:id", agentSkillH.Get)
			agentSkills.POST("", agentSkillH.Create)
			agentSkills.PUT("/:id", agentSkillH.Update)
			agentSkills.DELETE("/:id", agentSkillH.Delete)
		}

		ann := api.Group("/announcement")
		{
			ann.GET("", sysH.GetAnnouncement)
			ann.POST("", sysH.UpdateAnnouncement)
			ann.POST("/toggle", sysH.ToggleAnnouncement)
		}

		notifications := api.Group("/notifications")
		{
			notifications.GET("", notificationH.List)
			notifications.GET("/:id", notificationH.Get)
			notifications.POST("", notificationH.Create)
			notifications.PUT("/:id", notificationH.Update)
			notifications.POST("/:id/publish", notificationH.Publish)
			notifications.POST("/:id/revoke", notificationH.Revoke)
		}

		wechat := api.Group("/admin/wechat-config")
		{
			wechat.GET("", sysH.GetWechatConfig)
			wechat.PUT("", sysH.UpdateWechatConfig)
			wechat.POST("/test", sysH.TestWechatConfig)
		}

		sys := api.Group("/system")
		{
			sys.GET("/config", sysH.GetSystemConfig)
			sys.POST("/config", sysH.SaveSystemConfig)
			sys.GET("/health", sysH.SystemHealth)
		}

		outline := api.Group("/outline")
		{
			outline.GET("/novel/:novelId", novelH.GetOutlineByNovelID)
			outline.PUT("/novel/:novelId", novelH.UpdateOutlineByNovelID)
		}

		chapters := api.Group("/chapters")
		{
			chapters.GET("/:id", novelH.GetChapterByID)
			chapters.GET("/novel/:novelId", novelH.ListChaptersByNovelID)
			chapters.PUT("/:id", novelH.UpdateChapterByID)
		}

		volumes := api.Group("/volumes")
		{
			volumes.GET("/novel/:novelId", novelH.ListVolumesByNovelID)
			volumes.GET("/detail/:volumeId", novelH.GetVolumeDetailByID)
			volumes.PUT("/:volumeId", novelH.UpdateVolumeByID)
		}

		logs := api.Group("/logs")
		{
			logs.GET("", sysH.GetLogs)
			logs.GET("/stats", sysH.GetLogStats)
		}

		api.GET("/email-verification-logs", sysH.GetEmailVerificationLogs)

		qimao := api.Group("/qimao")
		{
			qimao.GET("/novels", qimaoH.List)
			qimao.GET("/novels/:id", qimaoH.Get)
			qimao.GET("/stats", qimaoH.Stats)
		}
	}

	email := root.Group("/api/admin/email-config", middleware.Auth(db), middleware.OperationLogger(db))
	{
		email.GET("", sysH.GetEmailConfig)
		email.POST("", sysH.UpdateEmailConfig)
		email.POST("/test", sysH.TestEmailConfig)
	}
}
