import type { DissectionChapter, DissectionDocument, DissectionSource } from './bookDissectionService'

export interface BenchmarkCandidateTitle {
  title: string
  formulaTag?: string
  hookNote?: string
}

export interface BenchmarkPitch {
  id: string
  directionName: string
  targetGenre: string
  oneLineHook: string
  suggestedTitles: BenchmarkCandidateTitle[]
  selectedTitle: string
  borrowedSkeleton: string
  protagonistSetup: string
  goldenFingerMutation: string
  goldenThreeChapters: string
  satisfactionEngine: string
  differentiationCheck: string
  coreIdeaForNovel: string
}

export interface BenchmarkGeneratorConfig {
  platform: string
  targetGenres: string[]
  keepElements: string[]
  mutateDirections: string[]
  customRequirement: string
  pitchCount: number
  selectedDocIds: string[]
}

export interface DissectionBrainstormSession {
  id: string
  sourceId: string
  sourceTitle: string
  config: BenchmarkGeneratorConfig
  pitches: BenchmarkPitch[]
  selectedPitchId?: string
  draftTitle?: string
  draftDescription?: string
  createdNovelId?: number
  createdNovelTitle?: string
  createdAt: string
  updatedAt: string
}

export const BENCHMARK_PLATFORMS = [
  '番茄小说（快节奏高概念）',
  '七猫中文网（强冲突强情绪）',
  '起点中文网（重设定长线发育）',
  '飞卢风格（极限脑洞/无敌爽）',
  '通用商业网文',
]

export const BENCHMARK_GENRES = [
  '都市脑洞',
  '高武 / 全民转职',
  '末世囤货',
  '规则怪谈',
  '穿书反派',
  '玄幻脑洞',
  '修仙苟道',
  '系统神豪',
  '历史架空',
  '科幻星际',
  '悬疑推理',
  '古言大女主 / 宅斗',
]

export const BENCHMARK_KEEP_ELEMENTS = [
  '黄金三章开局钩子',
  '核心外挂 / 金手指机制',
  '信息差与误解迪化爽点',
  '压抑→反转爽点节奏',
  '反派 / 势力博弈结构',
  '世界规则与代价感',
]

export const BENCHMARK_MUTATE_DIRECTIONS = [
  '跨题材土壤嫁接',
  '主角人设反转（利己/老六/苟道）',
  '金手指变异升级',
  '开局提速（首章直接引爆）',
  '规避原书毒点与降智',
  '强化群像震惊与情绪拉扯',
]

export const BENCHMARK_QUICK_REQUIREMENTS = [
  '主角开局处于底层绝境，反派贴脸欺压，第一章直接亮出底牌反制',
  '保留原书底层多巴胺机制，但彻底更换世界观与职业体系，禁止换皮',
  '主角性格偏冷静利己老六，反派智商在线，靠信息差与规则漏洞破局',
  '节奏拉满，前三章完成压抑、底牌初现、初次公开反转打脸与新危机钩子',
  '削弱感情线拖沓，专注事业/升级/资源掠夺主线',
]

export const NOVEL_PLAN_PRESETS = [
  { label: '轻快中短篇', chapters: 100, volumes: 2, wordsPerChapter: 2200 },
  { label: '标准商业长篇', chapters: 300, volumes: 3, wordsPerChapter: 2200 },
  { label: '宏大长篇连载', chapters: 600, volumes: 6, wordsPerChapter: 2500 },
]

export const BRAINSTORMS_STORAGE_KEY = 'bd_brainstorms_v1'

const readSessions = (): DissectionBrainstormSession[] => {
  try {
    return JSON.parse(localStorage.getItem(BRAINSTORMS_STORAGE_KEY) || '[]')
  } catch {
    return []
  }
}

const writeSessions = (sessions: DissectionBrainstormSession[]) => {
  localStorage.setItem(BRAINSTORMS_STORAGE_KEY, JSON.stringify(sessions.slice(0, 120)))
}

