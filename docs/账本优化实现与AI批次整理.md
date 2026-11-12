# 账本优化实现与 AI 批次整理

本轮的锚点是：减少正文反复携带的历史材料，同时保留重要记忆、具体条件和来源。改动围绕账本写入、账本读取和生成章纲前的整理展开。普通用户不需要了解字段、配置、筛选日志，也不需要为小说配置槽位。

## 从原来什么行为改成什么行为

| 原来 | 现在 | 解决的位置 |
|---|---|---|
| 核心账本和历史召回各选一次；人物名字命中后，一生经历又被带回正文 | 核心状态与历史资料经过同一个结构筛选器，按 ID 去重，再统一注入 | `compileStructuredProseLedger`、`buildStoryContext`、`rawStoryWritingMessages` |
| 程序用中文关键词、固定同义词识别重要属性或危机 | AI 写入时标注类型、持续性与关系；代码不理解本书槽位文字 | `ledgerMemoryAdmissionRules`、`applyLedgerDelta` |
| 6000 字符、12 条等直接写在筛选逻辑里 | 各任务预算来自内部配置；必要约束允许超过软预算 | `LedgerPolicy`、`ledger_policy_defaults.json` |
| 每章提取带部分完整旧记录，不易识别未展示的旧键 | 默认提取带全量键索引：实体目录＋每条 ID、槽位、一句话当前值 | `buildLedgerKeyIndex`、`rollNarrativeLedgerForChapter` |
| 普通过程持续增加，没有批次 AI 整理读取材料 | 在下一批章纲生成前，累计达到间隔时调用一次基础模型整理 | `generateChapterOutlinesAI`、`consolidateLedgerWithCall` |
| 没有可复用的整理结果 | 下一批整理输入复用上一版摘要，再加入新增或变化的记录 | `applyLedgerCompaction`、`rebaseLedgerCompaction` |
| 旧章修改后可能继续使用旧摘要 | 摘要绑定有效记忆前缀版本，来源变化使对应摘要失效 | `LatestLedgerCompaction`、`FinishLedgerCompaction` |

默认积累 **5 个实际写完且记忆同步成功的章节**，到下一次生成章纲时整理。数字是默认配置，不是业务判断。可以按书覆盖，普通作者无须设置。

## 改动分类与文件

| 分类 | 内容 | 主要文件/函数 |
|---|---|---|
| 保留 | 统一筛选去重、可选结构字段、旧值比对、原来源、内部统计 | `narrative_ledger_slots.go`、`story_context_stats.go`、`putLedgerFact` |
| 删除 | 正文语义词表、危机关键词筛选、固定属性同义词映射 | `narrative_ledger_prose.go`、`narrative_ledger_slots.go` |
| 配置化 | 各任务软预算、整理开关、累计间隔和运行租约 | `service/ledger_policy.go`、`prompts/ledger_policy_defaults.json` |
| 调整 | AI 写入结构标注、全量键索引、旧模板兼容 | `narrative_ledger_structure.go`、`narrative_ledger_delta.go`、`narrative_ledger_extraction.go`、`compat_narrative_ledger.go`、`story_memory.go` |
| 调整 | 按实体、明确关系、最新分线现场和有效状态读取 | `narrative_ledger_records.go`、`narrative_ledger_prose.go`、`story_context.go`、`compat_agentic_chapter.go` |
| 新增 | 批次 AI 整理、来源验证、摘要复用与失效回退 | `handlers/narrative_ledger_compaction.go`、`service/ledger_compaction.go` |
| 接入 | 下一批章纲前整理，不改变章纲解析与保存协议 | `volume.go:generateChapterOutlinesAI` |

## 逐章膨胀原来如何发生

章号变大不是根本问题，关键是旧经历不断获得新描述和新槽位，随后又被人物名命中召回。例如，人物第 2 章赶路、第 3 章谈判、第 4 章买药，每件事都存成独立事实；以后章纲再次写出这个人的名字，历史召回把所有经历重新带入。核心账本和历史召回还可能重复表达同一条信息。

单独限制输出字符不能解决这个问题：前面的叙述可能挤掉后面的否定、伤势限制或具体知情范围。只按“距今多少章”丢弃也不安全，许久未提的伤势和未履约承诺仍可能有效。

新方案分别处理三处：写入时少收无持续影响的普通过程；读取时不因人物名出现就重载全部经历；生成下一批章纲前，由 AI 把可归档经过合并成带原记录引用的摘要。原始档案继续保留。

## 写入与旧数据兼容

`StoryFact` 新增或保留的可选字段：

