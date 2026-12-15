package service

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// ReportKindDef 10 类独立专题报告定义
type ReportKindDef struct {
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Description string `json:"description"`
	FocusPrompt string `json:"-"`
}

var DissectionReportKinds = []ReportKindDef{
	{
		Kind:        "opening",
		Title:       "黄金三章与开局钩子",
		Description: "开篇压力、卖点抛出时机、首爽点落点与留存钩子拆解",
		FocusPrompt: "聚焦开篇 1~5 章：分析主角入局困境、金手指/核心卖点在多少字时抛出、前三章每章承担的任务、第一个小爽点如何成立、为什么能让读者点下一章，并给出可直接套用的开局公式。",
	},
	{
		Kind:        "main_plot",
		Title:       "主线推进与卷级架构",
		Description: "主目标升级路径、大卷切分、换地图节点与不可删除逻辑",
		FocusPrompt: "聚焦全书主线：梳理主角核心目标如何随卷升级、每次换地图/换副本的触发条件、各剧情弧之间的因果衔接，指出哪些阶段推进扎实、哪些阶段有拖沓。",
	},
	{
		Kind:        "sub_plot",
		Title:       "支线、感情线与多线交织",
		Description: "情感拉扯、关系副线、势力暗线如何为主线服务",
		FocusPrompt: "聚焦支线与关系线：拆解感情线/同伴线/势力侧线如何与主线互相咬合，分析它们在调节情绪节奏和制造冲突升级中的作用。",
	},
	{
		Kind:        "pacing",
		Title:       "节奏控制与压抑-释放曲线",
		Description: "压抑章数、蓄力方式、分段释放、高潮密度与水章诊断",
		FocusPrompt: "聚焦节奏控制：结合张力与情绪曲线，分析作者最长压抑几章、如何控制读者憋屈阈值、爽点是一次性爆发还是分段释放、高潮后如何用余波和新危机拉起下一波节奏。",
	},
	{
		Kind:        "character",
		Title:       "人物塑造与欲望驱动",
		Description: "主角立人设技巧、配角功能分工、欲望与选择弧光",
		FocusPrompt: "聚焦人物塑造：拆解主角的底层欲望、性格锚点与反差感，分析重要配角如何避免工具化（各自想要什么、害怕什么、误判了什么）。",
	},
	{
		Kind:        "antagonist",
		Title:       "反派设计与势力博弈",
		Description: "反派主动线、规则压制、利益博弈与避免降智手法",
		FocusPrompt: "聚焦反派与博弈：分析不同阶段的阻碍者/反派各自代表什么利益、他们如何利用规则压制主角、主角不在场时反派的计划如何推进，以及反派是否降智。",
	},
	{
		Kind:        "worldbuilding",
		Title:       "世界观规则与金手指设计",
		Description: "力量/资源体系、规则代价、金手指限制与成长暴露节奏",
		FocusPrompt: "聚焦世界设定与金手指：分析世界规则如何制造天然冲突与阶层压力，拆解金手指的能力边界、使用代价、成长曲线和对外暴露节奏。",
	},
	{
		Kind:        "foreshadowing",
		Title:       "伏笔布局与信息差操控",
		Description: "长短伏笔搭配、提醒频次、信息不对称如何制造爽点与悬念",
		FocusPrompt: "聚焦伏笔与信息差：梳理长短伏笔的埋设、提醒与回收手法，分析“读者知道 vs 主角知道 vs 反派知道”的信息差如何制造期待感与反转爽感，同时指出疑似弃坑点。",
	},
	{
		Kind:        "craft",
		Title:       "文风、场景与对话技巧",
		Description: "情绪渲染、群像反应、对话试探、先抑后扬的段落写法",
		FocusPrompt: "聚焦写作技法：结合关键高张力章节原文，拆解作者在开场切入、对话潜台词、公开打脸的群像反应、动作与情绪节拍上的可复用场景写法。",
	},
	{
		Kind:        "critique",
		Title:       "如果流优化与毒点/AI味体检",
		Description: "水章预警、套路重复、反派降智诊断与“换成爆款怎么改”",
		FocusPrompt: "聚焦实战批判与如果流优化：挑出本书最值得警惕的毒点、水章区间、套路重复或动机薄弱处，用“原写法问题 → 商业爆款如果流改法”对照给出实操建议。",
	},
}

func FindReportKind(kind string) *ReportKindDef {
	for i := range DissectionReportKinds {
		if DissectionReportKinds[i].Kind == kind {
			return &DissectionReportKinds[i]
		}
	}
	return nil
}

