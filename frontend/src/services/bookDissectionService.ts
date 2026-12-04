/**
 * 拆书研究系统 - 数据服务层
 *
 * 数据结构对齐 docs/拆书系统设计.md 的后端表设计（24节），
 * 当前用 localStorage，后续迁移 API 时只需替换服务实现。
 */

// ════════════════════════════════════════════════════════════════
// 类型定义（对齐文档 24 节后端表）
// ════════════════════════════════════════════════════════════════

/** 参考作品（book_dissection_sources） */
export interface DissectionSource {
  id: string
  title: string
  author?: string
  genre: string[]             // 玄幻/修仙/都市/末世/星际...
  subGenre?: string
  platformStyle?: string      // 七猫/番茄/起点...
  readerTarget?: string
  mainSatisfactionPoints: string[]  // 主要爽点
  mainConflictTypes: string[]       // 主要矛盾类型
  paceTags: string[]                // 节奏标签
  protagonistType?: string
  antagonistType?: string
  relationshipType?: string
  allowReferencePool: boolean       // 是否允许进入引用池
  notes?: string
  createdAt: string
  updatedAt: string
}

/** 参考章节（book_dissection_chapters） */
export interface DissectionChapter {
  id: string
  sourceId: string
  chapterNumber: number
  chapterTitle: string
  chapterRef: string          // 如：第12章
  rawText: string
  wordCount: number
  unitLabel?: string          // 如：开局1-10章
  dissectionStatus: 'PENDING' | 'DISSECTING' | 'AI_DONE' | 'CONFIRMED' | 'ASSET_EXTRACTED'
  createdAt: string
}

/** 15层拆解结果 */
export interface Layers15 {
  surfacePlot?: string         // ① 表层剧情
  authorIntent?: string        // ② 作者意图
  chapterFunction?: string     // ③ 章节功能
  conflictStructure?: string   // ④ 冲突结构
  characterDesires?: string    // ⑤ 人物欲望
  antagonistPlan?: string      // ⑥ 反派/阻碍方计划
  informationGap?: string      // ⑦ 信息差结构
  satisfactionDesign?: string  // ⑧ 爽点设计
  emotionCurve?: string        // ⑨ 情绪曲线
  foreshadowing?: string       // ⑩ 伏笔与回收
  sceneTechniques?: string     // ⑪ 场景技巧
  chapterHook?: string         // ⑫ 章节钩子
  deletabilityCheck?: string   // ⑬ 可删除性检查
  reusableFormula?: string     // ⑭ 可复用公式
  migrationAdvice?: string     // ⑮ 迁移建议
}

export type LayerKey = keyof Layers15
export type DepthTier = 'quick' | 'standard' | 'deep'

/** 拆解记录（book_dissection_records） */
export interface DissectionRecord {
  id: string
  sourceId: string
  chapterId: string
  rangeType: 'SINGLE' | 'CONTINUOUS'  // 单章/连续
  rangeLabel?: string                 // 如：开局1-10章
  depth: DepthTier
  modelId: string
  layers: Layers15
  humanNotes?: string
  confirmStatus: 'PENDING' | 'CONFIRMED' | 'REJECTED'
  createdAt: string
  updatedAt: string
}

/** 整书/连续章节拆解文档（book_dissection_documents） */
export interface DissectionDocument {
  id: string
  sourceId: string
  optionKey: string
  optionLabel: string
  title: string
  chapterIds: string[]
  chapterRange: string
  contextTokenEstimate: number
  content: string
  status: 'RUNNING' | 'DONE' | 'ERROR'
  error?: string
  modelId: string
  createdAt: string
  updatedAt: string
}