| 字段 | 用途 | 旧数据/自定义模板缺失时 |
|---|---|---|
| `id` | 稳定识别原记录，避免反复换名新增 | 程序按原实体、槽位和信息范围生成稳定 ID |
| `slot` | 本书自己的具体属性标识 | 使用原 `kind`，不做中文同义词归并 |
| `indexValue` | 一句话当前值，供键索引使用 | 暂用完整原值，不裁掉句尾；下一次 AI 整理可补齐 |
| `memoryType` | `STATE/CONSTRAINT/ANCHOR/EVENT` | 读取层按 `LEGACY` 保守保留，等待 AI 补标 |
| `persistence` | `PERSISTENT/EPISODIC/RESOLVED/UNKNOWN` | 按 `UNKNOWN` 处理，不因时间推定失效 |
| `relatedEntities` | 直接关联的实体 | 保留旧关联；未分类旧记录采用保守回退 |
| `relation` | 明确的 `POSSESSION/KNOWLEDGE/RELATIONSHIP` 及方向 | 不解析原值猜关系；可由整理模型补齐 |
| `condition` | 生效条件、期限或限制 | 省略继续继承；明确解除使用 `clearCondition` |

账本另有可选的实体目录 `entities` 和分线结尾现场 `endScenes`。实体名称、别名、地点、物品和能力都是本书数据。槽位前缀规则也只是内部可选的书级数据，默认空；系统可以仅依赖 AI 标注工作。

旧版自定义完整账本模板继续使用原输入形状和原返回格式。省略新字段不清空旧的类型、条件、持有关系、实体别名或来源。默认模板和 v2 模板使用键索引。索引中的摘要不能冒充完整 `previousValue`；程序仍支持精确旧值比对。

事实 ID 不能换实体、换槽位或跨 `certainty/perspective` 范围使用。重复观察相同事实不刷新最初来源；说法、推测、回忆和梦境不会因此变成已证实世界状态。

## 正文读取的确定性规则

以下是程序实际使用的结构条件；没有小说题材关键词列表：

1. `query` 命中 `entities.name/aliases/id`，将对应 `entities.name` 加入 `selected`；`protagonist.name` 加入 `selected`。
2. 只使用 `endScenes.sourceChapter == sourceChapter` 的现场，将 `presentEntities`、`location` 加入 `selected`，收集 `openActionIds`。缺少有效现场时，以 `characters.lastAppearedChapter == sourceChapter` 回退。
3. 对 `relation.type == POSSESSION`、`certainty in [explicit, author_override]` 且 `persistence != RESOLVED` 的记录，由已选 `relation.subject` 扩展 `relation.object`。
4. `record.entity/relatedEntities` 与 `selected` 相交，或命中 `record.id/sourceIds/openActionIds`，构成候选。`LEGACY` 以及无关联的受保护全局项保守保留。
5. `persistence == RESOLVED` 的记录需直接命中；命中的 `status in [RESOLVED, ABANDONED]` 保留结束状态。
6. `memoryType in [STATE, CONSTRAINT, ANCHOR, LEGACY]`、`persistence == PERSISTENT`、`condition != ""`、`perspective != ""` 或 `certainty in [claim, inferred]` 的相关记录，保留完整内容。
7. `memoryType == EVENT` 仅在命中 `id/sourceIds`、命中关联的非人物实体，或 `sourceChapter == ledger.sourceChapter` 时进入可选集合。只命中人物名不带回其全部旧经历。
8. 按 `id` 去重。必要记录优先，可选记录才受任务的 `maxCharacters/maxOptionalRecords` 控制。必要内容不会被硬截断。

正文与续写不重复附带每条辅助证据；编辑/审校可附带。来源、条件和说法范围仍保留。章纲读取更完整的整理后资料，不套用正文的可选条数限制。

本轮没有增加正文读取时的大范围模型筛选，也没有增加每章一次的冷层召回调用。

## AI 压缩具体压什么，什么不能压掉

模型读取当前有效记录，为旧数据补齐结构标注，并把已结束、没有持续约束的普通 `EVENT` 合并为历史摘要。摘要引用 `sourceIds`，而不是删除原档案。

程序要求每个输入 ID 都有且只有一个标注。未知 ID、重复 ID、漏项、未知关联实体和改变已有持有关系都会拒绝。已有类型、持续有效状态不能随意降级；`OPEN/PENDING/ACTIVATED` 不能被整理模型改成已结。带条件、持续状态、锚点、人物说法和观察者范围的记录不能进入普通历史摘要组。已明确结束的事项可以归档，其原始状态仍能回查。

第二次整理使用“上次有效读取层＋本轮新增/变化”，不重新展开已合并的普通经过。新摘要引用会展开回最初记录 ID，避免形成需要逐层追溯的摘要链。新读取层成功后清理旧的派生读取层，避免整理表本身又保存一串不断增大的累计副本；原始章节归档不参与这项清理。

