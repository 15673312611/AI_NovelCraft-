# 本地数据库表与存储盘点（2026-11-02）

范围：本机 MySQL `ai_novel`，结合当前 Go 主服务、Go 管理端和前端代码；不代表线上各表体积。数据库操作仅查询，没有删除、修改、重建表或执行清理。旧库结构、测试和迁移脚本里的表名不能单独证明当前功能在使用。

## 结论

库中有 97 张业务表，其中实际 COUNT(*) 为零的有 32 张。空表不等于废弃：支付、邀请、验证码、通知等功能尚未产生记录也必须保留。表多本身不是容量增长的主要原因。

本地 InnoDB 表文件合计约 228.92 MiB；information_schema 的表数据加索引统计约 84.69 MiB，其中索引约 4.88 MiB；TEXT/JSON 字段的实际字节和约 29.37 MiB。三者口径不同：文件还包含已分配空间，表统计含页和行等开销，文本字节和不含所有字段。不能把差额全部视为可立即释放的垃圾，也不能把两百多 MiB 全归因于小说正文。没有两个月前逐表快照，无法精确追溯这两个月的增长。

## 疑似旧功能表：不值得优先删

- `ai_adjectives`、`ai_adjectives_raw`：当前 Go 两端未查到直接引用，均为空。
- `ollama_config`：1 条配置，当前 Go 两端未查到直接引用，可能是旧独立配置方案。
- `qimao_categories`、`qimao_scraper_config`、`qimao_scraper_tasks`：6/7/10 条；当前 Go 只保留七猫小说展示，旧文档描述的是 Spring 抓取任务。需确认线上是否还有外部抓取程序。
- `user_oauth_bindings`：为空，当前 Go 两端未查到直接引用；不能因此推断第三方登录功能已废弃。

上述 7 张候选表，数据加索引统计合计约 0.36 MiB，对应表文件约 1.02 MiB。删掉主要是减少表名，几乎解决不了容量增长。

`chapter_analysis`、`rolling_outlines`、`volume_anchors`、`graph_summary_signal` 等只在当前删除小说的兼容清理清单中出现，且本地为空，是另一组低收益候选。`novel_template_progress` 有 2 条旧记录，不因低引用直接删除。

`ai_conversation`、`reference_file` 是旧单数表；当前相关接口分别使用 `ai_conversations`、`reference_files`，本地旧表为空。此处存在新旧命名兼容问题，不能为删表顺手改掉接口或处理用户资料。

## 旧图谱表：已经换方案，但尚不能整组删除

`graph_*` 共 19 张，数据加索引统计约 1.02 MiB。代码明确标注旧图谱方案已弃用，当前续写主要用章节叙事账本。但旧接口仍读写这些表，启动时的迁移也会读取部分旧图谱为老小说建立续写起点。必须先检查迁移结果和兼容入口，不能只看到 Deprecated 就 DROP。

## 更有收益的方向（按功能说明）

### 1. 章节历史版本：最大且已有规则

`writing_version_history.content` 约 8.20 MiB，其中自动版本约 6.35 MiB，手动版本约 1.85 MiB。本地现有约 961 条（文本约 6.89 MiB）符合当前超过 3 天的自动版本或已删除章节历史规则，尚未由这次审计执行清理；最终量会随时间和用户操作变化。

已实现的清理针对历史版本，不能动 `chapters.content`。用户现有小说和章节保留；手动版本不会仅因时间超过 3 天被清理，已删除章节的孤儿历史按现有规则另算。

### 2. 删除小说后，关联资料要一起正确收尾

本地发现：324 条章纲对应的小说已经不存在，相关文本约 0.23 MiB；另有 31 条章节摘要和 57 条 AI 任务指向不存在的小说。AI 任务可能仍能从任务页打开，不能直接按孤儿日志删除。

当前主服务和管理端的“删除整本小说”清理清单没有覆盖 `chapter_memory_jobs`、`story_memory_archives`、`chapter_narrative_states`、`novel_character_archives`、`novel_foundations`、`novel_cover_assets`、`novel_cover_history`、`agent_run_artifacts` 等新加业务表；这些本地表也没有指向 novels 的级联外键。这是后续越删越留残余的风险。更值得先补齐删除流程、并发锁和回归测试，而不是自动清空还在使用的小说资料。

注意：`short_novel_chapters.novel_id` 指向 `short_novels`，七猫数据的 novel_id 是外部小说编号。不能统一按 novels 不存在就当孤儿清理。

### 3. 大纲重复存储：目前是过渡改造，还没彻底单副本

正式大纲 `novel_outlines.plot_structure` 约 2.13 MiB，旧 `novels.outline` 约 1.97 MiB；96 本小说的旧字段与至少一份新表大纲逐字节相同，约 1.76 MiB 可作为进一步去重候选。