/** 剧情单元（book_plot_units） */
export interface PlotUnit {
  id: string
  sourceRecordId: string
  name: string
  unitType: string                      // 开局入局/低估反转/规则压制/资源争夺...
  genreTags: string[]
  stageTags: string[]                   // 适用阶段
  coreSatisfaction: string              // 核心爽点
  emotionCurve?: string
  structureSteps: string[]              // 剧情链路步骤
  requiredRoles: string[]               // 必要人物配置
  requiredRules?: string
  antagonistAction?: string
  protagonistSolution?: string
  variants?: string
  failurePatterns?: string
  abstractFormula: string
  deOriginalizedLevel: 'RAW' | 'PARTIAL' | 'FULL'  // 去原作化程度
  referenceStrength: 'LIGHT' | 'MEDIUM' | 'STRONG'
  confirmStatus: 'DRAFT' | 'CONFIRMED' | 'REFERENCE_POOL'
  weight: number
  createdAt: string
  updatedAt: string
}

/**
 * 节奏模板 — 从连续章节抽出，直接用于章纲骨架
 * 这是「节奏对标」的核心产物
 */
export interface PacingTemplate {
  id: string
  sourceId: string
  name: string                // 如："都市神豪开局30章节奏"
  genre: string[]
  stage: string               // 适用阶段：开局/卷中/高潮/结尾
  chapterRange: string        // 如："第1-30章"
  totalChapters: number
  /** 每章功能标注，key 为章节序号偏移(1-base) */
  chapterFunctions: { offset: number; func: string; note?: string }[]
  /** 压抑/释放波形摘要 */
  tensionWave: string         // 如："2铺垫→3压抑→1转机→1爆发→1余波→2升级"
  pacingRhythm: string        // 自由描述节奏感
  keyTurningPoints: string[]  // 关键转折点列表
  confirmStatus: 'DRAFT' | 'CONFIRMED' | 'REFERENCE_POOL'
  createdAt: string
  updatedAt: string
}

/**
 * 爽点链路 — 跨章爽点引擎，带量化指标
 * AI最缺的就是"压抑多久再释放"这个判断
 */
export interface SatisfactionChain {
  id: string
  sourceId: string
  name: string                // 如："规则压制→公开反转链路"
  genre: string[]
  coreType: string            // 打脸/旧伏笔爆发/绝境翻盘...
  /** 链路步骤：埋设→压抑→蓄力→释放→余波→升级 */
  steps: {
    phase: '埋设' | '压抑' | '蓄力' | '释放' | '余波' | '升级'
    chapterCount: number      // 该阶段持续几章
    description: string
    keyAction: string
  }[]
  suppressionChapters: number  // 压抑阶段共几章（AI最容易做错）
  releaseType: '单次' | '分段'  // 一次性爽还是分段释放
  witnessScale: '个人' | '小群' | '公开大场面'
  winCost: string             // 赢了之后付出什么代价/引出什么新麻烦
  canBeMigrated: boolean
  migrationNotes?: string
  confirmStatus: 'DRAFT' | 'CONFIRMED' | 'REFERENCE_POOL'
  createdAt: string
  updatedAt: string
}

// ════════════════════════════════════════════════════════════════
// 15 层拆解定义（对齐文档 4.2 节）
// ════════════════════════════════════════════════════════════════

export interface LayerDef {
  key: LayerKey
  label: string
  tier: DepthTier      // 属于哪个深度档
  icon: string
  color: string
  prompt: string
}

