import React, { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useDispatch } from 'react-redux'
import { Checkbox, Input, InputNumber, Select, message } from 'antd'
import {
  AdjustmentsHorizontalIcon,
  ArrowPathIcon,
  CheckIcon,
  PlusIcon,
  RocketLaunchIcon,
  SparklesIcon,
} from '@heroicons/react/24/outline'
import type { AppDispatch } from '@/store'
import { createNovel } from '@/store/slices/novelSlice'
import { bdApi, streamBDSSE } from '../api'
import { ModelSelect } from '../components/shared'
import { useDissectionModels } from '../hooks/useModels'
import { TEMPLATE_TYPE_META, type ForkPitch, type ForkSessionDTO, type TemplateDTO } from '../types'
import { CreateSubBar, useWorkspace } from './WorkspaceLayout'

const PLATFORMS = ['番茄小说', '七猫中文网', '起点中文网', '飞卢风格', '通用商业']
const PRESET_GENRES = [
  '都市爽文',
  '玄幻修仙',
  '都市神豪',
  '都市神医',
  '重生年代',
  '高武升级',
  '历史架空',
  '古代言情',
  '现代言情',
  '悬疑民俗',
  '种田基建',
  '宫斗宅斗',
  '仙侠奇缘',
  '末世囤货',
]
const KEEP_ELEMENTS = [
  '黄金三章开局节奏',
  '压抑→反转情绪拉扯',
  '类似剧情冲突结构',
  '信息差打脸设计',
  '长篇升级与换地图路线',
]
const MUTATE_DIRS = [
  '全新主角身份与开局切口',
  '金手指微创新（更耐写百万字长篇）',
  '规避原书毒点与中后期水章',
  '配角与反派更立体接地气',
]

function extractJsonArray(raw: string): any[] {
  const cleaned = raw.replace(/```(?:json)?/gi, '').replace(/```/g, '').trim()
  const start = cleaned.indexOf('[')
  const end = cleaned.lastIndexOf(']')
  if (start >= 0 && end > start) {
    try {
      const arr = JSON.parse(cleaned.slice(start, end + 1))
      if (Array.isArray(arr)) return arr
    } catch {
      // ignore
    }
  }
  return []
}

function composeIdeaFromPitch(p: ForkPitch): string {
  return [
    `【核心卖点】${p.oneLineHook}`,
    `【目标题材】${p.targetGenre}`,
    `【主角处境与人设】${p.protagonistSetup}`,
    `【全新金手指机制】${p.goldenFingerMutation}`,
    `【借鉴节奏骨相】${p.borrowedSkeleton}`,
    `【黄金三章设计】${p.goldenThreeChapters}`,
    `【百万字长篇分卷路线】${p.satisfactionEngine}`,
    `【差异化与避坑】${p.differentiationCheck}`,
  ]
    .filter(line => !line.endsWith('】'))
    .join('\n\n')
}

function cleanBookTitleInput(raw: string): string {
  return raw.trim().replace(/^[《「【]+|[》」】]+$/g, '').trim()
}