// ================================================================
// JSON 清洗提取工具（兼容模型输出 markdown fence / 前后缀解释）
// ================================================================

var codeFencePattern = regexp.MustCompile("(?s)```(?:json)?\\s*(.*?)\\s*```")

func extractCleanJSON(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if m := codeFencePattern.FindStringSubmatch(trimmed); len(m) > 1 {
		trimmed = strings.TrimSpace(m[1])
	}
	// 尝试定位最外层 { ... } 或 [ ... ]
	objStart := strings.Index(trimmed, "{")
	arrStart := strings.Index(trimmed, "[")
	start := -1
	var openCh, closeCh byte
	if arrStart >= 0 && (objStart < 0 || arrStart < objStart) {
		start = arrStart
		openCh, closeCh = '[', ']'
	} else if objStart >= 0 {
		start = objStart
		openCh, closeCh = '{', '}'
	}
	if start < 0 {
		return trimmed
	}
	depth := 0
	inStr := false
	escaped := false
	for i := start; i < len(trimmed); i++ {
		c := trimmed[i]
		if inStr {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			continue
		}
		if c == openCh {
			depth++
		} else if c == closeCh {
			depth--
			if depth == 0 {
				return trimmed[start : i+1]
			}
		}
	}
	return trimmed[start:]
}

func decodeJSONStrict(raw string, target any) error {
	clean := extractCleanJSON(raw)
	if clean == "" {
		return fmt.Errorf("AI 返回为空")
	}
	return json.Unmarshal([]byte(clean), target)
}

// ================================================================
// L1 / L2 / L3 / L4 / 报告 / 模板 / 改写开书 提示词构造函数
// ================================================================

func buildL1ChapterCardsPrompt(bookTitle, prevSummary, chaptersBlock string) string {
	prevPart := ""
	if strings.TrimSpace(prevSummary) != "" {
		prevPart = fmt.Sprintf("【上一批末尾承接摘要】\n%s\n\n", strings.TrimSpace(prevSummary))
	}
	return fmt.Sprintf(`你是资深商业网文拆书编辑。请阅读以下带段落编号（[P1],[P2]...）的连续章节，为每一章输出一张高密度结构卡。

【作品】《%s》
%s【待拆解章节】
%s

【严格受控词表】
- function.primary / secondary 仅限：入局、设定落地、规则展示、低估主角、压抑积累、小试能力、反派出招、主角破局、关系变化、伏笔提醒、伏笔回收、小高潮、大高潮、余波处理、新地图开启、新危机钩子、日常过渡
- beats[].type 仅限：冲突、压抑、揭示、转折、爽点、情感、日常、过渡、钩子
- payoff.type 仅限：被低估反转、规则反杀、身份压制、信息差打脸、群像震惊、旧伏笔爆发、绝境翻盘、反派破防、关系反转、公开审判、资源争夺、暗中布局、实力突破、收获奖励
- hook.type 仅限：新危机、新人物、新身份、新规则、新误会、新证据、反派后手、情绪未完成、选择压力、悬念揭示前夜
- characters[].role 仅限：主角、盟友、阻碍、反派、引路人、情感对象、工具人、路人见证
- deletability 仅限：核心、过渡、疑似水章

【输出硬规则】
1. 只输出合法 JSON 数组（不要任何解释文字），每章一个对象，顺序与输入章节一致。
2. 严禁摘抄超过 20 字的原文句子，只提炼结构与意图。
3. beats[].paraRange 必须填写 [起始段号, 结束段号] 整数数组。
4. tension 为 0~10 整数；mood 为 -5（极憋屈）~ +5（极爽快）整数；无爽点则 payoff 为 null；无钩子则 hook 为 null。

【JSON 格式示例】
[
  {
    "chapterNo": 1,
    "summary": "≤60字概括本章事件与结果",
    "beats": [{"type":"冲突","text":"简述节拍","paraRange":[1,5]}],
    "function": {"primary":"入局","secondary":["低估主角"]},
    "characters": [{"name":"林夜","role":"主角","action":"隐忍应对","desire":"保住资格"}],
    "tension": 7,
    "mood": -2,
    "payoff": null,
    "hook": {"type":"新危机","text":"结尾悬念","strength":4},
    "foreshadows": [{"op":"plant","key":"短关键词","text":"简述伏笔"}],
    "settings": [{"category":"规则","name":"设定名","desc":"简述作用"}],
    "location": "主要场景地",
    "deletability": "核心",
    "authorIntent": "≤50字写清作者安排本章的核心设计目的"
  }
]`, bookTitle, prevPart, chaptersBlock)
}

