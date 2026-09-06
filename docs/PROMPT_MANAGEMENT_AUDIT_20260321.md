# 提示词统一管理审计

日期：2026-03-21

## 本次已接入后台统一管理

以下业务提示词已经具备 `prompt_key`，运行时会优先从 `prompt_templates` 表读取，代码内内容仅作为首启回填和兜底默认值：

- `backend/src/main/java/com/novel/service/AIProofreadService.java`
- `backend/src/main/java/com/novel/service/AISmartSuggestionService.java`
- `backend/src/main/java/com/novel/service/AITraceRemovalService.java`
- `backend/src/main/java/com/novel/service/AIManuscriptReviewService.java`
- `backend/src/main/java/com/novel/service/AIPolishService.java`
- `backend/src/main/java/com/novel/service/AIWritingService.java`
- `backend/src/main/java/com/novel/service/NovelOutlineService.java`
- `backend/src/main/java/com/novel/service/VolumeChapterOutlineService.java`
- `backend/src/main/java/com/novel/service/VolumeService.java`
- `backend/src/main/java/com/novel/service/VolumeCharacterProfileService.java`
- `backend/src/main/java/com/novel/service/ChapterSummaryService.java`
- `backend/src/main/java/com/novel/service/CoreSettingsExtractionService.java`
- `backend/src/main/java/com/novel/shortstory/service/ShortStoryAIService.java`
- `backend/src/main/java/com/novel/script/service/VideoScriptAIService.java`
- `backend/src/main/java/com/novel/agentic/service/CoreStateExtractor.java`
- `backend/src/main/java/com/novel/agentic/service/graph/EntityExtractionService.java`

配套管理链路：

- `backend/src/main/java/com/novel/service/prompt/ManagedPromptService.java`
- `backend/src/main/java/com/novel/service/prompt/SystemPromptDescriptor.java`
- `backend/src/main/java/com/novel/service/prompt/PromptTemplateSchemaInitializer.java`
- `backend/src/main/java/com/novel/service/PromptTemplateService.java`
- `admin/backend/src/main/java/com/novel/admin/controller/AdminTemplateController.java`
- `admin/backend/src/main/java/com/novel/admin/service/AdminTemplateService.java`
- `admin/frontend/src/pages/Templates/TemplateList.tsx`
- `database/migrations/20260321_seed_long_managed_prompts.sql`
- `database/migrations/20260321_seed_extraction_managed_prompts.sql`

## 本次新增的关键 prompt 分类

- `writing`
- `outline`
- `volume`
- `editing`
- `short_story`
- `script`
- `summary`
- `agentic`

## 本次新增的关键 prompt_key

- `novel.outline.revision`
- `novel.outline.optimization`
- `novel.world_view.generation`
- `volume.chapter_outline.next_batch.text`
- `volume.chapter_outline.batch.context`
- `volume.chapter_outline.creative_pool.step1`
- `volume.chapter_outline.style_guard.step1`
- `volume.chapter_outline.batch.creative_pool`
- `volume.chapter_outline.batch.json`
- `volume.chapter_outline.chapter_from_content`
- `volume.outline.optimization`
- `volume.blueprint.modification.context`
- `chapter.summary.basic`
- `core.settings.extraction`
- `agentic.core_state.extraction.system`
- `agentic.core_state.extraction.user`
- `agentic.graph.entity_extraction.single`
- `agentic.graph.entity_extraction.batch`
- `agentic.graph.state_relation.extraction`

## 仍然存在内嵌 prompt 的入口

这些位置仍然包含代码内拼接的 prompt，当前没有完全纳入后台统一管理。建议作为二期迁移目标：

### 高优先级

- `backend/src/main/java/com/novel/service/VolumeService.java`
  - 仍有部分卷蓝图生成 prompt 未迁移，优化/上下文改单已接入后台管理
- `backend/src/main/java/com/novel/service/ContextManagementService.java`
- `backend/src/main/java/com/novel/service/LongNovelMemoryManager.java`
- `backend/src/main/java/com/novel/service/EnhancedAntiAIDetectionService.java`
- `backend/src/main/java/com/novel/service/LongFormCoherenceService.java`
- `backend/src/main/java/com/novel/service/NovelCraftAIService.java`

### 控制器级 / 工具级

- `backend/src/main/java/com/novel/controller/AIController.java`
- `backend/src/main/java/com/novel/controller/ChapterRewriteController.java`

### Agentic / 图谱 / 工具链

- `backend/src/main/java/com/novel/agentic/service/PlotReasoningService.java`
- `backend/src/main/java/com/novel/agentic/service/StructuredMessageBuilder.java`
- `backend/src/main/java/com/novel/agentic/service/orchestrator/AgentOrchestrator.java`
- `backend/src/main/java/com/novel/agentic/service/tools/GenerateForeshadowPlanTool.java`
- `backend/src/main/java/com/novel/agentic/service/tools/GenerateCharacterProfileTool.java`
- `backend/src/main/java/com/novel/agentic/service/tools/GenerateReversalIdeaTool.java`

## 迁移建议

优先顺序建议：

1. `VolumeService` 剩余优化/改单 prompt
2. `ContextManagementService` / `NovelCraftAIService`
3. `LongNovelMemoryManager` / `LongFormCoherenceService`
4. agentic 其余工具链

迁移原则建议统一为：

- 代码只保留默认模板和变量映射
- 运行时统一按 `prompt_key` 读取
- 后台只编辑 `prompt_templates`
- 新 prompt 必须补 `category`、`prompt_key`、`variables`
