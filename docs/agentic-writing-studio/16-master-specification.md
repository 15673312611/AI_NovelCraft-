# Agentic Writing Studio 总规格

本文件作为整个 `Agentic Writing Studio` 设计的单一实施入口。

后续任何实现工作，在开始之前都应优先阅读本文件，再按索引跳转到细分文档。

## 1. 项目目标

将当前 `/novels/:novelId/writing-studio` 升级为双模式工作台：

- `生成`
- `Agent`

其中：

- `生成` 模式保持现有点击生成流程，不主动重构，不破坏当前链路。
- `Agent` 模式新增一个类似 Codex 的智能体工作台，让 AI 能自己分析需求、检索上下文、调用 skills 和 modules、做质量判断、决定是否继续、并将结果落盘到工作区。

## 2. 核心设计原则

这是整个系统必须始终遵守的顶层原则。

### 2.1 不破坏原生成链路

原有 `生成` 模式：

- 继续保留
- 继续可用
- 继续服务现有用户

新增 `Agent` 模式不能把原有流程搅乱。

### 2.2 主 Agent 不承担写作质量

主 Agent 的职责是：

- 理解需求
- 分类任务
- 选择 skills
- 选择 modules
- 组织执行链
- 判断是否需要检查点
- 判断如何落盘

主 Agent 不应成为“主要写作者”。

写作质量必须尽量沉入：

- modules
- skills
- rules

### 2.3 技能与模块优先于即兴 prompt

如果一个创作动作已经有对应 module 或 skill，就不应让主 Agent 裸写一套新 prompt 来代替。

### 2.4 高风险动作必须可见、可控、可中断

例如：

- 整章替换
- 跨章续写
- 批量工作区创建
- 自动重写后覆盖正文

都必须有明确 checkpoint 或可视化决策点。

### 2.5 Agent 必须留下工作痕迹

系统不能只输出一段文本。

必须保留：

- 计划
- 活动轨迹
- 调用过的能力摘要
- 产物
- 最终决策

## 3. 系统整体结构

建议从概念上分成七层。

1. `页面层`
   `WritingStudio` 双模式工作台

2. `会话层`
   Agent session / run / checkpoint / artifacts

3. `调度层`
   主 Agent 编排器

4. `规则层`
   user / novel / platform / task rules

5. `技能层`
   system / admin / user skills

6. `模块层`
   续写、重写、审稿、修复、规划、资料整理

7. `资源层`
   大纲、章纲、图谱、工作区、参考资料、搜索能力

## 4. 页面目标形态

页面仍然是三栏工作台：

- 左：目录与工作区
- 中：编辑器
- 右：助手区

右侧助手区新增模式切换：

- `生成`
- `Agent`

### 4.1 生成模式

保持现状：

- 输入要求
- 选模板
- 选参考资料
- 调用现有生成接口

### 4.2 Agent 模式

Agent 模式不是聊天框，而是任务面板。

必须包含：

- 顶部运行栏
- 当前计划
- 会话时间线
- 当前活动
- 产物区
- 输入与配置区

## 5. 左侧工作区目标形态

左侧目录除现有章节、文档外，应新增：

- `Agent 工作台`

它是 Agent 的产物空间，不是装饰。

建议包含：

- 计划记录
- 草稿版本
- 审稿报告
- 运行日志
- 上下文快照

## 6. Agent 的角色边界

### 6.1 主 Agent 做什么

- 分析用户请求
- 判断任务类型
- 选择或发现 skill
- 选择 module
- 读取必要上下文
- 决定后续动作
- 发起检查点
- 决定落盘方式

### 6.2 主 Agent 不做什么

- 不负责所有正文质量细节
- 不把所有 skill 逻辑重写一遍
- 不把长期规则塞成一次性 prompt
- 不黑盒覆盖正文

### 6.3 子代理做什么

仅用于高噪声专项任务，例如：

- 需求分析
- 问题诊断
- 一致性校验
- 审稿建议

正文生成本身优先交给 module。

## 7. 能力分层

### 7.1 Rules

长期或阶段性约束：

- User Rules
- Novel Rules
- Platform Rules
- Task Rules

### 7.2 Skills

场景化创作策略资产：

- 系统 skill
- 后台 skill
- 用户 skill

### 7.3 Modules

可执行能力：

- 章节续写
- 选段重写
- 审稿
- 错字修复
- AI 消痕
- 卷规划
- 资料整理

### 7.4 Policies

系统行为约束：

- 哪些动作可自动继续
- 哪些动作必须 checkpoint
- skill 与 module 是否可组合