func buildL2ArcsPrompt(bookTitle, cardsDigest string) string {
	return fmt.Sprintf(`你是长篇网文结构架构师。基于《%s》的逐章结构卡摘要，将全书切分为连续、不重叠的「剧情弧（Arc）」，每弧通常 5~35 章（全书少于 15 章时切为 1~3 弧）。

【逐章结构卡摘要】
%s

【输出要求】
只输出合法 JSON 数组，不要多余文字：
[
  {
    "arcIndex": 1,
    "startNo": 1,
    "endNo": 18,
    "name": "简短弧名（如：外门大比）",
    "stage": "开局/升级/换地图/小高潮/大高潮/过渡",
    "goal": "主角在本弧的核心目标",
    "obstacle": "主要阻碍与压迫来源",
    "climaxNo": 16,
    "outcome": "弧结束时的收获与引出的新麻烦",
    "formula": "去原作化的抽象链路公式，用 → 连接 5~7 步",
    "functions": [{"chapterNo": 1, "func": "入局", "note": "简短备注"}]
  }
]`, bookTitle, cardsDigest)
}

func buildL2PayoffChainsPrompt(bookTitle, cardsDigest string) string {
	return fmt.Sprintf(`你是网文爽点节奏专家。基于《%s》的结构卡摘要，提取 3~10 条最有代表性的「跨章爽点链路」（埋设→压抑→蓄力→释放→余波→升级）。

【逐章结构卡摘要】
%s

【输出要求】
只输出合法 JSON 数组，不要多余文字：
[
  {
    "name": "链路名（如：规则压制→公开反转）",
    "payoffType": "被低估反转/规则反杀/信息差打脸/旧伏笔爆发/绝境翻盘/群像震惊等",
    "startNo": 4,
    "releaseNo": 9,
    "endNo": 11,
    "suppressionChapters": 4,
    "releaseType": "单次 或 分段",
    "witnessScale": "个人 或 小群 或 公开大场面",
    "winCost": "赢了之后付出的代价或引出的更大敌人",
    "steps": [
      {"phase":"埋设","chapterRange":"第4章","chapterCount":1,"action":"简述动作"},
      {"phase":"压抑","chapterRange":"第5-7章","chapterCount":3,"action":"简述如何积累憋屈感"},
      {"phase":"蓄力","chapterRange":"第8章","chapterCount":1,"action":"简述转机出现"},
      {"phase":"释放","chapterRange":"第9章","chapterCount":1,"action":"简述如何爆发"},
      {"phase":"余波","chapterRange":"第10章","chapterCount":1,"action":"简述群像震惊与收获"},
      {"phase":"升级","chapterRange":"第11章","chapterCount":1,"action":"简述引出新危机"}
    ]
  }
]`, bookTitle, cardsDigest)
}

func buildL2ThreadsPrompt(bookTitle, foreshadowDigest string, maxChapterNo int) string {
	return fmt.Sprintf(`你是长篇伏笔追踪编辑。请将《%s》（当前已拆至第 %d 章）各章记录的零散伏笔做同义归并，整理为清晰的「伏笔链」。

【原始伏笔记录】
%s

【状态规则】
- PAID_OFF：明确已回收
- ABANDONED：埋设后超过 60 章未回收且近期无提醒，疑似弃坑
- OPEN：进行中，尚未回收

【输出要求】
只输出合法 JSON 数组（最多 25 条重要伏笔），不要多余文字：
[
  {
    "threadKey": "伏笔名称",
    "category": "身份/道具/能力/规则/势力/关系/剧情",
    "plantNo": 3,
    "plantDesc": "首次埋设内容",
    "reminds": [{"chapterNo": 15, "desc": "提醒/加深方式"}],
    "payoffNo": 28,
    "payoffDesc": "回收结果（未回收则为空字符串且 payoffNo 为 null）",
    "status": "PAID_OFF",
    "techniqueNote": "≤40字点评作者埋收手法"
  }
]`, bookTitle, maxChapterNo, foreshadowDigest)
}

