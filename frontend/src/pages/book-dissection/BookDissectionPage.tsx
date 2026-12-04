import React, { useEffect, useMemo, useRef, useState } from 'react'
import { useLocation, useNavigate, useParams } from 'react-router-dom'
import ReactMarkdown from 'react-markdown'
// @ts-ignore
import remarkGfm from 'remark-gfm'
// @ts-ignore
import rehypeHighlight from 'rehype-highlight'
import 'highlight.js/styles/github.css'
import {
  Alert,
  Badge,
  Button,
  Checkbox,
  Drawer,
  Empty,
  Form,
  Input,
  message,
  Modal,
  Progress,
  Select,
  Space,
  Table,
  Tag,
  Tooltip,
} from 'antd'
import type { ColumnsType } from 'antd/es/table'
import {
  ArrowLeftOutlined,
  CheckCircleOutlined,
  ClockCircleOutlined,
  DeleteOutlined,
  EyeOutlined,
  FileTextOutlined,
  FireOutlined,
  FolderOpenOutlined,
  InboxOutlined,
  PlusOutlined,
  RocketOutlined,
  SafetyCertificateOutlined,
  ScissorOutlined,
  SearchOutlined,
  StopOutlined,
  UploadOutlined,
} from '@ant-design/icons'
import { ArrowRightIcon, BookOpenIcon } from '@heroicons/react/24/outline'
import { creditService, AIModel } from '@/services/creditService'
import { getPromptTemplateByKey } from '@/services/promptTemplateService'
import {
  DissectionChapter,
  DissectionDocument,
  DissectionSource,
  PlotUnit,
  PacingTemplate,
  SatisfactionChain,
  sourceService,
  chapterService,
  documentService as dissectionDocumentService,
  unitService,
  pacingService,
  chainService,
} from '@/services/bookDissectionService'
import {
  type DissectionBrainstormSession,
  brainstormService,
  streamChatPrompt,
} from '@/services/bookDissectionBrainstormService'
import BenchmarkWorkshop from '@/components/book-dissection/BenchmarkWorkshop'
import './BookDissectionPage.css'

const { TextArea } = Input

interface DissectionOption {
  key: string
  label: string
  description: string
}

interface BatchResult {
  id: string
  optionKey: string
  optionLabel: string
  status: 'queued' | 'running' | 'done' | 'error'
  content: string
  error?: string
}

const CONCURRENCY = 4
const MAX_CONTEXT_TOKENS = 100000
const DISSECTION_PROMPT_KEY = 'book_dissection.full_context_option'

const FALLBACK_DISSECTION_PROMPT = `你是资深长篇网文拆书编辑。你的任务不是逐章分别写小结，而是在完整章节上下文里，围绕用户选择的一个拆解维度，做整段/整本的系统结构拆解。

【作品】
{{source_title}}

【拆解维度】
{{option_label}}：{{option_description}}

【章节范围】
{{chapter_range}}

【上下文】
{{novel_context}}

【硬规则】
1. 必须把上下文里的章节当作一个连续整体分析，不要按“每章一份任务”拆散。
2. 只分析当前维度：{{option_label}}。可以引用主线、角色、伏笔等内容，但必须服务当前维度。
3. 不要复刻原文，不要输出大段原文句子，只提炼结构、意图、节奏和可迁移方法。
4. 结论要具体到章节范围、事件链、人物动机、伏笔位置和爽点节奏，禁止空泛套话。

【输出格式】
【总览结论】
【跨章结构链路】
【关键章节节点】
【作者意图】
【冲突/人物/信息差】
【伏笔与回收】
【爽点节奏】
【可迁移公式】
【如果流优化】
【AI味风险】`

const OPTIONS: DissectionOption[] = [
  {
    key: 'golden_three',
    label: '黄金三章',
    description: '开局压力、主角入局、卖点抛出、追读钩子',
  },
  {
    key: 'main_plot',
    label: '主线剧情',
    description: '主目标、阶段推进、不可删除理由',
  },
  {
    key: 'sub_plot',
    label: '支线剧情',
    description: '关系线、隐藏线、感情线、势力侧线',
  },
  {
    key: 'theme',
    label: '主题分析',
    description: '底层命题、价值冲突、情绪立场',
  },
  {
    key: 'character',
    label: '角色分析',
    description: '人物欲望、误判、选择、性格驱动',
  },
  {
    key: 'worldbuilding',
    label: '世界设定',
    description: '规则、资源、组织、阶层、代价',
  },
  {
    key: 'writing_style',
    label: '写作风格与技巧',
    description: '叙事节奏、信息差、压抑释放、钩子',
  },
  {
    key: 'author_intent',
    label: '作者意图',
    description: '逐段意图、事件复合目的、设计思路',
  },
  {
    key: 'foreshadowing',
    label: '伏笔回标',
    description: '新埋、提醒、误导、回收、回标位置',
  },
  {
    key: 'conflict_unit',
    label: '剧情单元公式',
    description: '目标、阻碍、信息差、爽点、后果、钩子',
  },
  {
    key: 'faction_game',
    label: '人物/势力博弈',
    description: '欲望、资源、误判、反派主动线',
  },
  {
    key: 'if_flow',
    label: '如果流评审',
    description: '普通写法 vs 更有看点写法',
  },
  {
    key: 'anti_ai',
    label: 'AI味检测',
    description: '套路重复、动机浅、反派降智、钩子空',
  },
]

const DEFAULT_OPTION_KEYS = ['golden_three', 'main_plot', 'character', 'foreshadowing', 'conflict_unit', 'if_flow']

const cnNumber = '0-9０-９零〇一二两三四五六七八九十百千万壹贰叁肆伍陆柒捌玖拾佰仟'
const chapterUnit = '章节回集部篇幕场卷话'
const titleCore = String.raw`(?:(?:正文|作品相关|正文卷|第一卷|第二卷|第三卷|第四卷|第五卷|第六卷|第七卷|第八卷|第九卷|第十卷)\s*)?(?:第\s*[${cnNumber}]+\s*[${chapterUnit}]|[${cnNumber}]+\s*[${chapterUnit}]|Chapter\s+(?:\d+|[IVXLCDM]+)|Chap\.\s*(?:\d+|[IVXLCDM]+)|序章|楔子|引子|前言|尾声|终章|后记|番外(?:\s*[${cnNumber}]+)?)`
const inlineTitlePattern = new RegExp(String.raw`(^|[\n\r\f。！？!?…]\s*)(${titleCore})`, 'gi')

