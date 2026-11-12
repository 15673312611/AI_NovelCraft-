package handlers

// Kept outside the managed default so old/custom templates receive the same
// backward-compatible memory semantics without replacing the author's template.
const ledgerMemoryAdmissionRules = `

【长期记忆准入与稳定属性规则】
只提交确有变化的状态、持续后果、具体知情、未结义务、不可重复结果及有辨识意义的细节。普通赶路、每轮打斗动作和暂时情绪留在本章摘要及原正文，不逐条变成永久 fact/anchor/seed。相同内容不要同时写入人物摘要、fact、anchor、milestone 四处。
fact 可增加 memoryType、relatedEntities、condition，旧格式仍可省略：
STATE=当前状态；CONSTRAINT=持续限制/知情边界/未结约定；ANCHOR=关系余波、特殊称呼、识别细节、必须准确记住的原话；EVENT=已结束的历史经过。所有类型均保留来源，EVENT 仍可按具体对象或话题召回。
同一人物的独立伤势、不同秘密、不同关系、不同约定分开记；恢复只更新确已恢复的具体伤势，不能因章节变老自动痊愈。关系余波写清当前态度、原因与尚未解除的条件，不只写“关系缓和”。原话/口令等需在 value 中完整保留，不靠重抄大量 evidence 维持。
entity 使用登记姓名/物品名；kind 复用历史中的同一具体属性，禁止每章换成“异变加深”“异常升级”等近义新槽。程序不通过固定同义词映射归并；物品所有权与临时持有绝不能合并。知情度:具体秘密、伤势:具体部位、关系:另一人物 使用稳定后缀。确有多个条件的约束使用不同具体 kind；condition 保留完整适用条件，旧条件解除时明确写“已解除，无额外条件”，不要靠省略使条件消失。
relatedEntities 写直接相关的人物、物品、地点；不要把出场的所有人塞进每条关系。提及旧事件不等于它今天仍在发生，ACTIVATED 也不代表每章都要推进。
替换已有 fact 时可在 change 层附 previousValue，逐字填写同一 entity+kind+说法来源的有效旧 value；程序会在合并前比对。持有者改变、物品恢复、认知反转等优先提供此字段，并核对正文是否确实交代转移、修复或揭晓；不能把“甲取出物品”自动补写成之前已由乙交给甲。合法转移、假死揭晓、回忆和人物谎言保持各自范围，不得只为消除矛盾将 claim 改为 explicit。
以上是记账方式，不是要求你增加剧情、凑条数或推测未来价值。不存在重要变化时 changes:[] 完全合法。
`
