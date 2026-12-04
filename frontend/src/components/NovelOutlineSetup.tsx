import { useEffect, useRef, useState } from 'react'
import { App, Button, Input, InputNumber, Modal } from 'antd'
import { ArrowLeftOutlined, ArrowRightOutlined, BookOutlined, CheckOutlined, EditOutlined, EyeOutlined, FireOutlined, PlayCircleFilled, ReloadOutlined, SettingOutlined, ThunderboltOutlined, UserOutlined } from '@ant-design/icons'
import { useNavigate } from 'react-router-dom'
import ReactMarkdown from 'react-markdown'
import rehypeRaw from 'rehype-raw'
import remarkBreaks from 'remark-breaks'
import remarkGfm from 'remark-gfm'
import DOMPurify from 'dompurify'
import { getNovelFoundation, streamFoundationAsset, updateFoundationCharacter, type CharacterArchive } from '../services/novelFoundationService'
import { checkAIConfig, AI_CONFIG_ERROR_MESSAGE } from '../utils/aiRequest'
import { formatAIErrorMessage } from '../utils/errorHandler'
import './NovelFoundationSetup.css'

const { TextArea } = Input

export type OutlineGenerationInput = {
  basicIdea: string
  targetChapters: number
  wordsPerChapter: number
  plannedVolumeCount?: number
  regenerationRequirement?: string
  regenerationMode?: 'fresh' | 'refine'
}

interface Props {
  novelId: number
  importedNovel?: boolean
  model?: string
  initialIdea?: string
  defaultTargetChapters?: number
  defaultWordsPerChapter?: number
  defaultPlannedVolumeCount?: number
  outlineContent?: string
  outlineGenerating?: boolean
  outlineConfirmed?: boolean
  outlineConfirming?: boolean
  blueprintContent?: string
  blueprintGenerating?: boolean
  blueprintConfirmed?: boolean
  blueprintRequirement?: string
  onGenerateOutline: (input: OutlineGenerationInput) => void | Promise<void>
  onSaveOutline: (content: string) => void | Promise<boolean | undefined>
  onConfirmOutline: () => boolean | void | Promise<boolean | void>
  onBlueprintRequirementChange?: (value: string) => void
  onGenerateBlueprint?: (requirement?: string, mode?: 'fresh' | 'refine') => void | Promise<boolean | undefined>
  onInvalidateBlueprint?: () => void
  onStartWriting?: () => void
  onOpenSettings?: () => void
  blueprintVolumeNumber?: number
}

type OutlineStage = 'outline' | 'highlights' | 'characters' | 'blueprint'

const stageOrder: OutlineStage[] = ['outline', 'highlights', 'characters', 'blueprint']

const normalizeMarkdown = (content: string) => {
  let value = content.trim()
  value = value.replace(/^```(?:markdown|md|html|text)?\s*(?:\r?\n)?/i, '')
  value = value.replace(/(?:\r?\n)?```\s*$/, '')
  return DOMPurify.sanitize(value, { USE_PROFILES: { html: true } })
}