func buildL2CharactersAndSettingsPrompt(bookTitle, charAndSettingDigest string) string {
	return fmt.Sprintf(`你是网文人物与世界观架构编辑。基于《%s》的结构卡汇总，合并人物别名并归纳核心人物档案与世界设定集。

【结构卡人物与设定原始汇总】
%s

【输出要求】
只输出合法 JSON 对象（人物最多 15 位核心角色，设定最多 20 条关键设定），不要多余文字：
{
  "characters": [
    {
      "name": "规范姓名",
      "aliases": ["别名1"],
      "role": "主角/盟友/阻碍/反派/引路人/情感对象",
      "appearances": [1, 2, 5],
      "profile": {
        "desire": "想要什么",
        "fear": "害怕失去什么",
        "misjudgment": "核心误判或盲点",
        "arc": "人物成长/变化弧光",
        "function": "在全书中的叙事功能定位"
      },
      "relations": [
        {"chapterNo": 2, "target": "主角", "change": "轻视压制"}
      ]
    }
  ],
  "settings": [
    {
      "category": "力量体系/势力组织/地理地图/核心规则/资源道具/金手指机制",
      "name": "设定名称",
      "firstChapterNo": 1,
      "description": "核心机制简述",
      "constraintNote": "对剧情制造了什么压力或爽点空间"
    }
  ]
}`, bookTitle, charAndSettingDigest)
}

func buildL3BookDNAPrompt(bookTitle, l2Summary, firstThreeChapters string) string {
	return fmt.Sprintf(`你是顶级网文总编。请结合《%s》的全书结构汇总与前三章原文，提炼「作品 DNA」「黄金三章精析」「值得学 & 不建议照搬」。

【全书结构汇总】
%s

【前三章原文节选】
%s

【输出要求】
只输出合法 JSON 对象，所有章节引用尽量准确，不要多余解释：
{
  "dna": {
    "oneLineHook": "≤50字，一句话精准概括本书最抓人的商业卖点",
    "genreTags": ["题材1", "子题材2"],
    "paceTags": ["快反馈", "强反转"],
    "readerTarget": "目标读者画像",
    "coreFormula": ["步骤1", "步骤2", "步骤3", "步骤4", "步骤5"],
    "topPayoffs": ["核心爽点1", "核心爽点2", "核心爽点3"],
    "mainConflicts": ["核心矛盾1", "核心矛盾2"],
    "protagonist": {
      "name": "主角名",
      "archetype": "人设标签",
      "desire": "核心欲望",
      "traits": ["性格锚点1", "性格锚点2", "性格锚点3"],
      "behaviorLaw": "遇事一贯的行事准则"
    },
    "goldenFinger": {
      "name": "金手指名称",
      "mechanism": "核心能力机制",
      "limitation": "代价或限制条件",
      "growthPath": "升级成长路径",
      "revealRhythm": "对外暴露节奏"
    }
  },
  "goldenThree": {
    "summary": "≤80字总结黄金三章如何留住读者",
    "firstHookAt": "如：第1章中段（约1800字）",
    "firstPayoffAt": "如：第3章末尾（约7500字）",
    "chapters": [
      {"chapterNo":1,"title":"章名","coreTask":"本章任务","sellingPoint":"抛出的卖点","pressureDesign":"制造的压力","hookDesign":"章末钩子","firstPayoffAt":"有无小爽点"}
    ],
    "formulaSteps": ["开局公式步骤1", "步骤2", "步骤3", "步骤4"]
  },
  "learn": [
    {"title":"值得学标题","detail":"具体设计亮点，可带 [[第12章]] 锚点","chapterRef":12}
  ],
  "avoid": [
    {"title":"不建议照搬/毒点标题","detail":"具体问题，带 [[第25章]] 锚点","ifFlowTip":"如果流改法：换成……会更有看点","chapterRef":25}
  ]
}`, bookTitle, l2Summary, firstThreeChapters)
}

func buildL4ChapterAnnotatePrompt(bookTitle string, chapterNo int, chapterTitle, cardSummary, numberedParagraphs string) string {
	return fmt.Sprintf(`你是古典评点派出身的顶级商业网文责编。请对《%s》第 %d 章《%s》做「朱批精拆」：既给出 6 组高密度章级分析，又在关键段落旁落笔写出精炼的页边朱批。

【已有章节摘要】
%s

【带段落编号的正文】
%s

【输出要求】
只输出合法 JSON 对象，不要任何解释文字：
{
  "analysis": [
    {"key":"plot_func","title":"剧情与章节功能","points":["3~5条精炼要点，含可删除性判断"]},
    {"key":"conflict_char","title":"冲突、人物欲望与反派计划","points":["3~5条精炼要点"]},
    {"key":"info_foreshadow","title":"信息差与伏笔联动","points":["2~4条精炼要点"]},
    {"key":"payoff_emotion","title":"爽点设计与情绪曲线","points":["3~4条精炼要点"]},
    {"key":"craft_hook","title":"场景技法、钩子与作者意图","points":["3~5条精炼要点"]},
    {"key":"formula_migrate","title":"可复用公式与跨题材迁移","points":["去原作化抽象公式 + 迁移注意事项"]}
  ],
  "marginalia": [
    {
      "paraIndex": 3,
      "kind": "意图",
      "title": "4~8字眉批短标题",
      "note": "≤55字一针见血点出作者此处为何这样写、用了什么手法"
    }
  ]
}
注意：marginalia 产出 7~13 条，分布覆盖开篇、中段转折、爽点/情绪高点与章末钩子，kind 仅限：意图、技法、伏笔、爽点、节奏、钩子；paraIndex 必须对应输入中的真实段落编号。`, bookTitle, chapterNo, chapterTitle, cardSummary, numberedParagraphs)
}

