# 现状分析

## 1. 目标背景

你要的不是“把右侧输入框换个皮肤”，而是把当前写作台升级成“双模式”：

- `生成`：保留现有点击生成链路，不动主流程。
- `Agent`：新增 Codex 风格的智能体工作模式，让 AI 能自己分析需求、检索上下文、调用已有模块、决定是否重写/审稿/修复/保存，并把操作结果落到目录中。

这意味着设计重点不是单一 prompt，而是：

- 页面模式切换
- 工具调用协议
- skills 组织
- 上下文检索策略
- 操作产物沉淀
- 与原内置写作流程兼容

## 2. 当前前端结构

### 2.1 路由入口

前端路由已经存在：

- `/novels/:novelId/writing-studio` -> `frontend/src/pages/WritingStudioPage.tsx`
- `/novels/:novelId/volumes/:volumeId/writing` -> `frontend/src/pages/VolumeWritingStudio.tsx`

其中你的目标页是 `WritingStudioPage.tsx`。

### 2.2 `WritingStudioPage` 的实际形态

`WritingStudioPage.tsx` 是一个超大页组件，约 6500 行，属于“大一统页面”：

- 左侧：目录/文件树/章节树
- 中间：正文编辑器
- 右侧：AI 工具面板 `ToolPanel`
- 额外：章纲、卷规划、历史、审稿、消痕、图谱等多个 Drawer/Modal

它不是一个松散组合页，而是大量状态集中在一个组件中管理。因此：

- 直接新建整套页面成本高
- 直接重构整页风险高
- 最稳妥方案是：在现有右侧工具位上做“模式切换”

### 2.3 当前右侧生成链路

`executeAIRequest()` 当前会：

1. 收集 `aiInput`
2. 收集选中的参考文件与关联文档内容
3. 组装请求：
   - `novelId`
   - `startChapter`
   - `count`
   - `userAdjustment`
   - `promptTemplateId`
   - `outlineContextMode`
   - `referenceContents`
   - 模型与温度配置
4. 调用：
   - `POST /api/agentic/generate-chapters-stream`
5. 通过 SSE 接收：
   - `phase`
   - `outline`
   - `warning`
   - `message`
   - `complete`
   - `error`

这说明一件重要的事：

- 前端虽然还是“生成式 UI”
- 但底层已经不是最原始的单次 AI 文本接口
- 已经接上了一个独立的 `agentic` 流式生成端点

## 3. 当前右侧 `ToolPanel` 能力

`frontend/src/components/writing/ToolPanel.tsx` 当前的定位仍是“生成助手面板”，主要能力有：

- 写作风格模板选择
- 关联文档选择
- AI 输入与发送
- AI 输出查看、复制、替换正文
- 模型选择
- 温度调节
- 大纲上下文模式切换
- 历史与图谱入口

当前缺失的不是“按钮不够”，而是缺少下面这些 Agent 能力：

- 会话级任务状态
- 工具调用时间线
- 子任务/子代理执行轨迹
- 技能选择与自动匹配
- 可回放的思考与动作日志
- 可保存的 Agent 产物

## 4. 当前左侧目录能力

`frontend/src/components/writing/FileTree.tsx` 的现状比表面上强很多，它已经支持：

- 文件夹创建/删除/重命名
- 文档创建/删除/重命名
- 章节创建/删除/重命名
- 搜索
- 分析模式
- 右键菜单

这非常关键，因为你想要的“像真人一样操作目录”，左侧本身已经具备基础承载能力。

当前缺的不是目录控件，而是：

- 为 Agent 预留系统工作区
- 明确哪些目录是 Agent 可写产物
- 定义 Agent 创建记录、草稿、审校报告、计划文件的规范

## 5. 当前后端 agentic 基础

仓库里已经有 `backend/src/main/java/com/novel/agentic/`，不是空壳，已经包含：

- `AgenticWritingController`
- `AgenticChapterWriter`
- `AgentOrchestrator`
- `ToolRegistry`
- 一批读工具
- 图谱服务接口与实现
- 上下文优化器
- 结构化消息构建

### 5.1 现有接口特征

`AgenticWritingController` 已经明确写了：

- 这是独立测试接口
- 不影响现有写作流程

这正好适合继续扩展成新模式的后端，而不必强行污染旧接口。

### 5.2 现有 orchestrator 特征

`AgentOrchestrator` 已经具备 ReAct 雏形：

- THOUGHT
- ACTION
- OBSERVATION
- 反思
- 必查工具
- 图谱预取

但它仍然偏“章节生成前的上下文收集器”，还不是完整的通用写作 Agent。

### 5.3 现有 tool registry 特征

`ToolRegistry` 已经是工具中心化入口：

- 工具注册
- 工具定义暴露
- 按名称执行工具

这非常适合扩展成“小说创作工具总线”。

## 6. 当前系统最接近需求的地方

离你想要的系统最近的，不是前端，而是后端 `agentic` 目录。

它已经有这些正确方向：

- 独立 agentic 接口
- 工具注册表
- 上下文结构化
- 图谱服务
- 按步骤生成而不是直接拼 prompt

所以新设计应该是：

- 前端借 `Codex` 风格重做“右侧交互”
- 后端继续扩展现有 `agentic`，而不是再造一套平行 AI 系统

## 7. 现有系统与目标之间的主要差距

### 7.1 产品形态差距

当前：

- 还是“用户输入一句话 -> AI 生成文本”

目标：

- “用户提出创作目标 -> Agent 自行拆解、检索、调用、审校、修复、保存”

### 7.2 调度职责差距

当前：

- 单个生成接口承担大部分创作流程

目标：

- 主 Agent 只负责判断下一步做什么
- 具体写作质量交给模块化接口和 skills

### 7.3 能力分层差距

当前：

- PromptTemplate 主要是“生成风格模板”

目标：

- 需要区分：
  - 主控 Agent 提示
  - 模块接口内置提示
  - 可选 skills
  - 审核/修复类后处理模块

### 7.4 上下文获取差距

当前：

- 参考文件和关联文档依赖用户显式选择

目标：

- Agent 自己决定什么时候看：
  - 大纲
  - 章纲
  - 卷规划
  - 角色档案
  - 最近章节
  - 历史事件
  - 伏笔
  - 图谱关系
  - 用户笔记

### 7.5 可观察性差距

当前：

- 用户只能看到阶段文本和最终输出

目标：

- 用户能看到：
  - 当前计划
  - 正在调用什么模块
  - 为什么调用
  - 产生了哪些产物
  - 是否自动触发了重写/审校/修复

## 8. 当前设计约束

后续方案必须遵守这些现实约束：

1. 不能大幅破坏 `WritingStudioPage` 现有流程。
2. 不能让 Agent 模式与原生成模式在交互上混成一锅。
3. 不能把写作质量寄托在主 Agent 的自由发挥上。
4. 需要复用原有接口和已有模块能力，尤其是那些已经封装了提示词的接口。
5. 需要把“目录可操作能力”纳入 Agent 工作流，而不是只做聊天框。

## 9. 结论

当前系统并不适合“直接把右侧聊天框改成智能体”，但非常适合做“兼容旧流程的新 Agent 模式”。

最合理的方向是：

- 页面层：右侧新增 `生成 / Agent` 切换
- 后端层：继续扩展现有 `agentic` 架构
- 能力层：把创作质量沉入模块和 skills
- 数据层：让左侧目录成为 Agent 的工作区与产物区

这套方向与仓库现状是顺着走的，不是逆着走的。