export const LAYER_DEFS: LayerDef[] = [
  {
    key: 'surfacePlot',
    label: '① 表层剧情',
    tier: 'quick',
    icon: '📋',
    color: '#3b82f6',
    prompt: `只记录这一章"发生了什么"，要短，不分析。用2-4句话概括主要事件流程，格式：事件→主角反应→结果。`,
  },
  {
    key: 'chapterFunction',
    label: '② 章节功能',
    tier: 'quick',
    icon: '🎯',
    color: '#8b5cf6',
    prompt: `记录本章在长线结构中的位置。从以下选主功能和副功能：
入局/设定落地/规则展示/低估主角/压抑积累/小试能力/反派出招/主角破局/关系变化/伏笔提醒/伏笔回收/小高潮/余波处理/新地图开启/新危机钩子。

输出格式：
主功能：xxx
副功能：xxx`,
  },
  {
    key: 'conflictStructure',
    label: '③ 冲突结构',
    tier: 'quick',
    icon: '⚔️',
    color: '#ef4444',
    prompt: `拆冲突表层和底层，逐项填写：
- 冲突双方：
- 表层冲突：双方明面上争什么
- 底层利益：真正的利益博弈是什么
- 规则压力：
- 失败代价：主角若失败会怎样
- 谁占主动：
- 谁误判了谁：
- 冲突是否可升级：`,
  },
  {
    key: 'satisfactionDesign',
    label: '④ 爽点设计',
    tier: 'quick',
    icon: '⚡',
    color: '#f59e0b',
    prompt: `拆爽点如何成立，逐项填写：
- 爽点类型：被低估反转/规则反杀/身份压制/信息差打脸/群像震惊/旧伏笔爆发/绝境翻盘/反派破防/关系反转/公开审判/资源争夺/暗中布局
- 前置压抑：
- 释放方式：
- 见证者：
- 后果：
- 是否延迟释放：
- 是否引出新威胁：`,
  },
  {
    key: 'chapterHook',
    label: '⑤ 章节钩子',
    tier: 'quick',
    icon: '🪝',
    color: '#06b6d4',
    prompt: `拆结尾为什么让人想看下一章：
- 钩子类型：新危机/新人物/新身份/新规则/新误会/新证据/反派后手/情绪未完成/选择压力
- 钩子指向：
- 读者最想知道的问题：
- 是否空钩子：
- 下一章必须承接什么：`,
  },
  {
    key: 'authorIntent',
    label: '⑥ 作者意图',
    tier: 'standard',
    icon: '🎨',
    color: '#8b5cf6',
    prompt: `回答：作者为什么安排这些事件？每个主要事件服务了哪些目的？

从以下选择并编号列出3-6个意图：
- 展示主角能力
- 制造压抑/憋屈
- 引出新势力/新人物
- 埋下规则/设定
- 推进主线任务
- 改变人物关系
- 埋伏笔/提醒伏笔
- 制造爽点/打脸
- 转移矛盾焦点
- 换地图准备`,
  },
  {
    key: 'characterDesires',
    label: '⑦ 人物欲望',
    tier: 'standard',
    icon: '👥',
    color: '#10b981',
    prompt: `拆每个关键人物（至少主角+主要阻碍者+关键配角），逐人填写：

【人物A】
- 想要什么：
- 害怕失去什么：
- 为什么现在行动：
- 知道什么：
- 误判了什么：
- 本章做了什么选择：
- 这选择暴露了什么性格：

【人物B】
...`,
  },
  {
    key: 'informationGap',
    label: '⑧ 信息差结构',
    tier: 'standard',
    icon: '🔍',
    color: '#ec4899',
    prompt: `拆信息在不同对象之间的分布：
- 读者知道什么：
- 主角知道什么：
- 反派知道什么：
- 配角知道什么：
- 谁隐瞒了什么：
- 谁误解了什么：
- 哪个信息差制造爽点：
- 哪个信息差制造悬念：`,
  },
  {
    key: 'foreshadowing',
    label: '⑨ 伏笔与回收',
    tier: 'standard',
    icon: '🔗',
    color: '#6366f1',
    prompt: `标本章所有伏笔（新埋/旧提醒/旧加深/旧误导/旧回收），每条写：

【伏笔X】
- 类型：道具/身份/能力/规则/地图/关系/反派/世界观/情绪/台词
- 表层作用：
- 真实作用（推测）：
- 回收窗口：
- 是真伏笔还是气氛描写：

如果是旧伏笔回收，标注【✓回收】`,
  },
  {
    key: 'reusableFormula',
    label: '⑩ 可复用公式',
    tier: 'standard',
    icon: '🧩',
    color: '#f59e0b',
    prompt: `把章节压缩为抽象公式。

要求：
- 必须去掉人名/地名/专有设定/特殊道具名/原作独有剧情
- 只保留结构
- 格式：A环节 → B环节 → C环节...

示例：
进入新环境 → 规则低估 → 小反派借权压制 → 主角暂不解释 → 公开测试反转 → 群像震惊 → 更高层敌人注意`,
  },
  {
    key: 'antagonistPlan',
    label: '⑪ 反派计划',
    tier: 'deep',
    icon: '🎭',
    color: '#ef4444',
    prompt: `拆反派/阻碍方行动（如果本章有）：
- 本章目标：
- 如果主角不出现，计划会怎么发展：
- 主角破坏了哪部分利益：
- 使用的手段：
- 为什么认为自己会赢：
- 失败后是否有后手：
- 失败有没有代价：`,
  },
  {
    key: 'emotionCurve',
    label: '⑫ 情绪曲线',
    tier: 'deep',
    icon: '📈',
    color: '#06b6d4',
    prompt: `拆读者情绪变化：
- 开章情绪：
- 中段情绪：
- 高点情绪：
- 结尾情绪：
- 情绪关键词（如：憋屈/期待/爽/震惊/紧张）：
- 是否压抑：
- 是否释放：
- 是否留悬念：`,
  },
  {
    key: 'sceneTechniques',
    label: '⑬ 场景技巧',
    tier: 'deep',
    icon: '🎬',
    color: '#8b5cf6',
    prompt: `拆本章用到的可复用场景写法（对话试探/公开羞辱/暗中布局/规则压迫/群像反应/关键道具出现/旧人情调用/反派设局/主角反制/感情态度变化），每个写：

【技巧X】
- 触发条件：
- 展开步骤：
- 成功原因：
- 常见失败写法：`,
  },
  {
    key: 'deletabilityCheck',
    label: '⑭ 可删除性检查',
    tier: 'deep',
    icon: '🗑️',
    color: '#64748b',
    prompt: `回答：如果删掉本章会损失什么？

从以下选择并说明：
- 损失主线推进
- 损失人物关系变化
- 损失伏笔铺垫
- 损失规则展示
- 损失情绪释放
- 损失反派行动
- 损失换地图准备

如果几乎不损失，明确指出这可能是水章，不应作为优质结构进入引用池。`,
  },
  {
    key: 'migrationAdvice',
    label: '⑮ 迁移建议',
    tier: 'deep',
    icon: '🔄',
    color: '#10b981',
    prompt: `回答：
- 这个结构适合哪些题材：
- 适合长篇哪个阶段：
- 需要什么人物配置：
- 迁移到新作品时哪些必须替换：
- 哪些部分不能用：`,
  },
]

