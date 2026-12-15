// ================================================================
// 拆书系统 V2（朱批）前端类型定义
// ================================================================

export interface DissectionPreviewChapter {
  chapterNo: number
  title: string
  content: string
  wordCount: number
  anomaly?: 'oversized' | 'too_short' | 'announcement' | 'duplicate' | ''
  note?: string
}

export interface DissectionImportPreview {
  detectedTitle: string
  totalWords: number
  chapterCount: number
  anomalyCount: number
  autoSplit: boolean
  warnings: string[]
  chapters: DissectionPreviewChapter[]
}

export interface BookSummary {
  id: number
  title: string
  author: string
  genreTags: string[]
  wordCount: number
  chapterCount: number
  dissectedChapterCount: number
  status: 'IDLE' | 'RUNNING' | 'PARTIAL' | 'DONE'
  hasRawText: boolean
  miniCurve: number[]
  coverSeed: number
  templateCount: number
  reportCount: number
  activeJobId?: number | null
  activeJobProgress?: number | null
  activeJobStage?: string
  linkedNovelId?: number | null
  linkedNovelTitle?: string
  createdAt: string
  updatedAt: string
}

export interface JobPlanInput {
  plan: 'quick' | 'standard' | 'full' | 'custom' | 'extend'
  startNo?: number
  endNo?: number
  modelL1?: string
  modelDeep?: string
  includeReports?: boolean
}

export interface JobEstimate {
  plan: string
  startNo: number
  endNo: number
  targetChapterCount: number
  newChapterCount: number
  estimatedMinutes: number
  estimatedCredits: number
  currentBalance: number
  enoughBalance: boolean
  resolvedModelL1: string
  resolvedModelDeep: string
  batchCount: number
}

export interface BDJobItem {
  id: number
  jobId: number
  stage: 'L1' | 'L2' | 'L3' | 'TPL' | 'REPORT'
  targetKey: string
  status: 'PENDING' | 'RUNNING' | 'DONE' | 'FAILED'
  attempts: number
  errorMsg: string
  creditsUsed: number
  updatedAt: string
}

export interface BDJobSnapshot {
  id: number
  userId: number
  bookId: number
  plan: string
  startNo: number
  endNo: number
  modelL1: string
  modelDeep: string
  includeReports: boolean
  status: 'PENDING' | 'RUNNING' | 'PAUSED' | 'PAUSED_NO_CREDIT' | 'PARTIAL' | 'DONE' | 'FAILED' | 'CANCELLED'
  totalItems: number
  doneItems: number
  failedItems: number
  currentStage: string
  creditsEstimated: number
  creditsUsed: number
  startedAt?: string | null
  finishedAt?: string | null
  createdAt: string
  items: BDJobItem[]
}

export interface ChapterBeat {
  type: string
  text: string
  paraRange: number[]
}

export interface ChapterCardPayload {
  chapterNo: number
  summary: string
  beats: ChapterBeat[]
  function: { primary: string; secondary: string[] }
  characters: { name: string; role: string; action: string; desire: string }[]
  tension: number
  mood: number
  payoff: { type: string; intensity: number; witness: string; summary: string } | null
  hook: { type: string; text: string; strength: number } | null
  foreshadows: { op: 'plant' | 'remind' | 'payoff'; key: string; text: string }[]
  settings: { category: string; name: string; desc: string }[]
  location: string
  deletability: string
  authorIntent: string
}

export interface MarginaliaItem {
  id: string
  paraIndex: number
  kind: '意图' | '技法' | '伏笔' | '爽点' | '节奏' | '钩子' | '金句' | '毒点' | string
  title: string
  note: string
  selectedText?: string
  source: 'ai' | 'user'
  createdAt?: string
}

export interface ExportDissectionInput {
  format: 'docx' | 'md'
  chapterScope: 'all_marked' | 'single' | 'range'
  chapterNo?: number
  startNo?: number
  endNo?: number
  includeOverview: boolean
  includeStructure: boolean
  includeUserMarks: boolean
  includeAIMarginalia: boolean
  includeAICards: boolean
  includeReports: boolean
  proseMode: 'excerpt' | 'full' | 'none'
}

export interface AnalysisGroup {
  key: string
  title: string
  points: string[]
}

export interface UserNoteItem {
  id: string
  paraIndex: number
  selectedText?: string
  question?: string
  content: string
  createdAt: string
}

export interface ChapterListItem {
  id: number
  chapterNo: number
  title: string
  wordCount: number
  cardStatus: 'PENDING' | 'DONE' | 'FAILED'
  annotated: boolean
  summary?: string
  function?: string
  tension: number
  mood: number
  arcName?: string
  arcId?: number
}

export interface ChapterDetail {
  id: number
  bookId: number
  chapterNo: number
  title: string
  wordCount: number
  hasRawText: boolean
  paragraphs: string[]
  cardStatus: string
  annotated: boolean
  card: ChapterCardPayload | null
  cardEdited: boolean
  analysis: AnalysisGroup[]
  marginalia: MarginaliaItem[]
  userNotes: UserNoteItem[]
  annotModel?: string
}

export interface TensionPoint {
  chapterNo: number
  title: string
  tension: number
  mood: number
  function: string
  summary: string
  payoffType?: string
  payoffPower?: number
  hookStrength?: number
  deletability?: string
}

export interface BookDNA {
  oneLineHook: string
  genreTags: string[]
  paceTags: string[]
  readerTarget: string
  coreFormula: string[]
  topPayoffs: string[]
  mainConflicts: string[]
  protagonist: {
    name: string
    archetype: string
    desire: string
    traits: string[]
    behaviorLaw: string
  }
  goldenFinger: {
    name: string
    mechanism: string
    limitation: string
    growthPath: string
    revealRhythm: string
  }
}