func buildAskPassagePrompt(bookTitle string, chapterNo int, chapterTitle, selectedText, contextText, question string) string {
	return fmt.Sprintf(`你是资深商业网文写作教练。读者正在精读《%s》第 %d 章《%s》，划选了下面这段文字并向你提问。

【划选原文】
%s

【前后上下文】
%s

【创作者提问】
%s

【回答要求】
1. 直接、犀利、可实操，不说空话套话，控制在 250~450 字。
2. 先点透作者的写法意图与生效原理，再给 1~2 条创作者可以立刻照着改写/套用到自己作品里的落地步骤。`, bookTitle, chapterNo, chapterTitle, selectedText, contextText, question)
}

func buildReportPrompt(bookTitle string, def ReportKindDef, contextDigest string) string {
	return fmt.Sprintf(`你是资深长篇网文主编。请围绕专题「%s」对《%s》撰写一份深度结构拆解报告。

【本专题核心分析焦点】
%s

【全书结构与关键章节参考】
%s

【硬规则】
1. 严禁套用千篇一律的固定模板，所有小节必须紧扣「%s」主题展开。
2. 严禁摘抄大段原文，所有判断必须落到具体章节，并用 [[第N章]] 格式标注章节锚点（例如 [[第12章]]），前端会自动把 [[第N章]] 渲染成可点击跳转链接。
3. 必须先输出一行 JSON 作为三句话核心结论，换行后输出 "---REPORT---"，再输出结构清晰的 Markdown 正文。

【输出格式】
{"summaryPoints":["核心结论1（≤40字）","核心结论2（≤40字）","核心结论3（≤40字）"]}
---REPORT---
## 一、...
（正文内容，使用清晰的 Markdown 标题、列表、对比表格与 [[第N章]] 锚点）`, def.Title, bookTitle, def.FocusPrompt, contextDigest, def.Title)
}

func buildTemplateDeorigPrompt(bookTitle, tplType, tplName, originalJSON, forbiddenTerms string) string {
	return fmt.Sprintf(`你是商业网文结构抽象专家。请将来自《%s》的「%s」（%s）彻底【去原作化】，转化成可供任意新书直接套用的通用结构模板。

【原作结构数据】
%s

【严禁出现的原作专名清单（人名/地名/门派/道具/境界）】
%s

【去原作化规则】
1. 所有人名替换为职能占位：【主角】【规则压制者】【对手势力】【高层引路人】【见证群体】等。
2. 所有地名、势力、道具、功法、专有设定替换为通用结构概念：【初阶考核场】【核心资源】【晋升通道】等。
3. 绝对不能残留上述专名清单中的任何词，也不能保留原作独有的世界观名词。
4. 只输出合法 JSON 对象，字段名用简洁中文（如："核心公式"、"适用阶段"、"操作步骤"、"关键控制点"、"避坑提示"），不要多余解释。`, bookTitle, templateTypeLabel(tplType), tplName, originalJSON, forbiddenTerms)
}

