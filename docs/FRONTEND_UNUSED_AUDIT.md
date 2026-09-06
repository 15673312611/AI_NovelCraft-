# 前端未使用功能深度审计报告

- 审计时间: 2026-03-09T05:05:59.746Z
- 审计范围: `frontend` + `admin/frontend`，以及对应后端 `backend` + `admin/backend`
- 分析方式: 以前端入口文件可达依赖图为准，统计 service 方法/接口引用，结合 Controller 路由做接口对账
- 说明: 结果基于静态分析，动态调用（字符串拼接、反射、运行时路由）可能存在少量漏检/误报

## 用户前端（frontend）

- 可达源码文件数: 111
- service 文件数: 29
- 不可达源码文件候选: 36

### 未使用 service 方法（65 项）

- frontend/src/services/aiService.ts
  - aiService.checkConfig (line 13)
  - aiService.removeTraceStream (line 21) -> POST /api/ai/remove-trace-stream
  - aiService.removeTrace (line 40) -> POST /ai/remove-trace
  - aiService.generateVolumeOutline (line 64) -> POST /volumes/${expr}/generate-outline
  - aiService.generateNextStepGuidance (line 73) -> POST /volumes/${expr}/next-guidance
  - aiService.writeChapterStream (line 85) -> POST /api/novel-craft/${expr}/write-chapter-stream
  - aiService.mineAdjectives (line 115) -> POST /ai-adjectives/mine
  - aiService.streamlineContentStream (line 144) -> POST /api/ai/streamline-content-stream
- frontend/src/services/aiTaskService.ts
  - aiTaskService.updateAITask (line 123) -> PUT /ai-tasks/${expr}
  - aiTaskService.validateApiKey (line 151) -> POST /ai-tasks/validate-api-key
  - aiTaskService.getTaskTypes (line 169) -> GET /ai-tasks/types
  - aiTaskService.getTaskStatuses (line 174) -> GET /ai-tasks/statuses
  - aiTaskService.searchAITasks (line 179) -> GET /ai-tasks/search?query=${expr}
  - aiTaskService.getTasksByNovel (line 184) -> GET /novels/${expr}/ai-tasks
  - aiTaskService.getTasksByChapter (line 189) -> GET /chapters/${expr}/ai-tasks
  - aiTaskService.cleanupStoredTasks (line 313)
- frontend/src/services/authService.ts
  - authService.updateProfile (line 72) -> PUT /auth/profile
  - authService.refreshToken (line 96) -> POST /auth/refresh
  - authService.validateToken (line 104) -> GET /auth/validate
- frontend/src/services/chapterAnalysisService.ts
  - chapterAnalysisService.createAnalysis (line 23) -> POST /novels/${expr}/analysis
  - chapterAnalysisService.getAnalysesByNovelId (line 29) -> GET /novels/${expr}/analysis
  - chapterAnalysisService.getAnalysisById (line 35) -> GET /novels/${expr}/analysis/${expr}
  - chapterAnalysisService.deleteAnalysis (line 41) -> DELETE /novels/${expr}/analysis/${expr}
- frontend/src/services/chapterService.ts
  - chapterService.getChapterByNumber (line 66) -> GET /novels/${expr}/chapters/${expr}
  - chapterService.reorderChapters (line 71) -> PUT /novels/${expr}/chapters/reorder
  - chapterService.getChapterStatistics (line 75) -> GET /novels/${expr}/chapters/statistics
  - chapterService.searchChapters (line 92) -> GET /novels/${expr}/chapters/search?query=${expr}
  - chapterService.autoSaveChapter (line 97) -> PATCH /chapters/${expr}/autosave
- frontend/src/services/creditService.ts
  - creditService.estimateCost (line 105) -> POST /credits/estimate
  - creditService.checkBalance (line 114) -> POST /credits/check
  - creditService.getDefaultModel (line 124) -> GET /credits/models/default
- frontend/src/services/novelOutlineService.ts
  - novelOutlineService.generateOutline (line 35) -> POST /outline/generate-stream
  - novelOutlineService.reviseOutline (line 63) -> PUT /outline/${expr}/revise
  - novelOutlineService.confirmOutline (line 71)
  - novelOutlineService.getOutlineById (line 147)
- frontend/src/services/novelService.ts
  - novelService.getAll (line 59)
  - novelService.getNovelsByUser (line 108) -> GET /users/${expr}/novels
  - novelService.searchNovels (line 113) -> GET /novels/search?${expr}
  - novelService.getNovelStatistics (line 122) -> GET /novels/${expr}/statistics
