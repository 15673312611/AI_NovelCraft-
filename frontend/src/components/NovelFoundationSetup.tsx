import { useEffect, useMemo, useRef, useState } from 'react'
import { App, Button, Input, Spin } from 'antd'
import { ArrowLeftOutlined, CheckOutlined, EditOutlined, PlayCircleFilled, ReloadOutlined, SettingOutlined, ThunderboltOutlined } from '@ant-design/icons'
import { useNavigate } from 'react-router-dom'
import ReactMarkdown from 'react-markdown'
import rehypeRaw from 'rehype-raw'
import remarkBreaks from 'remark-breaks'
import remarkGfm from 'remark-gfm'
import DOMPurify from 'dompurify'
import {
  CharacterArchive,
  FoundationAsset,
  getNovelFoundation,
  NovelFoundation,
  streamFoundationAsset,
  CharacterProfile,
  updateFoundationAsset,
  updateFoundationCharacter,
} from '../services/novelFoundationService'
import { checkAIConfig, AI_CONFIG_ERROR_MESSAGE } from '../utils/aiRequest'
import { formatAIErrorMessage } from '../utils/errorHandler'
import './NovelFoundationSetup.css'

const { TextArea } = Input

interface Props {
  novelId: number
  model?: string
  promptTemplateIds?: Partial<Record<FoundationAsset, number>>
  autoRunId?: string
  onReady?: (foundation: NovelFoundation) => void
  onGenerateFirstVolume?: () => void
  onAutoRunComplete?: () => void
  onAutoRunFailed?: () => void
  onOpenSettings?: () => void
  blueprintContent?: string
  blueprintRequirement?: string
  blueprintGenerating?: boolean
  blueprintConfirmed?: boolean
  onBlueprintRequirementChange?: (value: string) => void
  onGenerateBlueprint?: (requirement?: string) => Promise<boolean | undefined> | void
  onStartWriting?: () => void
}

const emptyFoundation: NovelFoundation = { foundation: {}, characters: [] }

