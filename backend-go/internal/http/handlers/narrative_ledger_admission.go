package handlers

const ledgerMemoryAdmissionRules = `

【长期记忆准入与结构标注】
只提取实际变化、持续后果、未结义务、具体知情、关系余波和精确辨识细节；普通经过留在 chapterSummary。
fact 可带 id、slot、indexValue、memoryType(STATE/CONSTRAINT/ANCHOR/EVENT)、persistence(PERSISTENT/EPISODIC/RESOLVED/UNKNOWN)、relatedEntities、condition、relation({type:POSSESSION/KNOWLEDGE/RELATIONSHIP,subject,object})。
需要持续约束后文时标 PERSISTENT；结束/痊愈/解除须有正文依据（解除 condition 用 clearCondition:true，撤销事实用 removed:true）。
修改已有事实时优先复用输入索引中的短编号 id 并保持相同 certainty/perspective；previousValue 通常省略，仅在明确知道完整旧值时填写。
顶层可选 entities:[{id?,name,aliases?}] 登记新物品/地点/别名；可选 endScenes:[{id,location,presentEntities,openActionIds?}] 记录本章结尾各分线最后在场者与未完动作。
输入仅包含活账本与本章提及的冷档案，未列出的旧状态由程序自动继承。
`
