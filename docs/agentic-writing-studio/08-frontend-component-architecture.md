# 前端组件与状态架构

本文件专门面向后续前端实现，目标是把当前超大的 `WritingStudioPage.tsx` 拆成可控结构，同时保证不破坏现有“生成”模式。

## 1. 当前问题

`WritingStudioPage.tsx` 当前同时承担了：

- 页面壳
- 左侧目录
- 中间编辑器
- 右侧工具面板
- 历史弹窗
- 章纲弹窗
- 卷规划弹窗
- 审稿抽屉
- AI 消痕抽屉
- 图谱弹窗

如果直接把 `Agent` 模式继续塞进同文件，复杂度会失控。

## 2. 推荐组件树

建议按下面结构拆分。

### 2.1 页面壳层

- `WritingStudioPage`
- `WritingStudioLayout`

职责：

- 路由参数
- 顶层数据加载
- 左中右布局
- 模式切换

### 2.2 左侧目录层

- `WritingWorkspaceSidebar`
- `WorkspaceFileTree`
- `WorkspaceTransferActions`

职责：

- 目录展示
- 章节/文档/文件夹操作
- `Agent 工作台` 展示

### 2.3 中央编辑层

- `WritingEditorShell`
- `EditorPanel`
- `EditorActionBar`

职责：

- 正文编辑
- 标题修改
- 选段操作
- 与 Agent 结果应用对接

### 2.4 右侧助手层

- `AssistantPanelHost`
- `GenerationPanel`
- `AgentPanel`

职责：

- `生成 / Agent` 模式切换
- 根据模式挂载不同面板

### 2.5 Agent 子组件

- `AgentRunHeader`
- `AgentMessageTimeline`
- `AgentPlanCard`
- `AgentActivityPanel`
- `AgentArtifactsPanel`
- `AgentCheckpointCard`
- `AgentComposer`

## 3. 状态归属建议

### 3.1 继续保留在 `WritingStudioPage` 的状态

这部分是页面公共真相源：

- `novelId`
- `selectedChapter`
- `selectedDocument`
- `editingType`
- `folders`
- `chapters`
- `documents`
- `referenceFiles`
- `outlineContextMode`
- `currentVolume`

### 3.2 应抽到 `GenerationPanel` 的状态

- `aiInput`
- `aiOutput`
- `generationPhases`
- `hasContentStarted`
- `selectedModel`
- `temperature`
- `writingStyleId`
- `selectedReferenceIds`
- `selectedLinkedIds`

### 3.3 应抽到 `AgentSessionStore` 的状态

- `sessionId`
- `status`
- `messages`
- `plan`
- `activities`
- `artifacts`
- `checkpoint`
- `runConfig`
- `selectedSkills`
- `autoDiscoveredSkills`
- `currentAction`
- `error`

## 4. 推荐的 store 结构

建议为 Agent 独立一个 store，不要混进现有生成态。

可以是：

- React Context + reducer
- Zustand
- Redux slice

从仓库当前规模看，建议优先：

- `AgentSessionContext`
- 或单独一个轻量 Zustand store

## 5. AgentPanel 的数据输入

`AgentPanel` 不应该自己直接查所有业务数据，而应接收明确 props：

- 当前章节信息
- 当前文档信息
- 当前选区
- 当前卷信息
- 左侧目录摘要
- 参考资料摘要
- 应用结果回调

这样它不会反向把整个页面重新耦合起来。

## 6. Editor 与 Agent 的接口边界

建议只开放少量明确动作给 Agent：

- `applyReplaceContent(content)`
- `applyInsertAfterSelection(content)`
- `applyPartialRewrite(range, content)`
- `openArtifactPreview(artifactId)`

不要让 Agent 直接拿编辑器内部 ref 做隐式改动。

## 7. Agent Session API 映射

建议前端围绕统一 session 模型消费后端，而不是散接 SSE。

### 7.1 建议的前端实体

```ts
type AgentSession = {
  id: string
  status: 'idle' | 'planning' | 'executing' | 'awaiting_user' | 'completed' | 'failed' | 'cancelled'
  taskType: string | null
  scope: AgentScope
  runConfig: AgentRunConfig
  plan: AgentPlan | null
  messages: AgentMessage[]
  activities: AgentActivity[]
  artifacts: AgentArtifact[]
  checkpoint: AgentCheckpoint | null
  currentAction: AgentAction | null
  error: AgentError | null
}
```

### 7.2 建议的 SSE 事件映射

后端事件不要只传 `phase/message/complete`，建议标准化：

- `session.created`
- `plan.updated`
- `context.loaded`
- `tool.started`
- `tool.completed`
- `skill.started`
- `skill.completed`
- `module.started`
- `module.completed`
- `artifact.created`
- `checkpoint.required`
- `run.completed`
- `run.failed`

## 8. 运行配置面板

Agent 模式建议有独立配置，不复用生成模式配置 UI。

建议配置项：

- `selectedSkills`
- `scope`
- `writeStrategy`
- `autoReview`
- `autoContinueLowRisk`
- `maxSteps`
- `allowAutoApplyLowRiskFixes`

## 9. 与当前抽屉/弹窗体系的关系

现有页面已有很多 Drawer/Modal。

建议：

- `Agent` 面板内优先内嵌展示计划、活动、产物
- 不要再给 Agent 新增大量独立 Drawer
- 高复杂内容才打开弹窗，例如：
  - 产物全文预览
  - 审稿报告详情
  - 检查点候选内容对比

## 10. 窄屏组件行为

窄屏时：

- `AssistantPanelHost` 继续进入现有 Drawer
- `AgentPanel` 内部使用顶部 tabs：
  - `会话`
  - `计划`
  - `活动`
  - `产物`

不要在移动端保留三列信息同时可见。

## 11. 推荐的拆分顺序

1. 先抽 `AssistantPanelHost`
2. 再把现有 `ToolPanel` 包成 `GenerationPanel`
3. 新建 `AgentPanel` 壳
4. 引入 `AgentSessionStore`
5. 最后再做 session 事件流接入

## 12. 第一版前端交付标准

第一版完成后，应满足：

1. `WritingStudioPage` 顶层不再直接持有 Agent 细粒度运行状态
2. `AgentPanel` 可以单独渲染一个 session
3. 编辑器接收 Agent 结果的路径清晰且有限
4. 生成模式和 Agent 模式互不污染

## 13. 结论

前端真正要做的不是“加一个按钮”，而是：

- 把右侧助手区域抽象成宿主
- 把 Agent 状态单独建模
- 把编辑器和 Agent 之间的接口边界收窄

这样后续不管你扩 skill、扩子代理还是扩产物，都不会重新把页面缠死。