这些检查能防止结构性漏项和覆盖，但不能用程序证明模型对每段自然语言的理解一定正确。测试使用模拟模型验证保护与回退机制；没有为此次验证调用真实收费模型，也没有改动真实小说数据。

## 一轮实际推演

| 时点 | 实际行为 |
|---|---|
| 写第 1—5 章 | 每章 AI 提取变化及标注，程序继承未变记忆，原始记录和来源保存 |
| 生成第 6 章起的下一批细纲 | 发现新增有效章节数达到 5；基础模型整理一次，再生成原来的章纲 |
| 写第 6—10 章 | 正文从有效账本＋整理读取层按结构选取；每章新的变化优先，旧摘要不能覆盖它 |
| 生成第 11 章起的下一批细纲 | 复用上次摘要，处理新增或变化的内容，再形成独立、来源扁平化的新读取层 |
| 同一批请求重复发送 | 相同来源版本已有成功结果则复用；运行中租约防止重复调用 |
| 调用失败或输出非法 | 不保存整理结果；章纲继续使用原记忆。失败详情仅写内部日志 |
| AI 整理过程中修改旧章 | 完成提交时重新核对版本，拒绝过期结果 |
| 作者修正旧记忆 | 旧读取层因版本不符失效，沿用原来的顺序同步与生成门禁 |
| 没有新增满 5 章 | 不调用整理模型；章号有空档也只统计实际有效章节数 |

## 内部配置与改动边界

默认配置在 `backend-go/internal/service/prompts/ledger_policy_defaults.json`，覆盖使用现有 `system_ai_config` 的 `ledger.policy.default`、`ledger.policy.novel.<id>`。正文、续写、编辑、审校预算分开；仅修改其中一个预算字段不会重置其他字段。没有新增作者设置页面。

上线核对时补齐了整理超时：默认 `timeoutSeconds:240`，必须严格短于 `leaseSeconds:300`。实际模型 HTTP 调用使用这个截止时间；即使适配器在超时后返回 JSON，也拒绝保存。这样不会因整理请求仍在等待、租约却先过期而启动第二次调用。普通章纲请求的上下文没有被取消，整理超时后继续使用原账本。

新派生表为 `ledger_compactions`，服务启动时随故事记忆 schema 初始化。完成结果绑定小说、来源章节、记忆版本及配置版本。删除小说时，服务端和管理端清理流程都会同时清理该派生表。

章纲入口只增加可失败回退的整理步骤。正文保存、章节编号、切卷规则、大纲生成协议、原来的记忆同步事务和计费计算规则不在本轮重构范围内。AI 整理使用现有基础模型和计费入口，不切换到正文模型。

统计仍以实际送入模型的消息内容计算，供内部测试核对；统计、筛选诊断和整理协议不增加到普通用户 JSON。没有改前端页面。

## 验收

跨题材 fixture 使用轨道信使题材，替换人物、人名别名、地点、能力和槽位，不修改业务代码。另用不带书级前缀规则的配置验证 AI 补标。

逐项旧/新上下文对照见 [账本跨题材约束验收.md](账本跨题材约束验收.md)。本轮 13 项约束检查全部保留，包括生死、伤势、触发条件、持有物限制、知情关系、人物说法、未履约承诺及未结线索。字符数仅作参考。

验证包含：500 章历史读取、长否定与条件不截断、旧模板兼容、实体别名、说法范围、整理全覆盖校验、来源变化回退、摘要来源扁平化，以及隔离 MySQL 中的批次触发、重复请求、并发租约、超时替换、作者修正和失败回退。常规内部测试、开启隔离集成的内部测试、`go vet ./internal/...` 和 `go build main.go` 通过。验证基于当前工作区，其他既有未提交改动不作为本次账本提交打包。

上述结果属于代码与模拟模型验证，不等于真实基础模型的上线验收。正式全量发布前仍需验证实际模型能完整返回标注、正确整理样本，并核对实际发布包。此次没有执行线上部署。

## 实际边界

保留完整历史意味着存储仍随小说增长。全量键索引也会随有效键数量增长；它比完整旧记录更轻，但不是固定长度。原始历史是资料库，正文读取层是工作记忆，两者不应混为一个需要永久清空的账本。

如果一本书确实有几百条仍未解除、且都与本章有关的限制，系统会保留它们并在内部标记超预算；不能为了看起来精简而擅自宣布结束。没有标注的旧数据在首次成功整理之前也会保守多带一些。已有 `docs/账本优化样本-第44章正文记忆.txt` 是被否决的早期关键词筛选实验，不能用来证明本版的缩减效果。