const DefaultForkBrainstormPromptTemplate = `你是番茄小说、七猫中文网的资深男频/女频长篇总编，专门帮签约作者策划能写 100 万~300 万字的商业长篇新书。

【锁定目标题材】{{target_genre}}
【目标平台】{{platform}}（商业长篇连载：目标 100 万~300 万字）
【生成方案数】{{pitch_count}} 套
【书名约束】
{{desired_title_rule}}

【参考原书与拆解范围】
- 参考原书：《{{book_title}}》（原书题材：{{source_genres}}）
- 拆解范围说明：{{dissection_scope}}

【原书可借鉴的节奏、卖点与骨架参考】
{{dissection_context}}

【创作者偏好设置】
{{creator_config}}

【商业长篇策划铁律（必须严格执行）】
1. **严格锁定【{{target_genre}}】纯正网文赛道，说大白话、接地气**：
   - 世界观、时代背景、主角身份、金手指、势力命名和对话感必须 100% 属于【{{target_genre}}】最主流、最受番茄/七猫读者欢迎的商业写法。
   - 必须有生活烟火气和真人网文质感，让普通读者 3 秒看懂“主角是谁、吃什么亏/遇什么事、靠什么翻身、接下来怎么一路爽下去”。
   - 禁止生造晦涩怪词、翻译腔、装深沉的伪哲学短句，禁止掺杂与【{{target_genre}}】无关的偏门猎奇元素。
2. **严禁把前几章局部场景当成全书总书名或全书舞台**：
   - 参考原书如果只拆解了前几章或局部章节，那些内容只是原书的“开局新手村/前几章切口”，**绝不是整部百万字长篇的全部世界观**！
   - 你只借原书已经验证过的“开局起势节奏、压抑→反转的情绪拉扯、信息差打脸结构、持续追读钩子”，而新书的**书名、核心主线、世界舞台和升级路线必须站在全书 100 万~300 万字的大格局来定**，绝不能拿原书前几章里某个临时场景或小副本直接当整本书的世界观和书名！
3. **书名与脑洞必须完全扣题（若创作者已填写书名，书名就是最高指令）**：
   - 如果创作者已经填写了自定书名，全部 {{pitch_count}} 套方案必须 100% 围绕该书名展开，主角身份、开局事件、金手指、黄金三章和后续主线都要自然兑现书名给读者的承诺，提供 {{pitch_count}} 种不同角度的高水准剧情演进方案。
   - 如果创作者未填书名，请为每套方案提供 4 个地道、直白、有点击欲的番茄/七猫主流长篇书名（10~18 字，体现主角身份、核心金手指或强反差悬念，聚焦全书长期卖点，严禁拿前几章某个小场景给整本书起名）。
4. **必须具备 100 万~300 万字长篇连载骨架**：
   - 绝不写几章就写完的短篇点子。金手指/核心底牌必须有明确的触发条件、限制代价和持续成长升级路径。
   - 黄金三章必须写清具体场景、具体利益赌注（钱、命、前途、尊严、亲情、感情）与具体对手，拒绝空喊口号。
   - 必须给出清晰的第 1~3 卷升级与换地图路线（第 1 卷新手立足与小圈子打脸 → 第 2 卷阶层跃迁与势力博弈 → 第 3 卷及以后大舞台展开与终极主线）。
   - 全新主角、全新人物关系与全新主线事件，不照搬原书人名、地名和原桥段。

【输出要求】
只输出合法 JSON 数组（不要任何解释文字或多余前后缀）：
[
  {
    "id": "pitch-1",
    "directionName": "方案定位名（8~14字，直白点出题材与核心看点）",
    "targetGenre": "{{target_genre}}",
    "oneLineHook": "一句话商业卖点（说大白话，25~45字，讲清主角身份+外挂/底牌+爽点反差）",
    "protagonistSetup": "主角开局处境、真实性格与核心欲望（有烟火气，交代具体困境与压迫者）",
    "goldenFingerMutation": "全新金手指/核心底牌（讲清触发条件、使用限制、前期怎么爽、中后期怎么升级撑长篇）",
    "borrowedSkeleton": "借鉴原书的开局节奏/爽点骨相（说明借了什么节奏手法，以及新书如何立足全书大主线做升级）",
    "goldenThreeChapters": "第1章：[具体开场冲突与现实压力]；第2章：[底牌生效与首次反制]；第3章：[公开打脸/反转与引出全书长线钩子]",
    "satisfactionEngine": "百万字长篇分卷路线（前30章稳住追读的节奏 + 第1~3卷换地图与势力升级阶梯，能顺畅写100万~300万字）",
    "differentiationCheck": "与原书的区隔点（全新主角、全新主线舞台、避开原书毒点与水章）",
    "suggestedTitles": [
      {"title":"地道接地气的番茄/七猫长篇书名1","formulaTag":"身份反差","hookNote":"为什么读者会点开"}
    ]
  }
]`

const DefaultForkTitlesPromptTemplate = `你是番茄小说、七猫中文网的爆款书名策划编辑。请严格围绕目标题材与核心构思，生成 6 个地道、直白、有点击欲的商业长篇网文候选书名。

【锁定目标题材】{{target_genre}}
【当前参考书名】{{current_title}}
【核心构思】
{{current_idea}}

【起名铁律】
1. 100% 符合【{{target_genre}}】主流读者语感，说大白话、接地气、10~18 字，一眼看懂主角身份、核心金手指或强反差悬念。
2. 书名必须概括**整部百万字长篇的核心长期卖点与大格局**，绝不能只盯着前几章某个临时小场景或过渡事件给全书起名。
3. 严禁生造晦涩怪词、翻译腔或偏离【{{target_genre}}】的猎奇混搭词。
4. 6 个书名分别覆盖不同畅销句式（身份反差型、开局事件型、金手指直给型、打脸反转悬念型、长篇大格局型）。

只输出合法 JSON 数组，不要任何多余文字：
[{"title":"书名","formulaTag":"句式标签","hookNote":"≤25字说明点击诱因"}]`