const normalizeMarkdownContent = (content: string) => {
  let unwrapped = content.trim()
  if (/^```(?:markdown|md|html)?\s*(?:\r?\n)?/i.test(unwrapped)) {
    unwrapped = unwrapped.replace(/^```(?:markdown|md|html)?\s*(?:\r?\n)?/i, '')
    unwrapped = unwrapped.replace(/(?:\r?\n)?```\s*$/, '')
  }
  return DOMPurify.sanitize(unwrapped, { USE_PROFILES: { html: true } })
}

type SetupStage = FoundationAsset | 'blueprint'

export default function NovelFoundationSetup({ novelId, model, promptTemplateIds, autoRunId, onReady, onGenerateFirstVolume, onAutoRunComplete, onAutoRunFailed, onOpenSettings, blueprintContent = '', blueprintRequirement = '', blueprintGenerating = false, blueprintConfirmed = false, onBlueprintRequirementChange, onGenerateBlueprint, onStartWriting }: Props) {
  const { message } = App.useApp()
  const navigate = useNavigate()
  const [foundation, setFoundation] = useState<NovelFoundation>(emptyFoundation)
  const [activeTab, setActiveTab] = useState<SetupStage>('world')
  const [loading, setLoading] = useState(true)
  const [generating, setGenerating] = useState<FoundationAsset | null>(null)
  const [streamText, setStreamText] = useState<Record<FoundationAsset, string>>({ world: '', characters: '', satisfaction: '' })
  const [generatingAll, setGeneratingAll] = useState(false)
  const [editingAsset, setEditingAsset] = useState<Exclude<FoundationAsset, 'characters'> | null>(null)
  const [assetDraft, setAssetDraft] = useState('')
  const [editingCharacter, setEditingCharacter] = useState<CharacterArchive | null>(null)
  const [characterDraft, setCharacterDraft] = useState<CharacterProfile | null>(null)
  const [saving, setSaving] = useState(false)
  const autoRunRef = useRef<string | null>(null)

  const refresh = async () => {
    setLoading(true)
    try {
      const next = await getNovelFoundation(novelId)
      setFoundation(next)
    } catch (error: any) {
      message.error(formatAIErrorMessage(error))
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => { void refresh() }, [novelId])

  const setResult = (next: NovelFoundation) => {
    setFoundation(next)
    onReady?.(next)
  }

  const generateAsset = async (asset: FoundationAsset, requirement = '') => {
    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return false
    }
    setActiveTab(asset)
    setGenerating(asset)
    setStreamText((previous) => ({ ...previous, [asset]: '' }))
    try {
      await streamFoundationAsset(novelId, asset, model, requirement, promptTemplateIds?.[asset], {
        onChunk: (chunk) => setStreamText((previous) => ({ ...previous, [asset]: previous[asset] + chunk })),
        onResult: setResult,
      })
      return true
    } catch (error: any) {
      message.error(formatAIErrorMessage(error))
      return false
    } finally {
      setGenerating(null)
    }
  }

  const generateAll = async () => {
    if (generatingAll || generating !== null || blueprintGenerating) return

    setGeneratingAll(true)
    try {
      // Read the persisted state at the start of every run. The page can be
      // resumed after a refresh or a previous partial run, so local UI state
      // alone is not a reliable source of which step should run next.
      let latest = await getNovelFoundation(novelId)
      setResult(latest)

      if (!latest.foundation.worldContent?.trim()) {
        if (!await generateAsset('world')) return
        latest = await getNovelFoundation(novelId)
        setResult(latest)
      }

      if (latest.characters.length === 0) {
        if (!await generateAsset('characters')) return
        latest = await getNovelFoundation(novelId)
        setResult(latest)
      }

      if (!latest.foundation.satisfactionContent?.trim()) {
        if (!await generateAsset('satisfaction')) return
      }

      if (!blueprintConfirmed) {
        setActiveTab('blueprint')
        const generated = await onGenerateBlueprint?.('')
        if (generated === false) return
      }

      message.success('未完成的创作设定已按顺序生成')
    } catch (error: any) {
      message.error(formatAIErrorMessage(error))
    } finally {
      setGeneratingAll(false)
    }
  }

  useEffect(() => {
    if (!autoRunId || loading || autoRunRef.current === autoRunId) return
    autoRunRef.current = autoRunId
    void (async () => {
      const worldReady = Boolean(foundation.foundation.worldContent?.trim())
      const charactersReady = foundation.characters.length > 0
      const satisfactionReady = Boolean(foundation.foundation.satisfactionContent?.trim())
      const completed = (worldReady || await generateAsset('world'))
        && (charactersReady || await generateAsset('characters'))
        && (satisfactionReady || await generateAsset('satisfaction'))
      if (completed) onAutoRunComplete?.()
      else onAutoRunFailed?.()
    })()
  }, [autoRunId, loading, foundation, onAutoRunComplete, onAutoRunFailed])

  const openAssetEditor = (asset: Exclude<FoundationAsset, 'characters'>) => {
    setEditingAsset(asset)
    setAssetDraft(normalizeMarkdownContent(asset === 'world' ? foundation.foundation.worldContent || '' : foundation.foundation.satisfactionContent || ''))
  }

  const saveAsset = async () => {
    if (!editingAsset || !assetDraft.trim()) return
    setSaving(true)
    try {
      setResult(await updateFoundationAsset(novelId, editingAsset, assetDraft))
      setEditingAsset(null)
      message.success('设定已保存')
    } catch (error: any) {
      message.error(formatAIErrorMessage(error))
    } finally {
      setSaving(false)
    }
  }

  const saveCharacter = async () => {
    if (!editingCharacter || !characterDraft) return
    setSaving(true)
    try {
      setResult(await updateFoundationCharacter(novelId, editingCharacter.id, characterDraft))
      setEditingCharacter(null)
      setCharacterDraft(null)
      message.success('角色档案已保存')
    } catch (error: any) {
      message.error(formatAIErrorMessage(error))
    } finally {
      setSaving(false)
    }
  }

  const assetContent = useMemo(() => ({
    world: normalizeMarkdownContent(foundation.foundation.worldContent || streamText.world),
    satisfaction: normalizeMarkdownContent(foundation.foundation.satisfactionContent || streamText.satisfaction),
  }), [foundation, streamText])
  const canGenerateFirstVolume = Boolean(
    foundation.foundation.worldContent?.trim()
    && foundation.foundation.satisfactionContent?.trim()
    && foundation.characters.length > 0
  )

  if (loading) {
    return <div className="foundation-loading"><Spin />正在加载创作设定...</div>
  }

  const stageMeta: Record<SetupStage, { index: string; step: string; title: string; prompt: string; description: string }> = {
    world: { index: '01', step: '世界观', title: '世界观设定', prompt: '构建你的故事世界', description: '生成世界规则、文明秩序、力量体系与核心冲突' },
    characters: { index: '02', step: '角色档案', title: '十维角色档案', prompt: '塑造第一卷核心角色', description: '生成高频出场角色的动机、边界、关系与成长方向' },
    satisfaction: { index: '03', step: '爽点体系', title: '爽点流向体系', prompt: '铺设故事的情绪节奏', description: '生成升级、反转、收获与情绪兑现的推进体系' },
    blueprint: { index: '04', step: '卷蓝图', title: '第一卷蓝图', prompt: '规划第一卷故事蓝图', description: '将前三步设定收束为可直接进入写作的第一卷剧情蓝图' },
  }
  const stageOrder: SetupStage[] = ['world', 'characters', 'satisfaction', 'blueprint']
  const stageReady: Record<SetupStage, boolean> = { world: Boolean(assetContent.world.trim()), characters: foundation.characters.length > 0, satisfaction: Boolean(assetContent.satisfaction.trim()), blueprint: Boolean(blueprintContent.trim()) }
  const stageComplete: Record<SetupStage, boolean> = { ...stageReady, blueprint: blueprintConfirmed }
  const activeMeta = stageMeta[activeTab]
  const activeReady = stageReady[activeTab]
  const activeGenerating = generatingAll || (activeTab === 'blueprint' ? blueprintGenerating : generating === activeTab)
  const sequenceRunning = generatingAll || generating !== null || blueprintGenerating
  const completedCount = stageOrder.filter((stage) => stageComplete[stage]).length

  const canGenerateStage = (stage: SetupStage) => {
    const stageIndex = stageOrder.indexOf(stage)
    return stageIndex === 0 || stageReady[stageOrder[stageIndex - 1]]
  }

  const selectStage = (stage: SetupStage) => {
    if (!canGenerateStage(stage)) {
      const previous = stageMeta[stageOrder[stageOrder.indexOf(stage) - 1]]
      message.warning(`请先完成${previous.step}`)
      return
    }
    setActiveTab(stage)
  }

  const generateStage = async (stage: SetupStage) => {
    if (!canGenerateStage(stage)) {
      const previous = stageMeta[stageOrder[stageOrder.indexOf(stage) - 1]]
      message.warning(`请先完成${previous.step}`)
      return false
    }
    if (stage === 'blueprint') {
      return await onGenerateBlueprint?.(blueprintRequirement)
    }
    return await generateAsset(stage)
  }

  const renderEmptyStage = () => (
    <div className="foundation-paper-empty">
      <div className="foundation-paper-generator">
        <div className="foundation-paper-generator-icon"><ThunderboltOutlined /></div>
        <h2>{activeGenerating ? `正在生成${activeMeta.title}` : activeMeta.prompt}</h2>
        <p>{activeGenerating ? 'AI 正在梳理设定中的关键信息，请稍候。' : activeMeta.description}</p>
        <button className="foundation-paper-generate foundation-paper-sequence-button" type="button" disabled={activeGenerating || !canGenerateStage(activeTab)} onClick={() => void generateStage(activeTab)}><PlayCircleFilled />{activeGenerating ? '正在生成...' : canGenerateStage(activeTab) ? '开始生成' : `请先完成${stageMeta[stageOrder[stageOrder.indexOf(activeTab) - 1]].step}`}</button>
      </div>
    </div>
  )

  const renderCharacterResult = () => (
    <article className="foundation-paper-result foundation-paper-result--output foundation-paper-result--characters">
      <div className="foundation-paper-character-list">
        {foundation.characters.map((character) => (
          <section className="foundation-paper-character" key={character.id}>
            {editingCharacter?.id === character.id && characterDraft ? <>
              <div className="foundation-paper-character-head foundation-paper-character-head--editing"><Input value={characterDraft.name} onChange={(event) => setCharacterDraft({ ...characterDraft, name: event.target.value })} placeholder="角色名" /><span>角色档案编辑中</span></div>
              <div className="foundation-paper-dimension-grid foundation-paper-dimension-grid--editing"><label><span>角色描述</span><TextArea value={characterDraft.description} onChange={(event) => setCharacterDraft({ ...characterDraft, description: event.target.value })} autoSize={{ minRows: 8, maxRows: 24 }} /></label></div>
              <div className="foundation-paper-inline-actions"><button type="button" onClick={() => { setEditingCharacter(null); setCharacterDraft(null) }}>取消</button><button className="primary" type="button" disabled={saving} onClick={() => void saveCharacter()}>{saving ? '保存中...' : '保存角色档案'}</button></div>
            </> : <>
              <div className="foundation-paper-character-head"><h3>{character.name}</h3><button type="button" onClick={() => { setEditingCharacter(character); setCharacterDraft({ name: character.name, summary: character.summary, description: character.description }) }}><EditOutlined />编辑</button></div>
              <div className="foundation-paper-dimension-grid"><div><span>角色描述</span><p>{character.description || '未填写'}</p></div></div>
            </>}
          </section>
        ))}
      </div>
    </article>
  )

  const renderAssetResult = (asset: Exclude<FoundationAsset, 'characters'>) => (
    <article className="foundation-paper-result foundation-paper-result--output">
      {editingAsset === asset ? <>
        <TextArea className="foundation-paper-markdown-editor" value={assetDraft} onChange={(event) => setAssetDraft(event.target.value)} autoSize={{ minRows: 24, maxRows: 42 }} />
        <div className="foundation-paper-inline-actions"><button type="button" onClick={() => setEditingAsset(null)}>取消</button><button className="primary" type="button" disabled={saving || !assetDraft.trim()} onClick={() => void saveAsset()}>{saving ? '保存中...' : '保存修改'}</button></div>
      </> : <div className="foundation-paper-markdown"><ReactMarkdown remarkPlugins={[remarkGfm, remarkBreaks]} rehypePlugins={[rehypeRaw]}>{assetContent[asset]}</ReactMarkdown></div>}
    </article>
  )

  const renderBlueprintResult = () => (
    <article className="foundation-paper-result foundation-paper-result--output foundation-paper-blueprint-result">
      <div className="foundation-paper-markdown"><ReactMarkdown remarkPlugins={[remarkGfm, remarkBreaks]} rehypePlugins={[rehypeRaw]}>{normalizeMarkdownContent(blueprintContent)}</ReactMarkdown></div>
      <div className="foundation-paper-blueprint-controls">
        <TextArea value={blueprintRequirement} onChange={(event) => onBlueprintRequirementChange?.(event.target.value)} placeholder="输入希望调整的方向，例如：开局更紧凑、加强某个角色、降低升级节奏" autoSize={{ minRows: 3, maxRows: 5 }} disabled={blueprintGenerating} maxLength={1200} showCount />
        <div className="foundation-paper-inline-actions">
          <button className="foundation-paper-button foundation-paper-button--primary foundation-paper-sequence-button" type="button" disabled={blueprintGenerating} onClick={() => void generateStage('blueprint')}><ReloadOutlined spin={blueprintGenerating} />按要求重新生成</button>
        </div>
      </div>
    </article>
  )

  return (
    <section className="foundation-paper-workspace">
      <header className="foundation-paper-topbar">
        <div className="foundation-paper-top-left">
          <button className="foundation-paper-back" type="button" aria-label="返回我的小说" onClick={() => navigate('/novels')}><ArrowLeftOutlined /></button>
          <div className="foundation-paper-title-block"><div><h1>创作设定</h1><span>第一卷</span></div><p>构建故事规则、核心角色与情绪节奏</p></div>
        </div>
        <div className="foundation-paper-top-actions">
          <button className="foundation-paper-button foundation-paper-settings-button" type="button" aria-label="设置" title="设置" onClick={onOpenSettings}><SettingOutlined /></button>
          <button className="foundation-paper-button foundation-paper-button--primary foundation-paper-sequence-button" type="button" disabled={sequenceRunning} onClick={() => void generateAll()}><ThunderboltOutlined />{generatingAll ? '正在补全...' : '一键生成'}</button>
          <button className="foundation-paper-button foundation-paper-start-button" type="button" disabled={!blueprintConfirmed || blueprintGenerating} onClick={onStartWriting}>{blueprintGenerating ? '正在保存第一卷...' : blueprintConfirmed ? '开始创作' : '完成四步后开始创作'}</button>
        </div>
      </header>

      <section className="foundation-paper-progress">
        <div className="foundation-paper-steps">
          {stageOrder.map((stage, index) => <div className="foundation-paper-step-wrap" key={stage}>
            <button type="button" className={`foundation-paper-step ${activeTab === stage ? 'active' : ''} ${stageComplete[stage] ? 'complete' : ''} ${!canGenerateStage(stage) ? 'locked' : ''}`} onClick={() => selectStage(stage)}>
              <span className="foundation-paper-step-index">{stageComplete[stage] ? <CheckOutlined /> : stageMeta[stage].index}</span>
              <span className="foundation-paper-step-copy"><strong>{stageMeta[stage].step}</strong><small>{generating === stage || (stage === 'blueprint' && blueprintGenerating) ? '正在生成' : stageComplete[stage] ? '已完成' : stageReady[stage] ? '待保存' : index === 0 ? '等待生成' : '尚未开始'}</small></span>
            </button>
            {index < stageOrder.length - 1 && <i className="foundation-paper-step-divider" />}
          </div>)}
        </div>
        <div className="foundation-paper-progress-actions">
          <span><strong>{completedCount}</strong> / 4</span>
          {activeReady && (activeTab === 'world' || activeTab === 'satisfaction') && <button className="foundation-paper-button" type="button" onClick={() => openAssetEditor(activeTab)}>编辑</button>}
          <button className="foundation-paper-button foundation-paper-button--primary foundation-paper-sequence-button" type="button" disabled={sequenceRunning || !canGenerateStage(activeTab)} onClick={() => void generateStage(activeTab)}><ReloadOutlined spin={activeGenerating} />{activeReady ? '重新生成' : '开始生成'}</button>
        </div>
      </section>

      <section className="foundation-paper-workspace-head"><div><i /><strong>{activeMeta.title}</strong><span>{activeGenerating ? '正在构建设定内容' : activeReady ? '已生成，可继续调整' : '点击生成后将在画布中显示完整文本'}</span></div></section>

      <section className="foundation-paper-stage">
        <i className="foundation-paper-corner foundation-paper-corner--tl" aria-hidden="true" />
        <i className="foundation-paper-corner foundation-paper-corner--br" aria-hidden="true" />
        {!activeReady ? renderEmptyStage() : activeTab === 'characters' ? renderCharacterResult() : activeTab === 'blueprint' ? renderBlueprintResult() : renderAssetResult(activeTab)}
        <div className="foundation-paper-tip">生成后可继续编辑故事节点</div>
      </section>

    </section>
  )
}