/** 根据深度档获取要拆的层 */
export const getLayersByDepth = (depth: DepthTier): LayerDef[] => {
  if (depth === 'quick') return LAYER_DEFS.filter(d => d.tier === 'quick')
  if (depth === 'standard') return LAYER_DEFS.filter(d => d.tier === 'quick' || d.tier === 'standard')
  return LAYER_DEFS // deep = all 15
}

// ════════════════════════════════════════════════════════════════
// localStorage 持久化
// ════════════════════════════════════════════════════════════════

const SOURCES_KEY = 'bd_sources_v2'
const CHAPTERS_KEY = 'bd_chapters_v2'
const RECORDS_KEY = 'bd_records_v2'
const DOCUMENTS_KEY = 'bd_documents_v1'
const UNITS_KEY = 'bd_units_v2'

const read = <T>(key: string): T[] => {
  try { return JSON.parse(localStorage.getItem(key) || '[]') } catch { return [] }
}
const write = <T>(key: string, data: T[]) => localStorage.setItem(key, JSON.stringify(data))

// ──────────────────────────────────────────────────────────────
// 参考作品服务
// ──────────────────────────────────────────────────────────────

export const sourceService = {
  getAll: (): DissectionSource[] => read(SOURCES_KEY),
  getById: (id: string): DissectionSource | undefined => sourceService.getAll().find(s => s.id === id),
  save: (s: DissectionSource) => {
    const rest = sourceService.getAll().filter(x => x.id !== s.id)
    write(SOURCES_KEY, [s, ...rest])
  },
  delete: (id: string) => {
    // 记录被级联删除的拆解记录 id，用于清理引用它们的剧情单元
    const removedRecordIds = new Set(recordService.getAll().filter(r => r.sourceId === id).map(r => r.id))
    write(SOURCES_KEY, sourceService.getAll().filter(x => x.id !== id))
    // 级联删除章节、记录和文档
    write(CHAPTERS_KEY, chapterService.getAll().filter(c => c.sourceId !== id))
    write(RECORDS_KEY, recordService.getAll().filter(r => r.sourceId !== id))
    write(DOCUMENTS_KEY, documentService.getAll().filter(d => d.sourceId !== id))
    // 级联删除引用已删记录的剧情单元
    if (removedRecordIds.size > 0) {
      write(UNITS_KEY, unitService.getAll().filter(u => !removedRecordIds.has(u.sourceRecordId)))
    }
    // 级联删除该作品的节奏模板、爽点链路
    write(PACING_KEY, pacingService.getAll().filter(p => p.sourceId !== id))
    write(CHAIN_KEY, chainService.getAll().filter(c => c.sourceId !== id))
    write('bd_brainstorms_v1', read<{ sourceId: string }>('bd_brainstorms_v1').filter(b => b.sourceId !== id))
  },
}

