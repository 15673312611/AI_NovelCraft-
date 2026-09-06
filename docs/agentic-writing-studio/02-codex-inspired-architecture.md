# 参考 Codex 的智能体架构方案

## 1. 参考对象里真正值得照搬的是什么

查看 `D:\code\claude-code` 后，真正适合迁移到小说创作场景的，不是“代码编辑器 UI”，而是下面几套机制：

### 1.1 AgentTool 思路

`claude-code` 里有 `AgentTool`：

- 主代理可以启动子代理
- 子代理有自己的任务、上下文、工具集
- 子代理完成后把结果返回给主线程

迁移到小说场景后，意义不是“多 AI 一起写一章”，而是：

- 主控 Agent 负责决策
- 专项子代理负责分析、校验、审稿、修复

### 1.2 SkillTool 思路

`claude-code` 里有 `SkillTool`：

- skill 是可复用工作流
- skill 可以被用户直接触发
- skill 也可以被主流程调用
- skill 可以跑在隔离上下文里

迁移到小说场景后，skills 最适合承载：

- 某类写作任务的固定套路
- 某种题材的处理方案
- 某种质量保障工作流

### 1.3 ToolSearch 思路

`claude-code` 里有 `ToolSearchTool`：

- 工具不是全部强塞给模型
- 可以按任务动态发现

迁移到小说场景后，价值很大：

- 不要把几十个模块一次性全暴露给主 Agent
- 先给核心工具
- 需要时再发现和载入专项工具/skills

### 1.4 任务与进度思路

`claude-code` 有完整的任务感知：

- 当前任务描述
- 进度
- 工具使用轨迹
- 后台任务
- 恢复与续跑

小说场景里同样需要：

- 当前正在做什么
- 正在调用哪个模块
- 为什么要重写/审稿
- 哪些操作已经完成

### 1.5 Memory / Compact 思路

`claude-code` 很重视：

- 长上下文记忆
- 压缩
- 把关键操作和已调用 skill 保留下来

小说创作更需要这一点，因为：

- 章节很长
- 历史很多
- 不能每轮都把整本小说全塞进去

### 1.6 Plan-first 思路

`claude-code` 与外部同类产品都强调：

- 复杂任务先计划
- 计划先于执行
- 计划需要可审阅

对小说创作尤其重要，因为创作任务经常是模糊目标：

- “把这章写得更抓人”
- “增强反派压迫感”
- “改得更像平台风格”

这类需求如果不先转成执行计划，主控 Agent 很容易直接走错模块。

## 2. 不应该直接照搬的部分

### 2.1 不要照搬“通用型主大模型自由发挥”

Codex 类产品面对的是泛任务环境，所以主 Agent 本身会承担大量推理与生成。

但小说系统不能照搬这一点，因为：

- 写作质量对 prompt 非常敏感
- 题材差异极大
- 具体创作动作更适合封进模块接口

结论：

- 主 Agent 负责“判断与调度”
- 模块和 skills 负责“质量与风格”

### 2.2 不要照搬“所有工具一律平权”

小说创作里的工具不是平的，应该分层：

- 核心读取工具
- 创作执行工具
- 质量保障工具
- 工作区管理工具
- 技能发现工具

### 2.3 不要照搬“所有任务都允许子代理”

小说场景里子代理只能用在高价值的专项任务：

- 剧情分析
- 一致性检查
- 风格诊断
- 审稿建议

正文写作本身不建议让多个子代理直接并发竞争生成正文，否则质量、风格、一致性会乱。

## 3. 适合小说创作的目标架构

建议采用五层结构：

1. `UI 层`
   `WritingStudioPage` 的 `Agent` 模式界面。

2. `Session 层`
   Agent 会话、任务、步骤、产物、上下文快照管理。

3. `Orchestrator 层`
   主控 Agent 的规划、选 skill、选工具、决定是否重试/重写/审校。

4. `Module / Skill 层`
   封装提示词和处理链路的创作模块、分析模块、修复模块、审校模块。

5. `Resource / Tool 层`
   大纲、章纲、卷规划、章节、参考资料、图谱、搜索、目录、保存接口。

## 4. 主控 Agent 的职责边界

主控 Agent 不应直接成为“写小说的人”，而应成为“小说创作调度员”。

主控 Agent 的职责：

- 解析用户目标
- 判断需要哪些上下文
- 选择调用哪些 tools
- 选择调用哪个 skill
- 判断当前结果是否足够
- 决定是否重写、审稿、修复、保存
- 决定产物应该落到哪

主控 Agent 不应承担：

- 所有正文 prompt 的手工即兴生成
- 所有风格策略
- 所有质量判断细节

这些应该下沉到模块。

## 5. 推荐的小说 Agent 角色分工

### 5.1 主控 Agent

职责：

- 理解用户意图
- 产出执行计划
- 调用工具
- 调用 skills
- 编排子代理
- 汇总结果

### 5.2 分析子代理

职责：

- 分析用户需求属于哪类创作任务
- 判断需要什么材料
- 给主控 Agent 返回结构化建议