export const ForkPage: React.FC = () => {
  const { book, dataVersion } = useWorkspace()
  const navigate = useNavigate()
  const dispatch = useDispatch<AppDispatch>()
  const { models, preferredModel, setPreferredModel } = useDissectionModels()

  const [stage, setStage] = useState<'setup' | 'studio'>('setup')
  const [templates, setTemplates] = useState<TemplateDTO[]>([])
  const [selectedTplIds, setSelectedTplIds] = useState<number[]>([])
  const [sessions, setSessions] = useState<ForkSessionDTO[]>([])
  const [activeSessionId, setActiveSessionId] = useState<number | null>(null)

  const [platform, setPlatform] = useState('番茄小说')
  // '' 表示沿用原书题材；非空表示用户明确选定/输入的题材
  const [targetGenre, setTargetGenre] = useState<string>('')
  const [desiredTitle, setDesiredTitle] = useState<string>('')
  const [keepElements, setKeepElements] = useState<string[]>([
    '黄金三章开局节奏',
    '压抑→反转情绪拉扯',
    '类似剧情冲突结构',
  ])
  const [mutateDirs, setMutateDirs] = useState<string[]>([
    '全新主角身份与开局切口',
    '金手指微创新（更耐写百万字长篇）',
    '规避原书毒点与中后期水章',
  ])
  const [customReq, setCustomReq] = useState('')
  const [pitchCount, setPitchCount] = useState(3)

  const [pitches, setPitches] = useState<ForkPitch[]>([])
  const [selectedPitchId, setSelectedPitchId] = useState<string>('')
  const [draftTitle, setDraftTitle] = useState('')
  const [draftDescription, setDraftDescription] = useState('')
  const [candidateTitles, setCandidateTitles] = useState<{ title: string; formulaTag: string; hookNote: string }[]>([])

  const [targetTotalChapters, setTargetTotalChapters] = useState(500)
  const [plannedVolumeCount, setPlannedVolumeCount] = useState(5)
  const [wordsPerChapter, setWordsPerChapter] = useState(2500)

  const [generating, setGenerating] = useState(false)
  const [streamPreview, setStreamPreview] = useState('')
  const [polishing, setPolishing] = useState(false)
  const [creating, setCreating] = useState(false)

  const sourceGenreText = (book?.genreTags || []).filter(Boolean).join(' / ')
  const effectiveGenre = targetGenre.trim() || sourceGenreText || '都市爽文'

  useEffect(() => {
    if (!book) return
    bdApi.listTemplates({ bookId: book.id }).then(list => {
      setTemplates(list)
      setSelectedTplIds(prev => (prev.length > 0 ? prev : list.slice(0, 4).map(t => t.id)))
    }).catch(() => {})
    bdApi.listForkSessions(book.id).then(list => {
      setSessions(list)
      if (list.length > 0 && !activeSessionId) {
        applySession(list[0])
      }
    }).catch(() => {})
  }, [book?.id, dataVersion])

  const buildCurrentConfig = (overrideTitle?: string) => {
    const cleanedTitle = cleanBookTitleInput(overrideTitle !== undefined ? overrideTitle : desiredTitle)
    const g = targetGenre.trim()
    return {
      platform,
      targetGenre: g,
      targetGenres: g ? [g] : [],
      desiredTitle: cleanedTitle,
      keepElements,
      mutateDirs,
      customReq,
      pitchCount,
    }
  }

  const applySession = (s: ForkSessionDTO) => {
    setActiveSessionId(s.id)
    setSelectedTplIds(s.templateIds || [])
    setPitches(s.pitches || [])
    setSelectedPitchId(s.selectedPitchId || s.pitches?.[0]?.id || '')
    setDraftTitle(s.draftTitle || '')
    setDraftDescription(s.draftDescription || '')
    const cur = (s.pitches || []).find(p => p.id === s.selectedPitchId) || s.pitches?.[0]
    setCandidateTitles(cur?.suggestedTitles || [])
    if (s.config?.platform) setPlatform(s.config.platform)
    if (typeof s.config?.targetGenre === 'string') {
      setTargetGenre(s.config.targetGenre)
    } else if (Array.isArray(s.config?.targetGenres) && s.config.targetGenres.length > 0) {
      setTargetGenre(String(s.config.targetGenres[0] || ''))
    }
    if (typeof s.config?.desiredTitle === 'string') {
      setDesiredTitle(s.config.desiredTitle)
    }
    if (s.pitches?.length > 0 || s.draftTitle) setStage('studio')
  }

  const persistSession = async (patch?: Partial<ForkSessionDTO>) => {
    if (!book) return null
    const saved = await bdApi.saveForkSession(book.id, {
      id: activeSessionId ?? undefined,
      config: buildCurrentConfig(),
      templateIds: selectedTplIds,
      pitches,
      selectedPitchId,
      draftTitle,
      draftDescription,
      ...patch,
    })
    setActiveSessionId(saved.id)
    setSessions(prev => [saved, ...prev.filter(x => x.id !== saved.id)])
    return saved
  }

  const handleGeneratePitches = async (overrideTitle?: string) => {
    if (!book) return
    setGenerating(true)
    setStreamPreview('')
    let full = ''
    const lockedTitle = cleanBookTitleInput(overrideTitle !== undefined ? overrideTitle : desiredTitle)
    const reqConfig = buildCurrentConfig(lockedTitle)
    try {
      await streamBDSSE(`/book-dissection/books/${book.id}/fork-stream`, {
        method: 'POST',
        body: {
          action: 'pitches',
          templateIds: selectedTplIds,
          config: reqConfig,
          modelId: preferredModel,
        },
        onEvent: (evt, payload) => {
          if (evt === 'chunk' && payload?.content) {
            full += payload.content
            setStreamPreview(full)
          } else if (evt === 'error') {
            message.error(payload?.message || '生成失败')
          }
        },
      })
      const parsed = extractJsonArray(full) as ForkPitch[]
      if (parsed.length === 0) {
        message.warning('未能解析方案结构，请重试或换一个模型')
        return
      }
      const normalized = parsed.map((p, i) => {
        const titles = Array.isArray(p.suggestedTitles) ? [...p.suggestedTitles] : []
        if (lockedTitle && !titles.some(t => cleanBookTitleInput(t.title) === lockedTitle)) {
          titles.unshift({ title: lockedTitle, formulaTag: '用户自定书名', hookNote: '已按你的书名定制全套脑洞' })
        }
        return { ...p, id: p.id || `pitch-${i + 1}`, suggestedTitles: titles }
      })
      const first = normalized[0]
      const firstTitle = lockedTitle || first.suggestedTitles?.[0]?.title || first.directionName
      const firstIdea = composeIdeaFromPitch(first)
      setPitches(normalized)
      setSelectedPitchId(first.id)
      setDraftTitle(firstTitle)
      setDraftDescription(firstIdea)
      setCandidateTitles(first.suggestedTitles || [])
      setStage('studio')
      await persistSession({
        config: reqConfig,
        pitches: normalized,
        selectedPitchId: first.id,
        draftTitle: firstTitle,
        draftDescription: firstIdea,
      })
      message.success(lockedTitle ? `已围绕《${lockedTitle}》生成 ${normalized.length} 套长篇方案` : `已生成 ${normalized.length} 套长篇对标方案`)
    } catch (e: any) {
      message.error(e?.message || '生成失败')
    } finally {
      setGenerating(false)
    }
  }

  const handleMoreTitles = async () => {
    if (!book || !draftDescription.trim()) return
    setGenerating(true)
    let full = ''
    try {
      await streamBDSSE(`/book-dissection/books/${book.id}/fork-stream`, {
        method: 'POST',
        body: {
          action: 'titles',
          config: buildCurrentConfig(draftTitle),
          currentTitle: draftTitle,
          currentIdea: draftDescription,
          modelId: preferredModel,
        },
        onEvent: (evt, payload) => {
          if (evt === 'chunk' && payload?.content) full += payload.content
        },
      })
      const titles = extractJsonArray(full)
      if (titles.length > 0) setCandidateTitles(titles)
    } finally {
      setGenerating(false)
    }
  }

  const handlePolish = async () => {
    if (!book || !draftDescription.trim()) return
    setPolishing(true)
    let full = ''
    try {
      await streamBDSSE(`/book-dissection/books/${book.id}/fork-stream`, {
        method: 'POST',
        body: {
          action: 'polish',
          templateIds: selectedTplIds,
          config: buildCurrentConfig(draftTitle),
          currentTitle: draftTitle,
          currentIdea: draftDescription,
          modelId: preferredModel,
        },
        onEvent: (evt, payload) => {
          if (evt === 'chunk' && payload?.content) {
            full += payload.content
            setDraftDescription(full)
          }
        },
      })
      void persistSession({ draftDescription: full })
    } finally {
      setPolishing(false)
    }
  }

  const handleOneClickCreate = async () => {
    if (!book) return
    if (!draftTitle.trim()) {
      message.warning('请先输入书名')
      return
    }
    if (draftDescription.trim().length < 30) {
      message.warning('核心脑洞构思至少需要 30 字')
      return
    }
    setCreating(true)
    try {
      const created: any = await dispatch(
        createNovel({
          title: cleanBookTitleInput(draftTitle),
          description: draftDescription.trim(),
          genre: effectiveGenre,
          targetTotalChapters,
          plannedVolumeCount,
          wordsPerChapter,
        } as any),
      ).unwrap()
      const novelId = Number(created?.id || created?.data?.id || 0)
      if (novelId > 0) {
        if (selectedTplIds.length > 0) {
          await bdApi.attachTemplatesToNovel(novelId, selectedTplIds).catch(() => {})
        }
        await persistSession({ createdNovelId: novelId, createdNovelTitle: cleanBookTitleInput(draftTitle) })
        message.success(`新书《${cleanBookTitleInput(draftTitle)}》已创建，拆书骨架已自动挂载至参考资料`)
        navigate(`/novels/${novelId}/volumes`)
      }
    } catch (e: any) {
      message.error(e?.message || '创建小说失败')
    } finally {
      setCreating(false)
    }
  }

  if (!book) return null
  const toggle = (list: string[], item: string, setter: (v: string[]) => void) =>
    setter(list.includes(item) ? list.filter(x => x !== item) : [...list, item])

  const dissectedCount = book.dissectedChapterCount || 0
  const totalCount = book.chapterCount || 0
  const lockedUserTitle = cleanBookTitleInput(desiredTitle)

  if (stage === 'setup') {
    return (
      <div className="zp-container" style={{ maxWidth: 960 }}>
        <CreateSubBar
          active="fork"
          extra={
            <div style={{ display: 'flex', gap: 8 }}>
              {sessions.length > 0 && (
                <Select
                  size="small"
                  placeholder="打开历史方案"
                  value={activeSessionId ?? undefined}
                  onChange={id => {
                    const found = sessions.find(s => s.id === id)
                    if (found) applySession(found)
                  }}
                  options={sessions.map((s, idx) => ({
                    value: s.id,
                    label: `${s.draftTitle || `方案 #${sessions.length - idx}`}${s.createdNovelId ? ' · 已开书' : ''}`,
                  }))}
                  style={{ width: 185 }}
                />
              )}
              <button
                type="button"
                className="zp-btn zp-btn-sm"
                onClick={() => {
                  if (lockedUserTitle && !draftTitle) setDraftTitle(lockedUserTitle)
                  setStage('studio')
                }}
              >
                直接手写开书 →
              </button>
            </div>
          }
        />

        <section className="zp-card" style={{ display: 'flex', flexDirection: 'column', gap: 22 }}>
          {/* 01 · 目标题材与平台 */}
          <div>
            <div className="zp-section-title">
              <span>01 · 选择新书题材与目标平台</span>
              <span style={{ fontSize: 12, color: 'var(--zp-ink-3)' }}>
                当前锁定：<strong style={{ color: 'var(--zp-zhu)' }}>{effectiveGenre}</strong> · {platform}
              </span>
            </div>

            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10, marginBottom: 12 }}>
              <div className="zp-segmented">
                {PLATFORMS.map(p => (
                  <button key={p} type="button" className={platform === p ? 'active' : ''} onClick={() => setPlatform(p)}>
                    {p}
                  </button>
                ))}
              </div>
              <Input
                value={targetGenre}
                onChange={e => setTargetGenre(e.target.value)}
                allowClear
                placeholder="或直接输入自定义题材，如：都市职场、权谋科举…"
                style={{ width: 280 }}
              />
            </div>

            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 7 }}>
              <button
                type="button"
                className={`zp-btn zp-btn-sm ${targetGenre.trim() === '' ? 'zp-btn-primary' : ''}`}
                onClick={() => setTargetGenre('')}
              >
                {sourceGenreText ? `沿用原书（${sourceGenreText}）` : '沿用原书题材'}
              </button>
              {PRESET_GENRES.map(g => {
                const active = targetGenre.trim() === g
                return (
                  <button
                    key={g}
                    type="button"
                    className={`zp-btn zp-btn-sm ${active ? 'zp-btn-primary' : ''}`}
                    onClick={() => setTargetGenre(g)}
                  >
                    {g}
                  </button>
                )
              })}
            </div>
          </div>

          {/* 02 · 自定新书名（选填）与生成设置 */}
          <div className="zp-two-col">
            <div>
              <div className="zp-section-title">
                <span>02 · 自定新书名（选填）</span>
                <span style={{ fontSize: 11.5, color: 'var(--zp-ink-3)' }}>填了则全部脑洞紧扣你的书名</span>
              </div>
              <Input
                size="large"
                value={desiredTitle}
                onChange={e => setDesiredTitle(e.target.value)}
                allowClear
                placeholder="例如：离婚当天，前妻发现我是幕后首富（留空则由 AI 起名）"
              />
              <div style={{ fontSize: 11.5, color: 'var(--zp-ink-3)', marginTop: 6 }}>
                已有想法时直接填书名，AI 会按你的书名卖点定制多套百万字长篇剧情走向，不会跑题。
              </div>
            </div>

            <div>
              <div className="zp-section-title"><span>分析模型与补充要求</span></div>
              <div style={{ display: 'flex', gap: 8, marginBottom: 8 }}>
                <ModelSelect models={models} value={preferredModel} onChange={setPreferredModel} style={{ flex: 1 }} />
                <Select
                  value={pitchCount}
                  onChange={setPitchCount}
                  options={[
                    { value: 2, label: '2 套方案' },
                    { value: 3, label: '3 套方案' },
                    { value: 4, label: '4 套方案' },
                  ]}
                  style={{ width: 105 }}
                />
              </div>
              <Input
                value={customReq}
                onChange={e => setCustomReq(e.target.value)}
                placeholder="补充定制要求（选填）：如主角职业、金手指点子、想避开的毒点…"
              />
            </div>
          </div>

          {/* 03 · 借鉴原书节奏骨架 */}
          <div>
            <div className="zp-section-title">
              <span>03 · 借鉴原书节奏骨架（勾选要带入新书的拆书模板）</span>
              <span style={{ fontSize: 12, color: 'var(--zp-ink-3)' }}>
                当前已拆解 {dissectedCount} / {totalCount} 章 · 仅借开局节奏与爽点结构，按百万字全书格局构思
              </span>
            </div>
            {templates.length > 0 ? (
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, marginBottom: 12 }}>
                {templates.map(t => {
                  const checked = selectedTplIds.includes(t.id)
                  return (
                    <label
                      key={t.id}
                      style={{
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: 6,
                        padding: '6px 12px',
                        borderRadius: 6,
                        border: checked ? '1px solid var(--zp-zhu)' : '1px solid var(--zp-line)',
                        background: checked ? 'var(--zp-zhu-soft)' : 'var(--zp-paper)',
                        fontSize: 12.5,
                        cursor: 'pointer',
                      }}
                    >
                      <Checkbox
                        checked={checked}
                        onChange={() =>
                          setSelectedTplIds(prev => (prev.includes(t.id) ? prev.filter(x => x !== t.id) : [...prev, t.id]))
                        }
                      />
                      <span>[{TEMPLATE_TYPE_META[t.type]?.label}] {t.name}</span>
                    </label>
                  )
                })}
              </div>
            ) : (
              <div style={{ fontSize: 12.5, color: 'var(--zp-ink-3)', marginBottom: 12 }}>
                未手动提取模板时，系统会自动参考已拆解章节的开局节奏、爽点循环与剧情结构。
              </div>
            )}

            <div className="zp-two-col">
              <div style={{ padding: '12px 14px', borderRadius: 8, background: 'var(--zp-paper)' }}>
                <div style={{ fontSize: 12.5, fontWeight: 600, marginBottom: 8 }}>保留原书节奏骨相</div>
                <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
                  {KEEP_ELEMENTS.map(el => (
                    <Checkbox key={el} checked={keepElements.includes(el)} onChange={() => toggle(keepElements, el, setKeepElements)}>
                      <span style={{ fontSize: 12.5 }}>{el}</span>
                    </Checkbox>
                  ))}
                </div>
              </div>
              <div style={{ padding: '12px 14px', borderRadius: 8, background: 'var(--zp-paper)' }}>
                <div style={{ fontSize: 12.5, fontWeight: 600, marginBottom: 8 }}>新书升级方向</div>
                <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
                  {MUTATE_DIRS.map(el => (
                    <Checkbox key={el} checked={mutateDirs.includes(el)} onChange={() => toggle(mutateDirs, el, setMutateDirs)}>
                      <span style={{ fontSize: 12.5 }}>{el}</span>
                    </Checkbox>
                  ))}
                </div>
              </div>
            </div>
          </div>

          {generating && (
            <div style={{ padding: '12px 14px', borderRadius: 8, background: 'var(--zp-paper)', border: '1px solid var(--zp-line)', fontSize: 12.5, color: 'var(--zp-ink-2)', maxHeight: 160, overflowY: 'auto', whiteSpace: 'pre-wrap' }}>
              {streamPreview || `正在按【${effectiveGenre}】百万字长篇标准生成方案…`}
            </div>
          )}

          <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
            <button type="button" className="zp-btn zp-btn-primary zp-btn-lg" disabled={generating} onClick={() => void handleGeneratePitches()}>
              <SparklesIcon style={{ width: 16, height: 16 }} />
              {generating
                ? '正在生成长篇对标方案…'
                : lockedUserTitle
                  ? `围绕《${lockedUserTitle}》生成长篇脑洞 →`
                  : `生成【${effectiveGenre}】长篇新书方案与书名 →`}
            </button>
          </div>
        </section>
      </div>
    )
  }

  return (
    <div className="zp-container">
      <CreateSubBar
        active="fork"
        extra={
          <div style={{ display: 'flex', gap: 8 }}>
            <button type="button" className="zp-btn zp-btn-sm" onClick={() => setStage('setup')}>
              <AdjustmentsHorizontalIcon style={{ width: 14, height: 14 }} /> 调整题材与配方
            </button>
            <ModelSelect size="small" models={models} value={preferredModel} onChange={setPreferredModel} />
            <button
              type="button"
              className="zp-btn zp-btn-sm"
              onClick={() => {
                setActiveSessionId(null)
                setPitches([])
                setStage('setup')
              }}
            >
              <PlusIcon style={{ width: 13, height: 13 }} /> 新一轮
            </button>
          </div>
        }
      />

      <div style={{ display: 'grid', gridTemplateColumns: 'minmax(340px, 0.43fr) minmax(0, 0.57fr)', gap: 20, alignItems: 'start' }}>
        {/* 左栏：脑洞方案卡片 */}
        <section className="zp-card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div className="zp-section-title" style={{ margin: 0 }}>
            <span>长篇脑洞方案对比</span>
            <button
              type="button"
              className="zp-btn zp-btn-sm"
              disabled={generating}
              onClick={() => void handleGeneratePitches(lockedUserTitle || undefined)}
            >
              <ArrowPathIcon style={{ width: 13, height: 13 }} /> 重生成
            </button>
          </div>
          {pitches.map((p, idx) => {
            const active = p.id === selectedPitchId
            return (
              <div
                key={p.id}
                onClick={() => {
                  setSelectedPitchId(p.id)
                  if (!lockedUserTitle) {
                    setDraftTitle(p.suggestedTitles?.[0]?.title || p.directionName)
                  }
                  setDraftDescription(composeIdeaFromPitch(p))
                  setCandidateTitles(p.suggestedTitles || [])
                }}
                style={{
                  padding: '14px 16px',
                  borderRadius: 8,
                  border: active ? '1.5px solid var(--zp-zhu)' : '1px solid var(--zp-line)',
                  background: active ? 'var(--zp-zhu-soft)' : 'var(--zp-paper)',
                  cursor: 'pointer',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 6,
                }}
              >
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                  <strong style={{ fontSize: 14.5 }}>方案 {idx + 1} · {p.directionName}</strong>
                  {active && <span className="zp-tag zp-tag-zhu"><CheckIcon style={{ width: 12, height: 12 }} /> 已选用</span>}
                </div>
                <div style={{ fontSize: 12, color: 'var(--zp-ink-3)' }}>{p.targetGenre}</div>
                <div style={{ fontSize: 13, color: 'var(--zp-ink)', fontWeight: 500 }}>{p.oneLineHook}</div>
                <div style={{ fontSize: 12.5, color: 'var(--zp-ink-2)' }}>主角处境：{p.protagonistSetup}</div>
                <div style={{ fontSize: 12.5, color: 'var(--zp-ink-2)' }}>金手指：{p.goldenFingerMutation}</div>
              </div>
            )
          })}
          {pitches.length === 0 && (
            <div style={{ fontSize: 13, color: 'var(--zp-ink-3)', padding: '20px 8px', textAlign: 'center' }}>
              可在右侧直接手写书名和脑洞，或点击上方「调整题材与配方」让 AI 围绕你的书名生成多套长篇方案。
            </div>
          )}
        </section>

        {/* 右栏：开书台 */}
        <section className="zp-card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="zp-section-title" style={{ margin: 0 }}>
            <span>开书台（建书后自动挂载所选拆书模板）</span>
          </div>

          <div>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 6 }}>
              <span style={{ fontSize: 12.5, fontWeight: 600 }}>作品名称（可自由修改，点右侧可按当前书名重生成脑洞）</span>
              <div style={{ display: 'flex', gap: 6 }}>
                <button
                  type="button"
                  className="zp-btn zp-btn-sm"
                  disabled={generating || !draftTitle.trim()}
                  onClick={() => {
                    setDesiredTitle(draftTitle)
                    void handleGeneratePitches(draftTitle)
                  }}
                >
                  按此书名生成脑洞
                </button>
                <button type="button" className="zp-btn zp-btn-sm zp-btn-ghost" disabled={generating || !draftDescription.trim()} onClick={() => void handleMoreTitles()}>
                  换一批书名
                </button>
              </div>
            </div>
            <Input
              size="large"
              value={draftTitle}
              onChange={e => setDraftTitle(e.target.value)}
              onBlur={() => void persistSession()}
              placeholder="输入你自己的书名，或点选下方候选书名…"
            />
            {candidateTitles.length > 0 && (
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, marginTop: 8 }}>
                {candidateTitles.map(item => (
                  <button
                    key={item.title}
                    type="button"
                    className={`zp-btn zp-btn-sm ${draftTitle === item.title ? 'zp-btn-primary' : ''}`}
                    title={item.hookNote}
                    onClick={() => setDraftTitle(item.title)}
                  >
                    《{item.title}》
                  </button>
                ))}
              </div>
            )}
          </div>

          <div>
            <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 6 }}>
              <span style={{ fontSize: 12.5, fontWeight: 600 }}>核心脑洞构思</span>
              <button type="button" className="zp-btn zp-btn-sm" disabled={polishing || !draftDescription.trim()} onClick={() => void handlePolish()}>
                <SparklesIcon style={{ width: 13, height: 13 }} /> {polishing ? '润色中…' : 'AI 扣题润色扩写'}
              </button>
            </div>
            <Input.TextArea
              rows={12}
              value={draftDescription}
              onChange={e => setDraftDescription(e.target.value)}
              onBlur={() => void persistSession()}
              placeholder="目标题材、主角开局处境、金手指限制与成长线、黄金三章及第1~3卷长篇升级路线…"
            />
          </div>

          <div style={{ display: 'grid', gridTemplateColumns: '1.2fr 1fr 0.9fr 1fr', gap: 10, padding: '12px 14px', borderRadius: 8, background: 'var(--zp-paper)' }}>
            <div>
              <div style={{ fontSize: 11.5, color: 'var(--zp-ink-3)', marginBottom: 4 }}>新书题材</div>
              <Select
                showSearch
                value={effectiveGenre}
                onChange={v => setTargetGenre(v)}
                options={[
                  ...(sourceGenreText && !PRESET_GENRES.includes(sourceGenreText) ? [{ value: sourceGenreText, label: sourceGenreText }] : []),
                  ...PRESET_GENRES.map(g => ({ value: g, label: g })),
                  ...(targetGenre.trim() && !PRESET_GENRES.includes(targetGenre.trim()) && targetGenre.trim() !== sourceGenreText
                    ? [{ value: targetGenre.trim(), label: targetGenre.trim() }]
                    : []),
                ]}
                style={{ width: '100%' }}
              />
            </div>
            <div>
              <div style={{ fontSize: 11.5, color: 'var(--zp-ink-3)', marginBottom: 4 }}>目标总章数</div>
              <InputNumber min={10} value={targetTotalChapters} onChange={v => setTargetTotalChapters(Number(v) || 500)} addonAfter="章" style={{ width: '100%' }} />
            </div>
            <div>
              <div style={{ fontSize: 11.5, color: 'var(--zp-ink-3)', marginBottom: 4 }}>计划卷数</div>
              <InputNumber min={1} value={plannedVolumeCount} onChange={v => setPlannedVolumeCount(Number(v) || 5)} addonAfter="卷" style={{ width: '100%' }} />
            </div>
            <div>
              <div style={{ fontSize: 11.5, color: 'var(--zp-ink-3)', marginBottom: 4 }}>单章字数</div>
              <InputNumber min={500} step={500} value={wordsPerChapter} onChange={v => setWordsPerChapter(Number(v) || 2500)} addonAfter="字" style={{ width: '100%' }} />
            </div>
          </div>

          <div style={{ display: 'flex', gap: 10 }}>
            <button type="button" className="zp-btn zp-btn-primary zp-btn-lg" style={{ flex: 1 }} disabled={creating} onClick={() => void handleOneClickCreate()}>
              <RocketLaunchIcon style={{ width: 16, height: 16 }} />
              {creating ? '正在创建新书并挂载骨架…' : '一键开书 · 立即生成大纲'}
            </button>
            <button
              type="button"
              className="zp-btn zp-btn-lg"
              onClick={() =>
                navigate('/novels/new', {
                  state: {
                    prefillTitle: draftTitle,
                    prefillDescription: draftDescription,
                    prefillGenre: effectiveGenre,
                    targetTotalChapters,
                    plannedVolumeCount,
                    wordsPerChapter,
                    fromDissectionTitle: book.title,
                    attachedTemplateIds: selectedTplIds,
                  },
                })
              }
            >
              带入新建页微调
            </button>
          </div>
        </section>
      </div>
    </div>
  )
}