export const brainstormService = {
  getAll: (): DissectionBrainstormSession[] => readSessions(),
  getBySource: (sourceId: string): DissectionBrainstormSession[] =>
    readSessions()
      .filter(item => item.sourceId === sourceId)
      .sort((a, b) => new Date(b.updatedAt).getTime() - new Date(a.updatedAt).getTime()),
  getById: (id: string): DissectionBrainstormSession | undefined =>
    readSessions().find(item => item.id === id),
  save: (session: DissectionBrainstormSession) => {
    const rest = readSessions().filter(item => item.id !== session.id)
    writeSessions([session, ...rest])
  },
  delete: (id: string) => {
    writeSessions(readSessions().filter(item => item.id !== id))
  },
  deleteBySource: (sourceId: string) => {
    writeSessions(readSessions().filter(item => item.sourceId !== sourceId))
  },
  markNovelCreated: (sessionId: string, novelId: number, novelTitle: string) => {
    const existing = brainstormService.getById(sessionId)
    if (!existing) return
    brainstormService.save({
      ...existing,
      createdNovelId: novelId,
      createdNovelTitle: novelTitle,
      updatedAt: new Date().toISOString(),
    })
  },
}

const PRIORITY_DOC_KEYS = [
  'golden_three',
  'conflict_unit',
  'main_plot',
  'writing_style',
  'worldbuilding',
  'character',
  'faction_game',
  'if_flow',
  'author_intent',
  'theme',
  'sub_plot',
  'foreshadowing',
  'anti_ai',
]

export const pickDefaultDocIds = (docs: DissectionDocument[]): string[] => {
  const doneDocs = docs.filter(d => d.status === 'DONE' && d.content.trim())
  if (doneDocs.length === 0) return []
  const preferred = doneDocs.filter(d =>
    ['golden_three', 'main_plot', 'conflict_unit', 'writing_style', 'character', 'worldbuilding', 'if_flow'].includes(d.optionKey),
  )
  return (preferred.length > 0 ? preferred : doneDocs).slice(0, 6).map(d => d.id)
}

export const buildBenchmarkDissectionContext = (
  source: DissectionSource,
  documents: DissectionDocument[],
  chapters: DissectionChapter[],
  selectedDocIds: string[],
): { contextText: string; modeLabel: string } => {
  const doneDocs = documents.filter(d => d.status === 'DONE' && d.content.trim())
  const chosenDocs = doneDocs
    .filter(d => selectedDocIds.includes(d.id))
    .sort((a, b) => {
      const ia = PRIORITY_DOC_KEYS.indexOf(a.optionKey)
      const ib = PRIORITY_DOC_KEYS.indexOf(b.optionKey)
      return (ia === -1 ? 99 : ia) - (ib === -1 ? 99 : ib)
    })

  if (chosenDocs.length > 0) {
    const maxTotalChars = 24000
    const perDocBudget = Math.max(1800, Math.floor(maxTotalChars / chosenDocs.length))
    const parts: string[] = []
    let used = 0

    for (const doc of chosenDocs) {
      const remaining = maxTotalChars - used
      if (remaining <= 400) break
      const budget = Math.min(perDocBudget, remaining)
      const snippet = doc.content.trim().slice(0, budget)
      parts.push(`【拆解维度：${doc.optionLabel}（${doc.chapterRange}）】\n${snippet}`)
      used += snippet.length
    }

    return {
      contextText: `【参考原著】《${source.title}》\n\n${parts.join('\n\n')}`,
      modeLabel: `已引用 ${chosenDocs.length} 份拆解报告`,
    }
  }

  const sampledChapters = chapters.slice(0, 4)
  if (sampledChapters.length > 0) {
    const parts = sampledChapters.map(ch => {
      const snippet = ch.rawText.trim().slice(0, 3200)
      return `【第${ch.chapterNumber}章 ${ch.chapterTitle || ''}】\n${snippet}`
    })
    return {
      contextText: `【参考原著】《${source.title}》（尚无拆解报告，以下为开篇章节原文抽样，请先自行逆向提炼其卖点、开局钩子与爽点机制，再做跨界对标改写）\n\n${parts.join('\n\n')}`,
      modeLabel: `已抽取前 ${sampledChapters.length} 章原文`,
    }
  }

  return {
    contextText: `【参考原著】《${source.title}》`,
    modeLabel: '仅基于作品名与自定义要求',
  }
}

