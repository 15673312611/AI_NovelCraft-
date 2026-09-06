# 系统链路提示词审计 2026-03-22

## 页面入口

页面：`/novels/:id/writing-studio`

当前页面有两条“开始生成”相关链路：

1. 生成卷内章纲
   - 前端：`frontend/src/pages/WritingStudioPage.tsx`
   - 后端入口：`POST /volumes/{volumeId}/chapter-outlines/generate`
   - 实际服务：`backend/src/main/java/com/novel/service/VolumeChapterOutlineService.java`

2. 生成正文
   - 前端：`frontend/src/pages/WritingStudioPage.tsx`
   - 后端入口：`POST /api/agentic/generate-chapters-stream`
   - 实际服务：`backend/src/main/java/com/novel/agentic/service/AgenticChapterWriter.java`

## 必走提示词

### 上游系统链路

- `novel.outline.advanced`
  - 全书大纲生成
- `volume.plan.legacy`
  - 确认大纲后自动分卷规划
- `core.settings.extraction`
  - 确认大纲后异步提炼核心设定

### 写作台章纲链路

- `volume.character.profile`
  - 条件前置：当本卷人设卡不存在时先生成
- `volume.chapter_outline.next_batch.text`
  - 当前 `/chapter-outlines/generate` 真正使用的章纲提示词

### 写作台正文链路

- `agentic.plot_reasoning.default`
  - 本章剧情推理
- `agentic.chapter_writing.default`
  - 正文默认系统提示词
- `chapter.summary.basic`
  - 章节摘要
- `agentic.core_state.extraction.system`
  - 核心状态提取 system prompt
- `agentic.core_state.extraction.user`
  - 核心状态提取 user prompt
- `agentic.graph.entity_extraction.single`
  - 单章实体抽取

## 明确排除

以下不属于当前必走链路：

- `volume.plan.first_volume`
- `volume.plan.remaining_volumes`
- `volume.blueprint.generation`
- `volume.chapter_outline.batch.context`
- `volume.chapter_outline.creative_pool.step1`
- `volume.chapter_outline.style_guard.step1`
- `volume.chapter_outline.batch.creative_pool`
- `volume.chapter_outline.batch.json`
- `volume.chapter_outline.chapter_from_content`
- `agentic.graph.entity_extraction.batch`
- `agentic.graph.state_relation.extraction`

## 特殊说明

- `AgenticChapterWriter` 中 `enableOutlineIntent = false`，章纲直驱正文的分支当前关闭，不计入必走链路。
- `volume.character.profile` 是“首轮章纲生成前置”，不是每次都调用，但属于当前有效系统链路。
- `volume.plan.legacy` 仍是当前自动分卷规划的实际生效键；`legacy` 只是历史命名遗留，不代表已废弃。