当前改动减少普通编辑和流式生成时的旧字段写入，并增加新表读取与旧字段兜底。但确认大纲、导入大纲仍有兼容双写，因此不能说最终存储已经只剩一份。下一步需补齐全部读取入口和失败回滚，再仅对当前正式大纲完全相同的旧副本做可恢复回收。未相同的两份可能是不同版本，不能当重复删。

### 4. 旧记忆归档：有增长趋势，但不是可以直接删的日志

46 个章节累计有 95 份 `story_memory_archives`，`state_json` 合计约 1.23 MiB；某一章最多 26 份。49 份归档不对应当前 job 的 source_hash，文本约 0.59 MiB；这只能说明当前版本未选中，不能证明永远无用。

正文反复修改同步时，旧哈希的归档会保留，供回退或恢复记忆。应先明确恢复依赖，再设计“当前有效版本永远保留，额外旧版本按期限/数量保留”；不能套用普通日志规则。累积账本也不适合盲目裁剪角色、事实和伏笔。

`chapter_memory_jobs.source_content` 约 0.77 MiB，其中 100 条与当前章节相同，但该基线参与小幅编辑的记忆复用判断，不能仅因为内容相同就清空。

### 5. 数据库文件空间回收：和删内容分开

例如章节表文件约 36 MiB，数据加索引统计约 27.61 MiB，而正文内容约 4.70 MiB；历史版本表文件约 21 MiB，数据加索引统计约 12.70 MiB。清理后 InnoDB 一般先内部复用空间，不保证文件立刻缩小。

如果目标是让云控制台/磁盘占用明显下降，要先确认控制台按文件、表统计还是备份计量；然后评估清理后的目标表是否值得重建。`OPTIMIZE TABLE`/重建可能占临时磁盘并影响并发，不能在用户无感的定时清理里自动执行。本次没有执行。

## 不建议优先做

- 不为减少表数合并所有业务表；可能让内容和任务更难安全管理。
- 不把 TEXT/LONGTEXT 改短来求节省；声明上限不是每行预占空间，改短存在截断风险。
- 不自动删小说正文、大纲、角色档案、短篇/视频脚本、任务产物、账本和积分订单。
- 角色档案 `description`/`profile_json` 还有约 0.19 MiB 重复，但旧新入口都在读，收益小于兼容改造成本。
- 不直接执行仓库里的旧 `cleanup_unused_objects.sql`。它是旧清理候选脚本，必须针对当前部署和数据重审。

## 全表只读清单

“代码文件数”仅表示表名在当前 Go 业务文件中出现的数量（不含测试），包含删除、迁移和兼容代码，并非访问频率，也不是是否可删的判断依据。大小是本地当时的 information_schema 数据加索引统计，单位 MiB。