export const extractDissectionFormulaSummary = (
  documents: DissectionDocument[],
  selectedDocIds: string[],
): string => {
  const doneDocs = documents.filter(d => d.status === 'DONE' && d.content.trim())
  const targets = selectedDocIds.length > 0
    ? doneDocs.filter(d => selectedDocIds.includes(d.id))
    : doneDocs
  if (targets.length === 0) return ''

  const picked: string[] = []
  for (const doc of targets) {
    const sectionMatches = doc.content.match(
      /(?:^|\n)(?:【|#{1,3}\s*)(?:总览结论|可迁移公式|爽点节奏|跨章结构链路|如果流优化|作者意图)[^]*?(?=\n(?:【|#{1,3}\s*)|$)/g,
    )
    const excerpt = sectionMatches && sectionMatches.length > 0
      ? sectionMatches.slice(0, 2).join('\n').trim().slice(0, 460)
      : doc.content.trim().slice(0, 360)
    if (excerpt) {
      picked.push(`- [${doc.optionLabel}] ${excerpt.replace(/\n{2,}/g, '\n')}`)
    }
    if (picked.join('\n').length > 1600) break
  }

  if (picked.length === 0) return ''
  return `【对标拆书结构参考（去原作化骨架）】\n${picked.join('\n')}`
}

export const buildBenchmarkBrainstormPrompt = (
  source: DissectionSource,
  contextText: string,
  config: BenchmarkGeneratorConfig,
): string => {
  const genreLine = config.targetGenres.length > 0
    ? config.targetGenres.join('、')
    : '保持原书大类或自由跨界到最有商业爆发力的热门赛道'
  const keepLine = config.keepElements.length > 0
    ? config.keepElements.join('、')
    : '底层多巴胺驱动机制与黄金三章钩子'
  const mutateLine = config.mutateDirections.length > 0
    ? config.mutateDirections.join('、')
    : '彻底剥离原作人物/地名/专有设定，做高概念变异升级'
  const customLine = config.customRequirement.trim() || '无额外指定，请发挥金牌主编创意给出高转化差异化方案'

  return `你是深谙番茄、七猫、起点、飞卢爆款规律的白金级网文策划主编。
现在用户刚刚拆解完参考作品《${source.title}》，希望基于它的底层卖点与结构进行“对标改写 + 高概念脑洞演化”，直接用来一键开新书。

【爆款对标改写铁律】
1. 彻底剥离《${source.title}》中的一切人名、地名、门派/组织名、技能名、专有设定词，严禁“同义词替换式换皮山寨”。
2. 对标的是“骨相”而非“皮相”：提取原著让读者上瘾的底层多巴胺机制、信息差或节奏结构，再嫁接到新题材/新人设/新冲突里。
3. 必须规避原著可能存在的毒点、降智或拖沓毛病，确保前三章（黄金三章）冲突直接、钩子有力。
4. 生成的每个脑洞方案都必须包含一段可直接写入【新建小说 - 核心构思】的高密度文本（coreIdeaForNovel，400~850字），包含：故事背景与世界规则、主角身份与开局绝境、核心金手指/外挂变异机制、核心冲突与主要反派压力、黄金三章推进与首波爽点、长线升级脉络与写作基调，方便下游直接生成全书大纲与分卷！

【用户点选的改写参数】
- 目标平台风格：${config.platform || '通用商业网文'}
- 目标赛道 / 题材：${genreLine}
- 希望保留的原书骨相：${keepLine}
- 希望强化的魔改创新方向：${mutateLine}
- 用户补充定制要求：${customLine}
- 需要输出的差异化脑洞方案数量：${config.pitchCount} 个（请确保彼此在切入角度、题材或主角人设上有明显区分！）

${contextText}

【输出格式要求 — 严格输出合法 JSON】
请只输出一个 JSON 对象（可用 \`\`\`json ... \`\`\` 包裹，不要在 JSON 外写废话），结构如下：
{
  "pitches": [
    {
      "directionName": "方案方向短标题（8-16字，如：外卖因果眼·规则反杀流）",
      "targetGenre": "题材标签（如：都市脑洞 · 规则怪谈）",
      "oneLineHook": "一句话高概念爆款卖点（30-60字，有强烈反差与好奇心）",
      "suggestedTitles": [
        { "title": "候选书名1（不要带书名号）", "formulaTag": "句式标签如：荒诞反问/条件对撞/身份错位/数字暴击/长因果闭环", "hookNote": "一句话说明为什么吸睛" },
        { "title": "候选书名2", "formulaTag": "句式标签", "hookNote": "吸睛点" },
        { "title": "候选书名3", "formulaTag": "句式标签", "hookNote": "吸睛点" }
      ],
      "borrowedSkeleton": "提炼并保留了原书的哪套底层爽点/节奏骨相（已去原作化）",
      "protagonistSetup": "新主角身份、性格底色与开局死局/压迫",
      "goldenFingerMutation": "变异后的核心金手指/外挂机制与限制代价",
      "goldenThreeChapters": "黄金三章逐章节奏：第1章切口与压迫→第2章底牌初现/破局→第3章小高潮反转与新钩子",
      "satisfactionEngine": "核心爽点循环与压抑-释放节奏设计",
      "differentiationCheck": "与参考原著的本质差异，以及规避了哪些毒点",
      "coreIdeaForNovel": "【直接用于开书的核心构思正文，400-850字，条理清晰、画面感强、无原作专有名词，可直接用来生成全书大纲和分卷】"
    }
  ]
}`
}

export const buildBenchmarkTitlesPrompt = (params: {
  sourceTitle: string
  currentTitle: string
  currentIdea: string
  platform: string
  customHint?: string
}): string => {
  return `你是爆款网文标题策划专家，精通番茄/七猫/起点/飞卢高点击书名语法。
用户正在基于参考书《${params.sourceTitle}》进行对标创新开书，请根据当前的脑洞构思，提炼 6 个不同爆款句式模型的候选书名（绝对禁止出现《${params.sourceTitle}》中的人名或专有词汇，禁止仅做同义词替换）。

【当前参考书名】${params.currentTitle || '未定'}
【目标平台】${params.platform || '通用商业网文'}
【附加偏好】${params.customHint?.trim() || '句式多样、高概念、有点击冲动、字数适中（8-22字）'}
【当前核心脑洞构思】
${params.currentIdea.slice(0, 3000)}

请覆盖以下句式模型中的多种：荒诞反问、条件对撞、身份错位、数字暴击、长因果闭环、反差日常。
只输出合法 JSON（可用 \`\`\`json ... \`\`\` 包裹）：
{
  "titles": [
    { "title": "候选书名（不带书名号《》）", "formulaTag": "句式模型标签", "hookNote": "核心反差与点击引信说明（25字内）" }
  ]
}`
}

export const buildPolishIdeaPrompt = (params: {
  sourceTitle: string
  currentTitle: string
  currentIdea: string
  platform: string
  dissectionNotes?: string
  customRequirement?: string
}): string => {
  return `你是金牌网文主编。请将用户的【对标脑洞构思】精修扩写为一份可以直接用于“新建小说 → 自动生成全书大纲与分卷”的高密度核心构思。

【要求】
1. 必须彻底去原作化，严禁出现参考作品《${params.sourceTitle}》中的人名、地名、技能名等专有名词。
2. 保留并强化爽点机制、冲突张力、黄金三章切口、主角驱动力、反派/环境压迫与长线升级空间。
3. 篇幅控制在 550-1200 字，分段清晰（包含：核心卖点与基调、主角与开局绝境、核心机制/金手指、黄金三章开局推进、主要矛盾与长线升级方向），直接输出精修后的构思正文，不要输出客套话或解释。

【目标平台】${params.platform || '通用商业网文'}
【当前书名】${params.currentTitle || '未定'}
【额外调整要求】${params.customRequirement?.trim() || '增强代入感与节奏推背感，确保大纲生成模型能直接抓准主线与爽点'}
${params.dissectionNotes ? `\n【可借鉴的拆书结构骨架】\n${params.dissectionNotes.slice(0, 2000)}\n` : ''}
【待精修的当前构思】
${params.currentIdea}`
}

const cleanTitleString = (raw: string): string =>
  raw.trim().replace(/^[《「『"']+|[》」』"']+$/g, '').trim()

const extractJsonSegment = (raw: string): string | null => {
  const fenced = raw.match(/```(?:json)?\s*([\s\S]*?)```/i)
  if (fenced?.[1]) return fenced[1].trim()

  const firstObj = raw.indexOf('{')
  const firstArr = raw.indexOf('[')
  const start = firstObj === -1 ? firstArr : firstArr === -1 ? firstObj : Math.min(firstObj, firstArr)
  if (start === -1) return null

  const openChar = raw[start]
  const closeChar = openChar === '{' ? '}' : ']'
  let depth = 0
  let inString = false
  let escaped = false

  for (let i = start; i < raw.length; i += 1) {
    const ch = raw[i]
    if (escaped) {
      escaped = false
      continue
    }
    if (ch === '\\') {
      escaped = true
      continue
    }
    if (ch === '"') {
      inString = !inString
      continue
    }
    if (inString) continue
    if (ch === openChar) depth += 1
    if (ch === closeChar) {
      depth -= 1
      if (depth === 0) return raw.slice(start, i + 1)
    }
  }
  return raw.slice(start)
}

const normalizeCandidateTitles = (raw: unknown): BenchmarkCandidateTitle[] => {
  if (!Array.isArray(raw)) return []
  return raw
    .map(item => {
      if (typeof item === 'string') {
        const title = cleanTitleString(item)
        return title ? { title } : null
      }
      if (item && typeof item === 'object') {
        const obj = item as Record<string, unknown>
        const title = cleanTitleString(String(obj.title || obj.name || ''))
        if (!title) return null
        return {
          title,
          formulaTag: obj.formulaTag ? String(obj.formulaTag).trim() : undefined,
          hookNote: obj.hookNote ? String(obj.hookNote).trim() : undefined,
        }
      }
      return null
    })
    .filter(Boolean) as BenchmarkCandidateTitle[]
}

export const composeNovelIdeaFromPitch = (pitch: BenchmarkPitch): string => {
  if (pitch.coreIdeaForNovel && pitch.coreIdeaForNovel.trim().length >= 120) {
    return pitch.coreIdeaForNovel.trim()
  }
  const sections = [
    pitch.oneLineHook ? `【核心卖点】${pitch.oneLineHook}` : '',
    pitch.targetGenre ? `【题材定位】${pitch.targetGenre}` : '',
    pitch.protagonistSetup ? `【主角与开局绝境】${pitch.protagonistSetup}` : '',
    pitch.goldenFingerMutation ? `【核心机制与变异外挂】${pitch.goldenFingerMutation}` : '',
    pitch.goldenThreeChapters ? `【黄金三章推进】${pitch.goldenThreeChapters}` : '',
    pitch.satisfactionEngine ? `【爽点与节奏引擎】${pitch.satisfactionEngine}` : '',
    pitch.differentiationCheck ? `【差异化与避坑】${pitch.differentiationCheck}` : '',
  ].filter(Boolean)
  return sections.join('\n\n')
}

export const parseBenchmarkPitches = (rawText: string, fallbackGenre = '商业脑洞'): BenchmarkPitch[] => {
  const jsonText = extractJsonSegment(rawText)
  if (jsonText) {
    try {
      const parsed = JSON.parse(jsonText)
      const list = Array.isArray(parsed) ? parsed : Array.isArray(parsed?.pitches) ? parsed.pitches : []
      const normalized = list
        .filter((item: unknown): item is Record<string, unknown> => Boolean(item && typeof item === 'object'))
        .map((item: Record<string, unknown>, index: number): BenchmarkPitch => {
          const suggestedTitles = normalizeCandidateTitles(item.suggestedTitles)
          const selectedTitle = cleanTitleString(
            String(item.selectedTitle || suggestedTitles[0]?.title || item.directionName || `对标新书方案 ${index + 1}`),
          )
          const pitch: BenchmarkPitch = {
            id: `pitch-${Date.now()}-${index}`,
            directionName: String(item.directionName || `对标脑洞方案 ${index + 1}`).trim(),
            targetGenre: String(item.targetGenre || fallbackGenre).trim(),
            oneLineHook: String(item.oneLineHook || '').trim(),
            suggestedTitles: suggestedTitles.length > 0 ? suggestedTitles : [{ title: selectedTitle }],
            selectedTitle,
            borrowedSkeleton: String(item.borrowedSkeleton || '').trim(),
            protagonistSetup: String(item.protagonistSetup || '').trim(),
            goldenFingerMutation: String(item.goldenFingerMutation || '').trim(),
            goldenThreeChapters: String(item.goldenThreeChapters || '').trim(),
            satisfactionEngine: String(item.satisfactionEngine || '').trim(),
            differentiationCheck: String(item.differentiationCheck || '').trim(),
            coreIdeaForNovel: String(item.coreIdeaForNovel || '').trim(),
          }
          pitch.coreIdeaForNovel = composeNovelIdeaFromPitch(pitch)
          return pitch
        })
      if (normalized.length > 0) return normalized
    } catch {
      // Fall back to raw-text pitch wrapper below
    }
  }

  const trimmed = rawText.trim()
  if (!trimmed) return []
  return [
    {
      id: `pitch-${Date.now()}-0`,
      directionName: '对标脑洞方案（AI 输出整理）',
      targetGenre: fallbackGenre,
      oneLineHook: '基于拆书结构提取的差异化脑洞方案（可在右侧自由编辑精修）',
      suggestedTitles: [{ title: '待定对标新书名（可点击右侧换一批生成）' }],
      selectedTitle: '待定对标新书名',
      borrowedSkeleton: '详见下方构思正文',
      protagonistSetup: '',
      goldenFingerMutation: '',
      goldenThreeChapters: '',
      satisfactionEngine: '',
      differentiationCheck: '',
      coreIdeaForNovel: trimmed.slice(0, 18000),
    },
  ]
}

export const parseBenchmarkTitles = (rawText: string): BenchmarkCandidateTitle[] => {
  const jsonText = extractJsonSegment(rawText)
  if (jsonText) {
    try {
      const parsed = JSON.parse(jsonText)
      const list = Array.isArray(parsed) ? parsed : Array.isArray(parsed?.titles) ? parsed.titles : []
      const normalized = normalizeCandidateTitles(list)
      if (normalized.length > 0) return normalized
    } catch {
      // Fallback to line parsing
    }
  }

  return rawText
    .split('\n')
    .map(line => line.replace(/^\s*(?:\d+[.、)）]|[-*•])\s*/, '').trim())
    .map(cleanTitleString)
    .filter(line => line.length >= 2 && line.length <= 42 && !line.startsWith('{') && !line.startsWith('['))
    .slice(0, 8)
    .map(title => ({ title }))
}

export const streamChatPrompt = async (
  prompt: string,
  modelId: string,
  onChunk?: (delta: string, accumulated: string) => void,
  signal?: AbortSignal,
): Promise<string> => {
  const token = localStorage.getItem('token')
  const response = await fetch('/api/ai/chat-stream', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
    },
    body: JSON.stringify({
      model: modelId,
      messages: [{ role: 'user', content: prompt }],
    }),
    signal,
  })

  if (!response.ok) {
    throw new Error(`请求失败 (${response.status})`)
  }

  const reader = response.body?.getReader()
  if (!reader) return ''

  const decoder = new TextDecoder()
  let buffer = ''
  let accumulated = ''

  const processLine = (line: string): boolean => {
    const trimmed = line.trim()
    if (!trimmed.startsWith('data:')) return false
    const data = trimmed.slice(5).trim()
    if (data === '[DONE]') return true
    try {
      const json = JSON.parse(data)
      const delta = json.choices?.[0]?.delta?.content || json.content || ''
      if (delta) {
        accumulated += delta
        onChunk?.(delta, accumulated)
      }
    } catch {
      // Ignore partial SSE chunks
    }
    return false
  }

  try {
    for (let next = await reader.read(); !next.done; next = await reader.read()) {
      buffer += decoder.decode(next.value, { stream: true })
      const lines = buffer.split('\n')
      buffer = lines.pop() ?? ''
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
    try {
      await reader.cancel()
    } catch {
      // Ignore closed reader
    }
  }

  return accumulated
}