// ──────────────────────────────────────────────────────────────
// 章节服务
// ──────────────────────────────────────────────────────────────

export const chapterService = {
  getAll: (): DissectionChapter[] => read(CHAPTERS_KEY),
  getBySource: (sourceId: string): DissectionChapter[] =>
    chapterService.getAll().filter(c => c.sourceId === sourceId).sort((a, b) => a.chapterNumber - b.chapterNumber),
  getById: (id: string): DissectionChapter | undefined => chapterService.getAll().find(c => c.id === id),
  save: (c: DissectionChapter) => {
    const rest = chapterService.getAll().filter(x => x.id !== c.id)
    write(CHAPTERS_KEY, [c, ...rest])
  },
  delete: (id: string) => {
    // 记录被级联删除的拆解记录 id，用于清理引用它们的剧情单元
    const removedRecordIds = new Set(recordService.getAll().filter(r => r.chapterId === id).map(r => r.id))
    write(CHAPTERS_KEY, chapterService.getAll().filter(x => x.id !== id))
    // 级联删除记录
    write(RECORDS_KEY, recordService.getAll().filter(r => r.chapterId !== id))
    // 级联删除引用已删记录的剧情单元
    if (removedRecordIds.size > 0) {
      write(UNITS_KEY, unitService.getAll().filter(u => !removedRecordIds.has(u.sourceRecordId)))
    }
  },
}

// ──────────────────────────────────────────────────────────────
// 拆解记录服务
// ──────────────────────────────────────────────────────────────

export const recordService = {
  getAll: (): DissectionRecord[] => read(RECORDS_KEY),
  getByChapter: (chapterId: string): DissectionRecord[] =>
    recordService.getAll().filter(r => r.chapterId === chapterId).sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime()),
  getById: (id: string): DissectionRecord | undefined => recordService.getAll().find(r => r.id === id),
  save: (r: DissectionRecord) => {
    const rest = recordService.getAll().filter(x => x.id !== r.id)
    write(RECORDS_KEY, [r, ...rest].slice(0, 200)) // 最多200条
  },
  delete: (id: string) => write(RECORDS_KEY, recordService.getAll().filter(x => x.id !== id)),
}