const DefaultForkPolishPromptTemplate = `你是番茄小说、七猫中文网的资深签约责编。请严格围绕以下书名与题材，将长篇新书的核心构思润色扩写为一份可直接用于立项写大纲的百万字商业长篇方案。

【锁定目标题材】{{target_genre}}
【新书书名】《{{current_title}}》
【当前构思】
{{current_idea}}

【可参考的节奏与结构骨架】
{{dissection_context}}

【润色要求】
1. 必须 100% 紧扣书名《{{current_title}}》和题材【{{target_genre}}】展开，主角身份、核心冲突与金手指必须完整兑现书名卖点，绝不擅自偏题或塞入与题材无关的猎奇元素。
2. 立足百万字长篇格局补齐以下内容：
   - 一句话核心卖点与目标读者情绪
   - 主角开局困境、真实接地气的人设与核心欲望
   - 金手指/底牌的触发规则、代价限制与可持续升级线
   - 黄金三章的具体事件链（每章有明确场景、利益赌注、反转与长线钩子）
   - 第 1 卷至第 3 卷的大主线推进与换地图升级路径（确保能撑起 100 万~300 万字）
3. 语言干脆利落、说人话、有烟火气，控制在 900~1600 字，直接输出纯正文不要客套。`

func renderPromptVars(tpl string, vars map[string]string) string {
	out := tpl
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
	}
	return out
}

func extractConfigStringSlice(cfg map[string]any, key string) []string {
	if cfg == nil {
		return nil
	}
	raw, ok := cfg[key]
	if !ok || raw == nil {
		return nil
	}
	var out []string
	switch v := raw.(type) {
	case []string:
		for _, item := range v {
			if s := strings.TrimSpace(item); s != "" {
				out = append(out, s)
			}
		}
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	}
	return out
}

func resolveForkTargetGenre(cfg map[string]any, sourceGenres string) (string, bool) {
	if cfg != nil {
		if g, ok := cfg["targetGenre"].(string); ok && strings.TrimSpace(g) != "" && strings.TrimSpace(g) != "沿用原书题材" {
			return strings.TrimSpace(g), true
		}
	}
	genres := extractConfigStringSlice(cfg, "targetGenres")
	if len(genres) > 0 {
		return strings.Join(genres, " / "), true
	}
	sg := strings.TrimSpace(sourceGenres)
	if sg != "" {
		return sg, false
	}
	return "与原书一致的主流商业长篇网文题材", false
}

func resolveForkDesiredTitle(cfg map[string]any) string {
	if cfg == nil {
		return ""
	}
	for _, k := range []string{"desiredTitle", "customTitle"} {
		if s, ok := cfg[k].(string); ok {
			cleaned := strings.TrimSpace(strings.Trim(s, "《》「」【】"))
			if cleaned != "" {
				return cleaned
			}
		}
	}
	return ""
}

func buildDissectionScopeNotice(dissectedCount, totalCount int) string {
	if dissectedCount <= 0 {
		return fmt.Sprintf("尚未完成批量拆书（共导入 %d 章），当前仅基于原书开篇极少量章节抽样。重要提醒：这只是极局部的开局片段，严禁拿前几章里的局部场景、临时困境或小地图直接当整本书的世界观和总书名！", totalCount)
	}
	if dissectedCount <= 25 {
		return fmt.Sprintf("本次仅拆解了原书前 %d 章（共导入 %d 章）。重要提醒：这 %d 章只是原书的“局部开局切口/新手村起步”，绝不等于全书的世界观与终极主线！严禁把前几章里的某个局部场景、临时困境或小副本直接拿来当整本书的总书名或全书舞台；只借其开局节奏和爽点手法，按【目标题材】的百万字全书大格局构思主线与书名！", dissectedCount, totalCount, dissectedCount)
	}
	return fmt.Sprintf("本次已拆解原书 %d 章（共导入 %d 章）。请借鉴原书已经验证的商业爽点结构与叙事节奏，新书书名和主线必须着眼于百万字全书大格局与长期核心卖点，不要被局部过渡场景框死。", dissectedCount, totalCount)
}