export interface GoldenThreePayload {
  summary: string
  firstHookAt: string
  firstPayoffAt: string
  chapters: {
    chapterNo: number
    title: string
    coreTask: string
    sellingPoint: string
    pressureDesign: string
    hookDesign: string
    firstPayoffAt: string
  }[]
  formulaSteps: string[]
}

export interface InsightAdvice {
  title: string
  detail: string
  ifFlowTip?: string
  chapterRef?: number
}

export interface InsightMetrics {
  totalChapters: number
  dissectedChapters: number
  totalWords: number
  avgPayoffInterval: number
  maxSuppressionRun: number
  fillerRatio: number
  climaxChapters: number[]
  payoffCount: number
  foreshadowPaidOffRate: number
}

export interface ArcDTO {
  id: number
  arcIndex: number
  startNo: number
  endNo: number
  name: string
  stage: string
  goal: string
  obstacle: string
  climaxNo: number
  outcome: string
  formula: string
  functions: { chapterNo: number; func: string; note?: string }[]
  deepReviewMd: string
  userAdjusted: boolean
}

export interface PayoffChainDTO {
  id: number
  arcId?: number | null
  name: string
  payoffType: string
  startNo: number
  releaseNo: number
  endNo: number
  suppressionChapters: number
  releaseType: string
  witnessScale: string
  winCost: string
  steps: { phase: string; chapterRange: string; chapterCount: number; action: string }[]
}

export interface OverviewDTO {
  book: BookSummary
  hasInsight: boolean
  dna: BookDNA | null
  goldenThree: GoldenThreePayload | null
  learn: InsightAdvice[]
  avoid: InsightAdvice[]
  metrics: InsightMetrics
  tensionSeries: TensionPoint[]
  arcs: ArcDTO[]
}

export interface StructureDTO {
  chapters: TensionPoint[]
  arcs: ArcDTO[]
  payoffChains: PayoffChainDTO[]
}

export interface CharacterDTO {
  id: number
  name: string
  aliases: string[]
  role: string
  appearances: number[]
  appearanceCount: number
  profile: {
    desire: string
    fear: string
    misjudgment: string
    arc: string
    function: string
  }
  relations: { chapterNo: number; target: string; change: string }[]
}

export interface SettingDTO {
  id: number
  category: string
  name: string
  firstChapterNo: number
  description: string
  constraintNote: string
}

export interface CastDTO {
  totalChapters: number
  characters: CharacterDTO[]
  settings: SettingDTO[]
}

export interface ThreadDTO {
  id: number
  threadKey: string
  category: string
  plantNo: number
  plantDesc: string
  reminds: { chapterNo: number; desc: string }[]
  payoffNo?: number | null
  payoffDesc: string
  span: number
  status: 'PAID_OFF' | 'OPEN' | 'ABANDONED'
  techniqueNote: string
}

export interface ReportKindDef {
  kind: string
  title: string
  description: string
}

export interface ReportDTO {
  id: number
  bookId: number
  kind: string
  title: string
  summaryPoints: string[]
  contentMd: string
  status: 'RUNNING' | 'DONE' | 'ERROR'
  modelId: string
  userEdited: boolean
  errorMsg?: string
  createdAt: string
  updatedAt: string
}

export type TemplateType =
  | 'opening'
  | 'pacing'
  | 'payoff_chain'
  | 'plot_unit'
  | 'character'
  | 'golden_finger'
  | 'scene_craft'

export interface TemplateDTO {
  id: number
  bookId?: number | null
  bookTitle: string
  type: TemplateType
  name: string
  genreTags: string[]
  stageTags: string[]
  original: Record<string, any>
  deorig: Record<string, any>
  residualTerms: string[]
  status: 'DRAFT' | 'CONFIRMED'
  useCount: number
  createdAt: string
  updatedAt: string
}

export interface ForkPitch {
  id: string
  directionName: string
  targetGenre: string
  oneLineHook: string
  protagonistSetup: string
  goldenFingerMutation: string
  borrowedSkeleton: string
  goldenThreeChapters: string
  satisfactionEngine: string
  differentiationCheck: string
  suggestedTitles: { title: string; formulaTag: string; hookNote: string }[]
}

export interface ForkSessionDTO {
  id: number
  bookId: number
  config: Record<string, any>
  templateIds: number[]
  pitches: ForkPitch[]
  selectedPitchId: string
  draftTitle: string
  draftDescription: string
  createdNovelId?: number | null
  createdNovelTitle: string
  createdAt: string
  updatedAt: string
}

export const TEMPLATE_TYPE_META: Record<TemplateType, { label: string; desc: string }> = {
  opening: { label: '开局模板', desc: '黄金三章任务分配、卖点抛出与首钩公式' },
  pacing: { label: '节奏模板', desc: '章节功能序列、张力波形与关键转折' },
  payoff_chain: { label: '爽点链路', desc: '埋设→压抑→蓄力→释放→余波→升级全链' },
  plot_unit: { label: '剧情单元', desc: '目标、阻碍、信息差、破局与新危机骨架' },
  character: { label: '人设模板', desc: '欲望、恐惧、误判、弧光与叙事定位' },
  golden_finger: { label: '金手指设计', desc: '机制、代价限制、升级路径与暴露节奏' },
  scene_craft: { label: '场景技法', desc: '触发条件、展开步骤与常见避坑写法' },
}
