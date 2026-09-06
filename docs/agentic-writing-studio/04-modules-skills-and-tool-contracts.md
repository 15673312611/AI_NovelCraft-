# 模块、Skills、工具与上下文契约

## 1. 设计原则

你这个系统最关键的一条不是“做 Agent”，而是：

`主控 Agent 不负责写作质量，模块和 skill 才负责写作质量。`

因此所有能力设计都要围绕这条原则展开。

## 2. 三层能力模型

建议能力按三层组织。

### 2.1 Tool

Tool 是最底层能力，负责“取数”和“执行动作”。

特点：

- 参数明确
- 行为原子
- 可审计
- 返回结构化结果

例如：

- 读取章纲
- 搜索最近章节
- 创建工作区文档
- 调用重写接口

### 2.2 Module

Module 是封装了 prompt 和处理流程的业务能力。

特点：

- 面向某类具体任务
- 内部可以串多个步骤
- 对主控 Agent 暴露为稳定接口

例如：

- `章节续写模块`
- `选段重写模块`
- `错字修复模块`
- `AI 消痕模块`
- `章节审稿模块`

### 2.3 Skill

Skill 是对 Tool 和 Module 的编排模板，既可以被用户选择，也可以被 Agent 调用。

特点：

- 面向场景而不是单个接口
- 带创作策略
- 可切题材
- 可切平台风格

建议再补一个概念：

### 2.4 Policy

Policy 不是给模型直接用的创作能力，而是系统行为规则，例如：

- 哪些动作必须用户确认
- 哪些模块允许自动复试
- 哪些 skill 不能与哪些模块组合
- 哪些任务最大自动步数是多少

如果没有 policy，Agent 很容易“会做很多事，但做法不稳”。

## 3. 主控 Agent 的调用顺序

建议固定遵循下面顺序：

1. 判断任务类型
2. 决定是否需要 skill
3. 决定需要读取哪些上下文
4. 选择具体 module 执行
5. 判断是否需要质量模块复检
6. 决定如何保存结果

这样主控 Agent 的角色才是“编排器”，不是“万能写手”。

## 4. Tool 分类建议

### 4.1 Context Tools

读取小说上下文：

- `getNovelMeta`
- `getNovelOutline`
- `getVolumePlan`
- `getChapterOutline`
- `getCurrentChapter`
- `getRecentChapters`
- `getChapterSummaries`
- `getReferenceFiles`
- `getWorkspaceDocuments`
- `getVolumeCharacterProfiles`

### 4.2 Retrieval Tools

读取关联知识：

- `searchByKeyword`
- `searchByCharacter`
- `searchByPlotline`
- `searchByForeshadow`
- `searchByCausality`
- `searchWorkspace`
- `searchReferenceLibrary`

### 4.3 Execution Tools

执行业务动作：

- `runGenerateDraftModule`
- `runRewriteModule`
- `runReviewModule`
- `runPolishModule`
- `runFixTyposModule`
- `runAiTraceRemovalModule`
- `runOutlineGenerationModule`

### 4.4 Workspace Tools

操作左侧目录与产物：

- `createFolder`
- `createDocument`
- `updateDocument`
- `createChapterDraft`
- `saveAgentReport`
- `savePlanNote`
- `appendRunLog`

### 4.5 Discovery Tools

- `discoverSkills`
- `discoverModules`
- `listAvailableActionsForTask`

## 5. Module 契约建议

每个 Module 不应只是“一个接口地址”，而应有统一元数据。

建议字段：

- `moduleKey`
- `name`
- `description`
- `taskTypes`
- `requiredContext`
- `optionalContext`
- `inputSchema`
- `outputSchema`
- `supportsSkills`
- `supportsAutoRetry`
- `supportsAutoReview`
- `artifactPolicy`

示例：

```json
{
  "moduleKey": "chapter_rewrite",
  "name": "章节重写",
  "taskTypes": ["rewrite", "repair"],
  "requiredContext": ["currentChapter"],
  "optionalContext": ["chapterOutline", "recentChapters", "characterProfiles"],
  "supportsSkills": true,
  "supportsAutoReview": true,
  "artifactPolicy": "draft_or_replace"
}
```

## 6. Skill 契约建议

Skill 不只是名字，应该是可被 Agent 理解的策略单元。

建议字段：

- `skillKey`
- `name`
- `description`
- `applicableTaskTypes`
- `recommendedModules`
- `requiredContextHints`
- `styleConstraints`
- `platformBias`
- `priority`
- `userVisible`
- `agentCallable`
- `conflictsWith`
- `requiresUserConfirmation`
- `defaultArtifactPolicy`

示例：

```json
{
  "skillKey": "qimao_pacing",
  "name": "七猫节奏强化",
  "applicableTaskTypes": ["draft", "rewrite", "polish"],
  "recommendedModules": ["chapter_generate", "chapter_rewrite", "chapter_review"],
  "requiredContextHints": ["chapterOutline", "recentChapters"],
  "platformBias": "qimao",
  "userVisible": true,
  "agentCallable": true
}
```