典型任务：

- 开篇优化分析
- 节奏问题诊断
- 情感线推进分析
- 伏笔回收分析

### 5.3 质量校验子代理

职责：

- 检查章节与大纲/章纲/设定的偏差
- 检查角色一致性
- 检查错别字、语病、机械感

### 5.4 不建议单独开放“自由写作子代理”

正文最好仍通过现有“封装好提示词的模块接口”输出，而不是让独立子代理直接裸写正文。

原因：

- 可控性更高
- 风格更稳定
- 更符合你现在的模块化思路

## 6. 小说工具池的正确分层

### 6.1 读取类工具

主控 Agent 应默认可用：

- `getNovelOutline`
- `getVolumeOutline`
- `getChapterOutline`
- `getRecentChapters`
- `getChapterSummary`
- `getVolumeCharacterProfiles`
- `getReferenceDocument`
- `searchWorkspaceNotes`
- `searchNovelKnowledge`

### 6.2 图谱 / 检索类工具

按需发现和启用：

- `searchEventsByCharacter`
- `searchEventsByCausality`
- `getOpenForeshadows`
- `getPlotlineStatus`
- `getConflictHistory`
- `getRelationshipState`

### 6.3 创作执行类工具

核心原则：尽量复用你现有封装过提示词的接口。

例如：

- `generateChapterDraft`
- `rewriteSelectedContent`
- `rewriteByGoal`
- `fixTyposAndGrammar`
- `reviewChapter`
- `removeAiTrace`
- `generateOutline`
- `generateCharacterProfile`

### 6.4 工作区管理类工具

这类工具是 Codex 风格页面必须补上的：

- `createWorkspaceFolder`
- `createWorkspaceDocument`
- `updateWorkspaceDocument`
- `createAgentNote`
- `savePlanArtifact`
- `saveReviewArtifact`

### 6.5 元工具

- `discoverSkills`
- `discoverModules`
- `estimateContextBudget`
- `summarizeSessionState`

## 7. Skills 在小说系统中的位置

skills 不是“可选装饰”，而是连接“用户需求”和“模块化处理链”的中间层。

建议分成两类：

### 7.1 用户可见 skills

用户输入需求时可以主动选择，例如：

- `开篇强化`
- `黄金三章`
- `升级流推进`
- `感情线升温`
- `高燃战斗`
- `悬念加压`
- `反派压迫感`
- `七猫风节奏`

### 7.2 系统内部 skills

用户不一定直接看到，但主控 Agent 可以自动调用，例如：

- `章节需求分析`
- `上下文补全`
- `章纲对齐检查`
- `角色一致性审查`
- `语病与错字修复`
- `机械感消解`
- `伏笔回收检查`

## 8. 推荐的执行循环

不要直接沿用简单 ReAct，而是升级成更适合创作的循环：

1. `Observe`
   读取用户需求、当前章节、已选 skill、当前工作区状态。

2. `Classify`
   判断这是：
   - 起草
   - 续写
   - 改写
   - 审稿
   - 修复
   - 规划
   - 资料整理

3. `Plan`
   产出一个简短执行计划。

4. `Acquire`
   决定读取哪些上下文。

5. `Execute`
   调用具体模块接口。

6. `Check`
   判断结果是否需要：
   - 再补上下文
   - 再次调用模块
   - 触发审稿
   - 触发修复

7. `Persist`
   决定是：
   - 替换正文
   - 生成草稿文档
   - 记录分析报告
   - 仅返回建议

### 8.1 为什么要加入显式 `Checkpoints`

建议在 `Execute` 与 `Persist` 之间加入检查点，不是每次自动到底：

- `NeedUserConfirmation`
- `AutoContinueAllowed`
- `HighRiskChange`
- `ContextInsufficient`

原因：

- 小说创作的“好坏”高度主观
- 替换正文属于高影响动作
- 自动继续适合低风险模块，不适合大规模重写

所以智能体要像资深协作者，而不是黑盒流水线。

## 9. 为什么这种结构适合你的系统

因为它同时满足三件事：

1. 复用现有 `agentic` 雏形
   已有 `ToolRegistry`、`AgentOrchestrator`、图谱工具，不会浪费。

2. 尊重你“质量沉入模块”的前提
   主控 Agent 不裸写，模块接口才承载 prompt 与流程。

3. 符合 Codex 风格的交互心智
   用户看到的是：
   - Agent 在分析
   - Agent 在操作
   - Agent 在调用能力
   - Agent 在把结果落盘

而不是一个“更花哨的生成按钮”。

## 10. 结论

最值得借鉴的设计，不是“做一个聊天框”，而是做一个：

- 有会话状态
- 有工具轨迹
- 有 skill 选择
- 有任务计划
- 有模块编排
- 有工作区产物

的小说创作 Agent 系统。

这套架构本质上是：

- `Codex 的调度方法`
- `小说系统的模块化创作能力`
- `你现有 writing-studio 的目录与编辑器`

三者的组合。