// ──────────────────────────────────────────────────────────────
// 拆解文档服务
// ──────────────────────────────────────────────────────────────

export const documentService = {
  getAll: (): DissectionDocument[] => read(DOCUMENTS_KEY),
  getBySource: (sourceId: string): DissectionDocument[] =>
    documentService.getAll()
      .filter(d => d.sourceId === sourceId)
      .sort((a, b) => new Date(b.updatedAt).getTime() - new Date(a.updatedAt).getTime()),
  getById: (id: string): DissectionDocument | undefined => documentService.getAll().find(d => d.id === id),
  save: (d: DissectionDocument) => {
    const rest = documentService.getAll().filter(x => x.id !== d.id)
    write(DOCUMENTS_KEY, [d, ...rest].slice(0, 300))
  },
  delete: (id: string) => write(DOCUMENTS_KEY, documentService.getAll().filter(x => x.id !== id)),
}

// ──────────────────────────────────────────────────────────────
// 剧情单元服务
// ──────────────────────────────────────────────────────────────

export const unitService = {
  getAll: (): PlotUnit[] => read(UNITS_KEY),
  getById: (id: string): PlotUnit | undefined => unitService.getAll().find(u => u.id === id),
  save: (u: PlotUnit) => {
    const rest = unitService.getAll().filter(x => x.id !== u.id)
    write(UNITS_KEY, [u, ...rest])
  },
  delete: (id: string) => write(UNITS_KEY, unitService.getAll().filter(x => x.id !== id)),
}

// ──────────────────────────────────────────────────────────────
// 节奏模板 & 爽点链路服务
// ──────────────────────────────────────────────────────────────

const PACING_KEY = 'bd_pacing_v2'
const CHAIN_KEY  = 'bd_chains_v2'

export const pacingService = {
  getAll: (): PacingTemplate[] => read(PACING_KEY),
  getBySource: (sourceId: string): PacingTemplate[] =>
    pacingService.getAll().filter(p => p.sourceId === sourceId),
  save: (p: PacingTemplate) => {
    const rest = pacingService.getAll().filter(x => x.id !== p.id)
    write(PACING_KEY, [p, ...rest])
  },
  delete: (id: string) => write(PACING_KEY, pacingService.getAll().filter(x => x.id !== id)),
  promote: (id: string) => {
    const p = pacingService.getAll().find(x => x.id === id)
    if (p) pacingService.save({ ...p, confirmStatus: 'REFERENCE_POOL', updatedAt: new Date().toISOString() })
  },
}

export const chainService = {
  getAll: (): SatisfactionChain[] => read(CHAIN_KEY),
  getBySource: (sourceId: string): SatisfactionChain[] =>
    chainService.getAll().filter(c => c.sourceId === sourceId),
  save: (c: SatisfactionChain) => {
    const rest = chainService.getAll().filter(x => x.id !== c.id)
    write(CHAIN_KEY, [c, ...rest])
  },
  delete: (id: string) => write(CHAIN_KEY, chainService.getAll().filter(x => x.id !== id)),
  promote: (id: string) => {
    const c = chainService.getAll().find(x => x.id === id)
    if (c) chainService.save({ ...c, confirmStatus: 'REFERENCE_POOL', updatedAt: new Date().toISOString() })
  },
}

// ════════════════════════════════════════════════════════════════
// 节奏对标 & 爽点链路 的 AI 提取提示词
// ════════════════════════════════════════════════════════════════

