# 系统日志与存储保留策略

本次改造按“普通日志停写，只保留错误诊断”的要求控制系统数据增长。清理范围固定在代码白名单中，不根据小说活跃时间清理用户内容。

## 保留的数据

小说、章节正文与摘要、大纲、设定、角色档案、文档、参考资料、对话、AI 任务输入输出、Agent 回复和产物、写作版本、故事记忆任务与归档、账本、支付订单和积分流水均不在自动删除范围。原有写作版本数量策略继续生效。

注册身份记录（user_auth_activity_logs 的 REGISTER）继续保留：注册限流和邀请防刷需要读取它。成功注册请求和成功注册验证码发送记录只保留约 24 小时至下一次清理，覆盖现有 1 小时限流窗口。它们是功能依赖，不能直接禁用。

## 停止写入

- 主服务和管理端关闭 Gin 每请求访问日志，Gorm 只输出错误。保留服务启动信息与错误输出。
- 成功模型调用不再逐条写入 ai_model_call_logs。失败调用继续记录，错误消息脱敏。
- 管理后台成功访问和操作不写 admin_operation_logs。
- 主服务成功安全请求不写 security_request_logs，注册请求除外；不保存 URL 查询参数。
- 成功登录不追加设备历史，成功注册身份仍保留。成功非注册验证码发送不写发送日志。
- 短篇与视频脚本不保存 ACTION、REVIEW、SUCCESS 等进度日志，失败继续保存；流程状态和实际审稿结果仍保存在业务表中。
- Agent 不保存普通 timeline/tool 轨迹；message、error 和失败事件继续保留。用户回复和产物不作为日志删除。
- SSE warning 仍发送给客户端，但不写入错误日志；真正的 SSE error 继续记录。
- 导入大纲不再将章节样例复制到 react_decision_log。

管理后台模型页面改为错误数量与最近失败，停止展示成功率。成功明细停写后，不能再用错误记录推算成功率。健康接口保留原响应字段以兼容旧调用方，新增 errorsOnly=true；totalRequests/total 仅代表查询到的错误记录数量，旧版后台需要随新版一起更新。

## 自动清理

主服务完成启动约 1 分钟后首次执行，之后每 6 小时执行一次。默认配置无需写入已有 .env：

```dotenv
STORAGE_CLEANUP_ENABLED=true
ERROR_LOG_RETENTION_DAYS=30
```

STORAGE_CLEANUP_ENABLED=false 关闭自动清理，不恢复普通日志写入。错误保留天数可取 1～3650，非法值回退到 30。由主服务统一清理共享数据库里的两端日志，管理端单独运行时不会启动清理器。

清理对象：

| 对象 | 规则 |
| --- | --- |
| application_error_logs | 错误保留 30 天；旧 WARNING 记录清理 |
| ai_model_call_logs | 清理旧成功明细，错误保留 30 天 |
| admin_operation_logs | 清理成功明细，错误保留 30 天 |
| security_request_logs | 清理成功明细，但保留近 24 小时注册请求；错误保留 30 天 |
| user_auth_activity_logs | 清理 LOGIN 成功登录历史，保留 REGISTER 注册身份 |
| email_verification_logs | 成功记录保留近 24 小时，错误保留 30 天 |
| verification_codes | 过期且创建均超过 24 小时才清理 |
| workflow_logs、video_script_logs | 清理已知普通进度类型，其他历史日志最多保留 30 天 |
| agent_run_events | 普通 timeline/tool 超过 24 小时清理；错误事件保留 30 天；message 回复不删除 |
| writing_version_history | 清理超过 3 天且已找不到对应章节的孤儿历史；另只清理章节的 `AUTO_SAVE` 历史：超过 3 天，或同一章节超过最近 50 个自动版本；现有章节、手动保存和 AI 替换版本不动 |
| chapters.generation_context、chapters.react_decision_log | 记录超过 7 天未更新时清空这些调试字段 |
| novel_outlines.react_decision_log、volume_chapter_outlines.react_decision_log、narrative_states.raw_evaluation | 同上，只清调试原文 |

更新调试字段时显式保留 updated_at，不改变用户文档的修改时间。不会清空 chapter_memory_jobs.source_content：该字段参与正文编辑判定，不是调试上下文。

每批最多 500 条，每条规则每轮最多 20 批，积压留待下一轮。整轮超时 2 分钟；连接上的 MySQL 命名锁避免多实例同时清理。不存在的旧表/字段自动跳过，失败会记录 storage/cleanup 错误。删除和字段更新分批提交，无全库大事务。

## 上线与验证

重新构建并部署主服务、管理端服务和管理端前端后生效，无需执行手工删除 SQL。首次自动清理会按上述白名单处理已有普通日志和旧调试快照。实际业务库未由本次开发测试清理。

MySQL 集成测试使用独立临时数据库，覆盖旧/新错误保留、成功日志删除、注册限流输入保留、过期验证码宽限、多批删除、多实例锁、重复执行、可选表缺失，以及正文/摘要/备注/修改时间、任务/版本/记忆/财务记录保护。

```powershell
cd backend-go
$env:STORY_MEMORY_INTEGRATION='1'
go test ./internal/... -count=1
go vet ./internal/...
go build -o <临时输出路径> main.go
```

DELETE/UPDATE 后 InnoDB 可复用空间，磁盘文件不保证立刻缩小。本次没有自动 OPTIMIZE TABLE，也没有修改实例级 binlog、备份或复制配置。用户正常创作内容继续增长是正常现象；本策略限制系统日志和调试快照的额外增长。

## 大纲字段的兼容策略

`novel_outlines.plot_structure` 现在是大纲正文的主要来源，`novels.outline` 只作为旧数据的读取兜底。生成过程和普通编辑不再把同一份长文本同时写入两张表，因此后续不会继续双份增长。现有旧字段暂不自动删除，等线上运行确认无误后，再做一次可回滚的重复数据回收。

`chapter_memory_jobs.source_content` 是记忆同步用的章节基线，用来判断正文是否只是小幅修改并复用已有记忆，不是普通日志；本轮不清空，避免触发重复提取或影响记忆判断。