- frontend/src/services/novelVolumeService.ts
  - novelVolumeService.generateVolumePlans (line 66) -> POST /volumes/${expr}/generate-plans
  - novelVolumeService.updateActualWordCount (line 123) -> PUT /volumes/${expr}/word-count
  - novelVolumeService.getVolumeProgress (line 145)
  - novelVolumeService.getChapterCount (line 155)
- frontend/src/services/promptService.ts
  - promptService.getPrompts (line 37) -> GET /prompts
  - promptService.getPrompt (line 45) -> GET /prompts/${expr}
  - promptService.createPrompt (line 53) -> POST /prompts
  - promptService.updatePrompt (line 61) -> PUT /prompts/${expr}
  - promptService.deletePrompt (line 69) -> DELETE /prompts/${expr}
  - promptService.incrementUsage (line 76) -> POST /prompts/${expr}/usage
  - promptService.rate (line 83) -> POST /prompts/${expr}/rate
  - promptService.copyPrompt (line 90) -> POST /prompts/${expr}/copy
- frontend/src/services/rewriteService.ts
  - rewriteService.rewriteChapter (line 147) -> POST /novels/${expr}/rewrite
- frontend/src/services/videoScriptService.ts
  - videoScriptService.delete (line 102) -> DELETE /video-scripts/${expr}
  - videoScriptService.getEpisode (line 126) -> GET /video-scripts/${expr}/episodes/${expr}
- frontend/src/services/wechatAuthService.ts
  - wechatAuthService.bind (line 44) -> POST /auth/wechat/bind
  - wechatAuthService.unbind (line 52) -> POST /auth/wechat/unbind
- frontend/src/services/writingTechniqueService.ts
  - writingTechniqueService.getTechniques (line 32)
  - writingTechniqueService.getTechnique (line 44) -> GET /writing-techniques/${expr}
  - writingTechniqueService.createTechnique (line 49) -> POST /writing-techniques
  - writingTechniqueService.updateTechnique (line 54) -> PUT /writing-techniques/${expr}
  - writingTechniqueService.deleteTechnique (line 59) -> DELETE /writing-techniques/${expr}
  - writingTechniqueService.rateTechnique (line 63) -> POST /writing-techniques/${expr}/rate
  - writingTechniqueService.incrementUsage (line 67) -> POST /writing-techniques/${expr}/use
  - writingTechniqueService.getPopular (line 71) -> GET /writing-techniques/popular
  - writingTechniqueService.getEffective (line 76) -> GET /writing-techniques/effective

### 仅被 service 内部调用的方法（2 项）

- frontend/src/services/aiTaskService.ts
  - aiTaskService.getTaskProgress (line 197)
- frontend/src/services/novelVolumeService.ts
  - novelVolumeService.unwrapResponse (line 49)

### 未被外部导入的导出接口（TypeScript interface）（41 项）

- frontend/src/services/aiTaskService.ts
  - CreateAITaskRequest (line 31)
  - UpdateAITaskRequest (line 45)
  - AITaskListResponse (line 56)
- frontend/src/services/authService.ts
  - LoginRequest (line 11)
  - RegisterRequest (line 17)
  - LoginResponse (line 23)
  - UserProfile (line 37)
- frontend/src/services/chapterAnalysisService.ts
  - AnalysisRequest (line 3)
  - ChapterAnalysis (line 9)
- frontend/src/services/chapterService.ts
  - CreateChapterRequest (line 16)
  - UpdateChapterRequest (line 23)
  - ChapterListResponse (line 30)
- frontend/src/services/creditService.ts
  - CostEstimate (line 53)
- frontend/src/services/novelOutlineService.ts
  - OutlineGenerationRequest (line 19)
  - OutlineRevisionRequest (line 26)
- frontend/src/services/novelService.ts
  - CreateNovelRequest (line 22)
  - UpdateNovelRequest (line 32)
  - NovelListResponse (line 44)
- frontend/src/services/novelVolumeService.ts
  - VolumeGenerationRequest (line 26)
  - VolumeUpdateRequest (line 31)
  - VolumeWordCountRequest (line 43)
- frontend/src/services/promptService.ts
  - Prompt (line 3)
  - PromptQuery (line 18)
  - PromptResponse (line 25)