func formatCreatorConfigForFork(cfg map[string]any, targetGenre string, userPickedGenre bool) string {
	keepElements := extractConfigStringSlice(cfg, "keepElements")
	rawMutateDirs := extractConfigStringSlice(cfg, "mutateDirs")
	customReq, _ := cfg["customReq"].(string)
	customReq = strings.TrimSpace(customReq)

	// 过滤历史遗留的“跨题材土壤嫁接”，避免未指定新题材时诱导模型偏题
	mutateDirs := make([]string, 0, len(rawMutateDirs))
	for _, d := range rawMutateDirs {
		if !userPickedGenre && (strings.Contains(d, "跨题材土壤嫁接") || strings.Contains(d, "仅在指定新题材时跨题材")) {
			continue
		}
		mutateDirs = append(mutateDirs, d)
	}

	var sb strings.Builder
	if userPickedGenre {
		sb.WriteString(fmt.Sprintf("- 题材锁定：创作者明确选定了【%s】，全部方案必须 100%% 贴合【%s】的主流商业长篇写法与读者口味。\n", targetGenre, targetGenre))
	} else {
		sb.WriteString(fmt.Sprintf("- 题材锁定：沿用原书题材【%s】，紧贴原书同赛道受众盘与类似剧情脉络做长篇对标升级。\n", targetGenre))
	}
	if len(keepElements) > 0 {
		sb.WriteString("- 重点借鉴原书骨相：" + strings.Join(keepElements, "、") + "\n")
	}
	if len(mutateDirs) > 0 {
		sb.WriteString("- 差异化优化方向：" + strings.Join(mutateDirs, "、") + "\n")
	}
	if customReq != "" {
		sb.WriteString("- 创作者补充要求：" + customReq + "\n")
	}
	return strings.TrimSpace(sb.String())
}

func buildForkBrainstormPrompt(tpl, bookTitle, sourceGenres, dissectionScope, contextText string, cfg map[string]any) string {
	if strings.TrimSpace(tpl) == "" {
		tpl = DefaultForkBrainstormPromptTemplate
	}
	platform, _ := cfg["platform"].(string)
	if platform == "" {
		platform = "番茄小说"
	}
	pitchCount := 3
	if v, ok := cfg["pitchCount"].(float64); ok && int(v) >= 2 && int(v) <= 4 {
		pitchCount = int(v)
	} else if v, ok := cfg["pitchCount"].(int); ok && v >= 2 && v <= 4 {
		pitchCount = v
	}
	if strings.TrimSpace(sourceGenres) == "" {
		sourceGenres = "待按原书内容识别"
	}
	targetGenre, userPickedGenre := resolveForkTargetGenre(cfg, sourceGenres)
	desiredTitle := resolveForkDesiredTitle(cfg)
	var desiredTitleRule string
	if desiredTitle != "" {
		desiredTitleRule = fmt.Sprintf("创作者已自行填写新书名：《%s》。这是最高优先级硬约束：全部 %d 套方案都必须 100%% 紧扣《%s》的字面卖点、主角身份、核心冲突与题材基调来构思（给出 %d 种不同角度的高水准剧情走向与开局切口，且全部完美契合此书名，绝不跑题）；每个方案的 suggestedTitles 第 1 条必须原样保留 \"%s\"（formulaTag 填 \"用户自定书名\"），其余 2~3 条仅作为相近微调参考。", desiredTitle, pitchCount, desiredTitle, pitchCount, desiredTitle)
	} else {
		desiredTitleRule = "创作者未预设书名，请为每套方案配 4 个地道、接地气、像番茄/七猫畅销榜真人作品的商业长篇书名（10~18字，概括全书百万字核心卖点与身份/金手指反差，绝不能拿前几章某个局部场景当整本书名）。"
	}
	if strings.TrimSpace(dissectionScope) == "" {
		dissectionScope = "当前参考内容仅覆盖原书局部开篇章节，严禁将局部开局场景直接当成整本书的总书名或全部世界观。"
	}
	creatorConfig := formatCreatorConfigForFork(cfg, targetGenre, userPickedGenre)
	return renderPromptVars(tpl, map[string]string{
		"book_title":         bookTitle,
		"source_genres":      sourceGenres,
		"target_genre":       targetGenre,
		"platform":           platform,
		"pitch_count":        fmt.Sprintf("%d", pitchCount),
		"desired_title_rule": desiredTitleRule,
		"dissection_scope":   dissectionScope,
		"dissection_context": contextText,
		"creator_config":     creatorConfig,
	})
}