const normalizeTitleLine = (line: string) =>
  {
  const text = line
    .replace(/^\uFEFF/, '')
    .replace(/^[\s　]*(?:#{1,6}|[-*])[\s　]*/, '')
    .trim()
  const paired = text.match(/^([【\[\(（〔「『《])\s*(.+?)\s*([】\]\)）〕」』》])$/)
  if (!paired) return text
  const pairs: Record<string, string> = { '【': '】', '[': ']', '(': ')', '（': '）', '〔': '〕', '「': '」', '『': '』', '《': '》' }
  if (/^(?:Chapter|Chap\.)\s+/i.test(paired[2])) return text
  return pairs[paired[1]] === paired[3] ? paired[2].trim() : text
}

const stripLeadingWrapperForMatch = (text: string) =>
  text.replace(/^[\s　]*[【\[\(（〔「『《]\s*/, '').trim()

const isProbablyTitleTail = (tail: string) => {
  const text = tail.trim()
  if (!text) return true
  if (text.length > 64) return false
  if (/^[】\]\)）〕」』》]/.test(text)) return true
  if (/^[\s　:：、.．·\-—]/.test(text)) return true
  if (/^[，,。！？!?；;]/.test(text)) return false
  if (/^(的|了|着|过|时|时候|中|里|上|下|后|前|就|也|还|但|却|而|和|与|把|被|在|从|向|对|为)/.test(text)) return false
  if (/[。！？!?；;]/.test(text)) return false
  return text.length <= 32
}

const isChapterTitleLine = (line: string) => {
  const text = normalizeTitleLine(line)
  if (!text || text.length > 88) return false
  const matchText = stripLeadingWrapperForMatch(text)
  const coreMatch = matchText.match(new RegExp(String.raw`^(${titleCore})(.*)$`, 'i'))
  if (coreMatch) return isProbablyTitleTail(coreMatch[2] ?? '')

  const patterns = [
    new RegExp(String.raw`^[${cnNumber}]{1,5}[、.．]\s*\S.{0,64}$`, 'i'),
    new RegExp(String.raw`^[${cnNumber}]{1,5}\s+\S.{0,64}$`, 'i'),
    new RegExp(String.raw`^卷\s*[${cnNumber}]+(?:[\s　:：、.．·\-—].{0,64})?$`, 'i'),
  ]
  return patterns.some(pattern => pattern.test(matchText))
}

const stripFileExt = (name: string) => name.replace(/\.[^.]+$/, '')

const splitImportedChaptersByLine = (text: string) => {
  const lines = text.split('\n')
  const chapters: { title: string; rawText: string }[] = []
  let title = ''
  let body: string[] = []

  const push = (force = false) => {
    const rawText = body.join('\n').trim()
    if (!rawText) return
    if (!title.trim() && !force && rawText.length < 300) return
    chapters.push({ title: title.trim(), rawText })
  }

  lines.forEach(line => {
    const trimmed = line.trim()
    if (trimmed && isChapterTitleLine(trimmed)) {
      if (body.length > 0) push(false)
      title = normalizeTitleLine(trimmed)
      body = []
      return
    }
    body.push(line)
  })
  push(true)

  if (chapters.length === 0 && text.trim()) return [{ title: '', rawText: text.trim() }]
  return chapters
}

const splitImportedChaptersInline = (text: string) => {
  const matches = Array.from(text.matchAll(inlineTitlePattern))
    .map(match => {
      const title = match[2]?.trim() ?? ''
      const offset = match[0].lastIndexOf(match[2] ?? '')
      return {
        start: (match.index ?? 0) + Math.max(offset, 0),
        title: normalizeTitleLine(title),
      }
    })
    .filter(match => match.title && isChapterTitleLine(match.title))

  const unique = matches.filter((match, index) => index === 0 || match.start !== matches[index - 1].start)
  if (unique.length <= 1) return []

  return unique.map((match, index) => {
    const next = unique[index + 1]?.start ?? text.length
    const bodyStart = match.start + match.title.length
    return {
      title: match.title,
      rawText: text.slice(bodyStart, next).trim(),
    }
  }).filter(chapter => chapter.rawText)
}

const splitImportedChaptersLoose = (text: string) => {
  const loosePattern = new RegExp(titleCore, 'gi')
  const matches = Array.from(text.matchAll(loosePattern))
    .map(match => {
      const coreStart = match.index ?? 0
      const core = match[0] ?? ''
      let start = coreStart
      let title = core

      const prev = text[coreStart - 1] ?? ''
      if (/[【\[\(（〔「『《]/.test(prev)) {
        const closing = text.slice(coreStart + core.length, coreStart + core.length + 4).match(/^\s*[】\]\)）〕」』》]/)
        if (closing) {
          start = coreStart - 1
          title = text.slice(start, coreStart + core.length + closing[0].length).trim()
          const afterBracket = text.slice(coreStart + core.length + closing[0].length, coreStart + core.length + closing[0].length + 80)
          const secondTitle = afterBracket.match(new RegExp(String.raw`^\s*((?:第\s*[${cnNumber}]+\s*[${chapterUnit}]|[${cnNumber}]+\s*[${chapterUnit}])(?:[\s　:：、.．·\-—]+[^\s　。！？!?；;\n\r]{1,32})?)`, 'i'))
          if (secondTitle) title += secondTitle[0]
        }
      }

      const tailStart = coreStart + core.length
      const tail = text.slice(tailStart, tailStart + 40).split(/\n|\r/)[0]
      return {
        start,
        title: normalizeTitleLine(title),
        validTail: isProbablyTitleTail(tail),
      }
    })
    .filter(match => match.title && match.validTail)

  const unique = matches.filter((match, index) => {
    const prev = matches[index - 1]
    if (!prev) return true
    return match.start - prev.start > 80
  })

  if (unique.length <= 1) return []

  const longEnough = unique.filter((match, index) => {
    const next = unique[index + 1]?.start ?? text.length
    return next - match.start > 120
  })

  if (longEnough.length <= 1) return []

  return longEnough.map((match, index) => {
    const next = longEnough[index + 1]?.start ?? text.length
    const bodyStart = match.start + match.title.length
    return {
      title: match.title,
      rawText: text.slice(bodyStart, next).trim(),
    }
  }).filter(chapter => chapter.rawText)
}

const splitImportedChapters = (raw: string) => {
  const text = raw
    .replace(/\r\n/g, '\n')
    .replace(/\r/g, '\n')
    .replace(/\u00A0/g, ' ')
    .replace(/[ \t　]+$/gm, '')
    .trim()

  if (!text) return []

  const byLine = splitImportedChaptersByLine(text)
  if (byLine.length > 1) return byLine

  const inline = splitImportedChaptersInline(text)
  if (inline.length > 1) return inline

  const loose = splitImportedChaptersLoose(text)
  if (loose.length > 1) return loose

  return byLine.length > 0 ? byLine : [{ title: '', rawText: text }]
}

const readImportFile = async (file: File) => {
  const buffer = await file.arrayBuffer()
  const bytes = new Uint8Array(buffer)
  let text = new TextDecoder('utf-8', { fatal: false }).decode(bytes)
  const replacementCount = (text.match(/\uFFFD/g) ?? []).length
  if (replacementCount > Math.max(8, text.length * 0.01)) {
    try {
      text = new TextDecoder('gb18030').decode(bytes)
    } catch {
      // Browser may not support gb18030.
    }
  }
  return text.replace(/^\uFEFF/, '')
}

const estimateTokens = (text: string) => {
  let tokens = 0
  for (const char of text) tokens += /[\u4e00-\u9fff]/.test(char) ? 1 : 0.35
  return Math.ceil(tokens)
}

const formatChapterForContext = (chapter: DissectionChapter, marker: string) =>
  `\n\n【${marker}｜第${chapter.chapterNumber}章 ${chapter.chapterTitle || chapter.chapterRef || '未命名'}】\n${chapter.rawText.trim()}`

const getChapterRangeLabel = (chapters: DissectionChapter[]) => {
  if (chapters.length === 0) return '未选择章节'
  const sorted = chapters.slice().sort((a, b) => a.chapterNumber - b.chapterNumber)
  const first = sorted[0]
  const last = sorted[sorted.length - 1]
  return first.id === last.id
    ? `第${first.chapterNumber}章`
    : `第${first.chapterNumber}-${last.chapterNumber}章，共${sorted.length}章`
}

const buildSelectedChaptersContext = (chapters: DissectionChapter[]) => {
  const sorted = chapters.slice().sort((a, b) => a.chapterNumber - b.chapterNumber)
  const header = `【上下文策略】\n- 本次请求最多塞入约 ${MAX_CONTEXT_TOKENS.toLocaleString()} token。\n- 选中章节会先累加成一个整体上下文；未超过预算时放入全部完整正文。\n- 超过预算时只按完整章节取舍，不切碎单章正文。\n- 模型必须把这些章节当作连续文本分析，判断跨章伏笔、人物关系、主线推进和爽点节奏。\n`

  const fullContext = header + sorted.map(ch => formatChapterForContext(ch, '选中上下文')).join('')
  if (estimateTokens(fullContext) <= MAX_CONTEXT_TOKENS) {
    return {
      context: `${fullContext}\n\n【上下文完整性】已放入本次选中的全部章节正文。`,
      includedChapters: sorted,
      tokenEstimate: estimateTokens(fullContext),
    }
  }

  let context = header
  const includedChapters: DissectionChapter[] = []
  for (const chapter of sorted) {
    const block = formatChapterForContext(chapter, '预算内上下文')
    const nextContext = context + block
    if (estimateTokens(nextContext) > MAX_CONTEXT_TOKENS) {
      if (includedChapters.length === 0) {
        context = nextContext
        includedChapters.push(chapter)
      }
      break
    }
    context = nextContext
    includedChapters.push(chapter)
  }

  const tokenEstimate = estimateTokens(context)
  return {
    context: `${context}\n\n【上下文完整性】本次选中 ${sorted.length} 章；因超过 ${MAX_CONTEXT_TOKENS.toLocaleString()} token，已按章节顺序放入 ${includedChapters.length} 章完整正文。`,
    includedChapters,
    tokenEstimate,
  }
}

const streamPrompt = async (
  modelId: string,
  prompt: string,
  onChunk: (delta: string) => void,
  signal?: AbortSignal,
) => {
  await streamChatPrompt(prompt, modelId, delta => onChunk(delta), signal)
}

const formatStatus = (status: DissectionChapter['dissectionStatus']) => {
  const map: Record<DissectionChapter['dissectionStatus'], { label: string; color: string }> = {
    PENDING: { label: '未拆', color: 'default' },
    DISSECTING: { label: '拆解中', color: 'processing' },
    AI_DONE: { label: '已拆', color: 'blue' },
    CONFIRMED: { label: '已确认', color: 'green' },
    ASSET_EXTRACTED: { label: '已入资产', color: 'purple' },
  }
  const item = map[status] ?? map.PENDING
  return <Tag color={item.color}>{item.label}</Tag>
}

const normalizeDissectionMarkdown = (text: string) =>
  text.replace(/^【(.+?)】\s*(.*)$/gm, (_, title, rest) => {
    const body = String(rest || '').trim()
    return body ? `### ${title}\n${body}` : `### ${title}`
  })

const ResultText: React.FC<{ text: string }> = ({ text }) => {
  if (!text) return null
  return (
    <div className="bd-result-text">
      <ReactMarkdown remarkPlugins={[remarkGfm]} rehypePlugins={[rehypeHighlight]}>
        {normalizeDissectionMarkdown(text)}
      </ReactMarkdown>
    </div>
  )
}

const formatCompactWords = (count: number) => {
  if (count >= 10000) return `${(count / 10000).toFixed(1)}万字`
  return `${count.toLocaleString()} 字`
}

const BookDissectionPage: React.FC = () => {
  const navigate = useNavigate()
  const location = useLocation()
  const { sourceId: routeSourceId } = useParams<{ sourceId: string }>()
  const [sources, setSources] = useState<DissectionSource[]>([])
  const [sourceKeyword, setSourceKeyword] = useState('')
  const [sourceFilter, setSourceFilter] = useState<'all' | 'done' | 'pending'>('all')
  const [chaptersMap, setChaptersMap] = useState<Record<string, DissectionChapter[]>>({})
  const [documentsMap, setDocumentsMap] = useState<Record<string, DissectionDocument[]>>({})
  const [isDraggingFile, setIsDraggingFile] = useState(false)
  const [selectedSourceId, setSelectedSourceId] = useState<string | null>(null)
  const [selectedRowKeys, setSelectedRowKeys] = useState<React.Key[]>([])
  const [selectedOptionKeys, setSelectedOptionKeys] = useState<string[]>(DEFAULT_OPTION_KEYS)
  const [models, setModels] = useState<AIModel[]>([])
  const [modelId, setModelId] = useState('')
  const [importing, setImporting] = useState(false)
  const [running, setRunning] = useState(false)
  const [results, setResults] = useState<BatchResult[]>([])
  const [assetDrawerOpen, setAssetDrawerOpen] = useState(false)
  const [previewChapter, setPreviewChapter] = useState<DissectionChapter | null>(null)
  const [documents, setDocuments] = useState<DissectionDocument[]>([])
  const [selectedDocumentId, setSelectedDocumentId] = useState<string | null>(null)
  const [manualOpen, setManualOpen] = useState(false)
  const [addChForm] = Form.useForm()
  const [units, setUnits] = useState<PlotUnit[]>([])
  const [pacingList, setPacingList] = useState<PacingTemplate[]>([])
  const [chainList, setChainList] = useState<SatisfactionChain[]>([])
  const [brainstormsMap, setBrainstormsMap] = useState<Record<string, DissectionBrainstormSession[]>>({})
  const abortRef = useRef<AbortController | null>(null)
  const fileRef = useRef<HTMLInputElement | null>(null)
  const docContentRef = useRef<HTMLElement | null>(null)

  const selectedSource = sources.find(item => item.id === selectedSourceId) ?? null
  const chapters = selectedSourceId ? (chaptersMap[selectedSourceId] ?? []) : []
  const selectedChapters = useMemo(
    () => chapters.filter(ch => selectedRowKeys.map(String).includes(ch.id)).sort((a, b) => a.chapterNumber - b.chapterNumber),
    [chapters, selectedRowKeys],
  )
  const selectedOptions = useMemo(
    () => OPTIONS.filter(opt => selectedOptionKeys.includes(opt.key)),
    [selectedOptionKeys],
  )
  const doneCount = results.filter(item => item.status === 'done' || item.status === 'error').length
  const totalCount = results.length
  const percent = totalCount ? Math.round((doneCount / totalCount) * 100) : 0
  const selectedWordCount = selectedChapters.reduce((sum, ch) => sum + ch.wordCount, 0)
  const selectedDocument = documents.find(doc => doc.id === selectedDocumentId) ?? documents[0] ?? null
  const pooledCount = units.filter(u => u.confirmStatus === 'REFERENCE_POOL').length
    + pacingList.filter(p => p.confirmStatus === 'REFERENCE_POOL').length
    + chainList.filter(c => c.confirmStatus === 'REFERENCE_POOL').length
  const isListPage = !routeSourceId
  const isDocumentsPage = !!routeSourceId && location.pathname.endsWith('/documents')
  const isBrainstormPage = !!routeSourceId && location.pathname.endsWith('/brainstorm')
  const librarySummary = useMemo(() => {
    let totalChapters = 0
    let dissectedChapters = 0
    let totalWords = 0
    let doneBooks = 0
    let doneDocs = 0

    for (const source of sources) {
      const chList = chaptersMap[source.id] ?? []
      const docList = documentsMap[source.id] ?? []
      totalChapters += chList.length
      const sourceDissected = chList.filter(ch => ch.dissectionStatus !== 'PENDING').length
      dissectedChapters += sourceDissected
      if (sourceDissected > 0) doneBooks += 1
      for (const ch of chList) totalWords += ch.wordCount || 0
      doneDocs += docList.filter(doc => doc.status === 'DONE').length
    }

    return {
      totalBooks: sources.length,
      doneBooks,
      pendingBooks: Math.max(0, sources.length - doneBooks),
      totalChapters,
      dissectedChapters,
      totalWords,
      doneDocs,
    }
  }, [chaptersMap, documentsMap, sources])

  const filteredSources = useMemo(() => {
    const keyword = sourceKeyword.trim().toLowerCase()
    return sources.filter(item => {
      const chList = chaptersMap[item.id] ?? []
      const hasDissected = chList.some(ch => ch.dissectionStatus !== 'PENDING')
      if (sourceFilter === 'done' && !hasDissected) return false
      if (sourceFilter === 'pending' && hasDissected) return false
      if (!keyword) return true
      return item.title.toLowerCase().includes(keyword)
    })
  }, [chaptersMap, sourceFilter, sourceKeyword, sources])

  const reload = (nextSelectedId?: string | null) => {
    const nextSources = sourceService.getAll()
    const map: Record<string, DissectionChapter[]> = {}
    const docMap: Record<string, DissectionDocument[]> = {}
    const bsMap: Record<string, DissectionBrainstormSession[]> = {}
    nextSources.forEach(source => {
      map[source.id] = chapterService.getBySource(source.id)
      docMap[source.id] = dissectionDocumentService.getBySource(source.id)
      bsMap[source.id] = brainstormService.getBySource(source.id)
    })
    setSources(nextSources)
    setChaptersMap(map)
    setDocumentsMap(docMap)
    setBrainstormsMap(bsMap)
    setUnits(unitService.getAll())
    setPacingList(pacingService.getAll())
    setChainList(chainService.getAll())
    const activeSourceId = nextSelectedId !== undefined ? nextSelectedId : routeSourceId
    const nextDocuments = activeSourceId ? dissectionDocumentService.getBySource(activeSourceId) : []
    setDocuments(nextDocuments)
    setSelectedDocumentId(prev => prev && nextDocuments.some(doc => doc.id === prev) ? prev : nextDocuments[0]?.id ?? null)
    if (nextSelectedId !== undefined) {
      setSelectedSourceId(nextSelectedId)
    } else if (routeSourceId) {
      setSelectedSourceId(routeSourceId)
    } else {
      setSelectedSourceId(null)
    }
  }

  useEffect(() => {
    reload()
    creditService.getAvailableModels().then(list => {
      setModels(list)
      const saved = localStorage.getItem('ai_chat_model')
      const model = saved ? list.find(item => String(item.id) === saved) : undefined
      setModelId(String((model ?? list.find(item => item.isDefault) ?? list[0])?.id ?? ''))
    }).catch(() => {})
  }, [])

  useEffect(() => {
    setSelectedSourceId(routeSourceId ?? null)
    setSelectedRowKeys([])
    resetResults()
  }, [routeSourceId])

  useEffect(() => {
    if (selectedDocument?.status === 'RUNNING' && docContentRef.current) {
      docContentRef.current.scrollTop = docContentRef.current.scrollHeight
    }
  }, [selectedDocument?.content, selectedDocument?.status])

  const resetResults = () => {
    setResults([])
  }

  const saveLiveDocument = (document: DissectionDocument, shouldSelect = false) => {
    dissectionDocumentService.save(document)
    setDocuments(prev => {
      const rest = prev.filter(item => item.id !== document.id)
      const next = [document, ...rest]
      return next.sort((a, b) => new Date(b.updatedAt).getTime() - new Date(a.updatedAt).getTime())
    })
    if (shouldSelect) {
      setSelectedDocumentId(document.id)
    }
  }

  const selectSource = (id: string) => {
    navigate(`/book-dissection/${id}`)
  }

  const importFiles = async (files: File[]) => {
    if (files.length === 0) return
    setImporting(true)
    try {
      const now = Date.now()
      const source: DissectionSource = {
        id: String(now),
        title: stripFileExt(files[0].name) || `导入作品 ${sources.length + 1}`,
        author: '',
        genre: [],
        mainSatisfactionPoints: [],
        mainConflictTypes: [],
        paceTags: [],
        allowReferencePool: true,
        notes: '',
        createdAt: new Date().toISOString(),
        updatedAt: new Date().toISOString(),
      }
      sourceService.save(source)

      const createdIds: string[] = []
      let chapterNumber = 1
      for (const file of files) {
        const content = await readImportFile(file)
        const pieces = splitImportedChapters(content)
        pieces.forEach(piece => {
          const chapter: DissectionChapter = {
            id: `${now}-${createdIds.length}`,
            sourceId: source.id,
            chapterNumber,
            chapterTitle: piece.title || `第${chapterNumber}章`,
            chapterRef: piece.title || `第${chapterNumber}章`,
            rawText: piece.rawText,
            wordCount: piece.rawText.length,
            unitLabel: chapterNumber <= 3 ? '黄金三章' : '',
            dissectionStatus: 'PENDING',
            createdAt: new Date().toISOString(),
          }
          chapterService.save(chapter)
          createdIds.push(chapter.id)
          chapterNumber += 1
        })
      }

      reload(source.id)
      setSelectedRowKeys(createdIds)
      resetResults()
      navigate(`/book-dissection/${source.id}`)
      message.success(`已导入 ${createdIds.length} 章`)
    } catch (error: any) {
      message.error('导入失败：' + (error?.message ?? '文件读取异常'))
    } finally {
      setImporting(false)
      if (fileRef.current) fileRef.current.value = ''
    }
  }

  const updateChapterStatus = (ids: string[], status: DissectionChapter['dissectionStatus']) => {
    ids.forEach(id => {
      const chapter = chapterService.getById(id)
      if (chapter) chapterService.save({ ...chapter, dissectionStatus: status })
    })
    if (selectedSourceId) {
      setChaptersMap(prev => ({ ...prev, [selectedSourceId]: chapterService.getBySource(selectedSourceId) }))
    }
  }

  const renderPrompt = (template: string, values: Record<string, string>) =>
    Object.entries(values).reduce((text, [key, value]) => {
      const pattern = new RegExp(`{{\\s*${key}\\s*}}`, 'g')
      return text.replace(pattern, value)
    }, template)

  const loadDissectionPromptTemplate = async () => {
    try {
      const template = await getPromptTemplateByKey(DISSECTION_PROMPT_KEY)
      return template?.content?.trim() || FALLBACK_DISSECTION_PROMPT
    } catch {
      return FALLBACK_DISSECTION_PROMPT
    }
  }

  const buildPrompt = async (
    option: DissectionOption,
    contextPackage: ReturnType<typeof buildSelectedChaptersContext>,
  ) => {
    const template = await loadDissectionPromptTemplate()
    return renderPrompt(template, {
      source_title: selectedSource?.title ?? '未命名作品',
      option_key: option.key,
      option_label: option.label,
      option_description: option.description,
      chapter_range: getChapterRangeLabel(contextPackage.includedChapters),
      novel_context: contextPackage.context,
      max_context_tokens: String(MAX_CONTEXT_TOKENS),
      included_chapter_count: String(contextPackage.includedChapters.length),
      context_token_estimate: String(contextPackage.tokenEstimate),
    })
  }

  const startDissection = async () => {
    if (!modelId) { message.warning('请选择模型'); return }
    if (selectedChapters.length === 0) { message.warning('请先选择章节'); return }
    if (selectedOptions.length === 0) { message.warning('请选择拆解内容'); return }

    const contextPackage = buildSelectedChaptersContext(selectedChapters)
    const chapterRange = getChapterRangeLabel(contextPackage.includedChapters)
    const initialResults: BatchResult[] = selectedOptions.map(option => ({
      id: `${Date.now()}-${option.key}`,
      optionKey: option.key,
      optionLabel: option.label,
      status: 'queued',
      content: '',
    }))

    setResults(initialResults)
    setRunning(true)
    abortRef.current = new AbortController()
    updateChapterStatus(selectedChapters.map(ch => ch.id), 'DISSECTING')
    if (selectedSource) {
      const now = new Date().toISOString()
      const draftDocuments = selectedOptions.map(option => {
        const documentId = initialResults.find(item => item.optionKey === option.key)?.id
        if (!documentId) return null
        return {
          id: documentId,
          sourceId: selectedSource.id,
          optionKey: option.key,
          optionLabel: option.label,
          title: `${option.label} · ${chapterRange}`,
          chapterIds: contextPackage.includedChapters.map(ch => ch.id),
          chapterRange,
          contextTokenEstimate: contextPackage.tokenEstimate,
          content: '',
          status: 'RUNNING',
          modelId,
          createdAt: now,
          updatedAt: now,
        } satisfies DissectionDocument
      }).filter(Boolean) as DissectionDocument[]
      draftDocuments.forEach((document, index) => saveLiveDocument(document, index === 0))
      setSelectedDocumentId(initialResults[0]?.id ?? null)
      navigate(`/book-dissection/${selectedSource.id}/documents`)
    }

    let cursor = 0
    const patchResult = (id: string, patch: Partial<BatchResult>) => {
      setResults(prev => prev.map(item => item.id === id ? { ...item, ...patch } : item))
    }

    const worker = async () => {
      while (cursor < initialResults.length) {
        const item = initialResults[cursor]
        cursor += 1
        const option = selectedOptions.find(opt => opt.key === item.optionKey)
        if (!option || !selectedSource) continue

        const now = new Date().toISOString()
        const documentId = item.id
        const baseDocument: DissectionDocument = {
          id: documentId,
          sourceId: selectedSource.id,
          optionKey: option.key,
          optionLabel: option.label,
          title: `${option.label} · ${chapterRange}`,
          chapterIds: contextPackage.includedChapters.map(ch => ch.id),
          chapterRange,
          contextTokenEstimate: contextPackage.tokenEstimate,
          content: '',
          status: 'RUNNING',
          modelId,
          createdAt: now,
          updatedAt: now,
        }
        saveLiveDocument(baseDocument)

        let content = ''
        patchResult(item.id, { status: 'running' })
        try {
          const prompt = await buildPrompt(option, contextPackage)
          await streamPrompt(modelId, prompt, delta => {
            content += delta
            patchResult(item.id, { content })
            saveLiveDocument({ ...baseDocument, content, status: 'RUNNING', updatedAt: new Date().toISOString() })
          }, abortRef.current?.signal)
          saveLiveDocument({ ...baseDocument, content, status: 'DONE', updatedAt: new Date().toISOString() })
          patchResult(item.id, { status: 'done', content })
        } catch (error: any) {
          if (error?.name === 'AbortError') throw error
          saveLiveDocument({
            ...baseDocument,
            content,
            status: 'ERROR',
            error: error?.message ?? '拆解失败',
            updatedAt: new Date().toISOString(),
          })
          patchResult(item.id, { status: 'error', error: error?.message ?? '拆解失败' })
        }
      }
    }

    try {
      await Promise.all(Array.from({ length: Math.min(CONCURRENCY, initialResults.length) }, worker))
      updateChapterStatus(selectedChapters.map(ch => ch.id), 'AI_DONE')
      message.success('拆解完成')
    } catch (error: any) {
      if (error?.name !== 'AbortError') message.error('拆解失败：' + (error?.message ?? '未知错误'))
    } finally {
      setRunning(false)
      abortRef.current = null
    }
  }

  const stopDissection = () => {
    abortRef.current?.abort()
    setRunning(false)
    message.info('已停止拆解')
  }

  const saveUnitFromResults = () => {
    if (!selectedSource || documents.length === 0) return
    const text = documents.filter(item => item.status === 'DONE' && item.content)
      .map(item => `【${item.optionLabel} · ${item.chapterRange}】\n${item.content}`)
      .join('\n\n')
    if (!text) { message.warning('没有可提炼的结果'); return }

    const unit: PlotUnit = {
      id: Date.now().toString(),
      sourceRecordId: '',
      name: `${selectedSource.title} · 拆书剧情单元`,
      unitType: '其他',
      genreTags: selectedSource.genre ?? [],
      stageTags: [],
      coreSatisfaction: '',
      structureSteps: [],
      requiredRoles: [],
      abstractFormula: text,
      deOriginalizedLevel: 'PARTIAL',
      referenceStrength: 'MEDIUM',
      confirmStatus: 'DRAFT',
      weight: 5,
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
    }
    unitService.save(unit)
    setUnits(unitService.getAll())
    updateChapterStatus(selectedChapters.map(ch => ch.id), 'ASSET_EXTRACTED')
    message.success('已提炼到资产库，入池前请做去原作化检查')
  }

  const addManualChapter = () => {
    if (!selectedSourceId) return
    addChForm.validateFields().then(values => {
      const current = chapterService.getBySource(selectedSourceId)
      const nextNumber = current.length > 0 ? Math.max(...current.map(ch => ch.chapterNumber)) + 1 : 1
      const chapter: DissectionChapter = {
        id: Date.now().toString(),
        sourceId: selectedSourceId,
        chapterNumber: values.chapterNumber ? Number(values.chapterNumber) : nextNumber,
        chapterTitle: values.chapterTitle || `第${nextNumber}章`,
        chapterRef: values.chapterTitle || `第${nextNumber}章`,
        rawText: values.rawText,
        wordCount: values.rawText.length,
        unitLabel: '',
        dissectionStatus: 'PENDING',
        createdAt: new Date().toISOString(),
      }
      chapterService.save(chapter)
      setChaptersMap(prev => ({ ...prev, [selectedSourceId]: chapterService.getBySource(selectedSourceId) }))
      setSelectedRowKeys([chapter.id])
      setManualOpen(false)
      addChForm.resetFields()
    })
  }

  const deleteSource = (sourceId: string) => {
    sourceService.delete(sourceId)
    reload(null)
    setSelectedRowKeys([])
    resetResults()
    if (routeSourceId === sourceId) navigate('/book-dissection')
    message.success('已删除拆书作品')
  }

  const confirmDeleteSource = (source: DissectionSource) => {
    Modal.confirm({
      title: `确认删除「${source.title}」？`,
      content: '删除后将同步移除该作品导入的章节与拆解文档，已入池的剧情单元不受影响。',
      okText: '确认删除',
      okType: 'danger',
      cancelText: '取消',
      onOk: () => deleteSource(source.id),
    })
  }

  const handleLibraryDrop = (event: React.DragEvent<HTMLElement>) => {
    event.preventDefault()
    event.stopPropagation()
    setIsDraggingFile(false)
    const files = Array.from(event.dataTransfer.files ?? []).filter(file =>
      /\.(txt|md)$/i.test(file.name) || file.type.startsWith('text/'),
    )
    if (files.length === 0) {
      message.warning('请拖入 TXT 或 Markdown (.md) 格式的小说文件')
      return
    }
    void importFiles(files)
  }

  const deleteChapter = (chapterId: string) => {
    chapterService.delete(chapterId)
    if (selectedSourceId) {
      setChaptersMap(prev => ({ ...prev, [selectedSourceId]: chapterService.getBySource(selectedSourceId) }))
    }
    setSelectedRowKeys(prev => prev.filter(key => String(key) !== chapterId))
  }

  const selectFirst = (count: number) => setSelectedRowKeys(chapters.slice(0, count).map(ch => ch.id))
  const addNext = (count: number) => {
    const selected = new Set(selectedRowKeys.map(String))
    const lastIndex = chapters.reduce((last, ch, index) => selected.has(ch.id) ? index : last, -1)
    const additions = chapters.slice(lastIndex + 1, lastIndex + 1 + count).map(ch => ch.id)
    setSelectedRowKeys(Array.from(new Set([...selectedRowKeys.map(String), ...additions])))
  }

  const chapterColumns: ColumnsType<DissectionChapter> = [
    { title: '序号', dataIndex: 'chapterNumber', width: 72, sorter: (a, b) => a.chapterNumber - b.chapterNumber },
    {
      title: '章节',
      dataIndex: 'chapterTitle',
      render: (_, row) => (
        <div className="bd-chapter-cell">
          <strong>{row.chapterTitle || row.chapterRef || '未命名'}</strong>
          {row.unitLabel && <span>{row.unitLabel}</span>}
        </div>
      ),
    },
    { title: '字数', dataIndex: 'wordCount', width: 92, render: value => `${value}` },
    { title: '状态', dataIndex: 'dissectionStatus', width: 94, render: formatStatus },
    {
      title: '',
      width: 92,
      render: (_, row) => (
        <Space size={2}>
          <Tooltip title="查看正文">
            <Button type="text" size="small" icon={<EyeOutlined />} onClick={() => setPreviewChapter(row)} />
          </Tooltip>
          <Tooltip title="删除章节">
            <Button type="text" size="small" icon={<DeleteOutlined />} onClick={() => deleteChapter(row.id)} />
          </Tooltip>
        </Space>
      ),
    },
  ]

  const renderDocumentStatus = (status: DissectionDocument['status']) => {
    if (status === 'RUNNING') return <Badge status="processing" text="生成中" />
    if (status === 'ERROR') return <Badge status="error" text="失败" />
    return <Badge status="success" text="完成" />
  }

  const renderResultWorkspace = () => (
    <section className="bd-docs">
      <aside className="bd-doc-list">
        <div className="bd-panel-title">
          <span>拆解文档</span>
          {totalCount > 0 && <Tag>{doneCount}/{totalCount}</Tag>}
        </div>
        {totalCount > 0 && <Progress percent={percent} size="small" showInfo={false} className="bd-doc-progress" />}
        {documents.length === 0 ? (
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="开始拆解后生成文档" />
        ) : documents.map(doc => (
          <button
            key={doc.id}
            type="button"
            className={`bd-doc-item ${selectedDocument?.id === doc.id ? 'active' : ''}`}
            onClick={() => setSelectedDocumentId(doc.id)}
          >
            <strong>{doc.optionLabel}</strong>
            <span>{doc.chapterRange}</span>
            {renderDocumentStatus(doc.status)}
          </button>
        ))}
      </aside>
      <article className="bd-doc-content" ref={docContentRef}>
        {selectedDocument ? (
          <>
            <header>
              <div>
                <h2>{selectedDocument.title}</h2>
                <p>{selectedDocument.chapterRange} · 约 {selectedDocument.contextTokenEstimate.toLocaleString()} token 上下文</p>
              </div>
              {renderDocumentStatus(selectedDocument.status)}
            </header>
            {selectedDocument.error ? (
              <Alert type="error" message={selectedDocument.error} showIcon />
            ) : selectedDocument.content ? (
              <ResultText text={selectedDocument.content} />
            ) : selectedDocument.status === 'RUNNING' ? (
              <div className="bd-doc-streaming-empty">
                <Badge status="processing" text="正在生成，内容会在这里实时出现" />
              </div>
            ) : (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无内容" />
            )}
          </>
        ) : (
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="选择左侧文档查看拆解内容" />
        )}
      </article>
    </section>
  )

  const renderAssetDrawer = () => (
    <Drawer title="拆书资产库" open={assetDrawerOpen} onClose={() => setAssetDrawerOpen(false)} width={560}>
      <div className="bd-asset-list">
        {units.length === 0 ? (
          <Empty description="还没有剧情单元" />
        ) : units.map(unit => (
          <section key={unit.id} className="bd-asset-card">
            <header>
              <strong>{unit.name}</strong>
              <Tag color={unit.confirmStatus === 'REFERENCE_POOL' ? 'purple' : 'default'}>
                {unit.confirmStatus === 'REFERENCE_POOL' ? '引用池' : unit.confirmStatus}
              </Tag>
            </header>
            <p>{unit.abstractFormula.slice(0, 220)}{unit.abstractFormula.length > 220 ? '...' : ''}</p>
            <Space>
              <Button
                size="small"
                icon={<SafetyCertificateOutlined />}
                onClick={() => {
                  unitService.save({ ...unit, deOriginalizedLevel: 'FULL', confirmStatus: 'CONFIRMED', updatedAt: new Date().toISOString() })
                  setUnits(unitService.getAll())
                }}
              >
                去原作化
              </Button>
              <Button
                size="small"
                type="primary"
                icon={<CheckCircleOutlined />}
                onClick={() => {
                  unitService.save({ ...unit, confirmStatus: 'REFERENCE_POOL', updatedAt: new Date().toISOString() })
                  setUnits(unitService.getAll())
                }}
              >
                加入引用池
              </Button>
              <Button size="small" danger icon={<DeleteOutlined />} onClick={() => { unitService.delete(unit.id); setUnits(unitService.getAll()) }} />
            </Space>
          </section>
        ))}
      </div>
    </Drawer>
  )

  return (
    <div className={`bd-page ${isListPage ? 'bd-page-list' : 'bd-page-detail'}`}>
      {isListPage && (
        <header className="bd-header">
          <div className="bd-header-top">
            <div className="bd-header-title">
              <div className="bd-title-row">
                <h1 className="bd-workshop-title">
                  <span>拆书研究</span>
                  <span className="bd-count-chip">{sources.length}</span>
                </h1>
              </div>
              <p className="bd-workshop-subtitle">
                导入参考小说并智能分章，从 13 个叙事维度拆解结构，再演化对标脑洞一键开书。
                {sources.length > 0 && (
                  <span className="bd-subtitle-stats">
                    <span>{librarySummary.totalChapters} 章</span>
                    <span>{formatCompactWords(librarySummary.totalWords)}</span>
                    <span>已拆 {librarySummary.dissectedChapters} 章</span>
                    {librarySummary.doneDocs > 0 && <span>{librarySummary.doneDocs} 份报告</span>}
                  </span>
                )}
              </p>
            </div>

            <div className="bd-header-actions">
              <button
                type="button"
                className="bd-asset-trigger"
                onClick={() => setAssetDrawerOpen(true)}
              >
                <FolderOpenOutlined />
                <span>拆书资产库</span>
                {(pooledCount > 0 || units.length > 0) && (
                  <span className="bd-asset-badge">{pooledCount > 0 ? pooledCount : units.length}</span>
                )}
              </button>
              <Button
                type="primary"
                className="bd-primary-btn bd-import-btn"
                icon={<UploadOutlined />}
                loading={importing}
                onClick={() => fileRef.current?.click()}
              >
                导入小说
              </Button>
            </div>
          </div>

          <div className="bd-filter-row">
            <div className="bd-filter-pills" role="tablist" aria-label="作品状态筛选">
              {[
                { key: 'all', label: '全部作品', count: librarySummary.totalBooks },
                { key: 'done', label: '已拆解', count: librarySummary.doneBooks },
                { key: 'pending', label: '待拆解', count: librarySummary.pendingBooks },
              ].map(tab => (
                <button
                  key={tab.key}
                  type="button"
                  className={`bd-filter-pill ${sourceFilter === tab.key ? 'active' : ''}`}
                  onClick={() => setSourceFilter(tab.key as 'all' | 'done' | 'pending')}
                >
                  <span>{tab.label}</span>
                  <span className="bd-pill-count">{tab.count}</span>
                </button>
              ))}
            </div>

            {sources.length > 0 && (
              <Input
                allowClear
                prefix={<SearchOutlined className="bd-search-icon" />}
                placeholder="搜索作品名称..."
                value={sourceKeyword}
                onChange={event => setSourceKeyword(event.target.value)}
                className="bd-library-search"
              />
            )}
          </div>
        </header>
      )}
      <input
        ref={fileRef}
        type="file"
        multiple
        accept=".txt,.md,text/plain,text/markdown"
        className="bd-hidden-input"
        onChange={event => void importFiles(Array.from(event.target.files ?? []))}
      />

      {isListPage ? (
        <main
          className={`bd-library-page ${isDraggingFile ? 'is-drag-over' : ''}`}
          onDragOver={event => {
            event.preventDefault()
            setIsDraggingFile(true)
          }}
          onDragLeave={event => {
            if (!event.currentTarget.contains(event.relatedTarget as Node)) {
              setIsDraggingFile(false)
            }
          }}
          onDrop={handleLibraryDrop}
        >
          {isDraggingFile && (
            <div className="bd-drop-overlay" aria-hidden="true">
              <div className="bd-drop-overlay-card">
                <InboxOutlined />
                <strong>松开即可导入小说</strong>
                <span>支持 TXT / Markdown (.md) 文件自动分章</span>
              </div>
            </div>
          )}

          {sources.length === 0 ? (
            <section className="bd-library-empty">
              <div className="bd-empty-visual">
                <BookOpenIcon className="bd-empty-svg" />
              </div>
              <h3>还没有导入拆书作品</h3>
              <p>支持上传或拖入 TXT / Markdown 小说文本，系统将自动识别章节并生成结构化拆解报告。</p>
              <div className="bd-empty-steps">
                <span>1. 导入 TXT / MD</span>
                <span>2. 智能切分章节</span>
                <span>3. 13 维结构拆解</span>
                <span>4. 沉淀可复用资产</span>
              </div>
              <Button type="primary" className="bd-primary-btn bd-import-btn" icon={<UploadOutlined />} onClick={() => fileRef.current?.click()}>
                导入第一本小说
              </Button>
            </section>
          ) : filteredSources.length === 0 ? (
            <section className="bd-library-empty">
              <div className="bd-empty-visual">
                <SearchOutlined />
              </div>
              <h3>没有找到匹配的作品</h3>
              <p>切换上方筛选状态，或清空搜索关键词再看看。</p>
              <Button className="bd-secondary-btn" onClick={() => { setSourceFilter('all'); setSourceKeyword('') }}>
                显示全部作品
              </Button>
            </section>
          ) : (
            <div className="bd-library-grid">
              {filteredSources.map(source => {
                const chList = chaptersMap[source.id] ?? []
                const docList = documentsMap[source.id] ?? []
                const bsList = brainstormsMap[source.id] ?? []
                const linkedNovelSession = bsList.find(item => item.createdNovelId)
                const count = chList.length
                const totalWords = chList.reduce((sum, ch) => sum + (ch.wordCount || 0), 0)
                const dissectedCount = chList.filter(ch => ch.dissectionStatus !== 'PENDING').length
                const doneDocsCount = docList.filter(doc => doc.status === 'DONE').length
                const progressPercent = count > 0 ? Math.round((dissectedCount / count) * 100) : 0
                const sourceUnits = units.filter(unit => unit.name.startsWith(source.title)).length
                const isStarted = dissectedCount > 0
                const isCompleted = count > 0 && dissectedCount === count
                const statusInfo = isCompleted
                  ? { label: '已完成拆解', cls: 'is-complete' }
                  : isStarted
                  ? { label: '拆解进行中', cls: 'is-progress' }
                  : { label: '待开始拆解', cls: 'is-pending' }

                return (
                  <article
                    key={source.id}
                    className="bd-library-card"
                    onClick={() => selectSource(source.id)}
                  >
                    <div className="bd-library-card-inner">
                      <div className="bd-card-visual">
                        <div className="bd-card-visual-left">
                          <span className={`bd-status-pill ${statusInfo.cls}`}>
                            <span className="bd-status-dot" />
                            {statusInfo.label}
                          </span>
                          {linkedNovelSession ? (
                            <button
                              type="button"
                              className="bd-linked-chip"
                              onClick={event => {
                                event.stopPropagation()
                                navigate(`/novels/${linkedNovelSession.createdNovelId}/volumes`)
                              }}
                              title={`进入已关联新书《${linkedNovelSession.createdNovelTitle}》`}
                            >
                              已开新书 ↗
                            </button>
                          ) : bsList.length > 0 ? (
                            <span className="bd-muted-tag">{bsList.length} 组脑洞</span>
                          ) : null}
                          {sourceUnits > 0 && (
                            <span className="bd-muted-tag">{sourceUnits} 资产</span>
                          )}
                        </div>

                        <div className="bd-card-visual-right" onClick={event => event.stopPropagation()}>
                          <Tooltip title="删除作品">
                            <Button
                              type="text"
                              danger
                              size="small"
                              className="bd-library-delete"
                              icon={<DeleteOutlined />}
                              onClick={() => confirmDeleteSource(source)}
                            />
                          </Tooltip>
                        </div>
                      </div>

                      <div className="bd-library-body">
                        <h2 title={source.title}>{source.title}</h2>

                        <div className="bd-book-metrics">
                          <div className="bd-metric-cell">
                            <span>章节规模</span>
                            <strong>{count} 章</strong>
                          </div>
                          <div className="bd-metric-cell">
                            <span>文本体量</span>
                            <strong>{formatCompactWords(totalWords)}</strong>
                          </div>
                          <div className="bd-metric-cell">
                            <span>拆解报告</span>
                            <strong>{doneDocsCount} 份</strong>
                          </div>
                        </div>

                        <div className="bd-book-progress-box">
                          <div className="bd-book-progress-head">
                            <span className="bd-book-progress-label">
                              {isStarted ? `已拆解 ${dissectedCount} / ${count} 章` : '待选取章节'}
                            </span>
                            <span className="bd-book-progress-pct">{progressPercent}%</span>
                          </div>
                          <Progress
                            percent={progressPercent}
                            showInfo={false}
                            strokeWidth={3}
                            strokeColor={isCompleted ? '#059669' : '#0f172a'}
                            trailColor="#e2e8f0"
                          />
                        </div>
                      </div>

                      <footer className="bd-library-footer">
                        <span className="bd-library-date">
                          <ClockCircleOutlined />
                          {new Date(source.createdAt).toLocaleDateString('zh-CN')}
                        </span>
                        <div className="bd-library-footer-actions">
                          {doneDocsCount > 0 && (
                            <button
                              type="button"
                              className="bd-library-docs-btn"
                              onClick={event => {
                                event.stopPropagation()
                                navigate(`/book-dissection/${source.id}/documents`)
                              }}
                            >
                              报告
                            </button>
                          )}
                          <button
                            type="button"
                            className="bd-library-docs-btn is-brainstorm"
                            onClick={event => {
                              event.stopPropagation()
                              navigate(`/book-dissection/${source.id}/brainstorm`)
                            }}
                          >
                            改写开书
                          </button>
                          <span className="bd-library-enter">
                            <span>拆书</span>
                            <ArrowRightIcon className="bd-enter-svg" />
                          </span>
                        </div>
                      </footer>
                    </div>
                  </article>
                )
              })}
            </div>
          )}
        </main>
      ) : !selectedSource ? (
        <main className="bd-library-page">
          <section className="bd-library-empty">
            <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="没有找到这本拆书作品">
              <Button type="primary" className="bd-primary-btn" onClick={() => navigate('/book-dissection')}>返回作品列表</Button>
            </Empty>
          </section>
        </main>
      ) : isDocumentsPage || isBrainstormPage ? (
        <>
          <div className="bd-detail-topbar">
            <Button className="bd-back-btn" icon={<ArrowLeftOutlined />} onClick={() => navigate('/book-dissection')}>
              作品库
            </Button>
            <div className="bd-topbar-title">
              <strong>{selectedSource.title}</strong>
              <div className="bd-workspace-tabs" role="tablist" aria-label="拆书工作区模式">
                <button
                  type="button"
                  onClick={() => navigate(`/book-dissection/${selectedSource.id}`)}
                >
                  <span>章节拆解</span>
                </button>
                <button
                  type="button"
                  className={isDocumentsPage ? 'active' : ''}
                  onClick={() => navigate(`/book-dissection/${selectedSource.id}/documents`)}
                >
                  <FileTextOutlined />
                  <span>拆解报告{documents.length > 0 ? ` (${documents.length})` : ''}</span>
                </button>
                <button
                  type="button"
                  className={isBrainstormPage ? 'active' : ''}
                  onClick={() => navigate(`/book-dissection/${selectedSource.id}/brainstorm`)}
                >
                  <FireOutlined />
                  <span>改写与开书</span>
                </button>
              </div>
            </div>
            <Space>
              {isDocumentsPage ? (
                <>
                  <Button className="bd-secondary-btn" disabled={documents.length === 0} onClick={saveUnitFromResults}>
                    提炼为单元
                  </Button>
                  <Button
                    type="primary"
                    className="bd-primary-btn"
                    onClick={() => navigate(`/book-dissection/${selectedSource.id}/brainstorm`)}
                  >
                    去改写开书
                  </Button>
                </>
              ) : (
                <Button className="bd-secondary-btn" icon={<FolderOpenOutlined />} onClick={() => setAssetDrawerOpen(true)}>
                  资产库{pooledCount > 0 ? ` (${pooledCount})` : ''}
                </Button>
              )}
            </Space>
          </div>
          <main className={isBrainstormPage ? 'bd-brainstorm-layout' : 'bd-document-layout'}>
            {isBrainstormPage ? (
              <BenchmarkWorkshop
                source={selectedSource}
                chapters={chapters}
                documents={documents}
                models={models}
                modelId={modelId}
                onModelChange={setModelId}
                onGoDissect={() => navigate(`/book-dissection/${selectedSource.id}`)}
                onSessionsUpdated={() => reload(selectedSource.id)}
              />
            ) : (
              renderResultWorkspace()
            )}
          </main>
        </>
      ) : (
        <>
          <div className="bd-detail-topbar">
            <Button className="bd-back-btn" icon={<ArrowLeftOutlined />} onClick={() => navigate('/book-dissection')}>
              作品库
            </Button>
            <div className="bd-topbar-title">
              <strong>{selectedSource.title}</strong>
              <div className="bd-workspace-tabs" role="tablist" aria-label="拆书工作区模式">
                <button type="button" className="active">
                  <span>章节拆解 ({chapters.length})</span>
                </button>
                <button
                  type="button"
                  onClick={() => navigate(`/book-dissection/${selectedSource.id}/documents`)}
                >
                  <FileTextOutlined />
                  <span>拆解报告{documents.length > 0 ? ` (${documents.length})` : ''}</span>
                </button>
                <button
                  type="button"
                  onClick={() => navigate(`/book-dissection/${selectedSource.id}/brainstorm`)}
                >
                  <FireOutlined />
                  <span>改写与开书</span>
                </button>
              </div>
            </div>
            <Space>
              <Button className="bd-secondary-btn" icon={<FolderOpenOutlined />} onClick={() => setAssetDrawerOpen(true)}>
                资产库{pooledCount > 0 ? ` (${pooledCount})` : ''}
              </Button>
              <Button type="primary" className="bd-primary-btn" icon={<UploadOutlined />} loading={importing} onClick={() => fileRef.current?.click()}>
                导入小说
              </Button>
            </Space>
          </div>
          <main className="bd-detail-layout">
            <section className="bd-chapters">
              <div className="bd-panel-title">
                <div className="bd-panel-title-meta">
                  <span>章节列表</span>
                  <em>已选 {selectedChapters.length} 章 · {selectedWordCount.toLocaleString()} 字</em>
                </div>
                {selectedSource && (
                  <Button size="small" className="bd-mini-btn" icon={<PlusOutlined />} onClick={() => setManualOpen(true)}>
                    单章导入
                  </Button>
                )}
              </div>
              <div className="bd-toolbar">
                <Button size="small" className="bd-pill-btn" onClick={() => selectFirst(3)}>黄金三章</Button>
                <Button size="small" className="bd-pill-btn" onClick={() => selectFirst(10)}>前 10 章</Button>
                <Button size="small" className="bd-pill-btn" onClick={() => addNext(10)}>+10 章</Button>
                <Button size="small" className="bd-pill-btn" onClick={() => addNext(50)}>+50 章</Button>
                <Button size="small" className="bd-pill-btn" onClick={() => setSelectedRowKeys(chapters.map(ch => ch.id))}>全选</Button>
                <Button size="small" className="bd-pill-btn" onClick={() => setSelectedRowKeys([])}>清空</Button>
              </div>
              <Table
                rowKey="id"
                size="small"
                columns={chapterColumns}
                dataSource={chapters}
                pagination={false}
                scroll={{ y: 'calc(100vh - 280px)' }}
                rowSelection={{
                  selectedRowKeys,
                  onChange: keys => {
                    setSelectedRowKeys(keys)
                    resetResults()
                  },
                }}
                locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="导入小说后显示章节" /> }}
              />
            </section>

            <aside className="bd-settings">
              <div className="bd-panel-title">
                <span>拆解配置</span>
                <em>{selectedOptions.length} 项维度</em>
              </div>
              <div className="bd-setting-block">
                <label>分析模型</label>
                <Select
                  value={modelId}
                  onChange={setModelId}
                  options={models.map(model => ({ value: String(model.id), label: model.displayName }))}
                  placeholder="选择模型"
                />
              </div>
              <div className="bd-setting-block bd-options-block">
                <div className="bd-check-head">
                  <label>拆解维度（建议选 3~6 项）</label>
                  <Space size={6}>
                    <Button size="small" className="bd-mini-btn" onClick={() => setSelectedOptionKeys(OPTIONS.map(item => item.key))}>全选</Button>
                    <Button size="small" className="bd-mini-btn" onClick={() => setSelectedOptionKeys([])}>清空</Button>
                  </Space>
                </div>
                <Checkbox.Group value={selectedOptionKeys} onChange={keys => setSelectedOptionKeys(keys.map(String))} className="bd-option-list">
                  {OPTIONS.map(option => {
                    const checked = selectedOptionKeys.includes(option.key)
                    return (
                      <Tooltip key={option.key} title={option.description} placement="left">
                        <label className={`bd-option ${checked ? 'selected' : ''}`}>
                          <Checkbox value={option.key} />
                          <strong>{option.label}</strong>
                        </label>
                      </Tooltip>
                    )
                  })}
                </Checkbox.Group>
              </div>
              <div className="bd-start-panel">
                {totalCount > 0 && (
                  <Progress
                    percent={percent}
                    size="small"
                    strokeColor="#0f172a"
                    trailColor="#e2e8f0"
                  />
                )}
                {running ? (
                  <Button danger block size="large" className="bd-stop-btn" icon={<StopOutlined />} onClick={stopDissection}>停止拆解</Button>
                ) : (
                  <Button
                    type="primary"
                    block
                    size="large"
                    className="bd-primary-btn"
                    icon={<RocketOutlined />}
                    disabled={!selectedSource || selectedChapters.length === 0 || selectedOptions.length === 0}
                    onClick={startDissection}
                  >
                    开始拆解（{selectedChapters.length} 章 · {selectedOptions.length} 项）
                  </Button>
                )}
                <p className="bd-settings-note">
                  所选章节将作为连续上下文统一分析，生成后可直接进入「改写与开书」。
                </p>
              </div>
            </aside>
          </main>
        </>
      )}

      {renderAssetDrawer()}

      <Drawer
        title={previewChapter ? `第${previewChapter.chapterNumber}章 ${previewChapter.chapterTitle || previewChapter.chapterRef || '未命名'}` : '章节正文'}
        open={!!previewChapter}
        onClose={() => setPreviewChapter(null)}
        width={720}
        extra={previewChapter ? <Tag>{previewChapter.wordCount} 字</Tag> : null}
      >
        {previewChapter && (
          <article className="bd-chapter-preview">
            <pre>{previewChapter.rawText}</pre>
          </article>
        )}
      </Drawer>

      <Modal title="手动导入单章" open={manualOpen} onOk={addManualChapter} onCancel={() => setManualOpen(false)} okText="导入">
        <Form form={addChForm} layout="vertical">
          <Form.Item name="chapterNumber" label="章节序号"><Input type="number" placeholder="不填则自动递增" /></Form.Item>
          <Form.Item name="chapterTitle" label="章节标题"><Input placeholder="如：第一章 入局" /></Form.Item>
          <Form.Item name="rawText" label="章节正文" rules={[{ required: true, message: '请填写章节正文' }]}>
            <TextArea autoSize={{ minRows: 8, maxRows: 16 }} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}

export default BookDissectionPage