- frontend/src/services/rewriteService.ts
  - RewriteRequest (line 4)
  - RewriteResponse (line 11)
- frontend/src/services/smartChapterOutlineService.ts
  - Highlight (line 33)
  - PlotUnit (line 43)
  - ChapterOutlineItem (line 55)
  - RhythmTemplate (line 75)
  - SmartGenerationConfig (line 88)
  - GenerationProgress (line 99)
  - QualityReport (line 113)
- frontend/src/services/smartSuggestionService.ts
  - SmartSuggestionsResponse (line 37)
- frontend/src/services/volumeChapterOutlineService.ts
  - ChapterOutlineResponse (line 24)
- frontend/src/services/wechatAuthService.ts
  - WechatAuthUrl (line 10)
- frontend/src/services/writingAIService.ts
  - GenerateContentRequest (line 3)
  - GenerateContentResponse (line 13)
- frontend/src/services/writingTechniqueService.ts
  - WritingTechnique (line 3)
  - WritingTechniqueQuery (line 16)
  - WritingTechniqueListResponse (line 23)

### 不可达源码文件候选（36 项）

- frontend/src/components/CreditBalance.tsx
- frontend/src/components/HumanizedWritingControl.tsx
- frontend/src/components/WritingToolkit.tsx
- frontend/src/components/ai/HumanizedWritingPanel.tsx
- frontend/src/components/ai/index.ts
- frontend/src/components/common/EnhancedEmptyState.tsx
- frontend/src/components/common/EnhancedStatsCard.tsx
- frontend/src/components/common/LoadingSpinner.tsx
- frontend/src/components/common/PageBackground.tsx
- frontend/src/components/common/index.ts
- frontend/src/components/editor/index.ts
- frontend/src/components/layout/AppFooter.tsx
- frontend/src/components/layout/AppHeader.new.tsx
- frontend/src/components/layout/AppHeader.tsx
- frontend/src/components/layout/AppSider.tsx
- frontend/src/components/writing/AIChatAssistant.tsx
- frontend/src/components/writing/AIGeneratedContent.tsx
- frontend/src/components/writing/ChapterAnalysisPanel.tsx
- frontend/src/components/writing/FileTree.refactored.tsx
- frontend/src/components/writing/index.ts
- frontend/src/constants/genres.ts
- frontend/src/hooks/useAuth.ts
- frontend/src/pages/HomePage.new.tsx
- frontend/src/pages/KnowledgeBrowserPage.tsx
- frontend/src/pages/NovelAIWritingPage.tsx
- frontend/src/pages/WritingStudioPage.refactored.tsx
- frontend/src/services/aiWritingService.ts
- frontend/src/services/chapterAnalysisService.ts
- frontend/src/services/promptService.ts
- frontend/src/services/smartChapterOutlineService.ts
- frontend/src/services/writingAIService.ts
- frontend/src/services/writingTechniqueService.ts
- frontend/src/types/aiConfig.ts
- frontend/src/types/index.ts
- frontend/src/utils/aiConfigStorage.ts
- frontend/src/utils/index.ts

## 管理前端（admin/frontend）

- 可达源码文件数: 36
- service 文件数: 13
- 不可达源码文件候选: 16

### 未使用 service 方法（33 项）

- admin/frontend/src/services/adminAIModelService.ts
  - adminAIModelService.getAvailableModels (line 47) -> GET /ai-models/available
  - adminAIModelService.getModel (line 52) -> GET /ai-models/${expr}
  - adminAIModelService.toggleAvailable (line 77) -> POST /ai-models/${expr}/toggle-available
  - adminAIModelService.getAllConfigs (line 82) -> GET /ai-models/configs
  - adminAIModelService.getAPIConfigs (line 87) -> GET /ai-models/api-configs
  - adminAIModelService.updateAPIConfig (line 92) -> POST /ai-models/api-configs/${expr}
- admin/frontend/src/services/adminAITaskService.ts
  - adminAITaskService.getAITaskById (line 8) -> GET /ai-tasks/${expr}
  - adminAITaskService.deleteTask (line 16) -> DELETE /ai-tasks/${expr}
  - adminAITaskService.getTaskStats (line 20) -> GET /ai-tasks/stats
- admin/frontend/src/services/adminAuthService.ts
  - adminAuthService.logout (line 8) -> POST /auth/logout
  - adminAuthService.getCurrentUser (line 12) -> GET /auth/current