| 表 | 实际行数 | 数据+索引 MiB | Go 引用文件数 |
| --- | ---: | ---: | ---: |
| `chapters` | 672 | 27.609 | 38 |
| `writing_version_history` | 1141 | 12.703 | 5 |
| `novel_outlines` | 122 | 5.578 | 20 |
| `ai_tasks` | 243 | 5.125 | 9 |
| `novel_volumes` | 490 | 4.594 | 16 |
| `novels` | 115 | 3.609 | 34 |
| `volume_chapter_outlines` | 1894 | 2.984 | 15 |
| `prompt_templates` | 120 | 2.578 | 10 |
| `short_novel_chapters` | 86 | 2.547 | 1 |
| `volume_character_profiles` | 127 | 1.562 | 10 |
| `video_script_episodes` | 50 | 1.547 | 1 |
| `novel_character_archives` | 84 | 1.547 | 5 |
| `story_memory_archives` | 95 | 1.531 | 6 |
| `chapter_memory_jobs` | 104 | 1.531 | 7 |
| `novel_foundations` | 20 | 1.516 | 3 |
| `short_novels` | 13 | 1.5 | 1 |
| `credit_transactions` | 1530 | 0.531 | 7 |
| `chapter_narrative_states` | 46 | 0.469 | 10 |
| `video_scripts` | 7 | 0.375 | 1 |
| `chapter_summaries` | 436 | 0.297 | 6 |
| `security_request_logs` | 19 | 0.281 | 4 |
| `qimao_novels` | 94 | 0.172 | 2 |
| `foreshadow_lifecycle_log` | 152 | 0.156 | 3 |
| `application_error_logs` | 48 | 0.141 | 4 |
| `users` | 2 | 0.125 | 22 |
| `novel_inspiration_pools` | 3 | 0.125 | 4 |
| `novel_document` | 18 | 0.125 | 6 |
| `user_auth_activity_logs` | 0 | 0.109 | 7 |
| `email_verification_logs` | 0 | 0.094 | 5 |
| `notifications` | 0 | 0.094 | 7 |
| `graph_event` | 44 | 0.094 | 6 |
| `novel_template_progress` | 2 | 0.078 | 2 |
| `credit_redeem_codes` | 0 | 0.078 | 4 |
| `agent_skills` | 2 | 0.078 | 5 |
| `ai_conversation` | 0 | 0.078 | 2 |
| `novel_world_dictionary` | 0 | 0.078 | 6 |
| `novel_character_profiles` | 0 | 0.078 | 7 |
| `ai_model` | 14 | 0.062 | 8 |
| `graph_relationship_state` | 45 | 0.062 | 9 |
| `agent_runs` | 5 | 0.062 | 5 |
| `qimao_categories` | 6 | 0.062 | 0 |
| `graph_plotline_event` | 0 | 0.062 | 2 |
| `qimao_scraper_tasks` | 10 | 0.062 | 0 |
| `rolling_outlines` | 0 | 0.062 | 2 |
| `admin_operation_logs` | 35 | 0.062 | 4 |
| `ai_model_call_logs` | 32 | 0.062 | 3 |
| `chapter_analysis` | 0 | 0.062 | 2 |
| `characters` | 0 | 0.062 | 14 |
| `graph_open_quest` | 17 | 0.062 | 8 |
| `credit_recharge_orders` | 0 | 0.062 | 2 |
| `credit_redeem_code_usages` | 0 | 0.062 | 2 |
| `user_oauth_bindings` | 0 | 0.062 | 0 |
| `novel_foreshadowing` | 0 | 0.062 | 5 |
| `graph_foreshadowing` | 27 | 0.062 | 10 |
| `graph_character_state` | 39 | 0.062 | 9 |
| `graph_character_state_history` | 115 | 0.062 | 3 |
| `graph_relationship_state_history` | 131 | 0.062 | 3 |
| `notification_user_status` | 0 | 0.062 | 2 |
| `novel_chronicle` | 0 | 0.062 | 6 |
| `user_credits` | 3 | 0.062 | 10 |
| `ollama_config` | 1 | 0.062 | 0 |
| `graph_plotline` | 36 | 0.047 | 3 |
| `ai_adjectives` | 0 | 0.047 | 0 |
| `graph_world_rule` | 34 | 0.047 | 4 |
| `ai_generator` | 17 | 0.047 | 4 |
| `ai_image_models` | 1 | 0.047 | 5 |
| `system_ai_config` | 56 | 0.047 | 12 |
| `agent_run_artifacts` | 8 | 0.047 | 1 |
| `graph_character_arc` | 24 | 0.047 | 3 |
| `graph_character_profile` | 0 | 0.047 | 3 |
| `invite_relations` | 0 | 0.047 | 3 |
| `graph_summary_signal` | 0 | 0.047 | 2 |
| `narrative_states` | 0 | 0.047 | 3 |
| `roles` | 3 | 0.047 | 8 |
| `graph_conflict_arc` | 24 | 0.047 | 3 |
| `graph_narrative_beat` | 13 | 0.047 | 2 |
| `invite_rewards` | 0 | 0.047 | 3 |
| `user_roles` | 2 | 0.047 | 5 |
| `notification_target_users` | 0 | 0.047 | 4 |
| `verification_codes` | 0 | 0.047 | 3 |
| `novel_folder` | 282 | 0.047 | 6 |
| `video_script_logs` | 0 | 0.047 | 2 |
| `volume_anchors` | 0 | 0.047 | 2 |
| `graph_event_participant` | 155 | 0.047 | 3 |
| `graph_event_causal` | 29 | 0.047 | 3 |
| `workflow_logs` | 0 | 0.047 | 2 |
| `agent_run_events` | 22 | 0.031 | 4 |
| `graph_open_quest_history` | 51 | 0.031 | 3 |
| `ai_adjectives_raw` | 0 | 0.031 | 0 |
| `novel_cover_history` | 0 | 0.031 | 4 |
| `qimao_scraper_config` | 7 | 0.031 | 0 |
| `reference_file` | 0 | 0.031 | 2 |
| `novel_cover_assets` | 1 | 0.031 | 1 |
| `graph_perspective_usage` | 14 | 0.031 | 4 |
| `legacy_graph_migrations` | 9 | 0.016 | 4 |
| `novel_imported_memories` | 0 | 0.016 | 6 |
| `credit_packages` | 3 | 0.016 | 4 |

建议顺序：先验证历史清理上线效果 → 补齐删除整本小说的关联收尾 → 完成大纲兼容去重 → 设计记忆旧版本保留 → 最后评估文件回收。清掉空表仅作为结构整理。
