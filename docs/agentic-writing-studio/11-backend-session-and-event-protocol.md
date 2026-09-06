# 后端 Session 与事件协议设计

本文件定义 `Agent` 模式建议的后端接口、会话模型、SSE 事件和检查点协议。

目标是把当前 `/api/agentic/generate-chapters-stream` 从“单次章节生成流”升级成“通用创作 Agent 会话流”。

## 1. 为什么需要 Session 层

当前接口更像：

- 发起一次生成
- 收一段流式输出

但 `Agent` 模式需要：

- 有会话 ID
- 有任务状态
- 有结构化事件
- 有可恢复点
- 有检查点
- 有产物清单

所以必须引入 session 层。

## 2. 推荐接口族

### 2.1 创建会话

`POST /api/agent-sessions`

用途：

- 创建会话元信息
- 固定 scope / write strategy / skills / config

### 2.2 启动执行

`POST /api/agent-sessions/{sessionId}/runs`

用途：

- 基于当前会话发起一次执行
- 支持 SSE 或创建 run 再轮询

### 2.3 订阅事件

`GET /api/agent-sessions/{sessionId}/events`

用途：

- SSE 事件流

### 2.4 提交检查点决策

`POST /api/agent-sessions/{sessionId}/decisions`

用途：

- 用户在 checkpoint 上点击：
  - 继续
  - 应用
  - 保存草稿
  - 接管
  - 停止

### 2.5 查询会话详情

`GET /api/agent-sessions/{sessionId}`

### 2.6 取消执行

`POST /api/agent-sessions/{sessionId}/cancel`

### 2.7 获取产物

`GET /api/agent-sessions/{sessionId}/artifacts`

`GET /api/agent-sessions/{sessionId}/artifacts/{artifactId}`

## 3. 核心实体

### 3.1 AgentSession

建议字段：

```json
{
  "id": "as_001",
  "novelId": 385,
  "status": "idle",
  "currentRunId": null,
  "scope": {
    "type": "current_chapter",
    "chapterId": 1024
  },
  "writeStrategy": "draft_only",
  "selectedSkills": ["romance_tension"],
  "configSnapshot": {
    "maxSteps": 8,
    "autoReview": true,
    "autoContinueLowRisk": false
  },
  "createdAt": "2026-06-18T13:00:00Z",
  "updatedAt": "2026-06-18T13:00:00Z"
}
```

### 3.2 AgentRun

```json
{
  "id": "ar_001",
  "sessionId": "as_001",
  "status": "running",
  "taskType": "continue",
  "currentStep": "executing",
  "startedAt": "2026-06-18T13:01:00Z",
  "finishedAt": null
}
```

### 3.3 AgentArtifact

```json
{
  "id": "aa_001",
  "sessionId": "as_001",
  "runId": "ar_001",
  "type": "chapter_candidate",
  "title": "第38章候选稿 A",
  "status": "ready",
  "storageType": "workspace_document",
  "targetRef": {
    "documentId": 9981
  }
}
```

### 3.4 AgentCheckpoint

```json
{
  "id": "cp_001",
  "sessionId": "as_001",
  "runId": "ar_001",
  "reason": "high_risk_replace",
  "summary": "整章替换属于高风险动作",
  "recommendedAction": "save_draft",
  "availableActions": [
    "continue",
    "apply_result",
    "save_draft",
    "take_over",
    "stop"
  ],
  "status": "waiting"
}
```

## 4. 请求体设计

### 4.1 创建会话请求

```json
{
  "novelId": 385,
  "scope": {
    "type": "current_chapter",
    "chapterId": 1024
  },
  "writeStrategy": "draft_only",
  "selectedSkills": ["romance_tension"],
  "config": {
    "autoReview": true,
    "autoContinueLowRisk": false,
    "maxSteps": 8,
    "allowAutoApplyLowRiskFixes": true
  }
}
```

### 4.2 启动 run 请求

```json
{
  "userRequest": "按当前章纲续写第38章，强化男女主拉扯感",
  "selection": null,
  "overrideSkills": [],
  "referenceSelection": {
    "referenceFileIds": [1, 5],
    "documentIds": [3, 7]
  }
}
```

### 4.3 检查点决策请求

