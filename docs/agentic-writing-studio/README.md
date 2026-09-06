# Agentic Writing Studio 规划文档

本目录用于规划 `/novels/:novelId/writing-studio` 的新一代智能体写作模式。

目标不是替换现有“点击生成”流程，而是在不破坏现有链路的前提下，新增一个类似 Codex 的 `Agent` 模式，让 AI 像操作员一样自己分析、检索、调用模块、校验、落盘。

文档清单：

1. [01-current-state-analysis.md](./01-current-state-analysis.md)
   现有前端、接口、后端 agentic 雏形的梳理，以及当前不足。

2. [02-codex-inspired-architecture.md](./02-codex-inspired-architecture.md)
   参考 `D:\code\claude-code` 的工具、skill、sub-agent、任务编排思路，转成适合小说创作的架构。

3. [03-ui-ux-plan.md](./03-ui-ux-plan.md)
   `writing-studio` 页面如何在不破坏现有“生成”模式的情况下新增 `Agent` 模式。

4. [04-modules-skills-and-tool-contracts.md](./04-modules-skills-and-tool-contracts.md)
   模块、skills、工具、上下文、产物、检索能力的契约设计。

5. [05-implementation-roadmap.md](./05-implementation-roadmap.md)
   建议的分阶段实施路线、风险控制与兼容策略。

6. [06-product-benchmark-insights.md](./06-product-benchmark-insights.md)
   参考 Codex、Claude Code、Cursor 的官方设计思路，提炼适合小说智能体的产品原则。

7. [07-agent-interaction-state-machine.md](./07-agent-interaction-state-machine.md)
   `Agent` 模式的页面信息架构、状态机、事件流、暂停恢复、用户接管和产物落盘规则。

8. [08-frontend-component-architecture.md](./08-frontend-component-architecture.md)
   前端组件拆分、状态归属、SSE 事件映射、与现有 `WritingStudioPage` 的融合方式。

9. [09-agent-execution-chain-examples.md](./09-agent-execution-chain-examples.md)
   典型小说创作任务下的执行链示例，说明主 Agent、skills、modules、检查点如何协同。

10. [10-agent-panel-wireframes.md](./10-agent-panel-wireframes.md)
    `AgentPanel` 的信息布局、区域职责、控件与交互细节，作为前端实现前的界面定稿。

11. [11-backend-session-and-event-protocol.md](./11-backend-session-and-event-protocol.md)
    后端 `agent session`、SSE 事件、DTO、命令与检查点协议设计。

12. [12-rules-skills-module-governance.md](./12-rules-skills-module-governance.md)
    rules / skills / modules / policies 的分层、治理、冲突处理和版本演进策略。

13. [13-workspace-data-model-and-persistence.md](./13-workspace-data-model-and-persistence.md)
    `Agent 工作台` 的目录结构、产物模型、命名规范、可恢复性和审计策略。

14. [14-skill-platform-design.md](./14-skill-platform-design.md)
    skill 平台的整体产品模型，涵盖系统 skill、后台配置 skill、用户 skill、自动生成和 Agent 调用。

15. [15-skill-admin-and-user-experience.md](./15-skill-admin-and-user-experience.md)
    后台技能管理、用户创建/启停/生成 skill 的交互方案，以及审核、分发、推荐与治理思路。

16. [16-master-specification.md](./16-master-specification.md)
    单一实施入口，总结所有核心目标、边界、能力、页面、会话、技能平台与工作区要求。

17. [17-acceptance-criteria-and-edge-cases.md](./17-acceptance-criteria-and-edge-cases.md)
    验收标准、异常场景、降级策略、冲突处理和高风险边界。

18. [18-user-journeys-and-task-matrix.md](./18-user-journeys-and-task-matrix.md)
    端到端用户旅程、任务类型矩阵、角色差异和 Agent 执行预期。

核心原则：

- 保留原有 `生成` 模式，新增 `Agent` 模式。
- 主 Agent 负责决策与调度，不直接承担全部写作质量。
- 写作质量尽量沉入“模块化接口”和“skills”中，而不是依赖主 Agent 即兴提示词。
- Agent 的能力必须建立在“可读、可查、可回放、可审计”的操作链路上。
- 左侧目录不仅给人用，也要给 Agent 用来创建草稿、计划、记录、审校报告。
- 页面设计必须以“任务面板”而不是“聊天框”为中心，突出计划、操作、产物和接管节点。
- 参考产品只能借鉴“机制”，不能照搬编码场景的 UI 表皮到小说创作场景。
