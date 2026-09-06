# Agent 模式交互状态机

本文件定义 `writing-studio` 中 `Agent` 模式的页面信息架构、状态机、事件流和接管规则。

目标是让后续前端实现可以按状态和事件来搭，而不是靠临时布尔值堆界面。

## 1. 信息架构

`Agent` 面板建议固定为四个层级。

### 1.1 顶部运行栏

展示全局运行态：

- 当前状态
- 当前任务标题
- 当前目标章节/范围
- 当前 skill
- 停止
- 继续
- 接管

### 1.2 主会话流

展示按时间排序的结构化消息卡片：

- 用户请求
- Agent 计划
- 工具调用
- skill 调用
- module 执行
- 检查点
- 结果

### 1.3 侧边摘要区

可以放在面板内部上半区或折叠区，显示：

- 当前计划
- 当前动作
- 最近动作
- 关键上下文来源

### 1.4 底部输入与控制区

包含：

- 任务输入框
- skill 选择器
- 作用范围选择
- 写入策略选择
- 发送按钮

## 2. 核心状态枚举

建议前端 `AgentSession` 至少具备以下状态。

### 2.1 会话生命周期

- `idle`
- `preparing`
- `planning`
- `acquiring_context`
- `executing`
- `reviewing`
- `awaiting_user`
- `persisting`
- `completed`
- `failed`
- `cancelled`

### 2.2 动作风险级别

- `low`
- `medium`
- `high`

### 2.3 用户接管模式

- `agent_full_control`
- `agent_suggest_only`
- `user_takeover`

## 3. 主状态机

建议主状态机流转如下。

### 3.1 Idle -> Preparing

触发条件：

- 用户提交任务

动作：

- 创建 session
- 记录初始请求
- 记录当前工作范围
- 锁定运行配置快照

### 3.2 Preparing -> Planning

动作：

- 判断任务类型
- 读取最小上下文
- 生成执行计划

输出：

- `plan`
- `taskType`
- `candidateSkills`

### 3.3 Planning -> AcquiringContext

动作：

- 根据计划读取：
  - 章纲
  - 最近章节
  - 人设
  - 参考文档
  - 工作区资料

### 3.4 AcquiringContext -> Executing

动作：

- 选择 module
- 选择 skill
- 调用执行链路

### 3.5 Executing -> Reviewing

触发条件：

- 主模块返回内容候选

动作：

- 触发审稿模块或诊断模块
- 得到质量标签与建议

### 3.6 Reviewing -> AwaitingUser

触发条件：

- 高风险动作
- 质量不达标但需要用户判断
- 结果存在多个候选方案

### 3.7 Reviewing -> Persisting

触发条件：

- 低风险可自动保存
- 用户已授权自动应用
- 当前策略是生成草稿并落盘

### 3.8 Persisting -> Completed

动作：

- 写入正文或草稿
- 写入报告/计划/日志
- 产出最终摘要

### 3.9 任意状态 -> Cancelled

触发条件：

- 用户点击停止

动作：

- 终止后续自动链路
- 保留已产生的中间产物

### 3.10 任意状态 -> Failed

触发条件：

- 工具失败且不可恢复
- 上下文严重不足
- 模块执行连续失败

动作：

- 输出失败原因
- 给出下一步建议

## 4. 检查点状态设计

`awaiting_user` 不是异常状态，而是产品设计核心。

### 4.1 应进入检查点的场景

- 整章重写前
- 覆盖当前正文前
- 批量续写多章前
- 发现章纲冲突但无法自动决定时
- 审稿给出多个优化方向时

### 4.2 检查点按钮

建议只保留四个高价值动作：

- `继续执行`
- `应用结果`
- `保存草稿`
- `接管编辑`

可附带：

- `停止本轮`

### 4.3 检查点文案结构

建议统一显示：

- 当前判断
- 触发原因
- 候选结果
- 推荐动作
- 风险提示

## 5. 会话消息类型

前端不要把所有内容都当字符串，应建结构化消息类型。

建议类型：

- `user_request`
- `agent_plan`
- `context_loaded`
- `tool_called`
- `skill_called`
- `module_started`
- `module_finished`
- `review_summary`
- `checkpoint`
- `artifact_created`
- `final_summary`
- `warning`
- `error`

## 6. 产物状态机

一个 Agent 运行可能生成多个产物。

建议产物状态：

- `drafting`
- `ready`
- `applied`
- `saved`
- `discarded`

建议产物类型：

- `chapter_candidate`
- `partial_rewrite_candidate`
- `plan_note`
- `review_report`
- `run_log`
- `context_snapshot`

## 7. 模式切换规则

### 7.1 从 `生成` 切到 `Agent`

建议：

- 保留当前章节、目录、正文上下文
- 不继承 `生成` 模式的输出缓冲
- 可继承用户已选参考资料和模板

### 7.2 从 `Agent` 切回 `生成`

如果 Agent 正在运行：

- 先询问是否后台继续或停止

如果 Agent 已完成：

- 保留 session 记录
- 不强制清空

## 8. 与编辑器的协作

中间编辑器是最终内容主场，Agent 只能通过明确动作影响它。

### 8.1 编辑器可接受的 Agent 动作

- `replace_current_content`
- `insert_after_selection`
- `open_draft_preview`
- `apply_low_risk_fix`

### 8.2 编辑器不应接受的隐式动作

- 静默覆盖整章
- 未提示地批量改多个文档
- 用户输入中途被后台刷新覆盖

## 9. 暂停、恢复、后台继续

### 9.1 暂停

用途：

- 用户想先看结果
- 用户要临时去编辑正文

暂停后保留：

- 当前计划
- 当前上下文快照
- 已产生产物
- 下一步待执行动作

### 9.2 恢复

恢复时应显示：

- 上次停在什么步骤
- 为什么停下
- 是否需要重新拉上下文

### 9.3 后台继续

第一版建议慎用。

适合后台继续的只有：

- 长时间检索
- 审稿
- 低风险生成草稿

不适合后台继续的：

- 高风险正文覆盖
- 需要频繁用户确认的链路

## 10. 错误与降级交互

### 10.1 工具失败

展示：

- 哪个工具失败
- 是读取失败还是执行失败
- Agent 是否会自动降级

### 10.2 skill 不可用

展示：

- skill 名称
- 为什么不可用
- 替代方案是什么

### 10.3 上下文不足

不要只报错，应给出下一步操作：

- 去生成章纲
- 去补角色档案
- 去选择参考资料
- 继续在低上下文模式下运行

## 11. 推荐的前端状态结构

建议单独建立 `AgentSessionState`，不要混进现有 `ToolPanel` 状态。

建议字段：

- `sessionId`
- `mode`
- `status`
- `taskType`
- `runStatus`
- `messages`
- `plan`
- `currentAction`
- `recentActions`
- `selectedSkills`
- `autoDiscoveredSkills`
- `artifacts`
- `checkpoint`
- `error`
- `configSnapshot`

## 12. 第一版必须做到的交互品质

如果只追求最小上线，至少保证：

1. 用户永远知道 Agent 当前在做什么
2. 用户永远知道下一步会做什么
3. 高风险动作前一定会停住
4. 结果不会悄悄覆盖正文
5. 运行记录和产物都可回看

## 13. 结论

`Agent` 模式的本质不是一个更强的输入框，而是一套：

- 有状态
- 有计划
- 有检查点
- 有产物
- 可暂停恢复
- 可用户接管

的创作执行界面。

只有按状态机设计，后续实现才不会在 `WritingStudioPage` 里继续堆布尔值失控。