- admin/frontend/src/services/adminCreditService.ts
  - adminCreditService.getUserCredit (line 91) -> GET /credits/users/${expr}
- admin/frontend/src/services/adminDashboardService.ts
  - adminDashboardService.getUserTrend (line 8) -> GET /dashboard/user-trend
  - adminDashboardService.getAITaskStats (line 12) -> GET /dashboard/ai-task-stats
  - adminDashboardService.getRecentTasks (line 16) -> GET /dashboard/recent-tasks
- admin/frontend/src/services/adminLogService.ts
  - adminLogService.getLogs (line 4) -> GET /logs
  - adminLogService.getLogStats (line 8) -> GET /logs/stats
- admin/frontend/src/services/adminNovelService.ts
  - adminNovelService.getNovelById (line 8) -> GET /novels/${expr}
  - adminNovelService.deleteNovel (line 12) -> DELETE /novels/${expr}
  - adminNovelService.getNovelStats (line 16) -> GET /novels/${expr}/stats
- admin/frontend/src/services/adminSystemService.ts
  - adminSystemService.getConfig (line 4) -> GET /system/config
  - adminSystemService.saveConfig (line 8) -> POST /system/config
- admin/frontend/src/services/adminTemplateService.ts
  - adminTemplateService.getTemplateById (line 8) -> GET /templates/${expr}
  - adminTemplateService.batchUpdateSortOrder (line 32) -> POST /templates/sort-order
- admin/frontend/src/services/adminUserService.ts
  - adminUserService.getUserById (line 8) -> GET /users/${expr}
  - adminUserService.getUserStats (line 24) -> GET /users/${expr}/stats
- admin/frontend/src/services/novelDetail.ts
  - novelDetailAPI.getLatestOutline (line 103) -> GET /novels/${expr}/outline
  - novelDetailAPI.getVolumes (line 107) -> GET /novels/${expr}/volumes
  - novelDetailAPI.getChapters (line 111) -> GET /novels/${expr}/chapters
  - novelDetailAPI.getCharacters (line 115) -> GET /novels/${expr}/characters
  - novelDetailAPI.getWorldview (line 119) -> GET /novels/${expr}/worldview
  - novelDetailAPI.getAllData (line 123) -> GET /novels/${expr}/all
- admin/frontend/src/services/qimao.ts
  - qimaoAPI.getQimaoNovelById (line 33) -> GET /qimao/novels/${expr}

### 仅被 service 内部调用的方法（0 项）

- 无

### 未被外部导入的导出接口（TypeScript interface）（9 项）

- admin/frontend/src/services/adminAIModelService.ts
  - SystemAIConfig (line 24)
  - APIConfig (line 34)
- admin/frontend/src/services/adminCreditService.ts
  - YiPayVerifyResult (line 76)
- admin/frontend/src/services/adminWechatConfigService.ts
  - WechatConfig (line 3)
  - TestResult (line 16)
- admin/frontend/src/services/novelDetail.ts
  - Outline (line 16)
  - Character (line 62)
  - ChapterPlan (line 72)
  - Worldview (line 83)

### 不可达源码文件候选（16 项）

- admin/frontend/src/components/ActionButton/index.tsx
- admin/frontend/src/components/DataTable/index.tsx
- admin/frontend/src/components/EmptyState/index.tsx
- admin/frontend/src/components/InfoCard/index.tsx
- admin/frontend/src/components/LoadingSkeleton/index.tsx
- admin/frontend/src/components/PageContainer/index.tsx
- admin/frontend/src/components/PageHeader/index.tsx
- admin/frontend/src/components/SearchBar/index.tsx
- admin/frontend/src/components/StatCard/index.tsx
- admin/frontend/src/components/StatsCard/index.tsx
- admin/frontend/src/components/StatusBadge/index.tsx
- admin/frontend/src/components/StatusTag/index.tsx
- admin/frontend/src/components/UserAvatar/index.tsx
- admin/frontend/src/services/adminLogService.ts
- admin/frontend/src/services/adminSystemService.ts
- admin/frontend/src/types/index.ts

## 用户端后端接口对账（backend <- frontend）

- 后端接口总数（按 HTTP 方法+路径）: 254
- 被对应前端调用: 159
- 未被对应前端调用: 95

### 未被前端调用的后端接口