export const PACING_EXTRACT_PROMPT = `你是一个网文节奏分析专家。分析以下连续章节内容，提取可复用的节奏模板。

要求输出以下内容（严格按格式）：

【节奏波形】
用"X章功能→X章功能→..."描述整体节奏，如：2铺垫→3压抑→1转机→1爆发→1余波→2升级

【每章功能】
第1章：[功能]（入局/设定落地/规则展示/低估主角/压抑积累/小试能力/反派出招/主角破局/关系变化/伏笔提醒/伏笔回收/小高潮/余波处理/新地图开启/新危机钩子）
第2章：...
（每章一行）

【关键转折点】
- 第X章：[转折内容]
（标出2-4个关键节点）

【节奏感总结】
用2-3句话描述这段剧情的节奏特点，以及AI生成章纲时应如何借鉴。

注意：去掉所有原作人物名、地名、专有设定，只描述结构功能。`

export const CHAIN_EXTRACT_PROMPT = `你是一个网文爽点结构专家。分析以下章节内容，提取其中的爽点链路（跨章爽点引擎）。

要求输出以下内容（严格按格式）：

【爽点类型】
（被低估反转/规则反杀/信息差打脸/旧伏笔爆发/绝境翻盘/反派破防/群像震惊/其他）

【链路步骤】
埋设阶段（X章）：[描述：如何埋下伏笔/低估/压力]
压抑阶段（X章）：[描述：如何积累憋屈感，读者为什么不爽]
蓄力阶段（X章）：[描述：转机/关键信息出现，但还没爆]
释放阶段（X章）：[描述：爽点如何爆发，是一次性还是分段]
余波阶段（X章）：[描述：群像反应/关系变化/短暂喘息]
升级阶段（X章）：[描述：赢了之后引出的更大威胁/麻烦]

【量化指标】
压抑章数：X章（从开始压抑到释放共几章）
释放方式：单次/分段
见证规模：个人/小群/公开大场面
代价/新麻烦：赢了之后付出什么或引出什么

【迁移说明】
这个爽点链路可以被哪些题材、哪个故事阶段使用？迁移时需要注意什么？

注意：去掉原作专名，只保留结构描述。`

// ════════════════════════════════════════════════════════════════
// AI 流式分析
// ════════════════════════════════════════════════════════════════

export const streamLayerAnalysis = async (
  rawText: string,
  layerKey: LayerKey,
  modelId: string,
  onChunk: (delta: string) => void,
  signal?: AbortSignal
): Promise<void> => {
  const layerDef = LAYER_DEFS.find(d => d.key === layerKey)
  if (!layerDef) return

  const token = localStorage.getItem('token')
  const response = await fetch('/api/ai/chat-stream', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
    },
    body: JSON.stringify({
      model: modelId,
      messages: [{ role: 'user', content: `${layerDef.prompt}\n\n【章节内容】\n${rawText}` }],
    }),
    signal,
  })

  if (!response.ok) throw new Error(`分析失败 (HTTP ${response.status})`)

  const reader = response.body?.getReader()
  const decoder = new TextDecoder()
  let buffer = ''

  if (!reader) return

  /** 返回 true 表示收到 [DONE]，应停止读取 */
  const processLine = (line: string): boolean => {
    const trimmed = line.trim()
    if (!trimmed.startsWith('data:')) return false
    const data = trimmed.slice(5).trim()
    if (data === '[DONE]') return true
    try {
      const json = JSON.parse(data)
      const delta = json.choices?.[0]?.delta?.content || json.content || ''
      if (delta) onChunk(delta)
    } catch { /* 忽略不完整 chunk */ }
    return false
  }

  try {
    while (true) {
      const { done, value } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })
      const lines = buffer.split('\n')
      buffer = lines.pop() || ''
      let sawDone = false
      for (const line of lines) {
        if (processLine(line)) {
          sawDone = true
          break
        }
      }
      if (sawDone) break
    }
    if (buffer.trim()) processLine(buffer)
  } finally {
    // 关闭底层连接，避免连接泄漏（对已完成的流是 no-op）
    try {
      await reader.cancel()
    } catch {
      // ignore closed reader
    }
  }
}
