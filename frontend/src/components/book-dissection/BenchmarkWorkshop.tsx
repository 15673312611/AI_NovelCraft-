import React, { useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useDispatch } from 'react-redux'
import {
  Button,
  Checkbox,
  Empty,
  Input,
  InputNumber,
  Select,
  Tooltip,
  message,
} from 'antd'
import {
  ArrowLeftOutlined,
  ArrowRightOutlined,
  CheckCircleFilled,
  DeleteOutlined,
  EditOutlined,
  PlusOutlined,
  ReloadOutlined,
  RocketOutlined,
  SlidersOutlined,
  StopOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons'
import type { AppDispatch } from '@/store'
import { createNovel } from '@/store/slices/novelSlice'
import type { AIModel } from '@/services/creditService'
import type { DissectionChapter, DissectionDocument, DissectionSource } from '@/services/bookDissectionService'
import {
  BENCHMARK_GENRES,
  BENCHMARK_KEEP_ELEMENTS,
  BENCHMARK_MUTATE_DIRECTIONS,
  BENCHMARK_PLATFORMS,
  BENCHMARK_QUICK_REQUIREMENTS,
  NOVEL_PLAN_PRESETS,
  type BenchmarkCandidateTitle,
  type BenchmarkGeneratorConfig,
  type BenchmarkPitch,
  type DissectionBrainstormSession,
  brainstormService,
  buildBenchmarkBrainstormPrompt,
  buildBenchmarkDissectionContext,
  buildBenchmarkTitlesPrompt,
  buildPolishIdeaPrompt,
  composeNovelIdeaFromPitch,
  extractDissectionFormulaSummary,
  parseBenchmarkPitches,
  parseBenchmarkTitles,
  pickDefaultDocIds,
  streamChatPrompt,
} from '@/services/bookDissectionBrainstormService'

const { TextArea } = Input

interface BenchmarkWorkshopProps {
  source: DissectionSource
  chapters: DissectionChapter[]
  documents: DissectionDocument[]
  models: AIModel[]
  modelId: string
  onModelChange: (modelId: string) => void
  onGoDissect: () => void
  onSessionsUpdated?: () => void
}

type WorkshopStage = 'setup' | 'studio'

const PLATFORM_OPTIONS = [
  { value: BENCHMARK_PLATFORMS[0], label: '番茄小说' },
  { value: BENCHMARK_PLATFORMS[1], label: '七猫中文网' },
  { value: BENCHMARK_PLATFORMS[2], label: '起点中文网' },
  { value: BENCHMARK_PLATFORMS[3], label: '飞卢风格' },
  { value: BENCHMARK_PLATFORMS[4], label: '通用商业' },
]

const HOT_GENRES = ['都市脑洞', '高武 / 全民转职', '末世囤货', '规则怪谈', '穿书反派', '玄幻脑洞']

const QUICK_IDEA_HINTS = [
  { label: '底层绝境开局', text: BENCHMARK_QUICK_REQUIREMENTS[0] },
  { label: '彻底去皮换骨', text: BENCHMARK_QUICK_REQUIREMENTS[1] },
  { label: '冷静老六主角', text: BENCHMARK_QUICK_REQUIREMENTS[2] },
  { label: '前三章直接爆', text: BENCHMARK_QUICK_REQUIREMENTS[3] },
]

const DEFAULT_CONFIG = (docs: DissectionDocument[]): BenchmarkGeneratorConfig => ({
  platform: BENCHMARK_PLATFORMS[0],
  targetGenres: [],
  keepElements: ['黄金三章开局钩子', '核心外挂 / 金手指机制', '压抑→反转爽点节奏'],
  mutateDirections: ['跨题材土壤嫁接', '金手指变异升级', '规避原书毒点与降智'],
  customRequirement: '',
  pitchCount: 3,
  selectedDocIds: pickDefaultDocIds(docs),
})

const toggleItem = (list: string[], value: string) =>
  list.includes(value) ? list.filter(item => item !== value) : [...list, value]

const getErrorMessage = (error: unknown, fallback: string): string => {
  if (error instanceof Error && error.message) return error.message
  if (error && typeof error === 'object') {
    const record = error as { message?: string; response?: { data?: { message?: string } } }
    return record.message || record.response?.data?.message || fallback
  }
  return fallback
}

const BenchmarkWorkshop: React.FC<BenchmarkWorkshopProps> = ({
  source,
  chapters,
  documents,
  models,
  modelId,
  onModelChange,
  onGoDissect,
  onSessionsUpdated,
}) => {
  const navigate = useNavigate()
  const dispatch = useDispatch<AppDispatch>()

  const doneDocuments = useMemo(
    () => documents.filter(doc => doc.status === 'DONE' && doc.content.trim()),
    [documents],
  )

  const [stage, setStage] = useState<WorkshopStage>('setup')
  const [sessions, setSessions] = useState<DissectionBrainstormSession[]>([])
  const [activeSessionId, setActiveSessionId] = useState<string | null>(null)
  const [config, setConfig] = useState<BenchmarkGeneratorConfig>(() => DEFAULT_CONFIG(doneDocuments))

  const [pitches, setPitches] = useState<BenchmarkPitch[]>([])
  const [selectedPitchId, setSelectedPitchId] = useState<string | null>(null)
  const [expandedPitchId, setExpandedPitchId] = useState<string | null>(null)

  const [draftTitle, setDraftTitle] = useState('')
  const [draftDescription, setDraftDescription] = useState('')
  const [candidateTitles, setCandidateTitles] = useState<BenchmarkCandidateTitle[]>([])

  const [targetTotalChapters, setTargetTotalChapters] = useState(300)
  const [plannedVolumeCount, setPlannedVolumeCount] = useState(3)
  const [wordsPerChapter, setWordsPerChapter] = useState(2200)

  const [generatingPitches, setGeneratingPitches] = useState(false)
  const [streamingPreview, setStreamingPreview] = useState('')
  const [generatingTitles, setGeneratingTitles] = useState(false)
  const [polishingIdea, setPolishingIdea] = useState(false)
  const [creatingNovel, setCreatingNovel] = useState(false)

  const abortRef = useRef<AbortController | null>(null)
  const prevSourceIdRef = useRef<string>('')
  const doneDocumentsRef = useRef<DissectionDocument[]>(doneDocuments)
  doneDocumentsRef.current = doneDocuments

  const applySession = (session: DissectionBrainstormSession) => {
    setActiveSessionId(session.id)
    setConfig(session.config)
    setPitches(session.pitches)
    const targetPitch = session.pitches.find(p => p.id === session.selectedPitchId) ?? session.pitches[0] ?? null
    setSelectedPitchId(targetPitch?.id ?? null)
    setDraftTitle(session.draftTitle ?? targetPitch?.selectedTitle ?? '')
    setDraftDescription(session.draftDescription ?? (targetPitch ? composeNovelIdeaFromPitch(targetPitch) : ''))
    setCandidateTitles(targetPitch?.suggestedTitles ?? [])
    setStage(session.pitches.length > 0 || session.draftTitle || session.draftDescription ? 'studio' : 'setup')
  }

  useEffect(() => {
    const list = brainstormService.getBySource(source.id)
    setSessions(list)

    if (prevSourceIdRef.current !== source.id) {
      prevSourceIdRef.current = source.id
      setStreamingPreview('')
      if (list.length > 0) {
        applySession(list[0])
      } else {
        setActiveSessionId(null)
        setConfig(DEFAULT_CONFIG(doneDocumentsRef.current))
        setPitches([])
        setSelectedPitchId(null)
        setDraftTitle('')
        setDraftDescription('')
        setCandidateTitles([])
        setStage('setup')
      }
    }
  }, [source.id])

  useEffect(() => {
    if (doneDocuments.length > 0 && config.selectedDocIds.length === 0 && !activeSessionId) {
      setConfig(prev => ({ ...prev, selectedDocIds: pickDefaultDocIds(doneDocuments) }))
    }
  }, [doneDocuments, config.selectedDocIds.length, activeSessionId])

  useEffect(() => () => {
    abortRef.current?.abort()
  }, [])

  const contextInfo = useMemo(
    () => buildBenchmarkDissectionContext(source, doneDocuments, chapters, config.selectedDocIds),
    [source, doneDocuments, chapters, config.selectedDocIds],
  )

  const persistCurrentDraft = (patch?: Partial<DissectionBrainstormSession>) => {
    if (!activeSessionId) return
    const existing = brainstormService.getById(activeSessionId)
    if (!existing) return
    const next: DissectionBrainstormSession = {
      ...existing,
      config,
      pitches,
      selectedPitchId: selectedPitchId ?? undefined,
      draftTitle,
      draftDescription,
      ...patch,
      updatedAt: new Date().toISOString(),
    }
    brainstormService.save(next)
    setSessions(brainstormService.getBySource(source.id))
    onSessionsUpdated?.()
  }

  const selectPitch = (pitch: BenchmarkPitch, preferredTitle?: string) => {
    const nextTitle = preferredTitle || pitch.selectedTitle || pitch.suggestedTitles[0]?.title || ''
    const nextIdea = composeNovelIdeaFromPitch(pitch)
    setSelectedPitchId(pitch.id)
    setDraftTitle(nextTitle)
    setDraftDescription(nextIdea)
    setCandidateTitles(pitch.suggestedTitles)
    persistCurrentDraft({
      selectedPitchId: pitch.id,
      draftTitle: nextTitle,
      draftDescription: nextIdea,
    })
  }

  const handleStartNewRound = () => {
    setActiveSessionId(null)
    setConfig(DEFAULT_CONFIG(doneDocuments))
    setPitches([])
    setSelectedPitchId(null)
    setDraftTitle('')
    setDraftDescription('')
    setCandidateTitles([])
    setStage('setup')
  }

  const handleGeneratePitches = async () => {
    if (!modelId) {
      message.warning('请先选择模型')
      return
    }
    if (doneDocuments.length === 0 && chapters.length === 0) {
      message.warning('请先导入小说章节后再生成对标脑洞')
      return
    }

    abortRef.current?.abort()
    const controller = new AbortController()
    abortRef.current = controller

    setGeneratingPitches(true)
    setStreamingPreview('')

    try {
      const prompt = buildBenchmarkBrainstormPrompt(source, contextInfo.contextText, config)
      const fullText = await streamChatPrompt(
        prompt,
        modelId,
        (_, accumulated) => setStreamingPreview(accumulated),
        controller.signal,
      )

      const parsed = parseBenchmarkPitches(fullText, config.targetGenres.join(' · ') || '商业脑洞')
      if (parsed.length === 0) {
        throw new Error('未能解析出有效脑洞方案，请重试')
      }

      const firstPitch = parsed[0]
      const initialTitle = firstPitch.selectedTitle || firstPitch.suggestedTitles[0]?.title || ''
      const initialDesc = composeNovelIdeaFromPitch(firstPitch)
      const now = new Date().toISOString()

      const session: DissectionBrainstormSession = {
        id: `${Date.now()}`,
        sourceId: source.id,
        sourceTitle: source.title,
        config,
        pitches: parsed,
        selectedPitchId: firstPitch.id,
        draftTitle: initialTitle,
        draftDescription: initialDesc,
        createdAt: now,
        updatedAt: now,
      }
      brainstormService.save(session)
      setSessions(brainstormService.getBySource(source.id))
      onSessionsUpdated?.()
      applySession(session)
      message.success(`已生成 ${parsed.length} 个对标脑洞方案`)
    } catch (error: unknown) {
      if (!(error instanceof Error && error.name === 'AbortError')) {
        message.error(`生成脑洞失败：${getErrorMessage(error, '请稍后重试')}`)
      }
    } finally {
      setGeneratingPitches(false)
      setStreamingPreview('')
      abortRef.current = null
    }
  }

  const handleStopGenerating = () => {
    abortRef.current?.abort()
    setGeneratingPitches(false)
    setStreamingPreview('')
    message.info('已停止生成')
  }

  const handleGenerateMoreTitles = async () => {
    if (!modelId) {
      message.warning('请先选择模型')
      return
    }
    if (!draftDescription.trim() && !draftTitle.trim()) {
      message.warning('请先选一个脑洞或填写核心构思，再生成对标书名')
      return
    }

    setGeneratingTitles(true)
    try {
      const prompt = buildBenchmarkTitlesPrompt({
        sourceTitle: source.title,
        currentTitle: draftTitle,
        currentIdea: draftDescription || config.customRequirement || source.title,
        platform: config.platform,
        customHint: config.targetGenres.join('、'),
      })
      const raw = await streamChatPrompt(prompt, modelId)
      const titles = parseBenchmarkTitles(raw)
      if (titles.length === 0) throw new Error('未生成有效书名')
      setCandidateTitles(titles)
      message.success(`已生成 ${titles.length} 个候选书名`)
    } catch (error: unknown) {
      message.error(`生成对标书名失败：${getErrorMessage(error, '请重试')}`)
    } finally {
      setGeneratingTitles(false)
    }
  }

  const handleMergeDissectionReference = () => {
    const summary = extractDissectionFormulaSummary(doneDocuments, config.selectedDocIds)
    if (!summary) {
      message.warning('当前没有可提取的拆解报告内容')
      return
    }

    const marker = '【对标拆书结构参考（去原作化骨架）】'
    const base = draftDescription.split(marker)[0].trim()
    const merged = base ? `${base}\n\n${summary}` : summary
    if (merged.length > 20000) {
      message.warning('合并后字数超过 20000 字上限，请精简后再试')
      return
    }
    setDraftDescription(merged)
    persistCurrentDraft({ draftDescription: merged })
    message.success('已将拆书结构骨架融入核心构思')
  }

  const handlePolishIdea = async () => {
    if (!modelId) {
      message.warning('请先选择模型')
      return
    }
    if (!draftDescription.trim()) {
      message.warning('请先输入或生成一个脑洞构思')
      return
    }
    setPolishingIdea(true)
    try {
      const notes = extractDissectionFormulaSummary(doneDocuments, config.selectedDocIds)
      const prompt = buildPolishIdeaPrompt({
        sourceTitle: source.title,
        currentTitle: draftTitle,
        currentIdea: draftDescription,
        platform: config.platform,
        dissectionNotes: notes,
        customRequirement: config.customRequirement,
      })
      const polished = (await streamChatPrompt(prompt, modelId)).trim()
      if (!polished) throw new Error('未返回有效内容')
      setDraftDescription(polished)
      persistCurrentDraft({ draftDescription: polished })
      message.success('已润色扩写核心构思')
    } catch (error: unknown) {
      message.error(`润色失败：${getErrorMessage(error, '请重试')}`)
    } finally {
      setPolishingIdea(false)
    }
  }

  const validateBeforeLaunch = () => {
    const title = draftTitle.trim()
    const desc = draftDescription.trim()
    if (!title) {
      message.warning('请先填写或点选一个作品名称')
      return null
    }
    if (desc.length < 50) {
      message.warning('核心脑洞构思至少需要 50 个字，方便下游生成有效全书大纲')
      return null
    }
    if (desc.length > 20000) {
      message.error('核心构思字数不能超过 20000 字')
      return null
    }
    return { title, desc }
  }

  const handleOneClickCreateNovel = async () => {
    const validated = validateBeforeLaunch()
    if (!validated) return

    setCreatingNovel(true)
    try {
      const created = await dispatch(createNovel({
        title: validated.title,
        description: validated.desc,
        targetTotalChapters,
        wordsPerChapter,
        plannedVolumeCount,
        totalWordTarget: targetTotalChapters * wordsPerChapter,
      })).unwrap()

      if (activeSessionId) {
        brainstormService.markNovelCreated(activeSessionId, created.id, created.title)
        setSessions(brainstormService.getBySource(source.id))
        onSessionsUpdated?.()
      } else {
        const now = new Date().toISOString()
        const adhocSession: DissectionBrainstormSession = {
          id: `${Date.now()}`,
          sourceId: source.id,
          sourceTitle: source.title,
          config,
          pitches,
          selectedPitchId: selectedPitchId ?? undefined,
          draftTitle: validated.title,
          draftDescription: validated.desc,
          createdNovelId: created.id,
          createdNovelTitle: created.title,
          createdAt: now,
          updatedAt: now,
        }
        brainstormService.save(adhocSession)
        setActiveSessionId(adhocSession.id)
        setSessions(brainstormService.getBySource(source.id))
        onSessionsUpdated?.()
      }

      message.success(`《${created.title}》开书成功`)
      navigate(`/novels/${created.id}/volumes`, {
        state: { initialIdea: validated.desc, autoGenerate: true },
      })
    } catch (error: unknown) {
      message.error(getErrorMessage(error, '一键开书失败，请重试'))
    } finally {
      setCreatingNovel(false)
    }
  }

  const handleOpenInWizard = () => {
    const title = draftTitle.trim()
    const desc = draftDescription.trim()
    if (!title && !desc) {
      message.warning('请先生成或填写书名与核心脑洞')
      return
    }
    persistCurrentDraft()
    navigate('/novels/new', {
      state: {
        prefillTitle: title,
        prefillDescription: desc,
        targetTotalChapters,
        plannedVolumeCount,
        wordsPerChapter,
        fromDissectionTitle: source.title,
      },
    })
  }

  const activeSession = sessions.find(s => s.id === activeSessionId) ?? null
  const activePlatformLabel = PLATFORM_OPTIONS.find(p => p.value === config.platform)?.label ?? config.platform

  /* ════════════════════════════════════════════════════════════════
     阶段一：居中的改写策划台（大留白、清晰分块、专注生成）
     ════════════════════════════════════════════════════════════════ */
  if (stage === 'setup') {
    return (
      <div className="bw-setup-wrap">
        <div className="bw-setup-container">
          <div className="bw-setup-hero">
            <div>
              <h2>基于《{source.title}》改写新脑洞</h2>
              <p>抽取原著底层卖点与节奏骨架，按你的赛道偏好生成差异化新书方案。</p>
            </div>
            <div className="bw-setup-hero-actions">
              {sessions.length > 0 && (
                <Select
                  size="middle"
                  value={activeSessionId ?? undefined}
                  placeholder="打开历史脑洞方案"
                  style={{ width: 210 }}
                  onChange={id => {
                    const found = sessions.find(s => s.id === id)
                    if (found) applySession(found)
                  }}
                  options={sessions.map((s, idx) => ({
                    value: s.id,
                    label: `${s.draftTitle || s.pitches[0]?.selectedTitle || `方案 #${sessions.length - idx}`}${s.createdNovelId ? ' · 已开书' : ''}`,
                  }))}
                />
              )}
              <Button type="link" onClick={() => setStage('studio')}>
                跳过生成，直接手写开书 <ArrowRightOutlined />
              </Button>
            </div>
          </div>

          <div className="bw-setup-card">
            {/* 模块 1：拆书依据 */}
            <div className="bw-section">
              <div className="bw-section-head">
                <span className="bw-step-num">01</span>
                <div>
                  <h4>拆书参考依据</h4>
                  <p>
                    {doneDocuments.length > 0
                      ? '默认已勾选核心拆解报告，生成时将提炼其中结构而不照搬原书人物与名词。'
                      : '当前还没有拆解报告，将直接读取原书前 4 章内容逆向提炼卖点。'}
                  </p>
                </div>
                {doneDocuments.length === 0 && (
                  <Button size="small" onClick={onGoDissect}>先去拆解报告</Button>
                )}
              </div>

              {doneDocuments.length > 0 && (
                <div className="bw-doc-checks">
                  {doneDocuments.map(doc => {
                    const checked = config.selectedDocIds.includes(doc.id)
                    return (
                      <label key={doc.id} className={`bw-doc-check ${checked ? 'is-checked' : ''}`}>
                        <Checkbox
                          checked={checked}
                          onChange={() =>
                            setConfig(prev => ({
                              ...prev,
                              selectedDocIds: toggleItem(prev.selectedDocIds, doc.id),
                            }))
                          }
                        />
                        <span>{doc.optionLabel}</span>
                        <em>{doc.chapterRange}</em>
                      </label>
                    )
                  })}
                </div>
              )}
            </div>

            {/* 模块 2：平台与目标赛道 */}
            <div className="bw-section">
              <div className="bw-section-head">
                <span className="bw-step-num">02</span>
                <div>
                  <h4>平台调性与跨界赛道</h4>
                  <p>选定目标阅读平台，并点选或输入想跨界嫁接的新题材（留空则由 AI 自由发挥）。</p>
                </div>
              </div>

              <div className="bw-two-col">
                <div className="bw-input-group">
                  <label>目标平台</label>
                  <div className="bw-seg">
                    {PLATFORM_OPTIONS.map(item => (
                      <button
                        key={item.value}
                        type="button"
                        className={config.platform === item.value ? 'active' : ''}
                        onClick={() => setConfig(prev => ({ ...prev, platform: item.value }))}
                      >
                        {item.label}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="bw-input-group">
                  <label>生成方案数 & 分析模型</label>
                  <div className="bw-inline-pair">
                    <Select
                      value={modelId}
                      onChange={onModelChange}
                      options={models.map(m => ({ value: String(m.id), label: m.displayName }))}
                      placeholder="选择模型"
                      style={{ flex: 1 }}
                    />
                    <Select
                      value={config.pitchCount}
                      onChange={pitchCount => setConfig(prev => ({ ...prev, pitchCount }))}
                      options={[
                        { value: 2, label: '2 个方案' },
                        { value: 3, label: '3 个方案' },
                        { value: 4, label: '4 个方案' },
                      ]}
                      style={{ width: 110 }}
                    />
                  </div>
                </div>
              </div>

              <div className="bw-input-group">
                <label>目标赛道（可多选或直接输入自定义题材）</label>
                <Select
                  mode="tags"
                  size="large"
                  value={config.targetGenres}
                  onChange={targetGenres => setConfig(prev => ({ ...prev, targetGenres }))}
                  placeholder="输入自定义题材按回车，或点击下方常见热门赛道..."
                  options={BENCHMARK_GENRES.map(g => ({ value: g, label: g }))}
                  style={{ width: '100%' }}
                />
                <div className="bw-hot-links">
                  <span>热门点选：</span>
                  {HOT_GENRES.map(g => (
                    <button
                      key={g}
                      type="button"
                      className={config.targetGenres.includes(g) ? 'active' : ''}
                      onClick={() =>
                        setConfig(prev => ({ ...prev, targetGenres: toggleItem(prev.targetGenres, g) }))
                      }
                    >
                      {config.targetGenres.includes(g) ? '✓ ' : '+ '}
                      {g}
                    </button>
                  ))}
                </div>
              </div>
            </div>

            {/* 模块 3：骨相保留与魔改突破 */}
            <div className="bw-section">
              <div className="bw-section-head">
                <span className="bw-step-num">03</span>
                <div>
                  <h4>保留骨相与创新方向</h4>
                  <p>决定保留原书的哪部分爽点结构，以及要做出怎样的差异化突破。</p>
                </div>
              </div>

              <div className="bw-two-col">
                <div className="bw-checklist-box">
                  <h5>保留原书骨相</h5>
                  <div className="bw-checklist">
                    {BENCHMARK_KEEP_ELEMENTS.map(item => (
                      <Checkbox
                        key={item}
                        checked={config.keepElements.includes(item)}
                        onChange={() =>
                          setConfig(prev => ({ ...prev, keepElements: toggleItem(prev.keepElements, item) }))
                        }
                      >
                        {item}
                      </Checkbox>
                    ))}
                  </div>
                </div>

                <div className="bw-checklist-box">
                  <h5>魔改突破方向</h5>
                  <div className="bw-checklist">
                    {BENCHMARK_MUTATE_DIRECTIONS.map(item => (
                      <Checkbox
                        key={item}
                        checked={config.mutateDirections.includes(item)}
                        onChange={() =>
                          setConfig(prev => ({ ...prev, mutateDirections: toggleItem(prev.mutateDirections, item) }))
                        }
                      >
                        {item}
                      </Checkbox>
                    ))}
                  </div>
                </div>
              </div>
            </div>

            {/* 模块 4：额外要求 & 生成 */}
            <div className="bw-section">
              <div className="bw-section-head">
                <span className="bw-step-num">04</span>
                <div>
                  <h4>补充定制要求（选填）</h4>
                  <p>有具体的职业、金手指想法或想避开的毒点，可以直接告诉 AI。</p>
                </div>
              </div>

              <TextArea
                value={config.customRequirement}
                onChange={e => setConfig(prev => ({ ...prev, customRequirement: e.target.value }))}
                autoSize={{ minRows: 3, maxRows: 5 }}
                placeholder="例如：主角改成外卖员，金手指改成能看见万物因果线；开局退婚反杀，节奏要快..."
              />
              <div className="bw-hot-links">
                <span>快捷追加：</span>
                {QUICK_IDEA_HINTS.map(hint => (
                  <button
                    key={hint.label}
                    type="button"
                    onClick={() =>
                      setConfig(prev => ({
                        ...prev,
                        customRequirement: prev.customRequirement.trim()
                          ? `${prev.customRequirement.trim()}；${hint.text}`
                          : hint.text,
                      }))
                    }
                  >
                    + {hint.label}
                  </button>
                ))}
              </div>
            </div>

            {/* 实时生成预览 */}
            {generatingPitches && (
              <div className="bw-streaming-box">
                <div className="bw-streaming-head">
                  <ThunderboltOutlined spin />
                  <span>正在提炼《{source.title}》核心卖点并演化对标脑洞...</span>
                  <em>{streamingPreview.length} 字</em>
                </div>
                <pre>{streamingPreview || '正在构思跨界世界观、主角绝境与黄金三章切口...'}</pre>
              </div>
            )}

            <div className="bw-setup-footer">
              {generatingPitches ? (
                <Button danger size="large" icon={<StopOutlined />} onClick={handleStopGenerating}>
                  停止生成
                </Button>
              ) : (
                <Button
                  type="primary"
                  size="large"
                  className="bw-primary-cta"
                  icon={<ThunderboltOutlined />}
                  onClick={handleGeneratePitches}
                >
                  生成对标脑洞与候选书名
                </Button>
              )}
            </div>
          </div>
        </div>
      </div>
    )
  }

  /* ════════════════════════════════════════════════════════════════
     阶段二：左选右改 · 聚焦开书双栏工作台（配置已退场，纯粹决策与编辑）
     ════════════════════════════════════════════════════════════════ */
  return (
    <div className="bw-studio-wrap">
      {/* 顶部轻量控制条 */}
      <div className="bw-studio-bar">
        <div className="bw-studio-bar-left">
          <Button
            icon={<SlidersOutlined />}
            onClick={() => setStage('setup')}
          >
            调整改写条件
          </Button>
          <span className="bw-studio-summary">
            {activePlatformLabel}
            {' · '}
            {config.targetGenres.length > 0 ? config.targetGenres.join(' / ') : '自由跨界'}
            {' · '}
            {contextInfo.modeLabel}
          </span>
        </div>

        <div className="bw-studio-bar-right">
          {sessions.length > 0 && (
            <Select
              value={activeSessionId ?? undefined}
              placeholder="切换历史方案"
              style={{ width: 220 }}
              onChange={id => {
                const found = sessions.find(s => s.id === id)
                if (found) applySession(found)
              }}
              options={sessions.map((s, idx) => ({
                value: s.id,
                label: `${s.draftTitle || s.pitches[0]?.selectedTitle || `方案 #${sessions.length - idx}`}${s.createdNovelId ? ' · 已开书' : ''}`,
              }))}
            />
          )}
          <Button icon={<PlusOutlined />} onClick={handleStartNewRound}>
            新一轮
          </Button>
          {activeSession && (
            <Tooltip title="删除当前方案记录">
              <Button
                danger
                type="text"
                icon={<DeleteOutlined />}
                onClick={() => {
                  brainstormService.delete(activeSession.id)
                  const next = brainstormService.getBySource(source.id)
                  setSessions(next)
                  onSessionsUpdated?.()
                  if (next[0]) applySession(next[0])
                  else handleStartNewRound()
                }}
              />
            </Tooltip>
          )}
          {activeSession?.createdNovelId && (
            <Button
              type="primary"
              ghost
              onClick={() => navigate(`/novels/${activeSession.createdNovelId}/volumes`)}
            >
              进入已开新书《{activeSession.createdNovelTitle}》 →
            </Button>
          )}
        </div>
      </div>

      {/* 主双栏：左 42% 选方案 · 右 58% 编辑并一键开书 */}
      <div className="bw-studio-grid">
        {/* 左栏：脑洞方向对比 */}
        <section className="bw-pitch-col">
          <div className="bw-col-header">
            <div>
              <h3>脑洞方案</h3>
              <span>点击左侧任意卡片即可填入右侧开书台</span>
            </div>
            {generatingPitches ? (
              <Button size="small" danger icon={<StopOutlined />} onClick={handleStopGenerating}>
                停止
              </Button>
            ) : (
              <Button
                size="small"
                icon={<ReloadOutlined />}
                onClick={handleGeneratePitches}
              >
                按当前条件重生成
              </Button>
            )}
          </div>

          {generatingPitches ? (
            <div className="bw-streaming-box">
              <div className="bw-streaming-head">
                <ThunderboltOutlined spin />
                <span>正在重新生成方案...</span>
                <em>{streamingPreview.length} 字</em>
              </div>
              <pre>{streamingPreview || '正在构思中...'}</pre>
            </div>
          ) : pitches.length === 0 ? (
            <div className="bw-empty-pitch">
              <Empty
                image={Empty.PRESENTED_IMAGE_SIMPLE}
                description="当前处于手写开书模式，可直接编辑右侧表单，或返回设定条件由 AI 生成多个对标方案。"
              >
                <Button type="primary" onClick={() => setStage('setup')}>
                  <ArrowLeftOutlined /> 去设置条件并生成脑洞
                </Button>
              </Empty>
            </div>
          ) : (
            <div className="bw-pitch-list">
              {pitches.map((pitch, idx) => {
                const selected = pitch.id === selectedPitchId
                const expanded = expandedPitchId === pitch.id
                return (
                  <article
                    key={pitch.id}
                    className={`bw-pitch-card ${selected ? 'is-selected' : ''}`}
                    onClick={() => selectPitch(pitch)}
                  >
                    <div className="bw-pitch-top">
                      <div className="bw-pitch-title">
                        <span className="bw-pitch-idx">方案 {idx + 1}</span>
                        <h4>{pitch.directionName}</h4>
                      </div>
                      {selected && (
                        <span className="bw-selected-badge">
                          <CheckCircleFilled /> 已选用
                        </span>
                      )}
                    </div>

                    <div className="bw-pitch-genre">{pitch.targetGenre}</div>

                    {pitch.oneLineHook && (
                      <p className="bw-pitch-hook">{pitch.oneLineHook}</p>
                    )}

                    <div className="bw-pitch-meta">
                      {pitch.protagonistSetup && (
                        <div><strong>主角绝境：</strong>{pitch.protagonistSetup}</div>
                      )}
                      {pitch.goldenFingerMutation && (
                        <div><strong>核心机制：</strong>{pitch.goldenFingerMutation}</div>
                      )}
                      {expanded && (
                        <>
                          {pitch.borrowedSkeleton && (
                            <div><strong>保留骨相：</strong>{pitch.borrowedSkeleton}</div>
                          )}
                          {pitch.goldenThreeChapters && (
                            <div><strong>黄金三章：</strong>{pitch.goldenThreeChapters}</div>
                          )}
                          {pitch.satisfactionEngine && (
                            <div><strong>爽点节奏：</strong>{pitch.satisfactionEngine}</div>
                          )}
                          {pitch.differentiationCheck && (
                            <div><strong>差异避坑：</strong>{pitch.differentiationCheck}</div>
                          )}
                        </>
                      )}
                    </div>

                    <div className="bw-pitch-foot" onClick={e => e.stopPropagation()}>
                      <button
                        type="button"
                        className="bw-link-action"
                        onClick={() => setExpandedPitchId(expanded ? null : pitch.id)}
                      >
                        {expanded ? '收起细节' : '展开三章与骨相细节'}
                      </button>
                      <button
                        type="button"
                        className="bw-link-action is-primary"
                        onClick={() => selectPitch(pitch)}
                      >
                        {selected ? '已同步至右侧' : '选用此方案 →'}
                      </button>
                    </div>
                  </article>
                )
              })}
            </div>
          )}
        </section>

        {/* 右栏：专注开书工作台 */}
        <section className="bw-launch-col">
          <div className="bw-launch-card">
            <div className="bw-col-header">
              <div>
                <h3><EditOutlined /> 开书台（书名与核心脑洞）</h3>
                <span>这里的内容会直接写入新建小说，并用于自动生成全书大纲与分卷</span>
              </div>
            </div>

            {/* 书名 + 候选书名 */}
            <div className="bw-form-block">
              <div className="bw-form-label-row">
                <label>作品名称</label>
                <Button
                  size="small"
                  type="text"
                  icon={<ReloadOutlined spin={generatingTitles} />}
                  disabled={generatingTitles}
                  onClick={handleGenerateMoreTitles}
                >
                  换一批对标书名
                </Button>
              </div>
              <Input
                size="large"
                value={draftTitle}
                onChange={e => setDraftTitle(e.target.value)}
                onBlur={() => persistCurrentDraft()}
                placeholder="输入新书书名，或点选下方候选对标书名..."
              />
              {candidateTitles.length > 0 && (
                <div className="bw-title-picks">
                  {candidateTitles.map(item => {
                    const active = draftTitle.trim() === item.title
                    return (
                      <Tooltip key={item.title} title={item.hookNote || item.formulaTag || '点击使用'}>
                        <button
                          type="button"
                          className={`bw-title-pick ${active ? 'active' : ''}`}
                          onClick={() => {
                            setDraftTitle(item.title)
                            persistCurrentDraft({ draftTitle: item.title })
                          }}
                        >
                          <span>《{item.title}》</span>
                          {item.formulaTag && <em>{item.formulaTag}</em>}
                        </button>
                      </Tooltip>
                    )
                  })}
                </div>
              )}
            </div>

            {/* 核心脑洞设定 */}
            <div className="bw-form-block">
              <div className="bw-form-label-row">
                <label>核心脑洞构思</label>
                <div className="bw-editor-tools">
                  <Tooltip title="从所选拆解报告中提炼结构公式与爽点节奏，附入构思末尾">
                    <Button
                      size="small"
                      disabled={doneDocuments.length === 0}
                      onClick={handleMergeDissectionReference}
                    >
                      + 融入拆书骨架
                    </Button>
                  </Tooltip>
                  <Button
                    size="small"
                    loading={polishingIdea}
                    disabled={!draftDescription.trim()}
                    onClick={handlePolishIdea}
                  >
                    AI 润色扩写
                  </Button>
                </div>
              </div>
              <TextArea
                value={draftDescription}
                onChange={e => setDraftDescription(e.target.value)}
                onBlur={() => persistCurrentDraft()}
                autoSize={{ minRows: 12, maxRows: 20 }}
                placeholder="这里填写新书的完整核心构思（世界观、主角处境、金手指机制、前三章开局切口、核心爽点与对标参考）..."
              />
              <div className="bw-editor-foot">
                <span className={draftDescription.trim().length > 20000 ? 'is-error' : ''}>
                  当前 {draftDescription.trim().length} 字（最少 50 字，上限 20000 字）
                </span>
                {draftDescription && (
                  <button
                    type="button"
                    className="bw-link-action"
                    onClick={() => {
                      setDraftDescription('')
                      persistCurrentDraft({ draftDescription: '' })
                    }}
                  >
                    清空内容
                  </button>
                )}
              </div>
            </div>

            {/* 创作规模 */}
            <div className="bw-form-block bw-plan-box">
              <div className="bw-form-label-row">
                <label>创作计划</label>
                <div className="bw-preset-links">
                  {NOVEL_PLAN_PRESETS.map(preset => (
                    <button
                      key={preset.label}
                      type="button"
                      className={
                        targetTotalChapters === preset.chapters && plannedVolumeCount === preset.volumes
                          ? 'active'
                          : ''
                      }
                      onClick={() => {
                        setTargetTotalChapters(preset.chapters)
                        setPlannedVolumeCount(preset.volumes)
                        setWordsPerChapter(preset.wordsPerChapter)
                      }}
                    >
                      {preset.label}（{preset.chapters}章）
                    </button>
                  ))}
                </div>
              </div>

              <div className="bw-plan-inputs">
                <div>
                  <span>目标总章数</span>
                  <InputNumber
                    min={1}
                    precision={0}
                    value={targetTotalChapters}
                    onChange={val => setTargetTotalChapters(Number(val) || 1)}
                    addonAfter="章"
                    style={{ width: '100%' }}
                  />
                </div>
                <div>
                  <span>计划卷数</span>
                  <InputNumber
                    min={1}
                    max={targetTotalChapters}
                    precision={0}
                    value={plannedVolumeCount}
                    onChange={val => setPlannedVolumeCount(Number(val) || 1)}
                    addonAfter="卷"
                    style={{ width: '100%' }}
                  />
                </div>
                <div>
                  <span>单章预计字数</span>
                  <InputNumber
                    min={100}
                    step={100}
                    precision={0}
                    value={wordsPerChapter}
                    onChange={val => setWordsPerChapter(Number(val) || 2000)}
                    addonAfter="字"
                    style={{ width: '100%' }}
                  />
                </div>
              </div>
              <div className="bw-plan-hint">
                预计全书 {(targetTotalChapters * wordsPerChapter).toLocaleString()} 字
              </div>
            </div>

            {/* 底部开书动作 */}
            <div className="bw-launch-actions">
              <Button
                type="primary"
                size="large"
                className="bw-primary-cta bw-launch-btn"
                icon={<RocketOutlined />}
                loading={creatingNovel}
                onClick={handleOneClickCreateNovel}
              >
                一键开书 · 立即生成大纲
              </Button>
              <Button size="large" onClick={handleOpenInWizard}>
                带入「新建小说」页微调
              </Button>
            </div>
          </div>
        </section>
      </div>
    </div>
  )
}

export default BenchmarkWorkshop