export default function NovelOutlineSetup({
  novelId,
  importedNovel = false,
  model,
  initialIdea = '',
  defaultTargetChapters = 300,
  defaultWordsPerChapter = 2000,
  defaultPlannedVolumeCount = 3,
  outlineContent = '',
  outlineGenerating = false,
  outlineConfirmed = false,
  outlineConfirming = false,
  blueprintContent = '',
  blueprintGenerating = false,
  blueprintConfirmed = false,
  blueprintRequirement = '',
  onGenerateOutline,
  onSaveOutline,
  onConfirmOutline,
  onBlueprintRequirementChange,
  onGenerateBlueprint,
  onInvalidateBlueprint,
  onStartWriting,
  onOpenSettings,
  blueprintVolumeNumber = 1,
}: Props) {
  const { message } = App.useApp()
  const navigate = useNavigate()
  const [activeStage, setActiveStage] = useState<OutlineStage>('outline')
  const [furthestStage, setFurthestStage] = useState<OutlineStage>('outline')
  const [idea, setIdea] = useState(initialIdea)
  const [targetChapters, setTargetChapters] = useState(defaultTargetChapters)
  const [wordsPerChapter, setWordsPerChapter] = useState(defaultWordsPerChapter)
  const [plannedVolumeCount, setPlannedVolumeCount] = useState(defaultPlannedVolumeCount)
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState('')
  const [outlineRequirement, setOutlineRequirement] = useState('')
  const [highlights, setHighlights] = useState('')
  const [highlightsLoading, setHighlightsLoading] = useState(false)
  const [highlightsGenerating, setHighlightsGenerating] = useState(false)
  const [highlightsRequirement, setHighlightsRequirement] = useState('')
  const [charactersContent, setCharactersContent] = useState('')
  const [characters, setCharacters] = useState<CharacterArchive[]>([])
  const [charactersLoading, setCharactersLoading] = useState(false)
  const [charactersGenerating, setCharactersGenerating] = useState(false)
  const [characterGenerationError, setCharacterGenerationError] = useState<string | null>(null)
  const [charactersSkipped, setCharactersSkipped] = useState(false)
  const [characterRequirement, setCharacterRequirement] = useState('')
  // 角色卡片查看/编辑弹窗状态
  const [viewingCharacter, setViewingCharacter] = useState<CharacterArchive | null>(null)
  const [editingCharacter, setEditingCharacter] = useState<CharacterArchive | null>(null)
  const [characterDraft, setCharacterDraft] = useState({ name: '', description: '' })
  const [characterSaving, setCharacterSaving] = useState(false)
  const [generatingAll, setGeneratingAll] = useState(false)
  const [generateAllAfterOutline, setGenerateAllAfterOutline] = useState(false)
  const foundationLoadVersionRef = useRef(0)

  useEffect(() => {
    // The saved idea can arrive together with an existing draft after refresh.
    // Restore it even when outline content is already present.
    setIdea(initialIdea)
  }, [initialIdea])

  useEffect(() => { setTargetChapters(defaultTargetChapters) }, [defaultTargetChapters])
  useEffect(() => { setWordsPerChapter(defaultWordsPerChapter) }, [defaultWordsPerChapter])
  useEffect(() => { setPlannedVolumeCount(defaultPlannedVolumeCount) }, [defaultPlannedVolumeCount])

  useEffect(() => {
    if (outlineConfirmed && (blueprintGenerating || blueprintContent.trim() || blueprintConfirmed)) {
      setActiveStage('blueprint')
    }
  }, [outlineConfirmed, blueprintContent, blueprintConfirmed, blueprintGenerating])

  useEffect(() => {
    const loadVersion = ++foundationLoadVersionRef.current
    setHighlightsLoading(true)
    setCharactersLoading(true)
    void getNovelFoundation(novelId)
      .then((result) => {
        if (loadVersion !== foundationLoadVersionRef.current) return
        setHighlights(result.foundation?.highlightsContent || '')
        setCharactersContent(result.foundation?.charactersContent || '')
        setCharacters(result.characters || [])
      })
      .catch(() => {
        if (loadVersion !== foundationLoadVersionRef.current) return
        setHighlights('')
        setCharactersContent('')
        setCharacters([])
      })
      .finally(() => {
        if (loadVersion !== foundationLoadVersionRef.current) return
        setHighlightsLoading(false)
        setCharactersLoading(false)
      })
  }, [novelId])

  const outlineReady = Boolean(outlineContent.trim())
  const highlightsReady = Boolean(highlights.trim())
  const charactersReady = characters.length > 0 || Boolean(charactersContent.trim())
  const charactersAvailable = charactersReady || charactersSkipped
  const blueprintReady = Boolean(blueprintContent.trim())
  // Persisted downstream assets are proof that the outline was confirmed.
  // This also keeps an older outline status response from resetting the
  // workflow to step one after a page refresh.
  const outlineProgressReady = outlineConfirmed || highlightsReady || charactersReady || blueprintReady || blueprintConfirmed
  const isBusy = outlineGenerating || outlineConfirming || highlightsLoading || highlightsGenerating || charactersLoading || charactersGenerating || blueprintGenerating || generatingAll
  const completedCount = Number(outlineProgressReady) + Number(highlightsReady) + Number(charactersReady) + Number(blueprintConfirmed)
  const blueprintVolumeLabel = `第${blueprintVolumeNumber}卷`
  const canOpenHighlights = outlineProgressReady
  const canOpenCharacters = charactersReady || (outlineProgressReady && highlightsReady)
  const canOpenBlueprint = blueprintReady || blueprintConfirmed || (outlineProgressReady && highlightsReady && charactersAvailable)
  // Merely opening the next step must not lock the previous one. A stage only
  // becomes historical after its dependent next-stage data has been generated.
  const activeStageIsHistory = activeStage === 'outline'
    ? highlightsReady || charactersReady || blueprintReady
    : activeStage === 'highlights'
      ? charactersReady || blueprintReady
      : activeStage === 'characters'
        ? blueprintReady
        : false

  const advanceToStage = (stage: OutlineStage) => {
    setFurthestStage((current) => stageOrder.indexOf(stage) > stageOrder.indexOf(current) ? stage : current)
    setActiveStage(stage)
  }

  useEffect(() => {
    if (charactersGenerating || highlightsGenerating || blueprintGenerating) return
    const inferredStage: OutlineStage = blueprintReady || blueprintConfirmed
      ? 'blueprint'
      : charactersReady
        ? 'characters'
      : highlightsReady || outlineConfirmed
          ? 'highlights'
          : 'outline'
    setFurthestStage((current) => stageOrder.indexOf(inferredStage) > stageOrder.indexOf(current) ? inferredStage : current)
    setActiveStage((current) => stageOrder.indexOf(inferredStage) > stageOrder.indexOf(current) ? inferredStage : current)
  }, [blueprintConfirmed, blueprintReady, charactersGenerating, highlightsGenerating, blueprintGenerating, charactersReady, highlightsReady, outlineProgressReady])

  const startOutlineGeneration = (mode: 'fresh' | 'refine' = 'fresh', continueAll = false) => {
    const basicIdea = idea.trim()
    if (!basicIdea && !importedNovel) return
    if (basicIdea.length > 20000) {
      message.error('核心构思字数不能超过20000字')
      return
    }
    setGenerateAllAfterOutline(continueAll)
    setEditing(false)
    void onGenerateOutline({
      basicIdea,
      targetChapters: Math.max(1, targetChapters || defaultTargetChapters),
      wordsPerChapter: Math.max(1, wordsPerChapter || defaultWordsPerChapter),
      plannedVolumeCount: Math.min(targetChapters, Math.max(1, plannedVolumeCount || defaultPlannedVolumeCount)),
      regenerationRequirement: outlineRequirement.trim() || undefined,
      regenerationMode: mode,
    })
  }

  const saveOutline = async () => {
    if (!draft.trim()) return
    const saved = await onSaveOutline(draft.trim())
    if (saved !== false) setEditing(false)
  }

  const generateCharacters = async (requirement = '', mode: 'fresh' | 'refine' = 'fresh') => {
    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return false
    }
    const loadVersion = ++foundationLoadVersionRef.current
    setHighlightsLoading(false)
    setCharactersLoading(false)
    setActiveStage('characters')
    onInvalidateBlueprint?.()
    const previousCharacters = charactersContent
    const previousCharactersArray = characters
    let streamedCharacters = ''
    setCharactersSkipped(false)
    setCharacterGenerationError(null)
    setCharactersGenerating(true)
    setCharactersContent('')
    setCharacters([])
    try {
      await streamFoundationAsset(novelId, 'characters', model, requirement, undefined, {
        onChunk: (chunk) => {
          streamedCharacters += chunk
          setCharactersContent(streamedCharacters)
        },
        onResult: (result) => {
          const persistedCharacters = result.foundation?.charactersContent || ''
          if (persistedCharacters.trim()) setCharactersContent(persistedCharacters)
          if (Array.isArray(result.characters)) setCharacters(result.characters)
        },
      }, mode)
      // The same persisted field is the only source for both display and later
      // first-volume blueprint context. Do not use temporary SSE data here.
      const persisted = await getNovelFoundation(novelId)
      if (loadVersion !== foundationLoadVersionRef.current) return false
      const persistedCharacters = persisted.foundation?.charactersContent || ''
      if (!persistedCharacters.trim()) {
        throw new Error('角色档案生成完成，但未读取到可展示的角色数据')
      }
      setCharactersContent(persistedCharacters)
      if (Array.isArray(persisted.characters)) setCharacters(persisted.characters)
      setActiveStage('characters')
      message.success('角色档案生成完成')
      return true
    } catch (error: any) {
      if (loadVersion === foundationLoadVersionRef.current) {
        setCharactersContent(previousCharacters)
        // 失败时恢复旧的结构化角色数据
        if (Array.isArray(previousCharactersArray)) setCharacters(previousCharactersArray)
      }
      const errorText = error instanceof Error ? error.message : String(error || '')
      if (/json|解析|unexpected end/i.test(errorText)) {
        setCharacterGenerationError(`角色档案的返回内容无法解析。请重试生成，或跳过此步骤后继续生成${blueprintVolumeLabel}蓝图。`)
      }
      message.error(formatAIErrorMessage(error))
      return false
    } finally {
      setCharactersGenerating(false)
    }
  }

  const skipCharacters = () => {
    setCharactersSkipped(true)
    setCharacterGenerationError(null)
    advanceToStage('blueprint')
    void onGenerateBlueprint?.('')
  }

  // 打开角色编辑弹窗
  const openCharacterEdit = (character: CharacterArchive) => {
    setEditingCharacter(character)
    setCharacterDraft({
      name: character.name || '',
      description: character.description || character.summary || '',
    })
  }

  // 保存角色编辑
  const saveCharacter = async () => {
    if (!editingCharacter || !editingCharacter.id) {
      message.warning('角色数据不完整，无法保存')
      return
    }
    const name = characterDraft.name.trim()
    const description = characterDraft.description.trim()
    if (!name) {
      message.warning('请输入角色名称')
      return
    }
    setCharacterSaving(true)
    try {
      const result = await updateFoundationCharacter(novelId, editingCharacter.id, {
        name,
        summary: editingCharacter.summary || '',
        description,
      })
      // 后端返回整个 NovelFoundation，更新本地的 characters 数组
      if (Array.isArray(result.characters)) {
        setCharacters(result.characters)
        // 同步更新 charactersContent JSON，保持后续卷蓝图上下文一致
        const current = charactersContent
        try {
          const parsed = JSON.parse(current)
          const items = Array.isArray(parsed) ? parsed : (parsed.characters || [])
          const updatedItems = items.map((item: any) =>
            (item.name === editingCharacter.name || item.characterName === editingCharacter.name)
              ? { ...item, name, summary: editingCharacter.summary || '', description }
              : item
          )
          const next = Array.isArray(parsed) ? updatedItems : { ...parsed, characters: updatedItems }
          setCharactersContent(JSON.stringify(next, null, 2))
        } catch {
          // charactersContent 无法解析时保留原文
        }
      }
      message.success('角色信息已保存')
      setEditingCharacter(null)
    } catch (error: any) {
      console.error('保存角色信息失败:', error)
      message.error(error?.response?.data?.message || error?.message || '保存失败')
    } finally {
      setCharacterSaving(false)
    }
  }

  const generateHighlights = async (requirement = '', mode: 'fresh' | 'refine' = 'fresh') => {
    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return false
    }
    ++foundationLoadVersionRef.current
    setHighlightsLoading(false)
    setCharactersLoading(false)
    const previousHighlights = highlights
    let streamedHighlights = ''
    setHighlightsGenerating(true)
    setHighlights('')
    try {
      await streamFoundationAsset(novelId, 'highlights', model, requirement, undefined, {
        onChunk: (chunk) => {
          streamedHighlights += chunk
          setHighlights(streamedHighlights)
        },
        // Do not let an invalid terminal response erase already displayed SSE
        // content. The persisted read below remains the source of truth.
        onResult: (result) => {
          const saved = result.foundation?.highlightsContent?.trim()
          if (saved) setHighlights(saved)
        },
      }, mode)
      const persisted = await getNovelFoundation(novelId)
      const savedHighlights = persisted.foundation?.highlightsContent?.trim()
      if (!savedHighlights) {
        throw new Error('看点预测已返回，但服务器未成功保存。请检查 novel_foundations 表及后端日志。')
      }
      setHighlights(savedHighlights)
      onInvalidateBlueprint?.()
      message.success('看点预测生成完成')
      return true
    } catch (error: any) {
      // Keep the streamed text available for this session when persistence
      // fails, while still surfacing the failure instead of reporting success.
      setHighlights(streamedHighlights || previousHighlights)
      message.error(formatAIErrorMessage(error))
      return false
    } finally {
      setHighlightsGenerating(false)
    }
  }

  const confirmOutlineAndContinue = async () => {
    if (isBusy) return
    try {
      const confirmed = await onConfirmOutline()
      if (confirmed === false) return

      advanceToStage('highlights')
      await generateHighlights()
    } catch (error: any) {
      message.error(formatAIErrorMessage(error))
    }
  }

  const generateAll = async () => {
    if (isBusy) return
    if (!outlineReady) {
      if (!importedNovel && !idea.trim()) {
        message.warning('请先填写创作构思')
        return
      }
      startOutlineGeneration('fresh', true)
      return
    }
    setGeneratingAll(true)
    try {
      let upstreamChanged = false
      if (!outlineProgressReady) {
        const confirmed = await onConfirmOutline()
        if (confirmed === false) return
      }
      advanceToStage('highlights')
      if (!highlightsReady) {
        if (!await generateHighlights()) return
        upstreamChanged = true
      }

      advanceToStage('characters')
      if (!charactersReady || upstreamChanged) {
        if (!await generateCharacters()) return
        upstreamChanged = true
      }

      advanceToStage('blueprint')
      if (!blueprintConfirmed || upstreamChanged) {
        const generated = await onGenerateBlueprint?.('')
        if (generated === false) return
      }
      message.success('未完成步骤已按顺序生成')
    } catch (error: any) {
      message.error(formatAIErrorMessage(error))
    } finally {
      setGeneratingAll(false)
    }
  }

  useEffect(() => {
    if (!generateAllAfterOutline || !outlineReady || outlineGenerating) return
    setGenerateAllAfterOutline(false)
    void generateAll()
  }, [generateAllAfterOutline, outlineReady, outlineGenerating])

  const renderHighlights = () => {
    if (!outlineProgressReady) {
      return <div className="foundation-paper-empty"><div className="foundation-paper-generator"><div className="foundation-paper-generator-icon"><FireOutlined /></div><h2>确认全书大纲后生成</h2><p>看点预测会基于已确认的全书大纲生成。</p></div></div>
    }
    if (highlightsLoading) {
      return <div className="foundation-paper-empty"><div className="foundation-paper-generator"><div className="foundation-paper-generator-icon"><FireOutlined /></div><h2>正在读取看点预测</h2></div></div>
    }
    if (!highlightsReady) {
      return <div className="foundation-paper-empty"><div className="foundation-paper-generator"><div className="foundation-paper-generator-icon"><FireOutlined /></div><h2>{highlightsGenerating ? '正在生成看点预测' : '看点预测尚未生成'}</h2><p>{highlightsGenerating ? 'AI 正在设计高浓度看点、情绪钩子与角色剧情功能。' : '基于已确认的全书大纲生成看点预测。'}</p>{!highlightsGenerating && <button className="foundation-paper-generate foundation-paper-sequence-button" type="button" disabled={isBusy} onClick={() => void generateHighlights()}><PlayCircleFilled />生成看点预测</button>}</div></div>
    }
    return <article className="foundation-paper-result foundation-paper-result--output">
      <div className="foundation-paper-markdown"><ReactMarkdown remarkPlugins={[remarkGfm, remarkBreaks]} rehypePlugins={[rehypeRaw]}>{normalizeMarkdown(highlights)}</ReactMarkdown></div>
      {!activeStageIsHistory && <><div className="foundation-paper-blueprint-controls"><TextArea value={highlightsRequirement} onChange={(event) => setHighlightsRequirement(event.target.value)} placeholder="输入看点调整要求；选择“基于当前看点调整”时必填" autoSize={{ minRows: 3, maxRows: 5 }} disabled={isBusy} maxLength={1200} showCount /></div>
      <div className="foundation-paper-inline-actions"><button type="button" disabled={isBusy} onClick={() => void generateHighlights(highlightsRequirement, 'fresh')}><ReloadOutlined spin={highlightsGenerating} />全新重生成看点</button><button type="button" disabled={isBusy || !highlightsRequirement.trim()} onClick={() => void generateHighlights(highlightsRequirement, 'refine')}><EditOutlined />基于当前看点调整</button><button className="primary foundation-paper-sequence-button" type="button" disabled={isBusy} onClick={() => { advanceToStage('characters'); void generateCharacters() }}><ArrowRightOutlined />生成角色档案</button></div></>}
    </article>
  }

  const renderOutline = () => {
    if (outlineReady) {
      return <article className="foundation-paper-result foundation-paper-result--output">
        {editing && !activeStageIsHistory ? <>
          <TextArea className="foundation-paper-markdown-editor" value={draft} onChange={(event) => setDraft(event.target.value)} autoSize={{ minRows: 24, maxRows: 42 }} disabled={outlineConfirming} />
          <div className="foundation-paper-inline-actions">
            <button type="button" onClick={() => setEditing(false)} disabled={outlineConfirming}>取消</button>
            <button className="primary" type="button" onClick={() => void saveOutline()} disabled={!draft.trim() || outlineConfirming}>保存大纲</button>
          </div>
        </> : <>
          <div className="foundation-paper-markdown"><ReactMarkdown remarkPlugins={[remarkGfm, remarkBreaks]} rehypePlugins={[rehypeRaw]}>{normalizeMarkdown(outlineContent)}</ReactMarkdown></div>
          {!activeStageIsHistory && <>
          <div className="foundation-paper-blueprint-controls">
            <TextArea value={outlineRequirement} onChange={(event) => setOutlineRequirement(event.target.value)} placeholder="输入本次调整要求；选择“基于当前大纲调整”时必填" autoSize={{ minRows: 3, maxRows: 5 }} disabled={isBusy} maxLength={1200} showCount />
          </div>
          <div className="foundation-paper-inline-actions">
            <button type="button" onClick={() => { setDraft(outlineContent); setEditing(true) }} disabled={isBusy}><EditOutlined />编辑大纲</button>
            <button type="button" onClick={() => startOutlineGeneration('fresh')} disabled={isBusy || (!importedNovel && !idea.trim())}><ReloadOutlined spin={outlineGenerating} />全新重生成</button>
            <button className="primary" type="button" onClick={() => startOutlineGeneration('refine')} disabled={isBusy || (!importedNovel && !idea.trim()) || !outlineRequirement.trim()}><EditOutlined />基于当前大纲调整</button>
            {!outlineProgressReady && <button className="primary foundation-paper-sequence-button" type="button" onClick={() => void confirmOutlineAndContinue()} disabled={isBusy}><CheckOutlined />确认大纲并继续生成</button>}
          </div>
          </>}
        </>}
      </article>
    }

    return <div className="foundation-paper-empty">
      <div className="foundation-paper-generator foundation-paper-outline-generator">
        <div className="foundation-paper-generator-icon"><BookOutlined /></div>
        <h2>{outlineGenerating ? '正在生成大纲' : importedNovel ? '根据已导入正文规划续写' : '从构思开始规划全书'}</h2>
        <p>{outlineGenerating ? 'AI 正在梳理主线、人物、世界规则与卷级推进。' : importedNovel ? '结合已导入正文、已有大纲和世界观生成续写规划，可选填续写要求。' : '填写核心构思后，生成可用于后续卷蓝图和正文写作的全书大纲。'}</p>
        <TextArea
          value={idea}
          onChange={(event) => setIdea(event.target.value)}
          placeholder={importedNovel ? '续写要求（选填），例如希望发展的剧情方向' : '描述题材、主角、核心冲突、故事钩子或想写的内容'}
          autoSize={{ minRows: 5, maxRows: 9 }}
          disabled={outlineGenerating}
          showCount={{
            formatter: ({ count }) => {
              if (count > 20000) {
                return <span style={{ color: '#ef4444', fontSize: '12px', fontWeight: 600 }}>已超过20000字限制（当前 {count} 字）</span>
              }
              return null
            },
          }}
        />
        <div className="foundation-paper-outline-fields">
          <label><span>预计总章数</span><InputNumber value={targetChapters} onChange={(value) => setTargetChapters(Number(value) || defaultTargetChapters)} min={1} max={5000} disabled={outlineGenerating} addonAfter="章" /></label>
          <label><span>计划卷数</span><InputNumber value={plannedVolumeCount} onChange={value => setPlannedVolumeCount(Number(value) || defaultPlannedVolumeCount)} min={1} max={targetChapters} precision={0} disabled={outlineGenerating} addonAfter="卷" /></label>
          <label><span>单章平均字数</span><InputNumber value={wordsPerChapter} onChange={(value) => setWordsPerChapter(Number(value) || defaultWordsPerChapter)} min={500} max={20000} disabled={outlineGenerating} addonAfter="字" /></label>
        </div>
        <button className="foundation-paper-generate foundation-paper-sequence-button" type="button" disabled={outlineGenerating || (!importedNovel && !idea.trim()) || idea.length > 20000} onClick={() => startOutlineGeneration('fresh')}><PlayCircleFilled />{outlineGenerating ? '正在生成...' : '生成大纲'}</button>
      </div>
    </div>
  }

  const renderCharacters = () => {
    if (!outlineProgressReady || !highlightsReady) {
      return <div className="foundation-paper-empty"><div className="foundation-paper-generator"><div className="foundation-paper-generator-icon"><UserOutlined /></div><h2>完成看点预测后生成</h2><p>角色档案会基于全书大纲和看点预测生成。</p></div></div>
    }
    if (charactersLoading) {
      return <div className="foundation-paper-empty"><div className="foundation-paper-generator"><div className="foundation-paper-generator-icon"><UserOutlined /></div><h2>正在读取角色档案</h2></div></div>
    }
    if (characterGenerationError) {
      return <div className="foundation-paper-empty"><div className="foundation-paper-generator foundation-paper-generator--error"><div className="foundation-paper-generator-icon"><UserOutlined /></div><h2>角色档案生成失败</h2><p>{characterGenerationError}</p><div className="foundation-paper-generator-actions"><button className="foundation-paper-generate foundation-paper-sequence-button" type="button" onClick={() => void generateCharacters()}><ReloadOutlined />重试生成</button><button className="foundation-paper-generate foundation-paper-skip-button" type="button" onClick={skipCharacters}><ArrowRightOutlined />跳过此步骤</button></div></div></div>
    }
    if (charactersGenerating || !charactersReady) {
      return <div className="foundation-paper-empty"><div className={`foundation-paper-generator ${charactersGenerating ? 'foundation-paper-generator--generating' : ''}`}><div className="foundation-paper-generator-icon"><UserOutlined /></div><h2>{charactersGenerating ? '正在生成角色档案' : '角色档案尚未生成'}</h2><p>{charactersGenerating ? 'AI 正在结合看点预测梳理角色动机、边界、关系与成长方向。' : '基于全书大纲和看点预测生成角色档案。'}</p>{charactersGenerating && <div className="foundation-paper-generation-status" role="status" aria-live="polite"><span className="foundation-paper-generation-dots" aria-hidden="true"><i /><i /><i /></span><span>正在组织角色设定</span></div>}{!charactersGenerating && <button className="foundation-paper-generate foundation-paper-sequence-button" type="button" disabled={isBusy} onClick={() => void generateCharacters()}><PlayCircleFilled />生成角色档案</button>}</div></div>
    }
    // 卡片渲染：优先使用结构化 characters 数组，为空时回退解析 charactersContent JSON
    const cardCharacters = characters.length > 0
      ? characters
      : parseCharactersFromContent(charactersContent)
    return <article className="foundation-paper-result foundation-paper-result--output">
      {cardCharacters.length > 0 ? (
        <div className="foundation-paper-character-grid">
          {cardCharacters.map((character, index) => (
            <div className="foundation-paper-character-card" key={character.id ?? `char-${index}`}>
              <div className="foundation-paper-character-card-accent" aria-hidden="true" />
              <div className="foundation-paper-character-card-head">
                <div className="foundation-paper-character-avatar">{String((character.name || '?').charAt(0)).toUpperCase()}</div>
                <div className="foundation-paper-character-title">
                  <div className="foundation-paper-character-name">{character.name || '未命名角色'}</div>
                  {character.summary && <div className="foundation-paper-character-summary">{character.summary}</div>}
                </div>
              </div>
              <div className="foundation-paper-character-desc">
                {character.description || character.summary || '暂无描述'}
              </div>
              <div className="foundation-paper-character-actions">
                <button type="button" onClick={() => setViewingCharacter(character)}><EyeOutlined />查看</button>
                <button type="button" onClick={() => openCharacterEdit(character)}><EditOutlined />编辑</button>
              </div>
            </div>
          ))}
        </div>
      ) : (
        <div className="foundation-paper-markdown"><ReactMarkdown remarkPlugins={[remarkGfm, remarkBreaks]} rehypePlugins={[rehypeRaw]}>{normalizeMarkdown(charactersContent)}</ReactMarkdown></div>
      )}
      {!activeStageIsHistory && <><div className="foundation-paper-blueprint-controls"><TextArea value={characterRequirement} onChange={(event) => setCharacterRequirement(event.target.value)} placeholder="输入角色调整要求；选择“基于当前角色调整”时必填" autoSize={{ minRows: 3, maxRows: 5 }} disabled={isBusy} maxLength={1200} showCount /></div><div className="foundation-paper-inline-actions"><button type="button" disabled={isBusy} onClick={() => void generateCharacters(characterRequirement, 'fresh')}><ReloadOutlined spin={charactersGenerating} />全新重生成角色</button><button type="button" disabled={isBusy || !characterRequirement.trim()} onClick={() => void generateCharacters(characterRequirement, 'refine')}><EditOutlined />基于当前角色调整</button><button className="primary foundation-paper-sequence-button" type="button" disabled={isBusy} onClick={() => { advanceToStage('blueprint'); void onGenerateBlueprint?.('') }}><ArrowRightOutlined />生成{blueprintVolumeLabel}蓝图</button></div></>}
    </article>
  }

  // 从 charactersContent JSON 字符串解析出角色卡片数据（后备方案）
  const parseCharactersFromContent = (content: string): CharacterArchive[] => {
    if (!content || !content.trim()) return []
    try {
      const trimmed = content.trim()
      let parsed: any
      if (trimmed.startsWith('```')) {
        const match = trimmed.match(/```(?:json)?\s*([\s\S]*?)\s*```/)
        parsed = match ? JSON.parse(match[1]) : JSON.parse(trimmed)
      } else {
        parsed = JSON.parse(trimmed)
      }
      const items = Array.isArray(parsed) ? parsed : (parsed.characters || [])
      return items
        .filter((item: any) => item && typeof item === 'object')
        .map((item: any) => ({
          id: item.id,
          name: item.name || item.characterName || '',
          summary: item.summary || '',
          description: item.description || '',
        }))
    } catch {
      return []
    }
  }

  const renderBlueprint = () => {
    const volumeLabel = blueprintVolumeLabel
    if (!outlineProgressReady || !charactersAvailable) {
      return <div className="foundation-paper-empty"><div className="foundation-paper-generator"><div className="foundation-paper-generator-icon"><BookOutlined /></div><h2>完成角色档案后生成</h2><p>{volumeLabel}蓝图会基于全书大纲、看点预测和角色档案生成。</p></div></div>
    }
    if (!blueprintReady) {
      return <div className="foundation-paper-empty"><div className="foundation-paper-generator"><div className="foundation-paper-generator-icon"><BookOutlined /></div><h2>{blueprintGenerating ? `正在生成${volumeLabel}蓝图` : `${volumeLabel}蓝图尚未生成`}</h2><p>{blueprintGenerating ? `AI 正在将全书大纲、看点预测和角色档案收束为${volumeLabel}剧情蓝图。` : `完成前三步后，系统会自动生成${volumeLabel}蓝图。`}</p>{!blueprintGenerating && <button className="foundation-paper-generate foundation-paper-sequence-button" type="button" disabled={isBusy} onClick={() => void onGenerateBlueprint?.('')}><PlayCircleFilled />生成{volumeLabel}蓝图</button>}</div></div>
    }
    return <article className="foundation-paper-result foundation-paper-result--output foundation-paper-blueprint-result">
      <div className="foundation-paper-markdown"><ReactMarkdown remarkPlugins={[remarkGfm, remarkBreaks]} rehypePlugins={[rehypeRaw]}>{normalizeMarkdown(blueprintContent)}</ReactMarkdown></div>
      <div className="foundation-paper-blueprint-controls">
        <TextArea value={blueprintRequirement} onChange={(event) => onBlueprintRequirementChange?.(event.target.value)} placeholder="输入蓝图调整要求；选择“基于当前蓝图调整”时必填" autoSize={{ minRows: 3, maxRows: 5 }} disabled={blueprintGenerating} maxLength={1200} showCount />
        <div className="foundation-paper-inline-actions"><button type="button" disabled={blueprintGenerating} onClick={() => void onGenerateBlueprint?.(blueprintRequirement, 'fresh')}><ReloadOutlined spin={blueprintGenerating} />全新重生成蓝图</button><button className="foundation-paper-button foundation-paper-button--primary foundation-paper-sequence-button" type="button" disabled={blueprintGenerating || !blueprintRequirement.trim()} onClick={() => void onGenerateBlueprint?.(blueprintRequirement, 'refine')}><EditOutlined />基于当前蓝图调整</button><button className="foundation-paper-button foundation-paper-start-button" type="button" disabled={!blueprintConfirmed || blueprintGenerating} onClick={onStartWriting}><PlayCircleFilled />开始创作</button></div>
      </div>
    </article>
  }

  const activeTitle = activeStage === 'outline' ? '全书大纲' : activeStage === 'highlights' ? '看点预测' : activeStage === 'characters' ? '角色档案' : `第${blueprintVolumeNumber}卷蓝图`
  const activeDescription = activeStage === 'outline'
    ? (activeStageIsHistory ? '已完成，仅供查看' : outlineGenerating ? '正在生成完整大纲' : outlineReady ? '已生成，可编辑、确认或重新生成' : importedNovel ? '根据已导入正文生成续写大纲' : '填写构思后生成大纲')
    : activeStage === 'highlights'
      ? (activeStageIsHistory ? '已完成，仅供查看' : highlightsGenerating ? '正在生成看点预测' : highlightsReady ? '已生成，可查看或重新生成' : '确认全书大纲后生成')
      : activeStage === 'characters'
      ? (activeStageIsHistory ? '已完成，仅供查看' : charactersGenerating ? '正在生成角色档案' : charactersSkipped ? `已跳过，可继续生成${blueprintVolumeLabel}蓝图` : charactersReady ? '已生成，可编辑或重新生成' : '完成看点预测后生成')
      : (blueprintGenerating ? `正在生成第${blueprintVolumeNumber}卷蓝图` : blueprintReady ? '已生成，可按要求调整' : '完成角色档案后生成')

  return <section className="foundation-paper-workspace">
    <header className="foundation-paper-topbar">
      <div className="foundation-paper-top-left">
        <button className="foundation-paper-back" type="button" aria-label="返回我的小说" onClick={() => navigate('/novels')}><ArrowLeftOutlined /></button>
        <div className="foundation-paper-title-block"><div><h1>小说大纲</h1><span>创作流程</span></div><p>从全书规划进入{blueprintVolumeLabel}写作</p></div>
      </div>
      <div className="foundation-paper-top-actions">
        <button className="foundation-paper-button foundation-paper-settings-button" type="button" aria-label="创作设置" title="创作设置" onClick={onOpenSettings}><SettingOutlined /></button>
        {!outlineReady && <button className="foundation-paper-button foundation-paper-button--primary foundation-paper-sequence-button" type="button" disabled={isBusy || (!importedNovel && !idea.trim())} onClick={() => startOutlineGeneration('fresh')}><ReloadOutlined spin={outlineGenerating} />生成大纲</button>}
        <button className="foundation-paper-button foundation-paper-button--primary foundation-paper-sequence-button" type="button" disabled={isBusy || (!outlineReady && !importedNovel && !idea.trim())} onClick={() => void generateAll()}><ThunderboltOutlined />{generatingAll || generateAllAfterOutline ? '正在生成...' : '一键生成'}</button>
        <button className="foundation-paper-button foundation-paper-start-button" type="button" disabled={!blueprintConfirmed || blueprintGenerating} onClick={onStartWriting}>{blueprintConfirmed ? '开始创作' : '完成四步后开始创作'}</button>
      </div>
    </header>

    <section className="foundation-paper-progress">
      <div className="foundation-paper-steps">
        <div className="foundation-paper-step-wrap"><button type="button" className={`foundation-paper-step ${activeStage === 'outline' ? 'active' : ''} ${outlineProgressReady ? 'complete' : ''}`} onClick={() => setActiveStage('outline')}><span className="foundation-paper-step-index">{outlineProgressReady ? <CheckOutlined /> : '01'}</span><span className="foundation-paper-step-copy"><strong>全书大纲</strong><small>{outlineGenerating ? '正在生成' : outlineProgressReady ? '已确认' : outlineReady ? '待确认' : '等待生成'}</small></span></button><i className="foundation-paper-step-divider" /></div>
        <div className="foundation-paper-step-wrap"><button type="button" className={`foundation-paper-step ${activeStage === 'highlights' ? 'active' : ''} ${highlightsReady ? 'complete' : ''} ${!canOpenHighlights ? 'locked' : ''}`} onClick={() => canOpenHighlights && advanceToStage('highlights')}><span className="foundation-paper-step-index">{highlightsReady ? <CheckOutlined /> : '02'}</span><span className="foundation-paper-step-copy"><strong>看点预测</strong><small>{highlightsGenerating ? '正在生成' : highlightsReady ? '已完成' : '尚未开始'}</small></span></button><i className="foundation-paper-step-divider" /></div>
        <div className="foundation-paper-step-wrap"><button type="button" className={`foundation-paper-step ${activeStage === 'characters' ? 'active' : ''} ${charactersReady ? 'complete' : ''} ${!canOpenCharacters ? 'locked' : ''}`} onClick={() => canOpenCharacters && advanceToStage('characters')}><span className="foundation-paper-step-index">{charactersReady ? <CheckOutlined /> : '03'}</span><span className="foundation-paper-step-copy"><strong>角色档案</strong><small>{charactersGenerating ? '正在生成' : characterGenerationError ? '解析失败' : charactersSkipped ? '已跳过' : charactersReady ? '已完成' : '尚未开始'}</small></span></button><i className="foundation-paper-step-divider" /></div>
        <div className="foundation-paper-step-wrap"><button type="button" className={`foundation-paper-step ${activeStage === 'blueprint' ? 'active' : ''} ${blueprintConfirmed ? 'complete' : ''} ${!canOpenBlueprint ? 'locked' : ''}`} onClick={() => canOpenBlueprint && advanceToStage('blueprint')}><span className="foundation-paper-step-index">{blueprintConfirmed ? <CheckOutlined /> : '04'}</span><span className="foundation-paper-step-copy"><strong>{blueprintVolumeLabel}蓝图</strong><small>{blueprintGenerating ? '正在生成' : blueprintConfirmed ? '已完成' : blueprintReady ? '待保存' : '尚未开始'}</small></span></button></div>
      </div>
      <div className="foundation-paper-progress-actions"><span><strong>{completedCount}</strong> / 4</span>{activeStage === 'outline' && outlineReady && !outlineProgressReady && <button className="foundation-paper-button foundation-paper-button--primary foundation-paper-sequence-button" type="button" disabled={isBusy} onClick={() => void confirmOutlineAndContinue()}><CheckOutlined />确认大纲</button>}</div>
    </section>

    <section className="foundation-paper-workspace-head"><div><i /><strong>{activeTitle}</strong><span>{activeDescription}</span></div></section>
    <section className="foundation-paper-stage"><i className="foundation-paper-corner foundation-paper-corner--tl" aria-hidden="true" /><i className="foundation-paper-corner foundation-paper-corner--br" aria-hidden="true" />{activeStage === 'outline' ? renderOutline() : activeStage === 'highlights' ? renderHighlights() : activeStage === 'characters' ? renderCharacters() : renderBlueprint()}<div className="foundation-paper-tip">大纲确认后依次生成看点预测、角色档案和{blueprintVolumeLabel}蓝图</div></section>

    {/* 角色查看弹窗 */}
    <Modal
      title={null}
      open={Boolean(viewingCharacter)}
      onCancel={() => setViewingCharacter(null)}
      footer={[
        <Button key="close" onClick={() => setViewingCharacter(null)}>关闭</Button>,
        <Button key="edit" type="primary" onClick={() => {
          if (viewingCharacter) openCharacterEdit(viewingCharacter)
          setViewingCharacter(null)
        }}>编辑</Button>,
      ]}
      width={620}
      centered
    >
      {viewingCharacter && (
        <div className="foundation-paper-character-modal">
          <div className="foundation-paper-character-modal-head">
            <div className="foundation-paper-character-avatar foundation-paper-character-avatar--lg">{String((viewingCharacter.name || '?').charAt(0)).toUpperCase()}</div>
            <div>
              <div className="foundation-paper-character-modal-name">{viewingCharacter.name || '未命名角色'}</div>
              {viewingCharacter.summary && <div className="foundation-paper-character-modal-summary">{viewingCharacter.summary}</div>}
            </div>
          </div>
          <div className="foundation-paper-character-modal-label">角色描述</div>
          <div className="foundation-paper-character-modal-desc">
            {viewingCharacter.description || viewingCharacter.summary || '暂无描述'}
          </div>
        </div>
      )}
    </Modal>

    {/* 角色编辑弹窗 */}
    <Modal
      title="编辑角色信息"
      open={Boolean(editingCharacter)}
      onCancel={() => setEditingCharacter(null)}
      onOk={() => void saveCharacter()}
      confirmLoading={characterSaving}
      okText="保存"
      cancelText="取消"
      width={620}
      centered
    >
      <div className="foundation-paper-character-modal">
        <div className="foundation-paper-character-modal-field">
          <label>角色名称</label>
          <Input
            value={characterDraft.name}
            onChange={(event) => setCharacterDraft({ ...characterDraft, name: event.target.value })}
            placeholder="请输入角色名称"
            maxLength={50}
          />
        </div>
        <div className="foundation-paper-character-modal-field">
          <label>角色描述</label>
          <TextArea
            value={characterDraft.description}
            onChange={(event) => setCharacterDraft({ ...characterDraft, description: event.target.value })}
            placeholder="请输入角色描述，包括外貌、性格、背景等信息"
            autoSize={{ minRows: 8, maxRows: 18 }}
            maxLength={5000}
            showCount
          />
        </div>
      </div>
    </Modal>
  </section>
}