## 8. skill 平台目标

skill 平台是整个系统的重要中台能力。

应支持：

- 官方内置 skill
- 后台发布 skill
- 用户自建 skill
- AI 自动生成 skill 草案
- skill 启用 / 停用 / 仅手动使用
- Agent 自动调用受控 skill

skill 不等于 prompt 模板。

skill 是：

- 面向场景的创作策略包

## 9. Agent 运行模型

一次 Agent 运行建议经过这些阶段：

1. `Preparing`
2. `Planning`
3. `AcquiringContext`
4. `Executing`
5. `Reviewing`
6. `AwaitingUser`
7. `Persisting`
8. `Completed / Failed / Cancelled`

不是每次都要走满，但状态模型必须支持它们。

## 10. 检查点模型

检查点不是异常，而是核心产品机制。

必须进入检查点的典型场景：

- 整章替换前
- 跨章续写前
- 结果存在多种方向时
- 上下文明显不足时
- 自动审稿后建议再优化，但风险升高时

用户在检查点可做：

- 继续
- 应用结果
- 保存草稿
- 接管编辑
- 停止

## 11. 产物模型

每次 Agent 运行可以生成多个 artifact。

建议至少支持：

- `plan_note`
- `chapter_candidate`
- `partial_rewrite_candidate`
- `review_report`
- `run_log`

产物既要有：

- 用户可读文档

也要有：

- 结构化元数据

## 12. 后台目标

后台不仅要管模板，也要管 skill。

后台技能管理模块应支持：

- 创建 skill
- 编辑 skill
- 启停 skill
- 归档 skill
- 默认分发
- 推荐分发
- 分类治理
- 调用统计

## 13. 用户目标体验

用户应能：

- 切换到 Agent 模式
- 给 Agent 一个明确创作任务
- 选择 skills
- 控制写入范围和风险
- 看到计划、过程、产物
- 在关键节点接管
- 保存自己的 skills
- 用 AI 自动生成自己的 skill 草案

## 14. 与现有系统的兼容策略

### 必须兼容

- 现有 WritingStudio 主流程
- 当前章节 / 文档编辑器
- 当前参考资料和关联文档能力
- 当前模板体系
- 当前后台模板管理能力

### 不应直接复用为同一状态

- `生成` 模式输出状态
- `Agent` 模式 session 状态

它们必须隔离。

## 15. 风险控制原则

### 15.1 风险分级

- 低风险：
  错字修复、轻微润色
- 中风险：
  局部重写、插入建议
- 高风险：
  整章重写、跨章续写、自动覆盖正文

### 15.2 默认策略

- 低风险可自动应用
- 中风险默认先出候选
- 高风险默认 checkpoint

## 16. 实施优先级

如果后面真正开始实现，优先顺序应是：

1. 双模式页面壳
2. AgentPanel 基础交互
3. Session 与事件流
4. Skills / Modules / Policies 基础能力
5. Agent 工作台落盘
6. 审稿与重写质量闭环
7. 高级推荐与治理

## 17. 文档索引

当需要细化某一块时，按下面跳转：

- 产品机制参考：
  [06-product-benchmark-insights.md](./06-product-benchmark-insights.md)
- 页面交互：
  [03-ui-ux-plan.md](./03-ui-ux-plan.md)
  [07-agent-interaction-state-machine.md](./07-agent-interaction-state-machine.md)
  [10-agent-panel-wireframes.md](./10-agent-panel-wireframes.md)
- 前端结构：
  [08-frontend-component-architecture.md](./08-frontend-component-architecture.md)
- 会话与事件：
  [11-backend-session-and-event-protocol.md](./11-backend-session-and-event-protocol.md)
- 能力层：
  [04-modules-skills-and-tool-contracts.md](./04-modules-skills-and-tool-contracts.md)
  [12-rules-skills-module-governance.md](./12-rules-skills-module-governance.md)
- skill 平台：
  [14-skill-platform-design.md](./14-skill-platform-design.md)
  [15-skill-admin-and-user-experience.md](./15-skill-admin-and-user-experience.md)
- 工作区与产物：
  [13-workspace-data-model-and-persistence.md](./13-workspace-data-model-and-persistence.md)
- 任务样例：
  [09-agent-execution-chain-examples.md](./09-agent-execution-chain-examples.md)

## 18. 结论

这个项目最终要做出来的，不是一个“更复杂的 AI 按钮”，而是一个：

- 有计划
- 有技能
- 有模块
- 有检查点
- 有产物
- 有后台治理
- 有用户自定义能力

的小说创作智能体工作台。