## 7. 建议的任务类型枚举

主控 Agent 在第一步必须先分类，否则工具和 skill 会乱用。

建议任务类型：

- `draft`
- `continue`
- `rewrite`
- `polish`
- `review`
- `repair`
- `outline_plan`
- `character_build`
- `workspace_manage`

## 8. 上下文构建策略

绝对不建议继续走“固定拼最近 N 章”的老路。

建议做“按任务拉取”的上下文构建器。

### 8.1 最小上下文

任何创作任务默认至少包含：

- 用户需求
- 当前小说信息
- 当前章节或目标章节信息

### 8.2 条件上下文

根据任务补充：

- 续写正文：
  - 当前章纲
  - 最近 1 到 2 章正文
  - 当前卷人设
- 改写：
  - 选中原文
  - 目标风格 skill
  - 相邻段落
- 审稿：
  - 当前正文
  - 当前章纲
  - 人设与设定约束

### 8.3 检索增强上下文

仅当 Agent 判断需要时再拉：

- 角色历史事件
- 伏笔线
- 因果链
- 关系状态
- 世界规则

### 8.4 进阶策略：渐进披露

从 Codex / Claude Code 这类产品能确认一个很关键的策略：

- 初始只暴露能力摘要
- 真正需要时再加载完整说明

迁移到小说系统后同样适用：

- 初始只给 Agent：
  - skill 名称
  - skill 描述
  - module 能力摘要
- 只有决定调用时，才加载：
  - 完整 skill 指令
  - 完整 module 参数和策略

这样可以显著减少上下文污染。

## 9. 搜索功能设计

你明确提到“还要给 AI 提供搜索功能”，这部分建议拆成三层。

### 9.1 工作区搜索

搜索左侧目录中的：

- 文档
- 章节
- Agent 工作台产物

### 9.2 小说知识搜索

搜索结构化业务数据：

- 大纲
- 章纲
- 人设
- 卷规划
- 图谱事件
- 伏笔

### 9.3 外部参考搜索

后续可扩展：

- 用户上传资料
- 已抓取写作技巧
- 外部联网搜索

第一阶段建议先做站内搜索，不急着上公网搜索。

## 10. 结果产物契约

每次 Agent 运行都不应只返回一段文本，而应返回结构化产物。

建议输出包含：

- `finalMessage`
- `plan`
- `usedSkills`
- `usedModules`
- `usedTools`
- `artifacts`
- `recommendedAction`

其中 `artifacts` 可以包含：

- `draft_document`
- `review_report`
- `rewrite_candidate`
- `plan_note`
- `context_snapshot`
- `run_log`
- `decision_checkpoint`

## 11. 自动复检链路

你特别强调“AI 觉得内容不对可以调用重写、修复、审核”，所以要把这个设计成标准链路，而不是补丁逻辑。

建议：

1. 主模块输出草稿
2. 质量模块检查
3. 如果分数或规则不达标：
   - 调 `rewrite`
   - 或调 `fix_typos`
   - 或调 `review`
4. 主控 Agent 再决定：
   - 继续优化
   - 交给用户确认
   - 保存为候选稿

## 12. 左侧目录产物规范

建议 Agent 的产物统一落在专门目录，并带标准命名。

例如：

- `Agent 工作台/计划记录/2026-06-18-任务计划.md`
- `Agent 工作台/草稿版本/第38章-候选稿-A.md`
- `Agent 工作台/审稿报告/第38章-审稿报告.md`
- `Agent 工作台/运行日志/2026-06-18-run-001.md`

这套命名规则很重要，因为后续搜索、恢复、比对都依赖它。

## 13. 推荐的后端接口组织方式

不要让前端直接散调很多接口，建议加一个统一的 Agent Session API 层。

建议新增接口族：

- `POST /api/agent-sessions`
- `POST /api/agent-sessions/{id}/run`
- `POST /api/agent-sessions/{id}/cancel`
- `GET /api/agent-sessions/{id}`
- `GET /api/agent-sessions/{id}/events`
- `GET /api/agent-capabilities`

其中 `agent-capabilities` 返回：

- 可用 tools
- 可用 modules
- 可用 skills
- 当前默认配置
- 当前 policy

建议再补两个接口：

- `POST /api/agent-sessions/{id}/decision`
  用于前端在检查点上提交 `继续/停止/接管/应用`
- `GET /api/agent-sessions/{id}/artifacts/{artifactId}`
  用于按产物类型回显正文、报告、草稿

## 14. 结论

正确的能力模型应当是：

- Tool 提供原子能力
- Module 封装 prompt 与流程
- Skill 提供场景策略
- 主控 Agent 只负责编排

这样你才不会落入“所有质量都靠主 Agent 硬写”的坑里。