```json
{
  "checkpointId": "cp_001",
  "action": "save_draft"
}
```

## 5. SSE 事件设计

建议所有事件统一使用：

- `event`
- `runId`
- `timestamp`
- `payload`

### 5.1 会话级事件

- `session.created`
- `session.updated`

### 5.2 run 生命周期事件

- `run.started`
- `run.status_changed`
- `run.completed`
- `run.failed`
- `run.cancelled`

### 5.3 计划事件

- `plan.created`
- `plan.updated`

### 5.4 上下文事件

- `context.loading`
- `context.loaded`
- `context.insufficient`

### 5.5 工具与模块事件

- `tool.started`
- `tool.completed`
- `tool.failed`
- `skill.started`
- `skill.completed`
- `module.started`
- `module.completed`
- `module.failed`

### 5.6 产物事件

- `artifact.created`
- `artifact.updated`

### 5.7 检查点事件

- `checkpoint.required`
- `checkpoint.resolved`

## 6. 事件 payload 示例

### 6.1 `plan.created`

```json
{
  "event": "plan.created",
  "runId": "ar_001",
  "timestamp": "2026-06-18T13:01:02Z",
  "payload": {
    "taskType": "continue",
    "steps": [
      { "id": "s1", "label": "读取当前章纲", "status": "completed" },
      { "id": "s2", "label": "检索最近两章", "status": "in_progress" },
      { "id": "s3", "label": "执行章节续写模块", "status": "pending" }
    ]
  }
}
```

### 6.2 `module.completed`

```json
{
  "event": "module.completed",
  "runId": "ar_001",
  "timestamp": "2026-06-18T13:01:18Z",
  "payload": {
    "moduleKey": "chapter_continue",
    "summary": "已生成候选正文 3260 字",
    "resultRef": {
      "artifactId": "aa_001"
    }
  }
}
```

### 6.3 `checkpoint.required`

```json
{
  "event": "checkpoint.required",
  "runId": "ar_001",
  "timestamp": "2026-06-18T13:01:20Z",
  "payload": {
    "checkpointId": "cp_001",
    "reason": "high_risk_replace",
    "summary": "当前结果建议先保存草稿，不建议直接覆盖正文",
    "recommendedAction": "save_draft",
    "availableActions": ["continue", "apply_result", "save_draft", "take_over", "stop"]
  }
}
```

## 7. 与现有接口的兼容策略

第一阶段不必立刻废弃：

- `/api/agentic/generate-chapters-stream`

建议做法：

1. 保留老接口给 `生成` 模式
2. 新建 session 协议给 `Agent` 模式
3. 底层可逐步复用 `AgenticChapterWriter`、`ToolRegistry`、`AgentOrchestrator`

## 8. Orchestrator 与 Session 的职责边界

### Session 层负责

- 生命周期
- 事件发射
- 持久化
- 检查点等待
- 决策恢复

### Orchestrator 层负责

- 计划
- 工具选择
- skill 选择
- module 调度
- 结果判断

不要让 `AgentOrchestrator` 同时承担全部 session 状态管理。

## 9. 检查点恢复机制

当 run 停在 checkpoint 时：

- run 状态变为 `awaiting_user`
- session 保存 checkpoint 快照
- 前端提交 decision 后，run 继续

后端必须保留：

- 当前 plan
- 已加载上下文摘要
- 已产生产物引用
- 下一步待执行动作

## 10. 错误模型

建议错误分层：

- `context_error`
- `tool_error`
- `module_error`
- `policy_error`
- `checkpoint_timeout`
- `user_cancelled`

前端可以根据错误类型决定文案和恢复建议。

## 11. 第一版最小协议

如果要做 MVP，可以先只支持这些事件：

- `run.started`
- `plan.created`
- `tool.started`
- `tool.completed`
- `module.started`
- `module.completed`
- `artifact.created`
- `checkpoint.required`
- `run.completed`
- `run.failed`

## 12. 结论

`Agent` 模式后端的关键，不是“把更多文本流给前端”，而是建立：

- 可持续的 session
- 可消费的结构化事件
- 可恢复的检查点
- 可引用的产物

这四件事一旦做对，前端体验才会真正像一个智能体工作台。
