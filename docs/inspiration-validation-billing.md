# 灵感与章纲格式校验及扣点

适用路径：灵感单章提取、章纲前灵感整合、分卷章节细纲生成和重新生成。

原逻辑在 AI 输出完成时立即结算，随后才解析 JSON 或检查灵感证据。输出格式错误、字段缺失、动作编号不合法时，调用已经扣点，也没有退点操作。

现在这些路径使用 `AIService.StreamMessagesWithValidation`：检查余额并冻结预估额度，接收完整输出，执行 JSON 和内容校验，只有通过才结算实际消耗。校验失败释放本次冻结额度，不扣每日免费点或套餐点，也不写消费记录。这比先扣再退避免了退回来源、重复退点等问题。主模型与备用模型均执行同样规则。

灵感提取和整合最多调用两次。仅输出校验错误触发一次纠正，失败尝试不收费；纠正成功只结算成功调用（含其实际输入输出）。服务商请求失败、扣费失败或取消请求不会触发格式纠正。章纲解析、章号完整性和灵感采用编号/动作/内容校验也在结算前完成。数据库提交失败或生成期间资料被修改属于后续保存错误，不在本次格式校验免扣范围；此前已经成功完成的故事记忆等独立调用保留消费。

提示词来源是后台 `inspiration_consolidate` 分类启用的官方默认模板，找不到才使用 `inspiration.consolidate.v1`。内置模板本身有合法 JSON 示例。旧运行时代码还会追加固定协议，其中把枚举写成 `keep|merge|discard` 和 `USED|ABANDONED`，该字符串虽符合 JSON 语法，但不是实际可用动作值，容易混淆。现改为分开说明字段、类型和单个允许值，并追加双引号、转义、数组及闭合规则。后台编辑的业务规则仍然保留，输出约束在运行时追加生效。提取和整合使用较低采样温度，遵守既有模型温度兼容规则。没有对所有第三方接口强加 `response_format` 参数。

纠正时只带原始输入和具体校验错误，不回灌整份被拒绝的输出。每次拒绝的输出和尝试编号保留在错误日志，方便区分语法、字段和内容问题。没有当次原始输出时，不能仅凭 `invalid character 't'` 断定模型具体生成了哪个字段。

代码更新后需重新构建并部署后端生效，不自动补退历史消费。

验证命令（模拟 HTTP 模型，临时本地 MySQL 数据库，不调用外部 AI）：

```powershell
$env:STORY_MEMORY_INTEGRATION='1'
go test ./internal/service ./internal/http/handlers -run 'TestValidatedStreamBillingPrimaryAndFallback|TestInspiration|TestConsolidation|TestOutlineInspiration' -count=1
```
