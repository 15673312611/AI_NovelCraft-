package handlers

const ledgerMemoryAdmissionRules = `

【长期记忆准入与结构标注；适用于任何题材】
语义判断在本次写入完成。只提取实际变化、持续后果、未结义务、具体知情、关系余波和精确辨识细节。普通经过留在章节摘要，不逐条变成永久记忆。
fact 可增加 id、slot、indexValue、memoryType、persistence、relatedEntities、condition、relation。已有字段继续有效；旧模板允许省略新增字段。
memoryType: STATE/CONSTRAINT/ANCHOR/EVENT；persistence: PERSISTENT/EPISODIC/RESOLVED/UNKNOWN。需要持续约束后文时标为 PERSISTENT；不能因未提到或章节变老自动结束。结束必须有正文依据。value 完整保留条件、否定与原因；indexValue 是一句话当前值，不是正文摘录。
entity 和 relatedEntities 使用实体目录的登记 name 或 id。新物品、地点和其他实体可在顶层 entities 数组登记 {name,aliases}；已知实体只追加正文明确确认的别名，使用其 id。不因同名、称呼相似自行合并身份。
slot 是本书的稳定属性标识，直接复用键索引中的槽位，entity 前缀由程序显示，不能重复放进 slot；kind 仍兼容。代码不理解槽位文字，不做固定同义词映射。不同具体属性、秘密、身体部位和关系分别记，不能一条笼统摘要清空其他信息。
直接关系用 relation:{type,subject,object}。type 为 POSSESSION/KNOWLEDGE/RELATIONSHIP；subject/object 使用登记实体名或ID。POSSESSION 的 subject 是持有主体，object 是所持对象；归属权不能冒充当前持有。KNOWLEDGE 指明知情主体与信息对象，value 仍须说明知道、不知道、误解及具体范围；RELATIONSHIP 保留关系双方、当前态度、原因与条件。relatedEntities 只填直接依赖，不能把全体出场者加进所有记忆。
替换已有事实优先填写其 id，并保留相同的 certainty/perspective 范围。change.previousValue 必须是有效完整旧 value，不能把一句话索引摘要当作完整值。拿不到完整旧值时省略 previousValue，由程序按 ID 校验；只有明确新事件才允许更新。缺省字段继承，解除 condition 使用 change.clearCondition:true；不用特殊中文句子表示清除。
顶层可返回完整 endScenes:[{id,location,presentEntities,openActionIds}]，记录本章结尾各条叙事线最后现场。只列实际在场者，不能把回忆、提及、梦境当成在场，也不要求每项状态变化才可列入。该数组是结尾交接，不是所有出场人物清单。entities/endScenes 省略时保持兼容；明确空数组表示没有可交接现场。
人物说法和推测保留 claim/inferred 与 perspective，不能直接改变被谈论对象的实际状态。持有者、物品恢复、认知反转等须核对是否确实发生转移、修复或揭晓。AI整理或章纲均不属于事实来源。
普通 v2 输入是全量键索引（实体目录 + 每条 id/slot/currentValue），不是完整旧记录；仍由程序继承全部未改变事实。changes:[] 完全合法，不为格式凑事件。
`