- GET /agentic/status  (backend/src/main/java/com/novel/agentic/controller/AgenticWritingController.java:81, AgenticWritingController.getStatus)
- GET /agentic/diagnostics/health/*  (backend/src/main/java/com/novel/agentic/controller/DiagnosticsController.java:32, DiagnosticsController.diagnoseNovel)
- GET /agentic/diagnostics/best-practices  (backend/src/main/java/com/novel/agentic/controller/DiagnosticsController.java:44, DiagnosticsController.getBestPractices)
- GET /agentic/diagnostics/failed-extractions  (backend/src/main/java/com/novel/agentic/controller/DiagnosticsController.java:52, DiagnosticsController.getFailedExtractions)
- POST /agentic/diagnostics/retry-extraction  (backend/src/main/java/com/novel/agentic/controller/DiagnosticsController.java:64, DiagnosticsController.retryExtraction)
- DELETE /agentic/graph/clear/*  (backend/src/main/java/com/novel/agentic/controller/GraphManagementController.java:203, GraphManagementController.clearGraph)
- GET /agentic/graph/status  (backend/src/main/java/com/novel/agentic/controller/GraphManagementController.java:233, GraphManagementController.getStatus)
- DELETE /agentic/graph/clear-metadata/*  (backend/src/main/java/com/novel/agentic/controller/GraphManagementController.java:246, GraphManagementController.clearMetadataOnly)
- POST /agentic/graph/regenerate-metadata  (backend/src/main/java/com/novel/agentic/controller/GraphManagementController.java:398, GraphManagementController.regenerateMetadata)
- POST /agentic/graph/regenerate-graph  (backend/src/main/java/com/novel/agentic/controller/GraphManagementController.java:539, GraphManagementController.regenerateGraphOnly)
- GET /agentic/graph/stats/*  (backend/src/main/java/com/novel/agentic/controller/GraphManagementController.java:64, GraphManagementController.getGraphStats)
- POST /agentic/graph/extract  (backend/src/main/java/com/novel/agentic/controller/GraphManagementController.java:75, GraphManagementController.extractEntities)
- POST /ai-adjectives/import  (backend/src/main/java/com/novel/controller/AdjectiveMiningController.java:69, AdjectiveMiningController.importWords)
- GET /ai-generator/admin/all  (backend/src/main/java/com/novel/controller/AiGeneratorController.java:183, AiGeneratorController.getAllGenerators)
- POST /ai-tasks/*/start  (backend/src/main/java/com/novel/controller/AITaskController.java:192, AITaskController.startTask)
- GET /auth/test  (backend/src/main/java/com/novel/controller/AuthController.java:36, AuthController.test)
- POST /volumes/*/brainstorm-plots  (backend/src/main/java/com/novel/controller/BrainstormController.java:107, BrainstormController.brainstormPlots)
- POST /volumes/*/generate-outlines-from-plots  (backend/src/main/java/com/novel/controller/BrainstormController.java:127, BrainstormController.generateOutlinesFromPlots)
- POST /volumes/*/save-chapter-outlines  (backend/src/main/java/com/novel/controller/BrainstormController.java:156, BrainstormController.saveChapterOutlines)
- POST /volumes/*/generate-phase-storylines  (backend/src/main/java/com/novel/controller/BrainstormController.java:31, BrainstormController.generatePhaseStorylines)
- POST /volumes/*/generate-phase-outlines  (backend/src/main/java/com/novel/controller/BrainstormController.java:67, BrainstormController.generatePhaseOutlines)
- POST /novels/*/analysis  (backend/src/main/java/com/novel/controller/ChapterAnalysisController.java:27, ChapterAnalysisController.createAnalysis)
- GET /novels/*/analysis  (backend/src/main/java/com/novel/controller/ChapterAnalysisController.java:60, ChapterAnalysisController.getAnalyses)
- GET /novels/*/analysis/*  (backend/src/main/java/com/novel/controller/ChapterAnalysisController.java:71, ChapterAnalysisController.getAnalysis)
- DELETE /novels/*/analysis/*  (backend/src/main/java/com/novel/controller/ChapterAnalysisController.java:87, ChapterAnalysisController.deleteAnalysis)
- GET /chapters/*/statistics  (backend/src/main/java/com/novel/controller/ChapterController.java:183, ChapterController.getChapterStatistics)
- POST /chapters/*/unpublish  (backend/src/main/java/com/novel/controller/ChapterController.java:245, ChapterController.unpublishChapter)
- POST /novels/*/rewrite/concise-stream  (backend/src/main/java/com/novel/controller/ChapterRewriteController.java:194, ChapterRewriteController.conciseStream)
- GET /admin/credits/packages  (backend/src/main/java/com/novel/controller/CreditPackageController.java:42, CreditPackageController.getAllPackages)
- POST /admin/credits/packages  (backend/src/main/java/com/novel/controller/CreditPackageController.java:51, CreditPackageController.createPackage)
- PUT /admin/credits/packages/*  (backend/src/main/java/com/novel/controller/CreditPackageController.java:60, CreditPackageController.updatePackage)
- DELETE /admin/credits/packages/*  (backend/src/main/java/com/novel/controller/CreditPackageController.java:70, CreditPackageController.deletePackage)
- GET /admin/credits/config/registration-bonus  (backend/src/main/java/com/novel/controller/CreditPackageController.java:81, CreditPackageController.getRegistrationBonus)
- PUT /admin/credits/config/registration-bonus  (backend/src/main/java/com/novel/controller/CreditPackageController.java:90, CreditPackageController.updateRegistrationBonus)
- GET /auth/email/config  (backend/src/main/java/com/novel/controller/EmailAuthController.java:29, EmailAuthController.getConfig)
- GET /novels/test  (backend/src/main/java/com/novel/controller/NovelController.java:142, NovelController.testDatabase)
- GET /novels/*/creation-stage  (backend/src/main/java/com/novel/controller/NovelController.java:500, NovelController.getCreationStage)
- POST /novels/generate-synopsis  (backend/src/main/java/com/novel/controller/NovelController.java:560, NovelController.generateSynopsis)
- PUT /novels/*/outline  (backend/src/main/java/com/novel/controller/NovelController.java:75, NovelController.updateNovelOutline)
- POST /novel-craft/*/outline/adjust  (backend/src/main/java/com/novel/controller/NovelCraftController.java:124, NovelCraftController.adjustOutline)
- POST /novel-craft/*/chapters/decompose  (backend/src/main/java/com/novel/controller/NovelCraftController.java:171, NovelCraftController.decomposeChapters)
- POST /novel-craft/*/write-batch  (backend/src/main/java/com/novel/controller/NovelCraftController.java:480, NovelCraftController.batchWriteChapters)
- POST /novel-craft/*/memory/update  (backend/src/main/java/com/novel/controller/NovelCraftController.java:553, NovelCraftController.updateMemoryBank)
- POST /novel-craft/*/consistency/check  (backend/src/main/java/com/novel/controller/NovelCraftController.java:586, NovelCraftController.performConsistencyCheck)
- POST /novel-craft/*/suggestions/generate  (backend/src/main/java/com/novel/controller/NovelCraftController.java:628, NovelCraftController.generateIntelligentSuggestions)
- GET /novel-craft/*/reminders/*  (backend/src/main/java/com/novel/controller/NovelCraftController.java:666, NovelCraftController.getProactiveReminders)
- POST /novel-craft/*/decision  (backend/src/main/java/com/novel/controller/NovelCraftController.java:737, NovelCraftController.executeUserDecision)
- POST /novel-craft/*/workflow/start  (backend/src/main/java/com/novel/controller/NovelCraftController.java:780, NovelCraftController.startCompleteWorkflow)
- POST /novel-craft/*/outline/expand  (backend/src/main/java/com/novel/controller/NovelCraftController.java:80, NovelCraftController.expandOutlineDynamically)
- GET /novel-craft/*/workflow/status  (backend/src/main/java/com/novel/controller/NovelCraftController.java:839, NovelCraftController.getWorkflowStatus)
- GET /outline/*  (backend/src/main/java/com/novel/controller/NovelOutlineController.java:210, NovelOutlineController.getOutlineById)
- POST /outline/generate  (backend/src/main/java/com/novel/controller/NovelOutlineController.java:34, NovelOutlineController.generateOutline)
- GET /prompt-templates/default  (backend/src/main/java/com/novel/controller/PromptTemplateController.java:163, PromptTemplateController.getDefaultTemplateId)
- GET /prompt-templates/*/is-favorited  (backend/src/main/java/com/novel/controller/PromptTemplateController.java:262, PromptTemplateController.isFavorited)
- GET /prompt-templates/category/*  (backend/src/main/java/com/novel/controller/PromptTemplateController.java:277, PromptTemplateController.getTemplatesByCategory)
- GET /prompt-templates/placeholders  (backend/src/main/java/com/novel/controller/PromptTemplateController.java:292, PromptTemplateController.getPlaceholders)
- POST /prompt-templates/validate  (backend/src/main/java/com/novel/controller/PromptTemplateController.java:306, PromptTemplateController.validateTemplate)
- GET /prompt-templates  (backend/src/main/java/com/novel/controller/PromptTemplateController.java:31, PromptTemplateController.getAvailableTemplates)
- POST /prompt-templates/*/set-default  (backend/src/main/java/com/novel/controller/PromptTemplateController.java:325, PromptTemplateController.setDefaultTemplate)
- POST /prompt-templates/sort-order  (backend/src/main/java/com/novel/controller/PromptTemplateController.java:343, PromptTemplateController.updateTemplatesSortOrder)
- PUT /prompt-templates/*/sort-order  (backend/src/main/java/com/novel/controller/PromptTemplateController.java:368, PromptTemplateController.updateTemplateSortOrder)
- GET /qimao/categories  (backend/src/main/java/com/novel/controller/QimaoScraperController.java:122, QimaoScraperController.getCategories)
- GET /qimao/statistics  (backend/src/main/java/com/novel/controller/QimaoScraperController.java:132, QimaoScraperController.getStatistics)
- GET /qimao/novels  (backend/src/main/java/com/novel/controller/QimaoScraperController.java:142, QimaoScraperController.getNovels)
- GET /qimao/tasks  (backend/src/main/java/com/novel/controller/QimaoScraperController.java:164, QimaoScraperController.getTasks)
- GET /qimao/config  (backend/src/main/java/com/novel/controller/QimaoScraperController.java:184, QimaoScraperController.getConfig)
- PUT /qimao/config/*  (backend/src/main/java/com/novel/controller/QimaoScraperController.java:194, QimaoScraperController.updateConfig)
- POST /qimao/trigger-schedule  (backend/src/main/java/com/novel/controller/QimaoScraperController.java:233, QimaoScraperController.triggerSchedule)
- GET /qimao/health  (backend/src/main/java/com/novel/controller/QimaoScraperController.java:264, QimaoScraperController.health)
- GET /qimao/test-url  (backend/src/main/java/com/novel/controller/QimaoScraperController.java:277, QimaoScraperController.testUrl)
- POST /qimao/scrape-chapters/*  (backend/src/main/java/com/novel/controller/QimaoScraperController.java:299, QimaoScraperController.scrapeChapters)
- POST /qimao/scrape-chapters/batch  (backend/src/main/java/com/novel/controller/QimaoScraperController.java:320, QimaoScraperController.batchScrapeChapters)
- POST /qimao/scrape/*  (backend/src/main/java/com/novel/controller/QimaoScraperController.java:46, QimaoScraperController.startScraping)
- POST /qimao/scrape/all  (backend/src/main/java/com/novel/controller/QimaoScraperController.java:82, QimaoScraperController.scrapeAll)
- POST /volumes/*/smart-outline/quality-check  (backend/src/main/java/com/novel/controller/SmartChapterOutlineController.java:108, SmartChapterOutlineController.checkOutlineQuality)
- POST /volumes/*/smart-outline/optimize  (backend/src/main/java/com/novel/controller/SmartChapterOutlineController.java:133, SmartChapterOutlineController.optimizeOutlines)
- POST /volumes/*/smart-outline/save  (backend/src/main/java/com/novel/controller/SmartChapterOutlineController.java:161, SmartChapterOutlineController.saveGeneratedOutlines)
- POST /volumes/*/smart-outline/extract-highlights  (backend/src/main/java/com/novel/controller/SmartChapterOutlineController.java:30, SmartChapterOutlineController.extractHighlights)
- POST /volumes/*/smart-outline/plan-units  (backend/src/main/java/com/novel/controller/SmartChapterOutlineController.java:51, SmartChapterOutlineController.planPlotUnits)
- POST /volumes/*/smart-outline/generate-unit  (backend/src/main/java/com/novel/controller/SmartChapterOutlineController.java:78, SmartChapterOutlineController.generatePlotUnitOutlines)
- DELETE /volumes/*/chapter-outlines  (backend/src/main/java/com/novel/controller/VolumeChapterOutlineController.java:292, VolumeChapterOutlineController.deleteChapterOutlinesByVolume)
- GET /volumes/chapter-outlines/by-novel/*  (backend/src/main/java/com/novel/controller/VolumeChapterOutlineController.java:60, VolumeChapterOutlineController.getAllChapterOutlinesByNovel)
- POST /volumes/*/chapter-outlines/generate-remaining  (backend/src/main/java/com/novel/controller/VolumeChapterOutlineController.java:90, VolumeChapterOutlineController.generateRemainingChapterOutlines)
- POST /volumes/*/generate-outline-async  (backend/src/main/java/com/novel/controller/VolumeController.java:132, VolumeController.generateVolumeOutlineAsync)
- POST /volumes/*/generate-outline-stream  (backend/src/main/java/com/novel/controller/VolumeController.java:204, VolumeController.generateVolumeOutlineStream)
- GET /volumes/*/outline  (backend/src/main/java/com/novel/controller/VolumeController.java:294, VolumeController.getVolumeOutline)
- POST /volumes/*/modify-blueprint-stream  (backend/src/main/java/com/novel/controller/VolumeController.java:443, VolumeController.modifyVolumeBlueprintStream)
- POST /volumes/*/generate-from-super-outline  (backend/src/main/java/com/novel/controller/VolumeController.java:55, VolumeController.generateVolumesFromSuperOutline)
- GET /auth/wechat/callback  (backend/src/main/java/com/novel/controller/WechatAuthController.java:75, WechatAuthController.callback)
- GET /auth/pay/yipay/notify  (backend/src/main/java/com/novel/controller/YiPayNotifyController.java:23, YiPayNotifyController.notify)
- POST /auth/pay/yipay/notify  (backend/src/main/java/com/novel/controller/YiPayNotifyController.java:23, YiPayNotifyController.notify)
- POST /rolling/*/write  (backend/src/main/java/com/novel/rolling/controller/RollingWritingController.java:47, RollingWritingController.write)
- DELETE /short-stories/*  (backend/src/main/java/com/novel/shortstory/controller/ShortStoryController.java:58, ShortStoryController.delete)
- GET /short-stories/*/chapters/*  (backend/src/main/java/com/novel/shortstory/controller/ShortStoryController.java:68, ShortStoryController.getChapter)
- PUT /short-stories/chapters/*  (backend/src/main/java/com/novel/shortstory/controller/ShortStoryController.java:73, ShortStoryController.updateChapter)

## 管理端后端接口对账（admin/backend <- admin/frontend）

- 后端接口总数（按 HTTP 方法+路径）: 83
- 被对应前端调用: 74
- 未被对应前端调用: 9

### 未被前端调用的后端接口

- POST /announcement/toggle  (admin/backend/src/main/java/com/novel/admin/controller/AdminAnnouncementController.java:68, AdminAnnouncementController.toggleAnnouncement)
- GET /logs  (admin/backend/src/main/java/com/novel/admin/controller/AdminLogController.java:17, AdminLogController.getLogs)
- GET /logs/stats  (admin/backend/src/main/java/com/novel/admin/controller/AdminLogController.java:27, AdminLogController.getLogStats)
- GET /novels/*/graph  (admin/backend/src/main/java/com/novel/admin/controller/AdminNovelController.java:46, AdminNovelController.getGraphData)
- GET /system/config  (admin/backend/src/main/java/com/novel/admin/controller/AdminSystemController.java:15, AdminSystemController.getConfig)
- POST /system/config  (admin/backend/src/main/java/com/novel/admin/controller/AdminSystemController.java:30, AdminSystemController.saveConfig)
- GET /templates/*/stats  (admin/backend/src/main/java/com/novel/admin/controller/AdminTemplateController.java:33, AdminTemplateController.getTemplateStats)
- GET /dev/encode-password  (admin/backend/src/main/java/com/novel/admin/controller/PasswordGeneratorController.java:22, PasswordGeneratorController.encodePassword)
- GET /dev/verify-password  (admin/backend/src/main/java/com/novel/admin/controller/PasswordGeneratorController.java:34, PasswordGeneratorController.verifyPassword)

## 清理建议

- 第一批（低风险）: 删除不可达 `.new`/`.refactored`/备份文件，以及“无外部引用的导出 interface”。
- 第二批（中风险）: 下线“未使用 service 方法”，先做 1 个迭代观察日志，再删除对应后端接口。
- 第三批（高风险）: 对“未被前端调用的后端接口”逐项确认是否被外部系统/定时任务/回调（如支付通知）使用。
- 清理顺序: 先前端删引用和方法 -> 再后端删接口与 service -> 最后删数据库遗留字段或任务。
