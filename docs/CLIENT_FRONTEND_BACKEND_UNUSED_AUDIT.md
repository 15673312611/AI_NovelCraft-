# Client Frontend/Backend Unused Audit

## Scope
- Client UI only (frontend + backend). Admin endpoints are out of scope unless they affect client flows.
- Only remove when no current frontend route/component calls the API.

## Latest Scan (2026-03-10)
Frontend unused service methods (client scope):
- None confirmed in this pass.

Backend endpoints unused by client (kept):
- GET `/auth/wechat/callback` (possible WeChat redirect; keep).
- GET/POST `/auth/pay/yipay/notify` (external payment callback; keep).

## Cleanup Batch (2026-03-10)
Frontend:
- [frontend/src/pages/VolumeManagementPage.tsx](/D:/code/a测试小说写作系统/novel-creation-system/frontend/src/pages/VolumeManagementPage.tsx) now loads outline templates via `/prompt-templates/public?category=outline` (uses `getWritingStyleTemplates`).
- [frontend/src/services/aiGeneratorService.ts](/D:/code/a测试小说写作系统/novel-creation-system/frontend/src/services/aiGeneratorService.ts) removed unused `getGeneratorsByCategory`.
- [frontend/src/services/aiGeneratorService.ts](/D:/code/a测试小说写作系统/novel-creation-system/frontend/src/services/aiGeneratorService.ts) removed admin-only `createGenerator`, `updateGenerator`, `deleteGenerator`.

Backend:
- [backend/src/main/java/com/novel/controller/AIController.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/controller/AIController.java) removed unused POST /ai/remove-trace and POST /ai/streamline-content-stream.
- [backend/src/main/java/com/novel/service/AIStreamlineService.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/service/AIStreamlineService.java) removed unused AI streamline service.
- [backend/src/main/java/com/novel/controller/NovelController.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/controller/NovelController.java) removed GET /novels/{id}/chapters/statistics.
- [backend/src/main/java/com/novel/service/ChapterService.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/service/ChapterService.java) removed getNovelChapterStatistics.
- [backend/src/main/java/com/novel/controller/NovelOutlineController.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/controller/NovelOutlineController.java) removed PUT /outline/{outlineId}/revise.
- [backend/src/main/java/com/novel/service/NovelOutlineService.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/service/NovelOutlineService.java) removed reviseOutline and reviseOutlineContentWithAI.
- [backend/src/main/java/com/novel/controller/NovelVolumeController.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/controller/NovelVolumeController.java) removed POST /volumes/batch-generate-outlines.
- [backend/src/main/java/com/novel/service/VolumeService.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/service/VolumeService.java) removed unused generateVolumeOutlineAsync.
- [backend/src/main/java/com/novel/controller/PromptTemplateController.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/controller/PromptTemplateController.java) removed GET `/prompt-templates/category/{category}`.
- [backend/src/main/java/com/novel/service/PromptTemplateService.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/service/PromptTemplateService.java) removed `getTemplatesByCategory`.
- [backend/src/main/java/com/novel/controller/WechatAuthController.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/controller/WechatAuthController.java) removed POST `/auth/wechat/bind` and POST `/auth/wechat/unbind`.
- [backend/src/main/java/com/novel/service/WechatAuthService.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/service/WechatAuthService.java) removed `bindWechat` and `unbindWechat`.
- [backend/src/main/java/com/novel/controller/AiGeneratorController.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/controller/AiGeneratorController.java) removed GET `/ai-generator/category/{category}`.
- [backend/src/main/java/com/novel/service/AiGeneratorService.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/service/AiGeneratorService.java) removed `getGeneratorsByCategory`.
- [backend/src/main/java/com/novel/controller/AiGeneratorController.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/controller/AiGeneratorController.java) removed admin-only POST/PUT/DELETE `/ai-generator` and GET `/ai-generator/admin/all`.
- [backend/src/main/java/com/novel/service/AiGeneratorService.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/service/AiGeneratorService.java) removed admin-only `createGenerator`, `updateGenerator`, `deleteGenerator`, `getAllGenerators`.
- [backend/src/main/java/com/novel/mapper/AiGeneratorMapper.java](/D:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/mapper/AiGeneratorMapper.java) removed unused admin/category mapper methods (`findByCategory`, `insert`, `update`, `delete`, `findAll`).

## Next Scan Targets
- Re-scan unused exported interfaces/DTOs.
- Re-check unused backend endpoints by comparing frontend API calls vs controller mappings.
