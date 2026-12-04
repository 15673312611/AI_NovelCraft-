import React, { useCallback, useEffect, useState, useMemo } from 'react'
import { Button, Checkbox, Input, Modal, message, Slider, Switch } from 'antd'
import type { ReferenceFile } from '@/services/referenceFileService'
import type { NovelDocument } from '@/services/documentService'
import type { NovelFolder } from '@/services/folderService'
import {
  getWritingStyleTemplates,
  getUserCustomTemplates,
  getUserFavoriteTemplates,
  type PromptTemplate
} from '@/services/promptTemplateService'
import creditService, { type AIModel } from '@/services/creditService'
import type { AiGenerator } from '@/services/aiGeneratorService'
import TomatoPublisherModal, { type TomatoPublisherChapter } from './TomatoPublisherModal'
import TemplateLibraryModal from './TemplateLibraryModal'
import WritingExtractionModelSetting from './studio/WritingExtractionModelSetting'
import {
  CopyOutlined,
  SwapOutlined,
  LinkOutlined,
  FileTextOutlined,
  SearchOutlined,
  FolderOpenOutlined,
  CheckOutlined,
  CloseOutlined,
  SettingOutlined,
  SendOutlined,
  StopOutlined,
  ThunderboltFilled,
  ThunderboltOutlined,
  HistoryOutlined,
  RocketOutlined,
  BookOutlined,
  BulbOutlined,
} from '@ant-design/icons'
import './ToolPanel.css'

interface SimpleAIHistoryItem {
  id: number
  content: string
  createdAt: string
}

const DISPLAY_STRUCTURED_PATTERN = /^(#{1,6}\s|[-*+]\s|>\s|\d+\.\s|\|)/u

const splitAIOutputBlocks = (content: string): string[] =>
  content
    .replace(/\r\n?/g, '\n')
    .split(/\n{2,}/)
    .map(block => block.trim())
    .filter(Boolean)

const getAITextBlockClassName = (block: string): string => {
  const firstLine = block.split('\n', 1)[0]?.trim() || ''

  if (firstLine.startsWith('\u7B2C') && firstLine.includes('\u7AE0')) {
    return 'ai-text-block is-heading'
  }

  if (DISPLAY_STRUCTURED_PATTERN.test(firstLine)) {
    return 'ai-text-block is-structured'
  }

  return 'ai-text-block is-paragraph'
}

interface ToolPanelProps {
  // 基本状态
  isGenerating: boolean
  thinkingDots?: number

  // 模板 / 写作风格
  writingStyleId?: number | null
  onWritingStyleChange?: (styleId: number | null) => void

  // 参考资料（目前未在面板内展示，但保留接口以兼容调用方）
  referenceFiles?: ReferenceFile[]
  onUploadReferenceFile?: (file: File) => Promise<void>
  onDeleteReferenceFile?: (id: number) => Promise<void>
  onSelectReferenceFiles?: (ids: number[]) => void
  selectedReferenceFileIds?: number[]

  // 关联内容（文档）
  linkedDocuments: NovelDocument[]
  onSelectLinkedDocuments?: (ids: number[]) => void
  selectedLinkedDocumentIds: number[]

  // AI 输入 / 输出
  aiInputValue: string
  onChangeAIInput: (value: string) => void
  onSendAIRequest: () => void
  aiOutput: string
  generationPhases?: string[]
  hasContentStarted?: boolean
  onCopyAIOutput?: () => void
  onReplaceWithAIOutput?: () => void
  generationStatus?: 'idle' | 'generating' | 'complete' | 'memory_pending' | 'interrupted' | 'error'
  canReplaceAIOutput?: boolean
  onStopGeneration?: () => void

  // 文档结构（用于关联内容弹窗）
  folders?: NovelFolder[]
  documentsMap?: Record<number, NovelDocument[]>

  // 章纲入口
  // 可选：AI 历史与生成器（目前仅保留接口，不在 UI 中强制展示）
  aiHistory?: SimpleAIHistoryItem[]
  onClearAIHistory?: () => void
  generators?: AiGenerator[]
  generatorId?: number | null
  onGeneratorChange?: (id: number | null) => void

  // 模型选择
  selectedModel?: string
  onModelChange?: (model: string) => void
  
  // 温度参数
  temperature?: number
  onTemperatureChange?: (temp: number) => void

  // 额外上下文（目前不在本组件内直接使用）
  novelId?: number
  novelTitle?: string
  chapters?: TomatoPublisherChapter[]
  onLoadChapter?: (chapterId: number) => Promise<TomatoPublisherChapter>
  currentChapterNumber?: number | null
  currentVolumeId?: number | null
  currentVolumeNumber?: number | null

  // 搜索结果（保留接口以便后续扩展）
  searchResults?: NovelDocument[]
  onSelectSearchResult?: (document: NovelDocument) => void

  // 顶部工具栏
  onShowGraph?: () => void
  onShowInspiration?: () => void
  onShowHistory?: () => void
  batchGenerationEnabled?: boolean
  onBatchGenerationEnabledChange?: (enabled: boolean) => void
  batchGenerationConfigVisible?: boolean
  batchGenerationPreparing?: boolean
  batchGenerationRunning?: boolean
  batchGenerationStart?: number | null
  batchGenerationTargetCount?: number
  batchGenerationCount?: number
  batchGenerationProgress?: {
    current: number
    total: number
    chapterNumber: number | null
    status: string
  }
  onBatchGenerationCountChange?: (count: number) => void
  onStartBatchGeneration?: () => void
  onCancelBatchGenerationSetup?: () => void
  onStopBatchGeneration?: () => void

  // 模式切换
  assistantMode?: 'generate' | 'agent'
  onAssistantModeChange?: (mode: 'generate' | 'agent') => void
  showAgentMode?: boolean
}

const ToolPanel: React.FC<ToolPanelProps> = ({
  isGenerating,
  writingStyleId,
  onWritingStyleChange,
  onSelectLinkedDocuments,
  selectedLinkedDocumentIds,
  aiInputValue,
  onChangeAIInput,
  onSendAIRequest,
  aiOutput,
  hasContentStarted = false,
  onCopyAIOutput,
  onReplaceWithAIOutput,
  generationStatus = 'idle',
  canReplaceAIOutput = true,
  onStopGeneration,
  folders = [],
  documentsMap = {},
  aiHistory = [],
  onClearAIHistory,
  selectedModel = '',
  onModelChange,
  temperature: propTemperature = 1.0,
  onTemperatureChange,
  novelId,
  onShowGraph,
  onShowInspiration,
  onShowHistory,
  batchGenerationEnabled = false,
  onBatchGenerationEnabledChange,
  batchGenerationConfigVisible = false,
  batchGenerationPreparing = false,
  batchGenerationRunning = false,
  batchGenerationStart = null,
  batchGenerationTargetCount = 0,
  batchGenerationCount = 1,
  batchGenerationProgress,
  onBatchGenerationCountChange,
  onStartBatchGeneration,
  onCancelBatchGenerationSetup,
  onStopBatchGeneration,
  novelTitle = '',
  chapters = [],
  onLoadChapter,
  currentChapterNumber,
  assistantMode = 'generate',
  onAssistantModeChange,
  showAgentMode = true,
}) => {
  const [isLinkedModalVisible, setIsLinkedModalVisible] = useState(false)
  const [isWritingStyleModalVisible, setIsWritingStyleModalVisible] = useState(false)
  const [isModelModalVisible, setIsModelModalVisible] = useState(false)
  const [settingsVisible, setSettingsVisible] = useState(false)
  const [tomatoPublisherVisible, setTomatoPublisherVisible] = useState(false)
  const [showAdvancedSettings, setShowAdvancedSettings] = useState(false)
  const [localTemperature, setLocalTemperature] = useState<number>(propTemperature)
  const [searchKeyword, setSearchKeyword] = useState('')
  const [defaultContextSize, setDefaultContextSize] = useState({ summaries: 30, fullTexts: 3 })
  const [selectedFolderId, setSelectedFolderId] = useState<number | null>(null)
  
  // 模板相关状态
  const [writingStyles, setWritingStyles] = useState<PromptTemplate[]>([])
  const [selectedWritingStyleId, setSelectedWritingStyleId] = useState<number | null>(writingStyleId ?? null)
  const [selectedWritingStyleNameFallback, setSelectedWritingStyleNameFallback] = useState('默认模板')
  // 强制过滤分类为'chapter'(写作正文)
  const [templateCategory] = useState<string>('chapter')
  
  const [availableModels, setAvailableModels] = useState<AIModel[]>([])
  const [loadingModels, setLoadingModels] = useState(false)
  const aiOutputBlocks = useMemo(() => splitAIOutputBlocks(aiOutput), [aiOutput])

  // 同步外部写作风格 ID
  useEffect(() => {
    setSelectedWritingStyleId(writingStyleId ?? null)
  }, [writingStyleId])

  useEffect(() => {
    setLocalTemperature(propTemperature)
  }, [propTemperature])

  // 初始化：自动加载默认模板
  useEffect(() => {
    let isMounted = true

    const initDefaultTemplate = async () => {
      // 这里的逻辑只在组件挂载时执行一次
      try {
        // 获取 'chapter' 分类的公开模板
        console.log('🚀 初始化：自动加载默认写作模板...')
        const styles = await getWritingStyleTemplates('chapter')

        if (isMounted) {
          // 保存模板列表以便显示名称
          setWritingStyles(styles)
        }
      } catch (error) {
        console.error('❌ 初始化默认模板失败:', error)
      }
    }

    initDefaultTemplate()

    return () => {
      isMounted = false
    }
  }, [novelId]) // 仅挂载时执行一次

  useEffect(() => {
    if (selectedWritingStyleId !== null || writingStyles.length === 0) {
      return
    }

    const defaultStyle = writingStyles.find(style => style.isDefault)
    if (defaultStyle) {
      setSelectedWritingStyleId(defaultStyle.id)
      onWritingStyleChange?.(defaultStyle.id)
    }
  }, [onWritingStyleChange, selectedWritingStyleId, writingStyles])

  useEffect(() => {
    if (!selectedWritingStyleId) {
      setSelectedWritingStyleNameFallback('默认模板')
      return
    }

    const currentStyle = writingStyles.find(style => style.id === selectedWritingStyleId)
    if (currentStyle) {
      setSelectedWritingStyleNameFallback(currentStyle.name)
      return
    }

    let cancelled = false

    const resolveSelectedWritingStyleName = async () => {
      try {
        const [publicStyles, customStyles, favoriteStyles] = await Promise.all([
          getWritingStyleTemplates(templateCategory || undefined),
          getUserCustomTemplates(templateCategory || undefined),
          getUserFavoriteTemplates(templateCategory || undefined),
        ])

        if (cancelled) {
          return
        }

        const matchedStyle = [...publicStyles, ...customStyles, ...favoriteStyles].find(
          style => style.id === selectedWritingStyleId
        )

        if (matchedStyle) {
          setSelectedWritingStyleNameFallback(matchedStyle.name)
          setWritingStyles(prev =>
            prev.some(style => style.id === matchedStyle.id) ? prev : [matchedStyle, ...prev]
          )
        } else {
          setSelectedWritingStyleNameFallback('默认模板')
        }
      } catch (error) {
        if (!cancelled) {
          console.warn('解析当前模板名称失败', error)
          setSelectedWritingStyleNameFallback('默认模板')
        }
      }
    }

    resolveSelectedWritingStyleName()

    return () => {
      cancelled = true
    }
  }, [selectedWritingStyleId, templateCategory, writingStyles])

  const handleTemplatesSynced = useCallback((templates: PromptTemplate[]) => {
    setWritingStyles(templates)
  }, [])

  const handleSelectTemplateStyle = useCallback(
    (style: PromptTemplate | null) => {
      const nextId = style?.id ?? null
      setSelectedWritingStyleId(nextId)
      setSelectedWritingStyleNameFallback(style?.name || '默认模板')
      onWritingStyleChange?.(nextId)
    },
    [onWritingStyleChange]
  )

  // 加载可用模型列表，并设置默认模型
  useEffect(() => {
    const loadModels = async () => {
      setLoadingModels(true)
      try {
        const models = await creditService.getAvailableModels()
        setAvailableModels(models)
        console.log('✅ 加载可用模型:', models)
      } catch (error) {
        console.error('加载模型列表失败:', error)
      } finally {
        setLoadingModels(false)
      }
    }
    loadModels()
  }, [])

  useEffect(() => {
    if (availableModels.length === 0) {
      return
    }

    const currentModelExists = availableModels.some(model => String(model.id) === selectedModel)
    if (currentModelExists) {
      return
    }

    const defaultModel = availableModels.find(model => model.isDefault) ?? availableModels[0]
    if (defaultModel) {
      onModelChange?.(String(defaultModel.id))
    }
  }, [availableModels, onModelChange, selectedModel])

  const selectedWritingStyleName = selectedWritingStyleId
    ? writingStyles.find((style) => style.id === selectedWritingStyleId)?.name || selectedWritingStyleNameFallback
    : '默认模板'

  const selectedModelDisplayName = loadingModels
    ? '加载中...'
    : availableModels.find((model) => String(model.id) === selectedModel)?.displayName || '自动模型'

  const selectedModelTitle =
    availableModels.find((model) => String(model.id) === selectedModel)?.displayName || '自动模型'

  const handleLinkedDocumentToggle = (checked: boolean, id: number) => {
    const current = new Set(selectedLinkedDocumentIds)
    if (checked) {
      current.add(id)
    } else {
      current.delete(id)
    }
    onSelectLinkedDocuments?.(Array.from(current))
  }

  // 过滤文档（按标题和内容简单搜索）
  const filteredDocuments = useMemo(() => {
    if (!isLinkedModalVisible || !documentsMap) return []
    const folderDocs = selectedFolderId === null
      ? Object.values(documentsMap).flat()
      : (documentsMap[selectedFolderId] || [])
    const kw = searchKeyword.trim().toLowerCase()
    if (!kw) return folderDocs
    return folderDocs.filter((doc) =>
      (doc.title || '').toLowerCase().includes(kw) ||
      (doc.content || '').toLowerCase().includes(kw)
    )
  }, [isLinkedModalVisible, documentsMap, selectedFolderId, searchKeyword])

  // 获取已选文档详情
  const selectedDocs = useMemo(() => {
    const allDocs = Object.values(documentsMap).flat()
    return allDocs.filter(d => selectedLinkedDocumentIds.includes(d.id || 0))
  }, [documentsMap, selectedLinkedDocumentIds])

  const wordCount = useMemo(() => aiOutput.replace(/\s+/g, '').length, [aiOutput])

  const allDocumentsCount = useMemo(
    () => Object.values(documentsMap).reduce((acc, docs) => acc + (docs?.length || 0), 0),
    [documentsMap]
  )

  return (
    <div className="tool-panel-container">
      {/* 顶部工具栏 */}
      <div className="tool-panel-toolbar">
        {onAssistantModeChange && showAgentMode && (
          <div className="tp-mode-switch">
            <button
              type="button"
              className={`tp-mode-btn ${assistantMode === 'generate' ? 'active' : ''}`}
              onClick={() => onAssistantModeChange('generate')}
            >
              生成
            </button>
            <button
              type="button"
              className={`tp-mode-btn ${assistantMode === 'agent' ? 'active' : ''}`}
              onClick={() => onAssistantModeChange('agent')}
            >
              Agent
            </button>
          </div>
        )}
        {onShowInspiration && (
          <button className="tp-tool-btn" onClick={onShowInspiration} title="灵感池">
            <BulbOutlined className="tp-tool-icon" />
            <span>灵感</span>
          </button>
        )}
        {onShowGraph && (
          <button className="tp-tool-btn" onClick={onShowGraph} title="叙事账本">
            <BookOutlined className="tp-tool-icon" />
            <span>账本</span>
          </button>
        )}
        <button className="tp-tool-btn" onClick={onShowHistory} title="历史版本">
          <HistoryOutlined className="tp-tool-icon" />
          <span>历史</span>
        </button>
        <button
          className={`tp-tool-btn ${batchGenerationEnabled ? 'tp-tool-btn-active' : ''}`}
          onClick={() => setSettingsVisible(true)}
          title="写作设置"
        >
          <SettingOutlined className="tp-tool-icon" />
          <span>设置</span>
        </button>
      </div>

      <Modal
        title={null}
        open={settingsVisible}
        onCancel={() => setSettingsVisible(false)}
        footer={null}
        width={540}
        centered
        closable={false}
        destroyOnClose
        className="tp-writing-settings-modal"
        styles={{
          content: { padding: 0, borderRadius: '18px', overflow: 'hidden' },
          body: { padding: 0 },
        }}
      >
        <div className="tp-settings-shell">
          <div className="tp-settings-header">
            <div className="tp-settings-header-left">
              <div className="tp-settings-modal-icon">
                <SettingOutlined />
              </div>
              <div className="tp-settings-header-copy">
                <h2 className="tp-settings-modal-title">写作设置</h2>
                <p className="tp-settings-modal-subtitle">管理自动批量生成、提取模型与外部发布工具</p>
              </div>
            </div>
            <button
              type="button"
              className="tp-settings-close-btn"
              onClick={() => setSettingsVisible(false)}
              aria-label="关闭写作设置"
            >
              <CloseOutlined />
            </button>
          </div>

          <div className="tp-settings-body">
            <div className="tp-settings-section">
              <div className="tp-settings-section-label">生成与模型</div>
              <div className="tp-settings-list">
                <div className={`tp-settings-item ${batchGenerationEnabled ? 'is-enabled' : ''}`}>
                  <div className="tp-settings-item-icon">
                    <ThunderboltOutlined />
                  </div>
                  <div className="tp-settings-copy">
                    <div className="tp-settings-title">自动批量生成</div>
                    <div className="tp-settings-desc">
                      开启后，点击“开始生成”会先确认本次生成数量，并逐章等待正文、概要和叙事账本处理完成。
                    </div>
                  </div>
                  <Switch
                    checked={batchGenerationEnabled}
                    onChange={onBatchGenerationEnabledChange}
                    aria-label="开启批量生成"
                    className="tp-settings-switch"
                  />
                </div>
                {!!novelId && settingsVisible && (
                  <WritingExtractionModelSetting key={novelId} novelId={novelId} models={availableModels} />
                )}
              </div>
            </div>

            <div className="tp-settings-section">
              <div className="tp-settings-section-label">扩展发布</div>
              <button
                type="button"
                className="tp-plugin-entry"
                onClick={() => {
                  setSettingsVisible(false)
                  setTomatoPublisherVisible(true)
                }}
              >
                <span className="tp-plugin-entry-icon"><RocketOutlined /></span>
                <span className="tp-plugin-entry-copy">
                  <strong>自动发布番茄</strong>
                  <small>同步章节、选择发布范围、记录已发布进度</small>
                </span>
                <span className="tp-plugin-entry-arrow">进入 <span aria-hidden="true">›</span></span>
              </button>
            </div>
          </div>
        </div>
      </Modal>

      <TomatoPublisherModal
        open={tomatoPublisherVisible}
        onClose={() => setTomatoPublisherVisible(false)}
        novelId={novelId || 0}
        novelTitle={novelTitle}
        chapters={chapters}
        currentChapterNumber={currentChapterNumber}
        onLoadChapter={onLoadChapter}
      />

      {batchGenerationRunning && (
        <div className="tp-batch-status" role="status" aria-live="polite">
          <div className="tp-batch-status-head">
            <span className="tp-batch-status-dot" />
            <strong>自动批量生成中</strong>
            <span className="tp-batch-status-count">
              {batchGenerationProgress?.current ?? 0} / {batchGenerationProgress?.total ?? 0} 章
            </span>
          </div>
          <div className="tp-batch-status-main">
            第 {batchGenerationProgress?.chapterNumber ?? '-'} 章 · {batchGenerationProgress?.status || '正在处理...'}
          </div>
          <div className="tp-batch-status-track">
            <span
              style={{
                width: `${batchGenerationProgress?.total
                  ? Math.min(100, Math.round(((batchGenerationProgress.current || 0) / batchGenerationProgress.total) * 100))
                  : 0}%`,
              }}
            />
          </div>
        </div>
      )}

      <Modal
        title={null}
        open={batchGenerationConfigVisible && !batchGenerationRunning}
        onCancel={onCancelBatchGenerationSetup}
        footer={null}
        width={460}
        centered
        destroyOnClose
        className="tp-batch-config-modal"
        getContainer={() => document.body}
        zIndex={1300}
      >
        <div className="tp-batch-config-dialog">
          <div className="tp-batch-config-hero">
            <div className="tp-batch-config-orbit tp-batch-config-orbit-one" />
            <div className="tp-batch-config-orbit tp-batch-config-orbit-two" />
            <div className="tp-batch-config-hero-icon"><ThunderboltFilled /></div>
          </div>
          <div className="tp-batch-config-title">自动批量生成</div>
          <div className="tp-batch-config-subtitle">
            从第 {batchGenerationStart ?? '-'} 章开始，共有 {batchGenerationTargetCount} 章可用章纲
          </div>
          {batchGenerationPreparing ? (
            <div className="tp-batch-config-loading-box">
              <span className="tp-batch-loading-ring" />
              <span>正在读取当前卷章纲...</span>
            </div>
          ) : (
            <>
              <div className="tp-batch-config-field">
                <div>
                  <strong>本次生成数量</strong>
                  <span>可生成 1 - {Math.max(1, batchGenerationTargetCount)} 章</span>
                </div>
                <Input
                  type="number"
                  min={1}
                  max={Math.max(1, batchGenerationTargetCount)}
                  value={batchGenerationCount}
                  onChange={(event) => {
                    const next = Number(event.target.value) || 1
                    onBatchGenerationCountChange?.(
                      Math.min(Math.max(1, next), Math.max(1, batchGenerationTargetCount)),
                    )
                  }}
                  suffix="章"
                  className="tp-batch-config-input"
                />
              </div>
              <div className="tp-batch-config-note">
                每完成一章的正文、概要和叙事账本后，才会继续下一章。生成过程中，底部“开始生成”按钮会变为停止按钮。
              </div>
              <div className="tp-batch-config-actions">
                <button type="button" className="tp-batch-config-cancel" onClick={onCancelBatchGenerationSetup}>
                  先不生成
                </button>
                <button type="button" className="tp-batch-config-start" onClick={onStartBatchGeneration}>
                  确认开始生成
                </button>
              </div>
            </>
          )}
        </div>
      </Modal>

      {/* AI 对话区域 */}
      <div className="ai-chat-area">
        {/* 历史生成入口 */}
        {aiHistory.length > 0 && (
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              marginBottom: 8,
            }}
          >
            <div style={{ fontSize: 13, color: '#595959' }}>
              历史生成（{aiHistory.length}）
            </div>
            <div style={{ display: 'flex', gap: 8 }}>
              <Button
                type="link"
                size="small"
                onClick={() => {
                  if (aiHistory.length === 0) return
                  const latest = aiHistory[0]
                  navigator.clipboard.writeText(latest.content)
                    .then(() => message.success('已复制最新一次生成内容'))
                    .catch(() => message.error('复制失败，请手动复制'))
                }}
              >
                复制最新
              </Button>
              {onClearAIHistory && (
                <Button type="link" size="small" danger onClick={onClearAIHistory}>
                  清空历史
                </Button>
              )}
            </div>
          </div>
        )}

        <div className="ai-chat-history">
          {/* AI生成中动画（仅在未开始内容时显示） */}
          {isGenerating && !hasContentStarted ? (
            <div className="ai-generating-box">
              {/* 背景装饰粒子 */}
              <div className="generating-particles">
                <span className="particle p1"></span>
                <span className="particle p2"></span>
                <span className="particle p3"></span>
                <span className="particle p4"></span>
                <span className="particle p5"></span>
                <span className="particle p6"></span>
              </div>
              
              {/* 主加载器 */}
              <div className="generating-spinner">
                <div className="spinner-ring ring-1"></div>
                <div className="spinner-ring ring-2"></div>
                <div className="spinner-ring ring-3"></div>
                <div className="spinner-core">
                  <div className="core-inner"></div>
                </div>
              </div>
              
              {/* 文字提示 */}
              <div className="generating-message">
                <span className="message-text">AI 正在创作中</span>
                <span className="message-dots">
                  <i></i><i></i><i></i>
                </span>
              </div>
              
              {/* 底部进度条 */}
              <div className="generating-progress">
                <div className="progress-track">
                  <div className="progress-fill"></div>
                </div>
              </div>
            </div>
          ) : null}

          {/* AI 生成内容 */}
          {hasContentStarted ? (
            <div className="ai-response-box premium-response">
              <div className="ai-response-header">
                <div className="ai-response-info">
                  <span className={`ai-status-indicator ${isGenerating ? 'pulsing' : 'finished'}`} />
                  <span className="ai-label">
                    {isGenerating ? 'AI 正在创作...' : generationStatus === 'memory_pending' ? '正文已保存 · 账本待同步' : generationStatus === 'interrupted' ? '生成已中断 · 内容已保留' : generationStatus === 'error' ? '生成未完成 · 内容已保留' : '创作完成'}
                  </span>
                  <span className="ai-word-count">{wordCount} 字</span>
                </div>
                <div className="ai-response-actions">
                  <Button
                    type="text"
                    size="small"
                    icon={<CopyOutlined />}
                    onClick={onCopyAIOutput}
                    disabled={!aiOutput}
                    className="action-icon-btn"
                    title="复制内容"
                  />
                  <Button
                    type="text"
                    size="small"
                    icon={<SwapOutlined />}
                    onClick={onReplaceWithAIOutput}
                    disabled={isGenerating || !canReplaceAIOutput}
                    className="action-icon-btn"
                    title="替换正文"
                  />
                </div>
              </div>
              <div className="ai-response-content">
                <div className="ai-text-display">
                  {aiOutput
                    ? aiOutputBlocks.map((block, index) => (
                      <div key={`${index}-${block.slice(0, 16)}`} className={getAITextBlockClassName(block)}>
                        {block}
                      </div>
                    ))
                    : '正在接收内容...'}
                </div>
              </div>
            </div>
          ) : !isGenerating && !aiOutput ? (
            <div className="premium-empty-state">
              <div className="empty-state-visual">
                <div className="visual-circle main-circle">
                   <ThunderboltFilled />
                </div>
                <div className="visual-circle small-circle c1" />
                <div className="visual-circle small-circle c2" />
              </div>
              <div className="empty-state-text">
                <h3 className="empty-title">AI 写作助手</h3>
                <p className="empty-desc">
                  您的私人创作伙伴。输入构思，让灵感流淌成文。
                </p>
              </div>
            </div>
          ) : null}
        </div>
      </div>

      {/* 底部输入区域 - Premium Redesign */}
      <div className="ai-input-section premium-ui-redesign">
        {/* 顶部工具栏：关联内容 & 章纲 */}
        <div className="premium-top-bar">
          <button
            onClick={() => setIsLinkedModalVisible(true)}
            className={`premium-tool-chip ${selectedLinkedDocumentIds.length > 0 ? 'active' : ''}`}
          >
            <div className="chip-icon blue">
              <LinkOutlined />
            </div>
            <span className="chip-label">关联内容</span>
            {selectedLinkedDocumentIds.length > 0 && (
              <span className="chip-badge">{selectedLinkedDocumentIds.length}</span>
            )}
          </button>

          
        </div>

        {/* 输入框区域 */}
        <div className="premium-input-wrapper">
          <Input.TextArea
            value={aiInputValue}
            onChange={(e: any) => onChangeAIInput(e.target.value)}
            placeholder="在此输入您的构思，让 AI 为您续写精彩篇章..."
            autoSize={{ minRows: 2, maxRows: 6 }}
            className="premium-textarea"
          />
        </div>

        {/* 底部工具栏：模板/模型 & 发送 */}
        <div className="premium-bottom-bar">
          <div className="bottom-left-group">
            {/* 模板选择 */}
            <button
              onClick={() => setIsWritingStyleModalVisible(true)}
              className="premium-capsule-btn template-selector"
              title={selectedWritingStyleName}
            >
              <span className="capsule-text">{selectedWritingStyleName}</span>
            </button>
            
            {/* 模型选择 */}
            <button
              onClick={() => setIsModelModalVisible(true)}
              className="premium-capsule-btn model-selector"
              disabled={loadingModels}
              title={selectedModelTitle}
            >
              <span className="capsule-text">{selectedModelDisplayName}</span>
            </button>
          </div>

          <div className="bottom-right-group">
            <Button
              type={batchGenerationRunning || isGenerating ? 'default' : 'primary'}
              danger={batchGenerationRunning || isGenerating}
              onClick={batchGenerationRunning ? onStopBatchGeneration : isGenerating ? onStopGeneration : onSendAIRequest}
              disabled={batchGenerationPreparing}
              loading={batchGenerationPreparing}
              className={`premium-send-btn ${batchGenerationRunning ? 'premium-send-btn-stop' : ''}`}
              title={batchGenerationRunning || isGenerating ? '停止生成' : '开始生成'}
              aria-label={batchGenerationRunning || isGenerating ? '停止生成' : '开始生成'}
            >
              {batchGenerationRunning || isGenerating ? <StopOutlined /> : <SendOutlined />}
              <span>
                {batchGenerationRunning || isGenerating
                  ? '停止生成'
                  : (batchGenerationPreparing ? '正在读取章纲...' : (isGenerating ? '生成中...' : '开始生成'))}
              </span>
            </Button>
          </div>
        </div>
      </div>

      {/* 关联内容弹窗 */}
      <Modal
        title={null}
        open={isLinkedModalVisible}
        onCancel={() => {
          setIsLinkedModalVisible(false)
          setSearchKeyword('')
          setSelectedFolderId(null)
        }}
        footer={null}
        width={900}
        className="linked-content-modal"
        centered
        closable={false}
        styles={{
          content: { padding: 0, borderRadius: 16, overflow: 'hidden' },
          body: { padding: 0 }
        }}
      >
        <div className="modal-header">
          <div className="modal-title-group">
            <div className="modal-title">关联内容</div>
            <div className="modal-subtitle">选择需要作为上下文参考的文档</div>
          </div>
          <div 
            className="modal-close-btn"
            onClick={() => {
              setIsLinkedModalVisible(false)
              setSearchKeyword('')
              setSelectedFolderId(null)
            }}
          >
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
              <path d="M18 6L6 18M6 6l12 12" />
            </svg>
          </div>
        </div>

        <div className="modal-body" style={{ padding: 0, maxHeight: 'none' }}>
          <div className="linked-modal-layout">
            {/* 左侧：文件夹导航 */}
            <div className="linked-sidebar">
              <div className="sidebar-header">
                <span className="sidebar-title">文档分类</span>
                <span className="sidebar-count">{allDocumentsCount} 个文档</span>
              </div>
              <div className="folder-list">
                <div
                  className={`folder-item ${selectedFolderId === null ? 'active' : ''}`}
                  onClick={() => setSelectedFolderId(null)}
                >
                  <div className="folder-icon-wrapper">
                    <FolderOpenOutlined />
                  </div>
                  <span className="folder-name">全部文档</span>
                  <span className="folder-badge">{allDocumentsCount}</span>
                </div>
                {folders.map((folder) => (
                  <div
                    key={folder.id}
                    className={`folder-item ${selectedFolderId === folder.id ? 'active' : ''}`}
                    onClick={() => setSelectedFolderId(folder.id)}
                  >
                    <div className="folder-icon-wrapper">
                      <FolderOpenOutlined />
                    </div>
                    <span className="folder-name">{folder.folderName}</span>
                    <span className="folder-badge">
                      {documentsMap[folder.id]?.length || 0}
                    </span>
                  </div>
                ))}
              </div>
            </div>

            {/* 右侧：内容区域 */}
            <div className="linked-main">
              {/* 顶部设置栏 */}
              <div className="linked-config-bar">
                <div className="config-header">
                  <div className="config-label">
                    <SettingOutlined className="config-icon" />
                    <span>自动上下文设置</span>
                  </div>
                  <div className="config-desc">
                    系统将自动引用最近 <b>{defaultContextSize.summaries}</b> 章概要和 <b>{defaultContextSize.fullTexts}</b> 章正文
                  </div>
                </div>
                <div className="config-inputs">
                  <div className="input-group">
                    <span>概要</span>
                    <Input
                      type="number"
                      value={defaultContextSize.summaries}
                      onChange={(e) =>
                        setDefaultContextSize({
                          ...defaultContextSize,
                          summaries: Number.parseInt(e.target.value) || 0,
                        })
                      }
                      className="config-input"
                      min={0}
                      max={100}
                    />
                    <span>章</span>
                  </div>
                  <div className="input-divider" />
                  <div className="input-group">
                    <span>正文</span>
                    <Input
                      type="number"
                      value={defaultContextSize.fullTexts}
                      onChange={(e) =>
                        setDefaultContextSize({
                          ...defaultContextSize,
                          fullTexts: Number.parseInt(e.target.value) || 0,
                        })
                      }
                      className="config-input"
                      min={0}
                      max={20}
                    />
                    <span>章</span>
                  </div>
                </div>
              </div>

              {/* 搜索与列表 */}
              <div className="linked-content-area">
                <div className="search-wrapper">
                  <Input
                    placeholder="搜索文档标题或内容..."
                    value={searchKeyword}
                    onChange={(e) => setSearchKeyword(e.target.value)}
                    allowClear
                    prefix={<SearchOutlined style={{ color: '#94a3b8' }} />}
                    className="linked-search-input"
                  />
                </div>

                {/* 已选文档展示区 */}
                {selectedDocs.length > 0 && (
                  <div className="selected-docs-area">
                    <div className="selected-docs-header">
                      <span className="selected-label">已选内容 ({selectedDocs.length})</span>
                      <span 
                        className="clear-selected-btn"
                        onClick={() => onSelectLinkedDocuments?.([])}
                      >
                        清空
                      </span>
                    </div>
                    <div className="selected-tags-list">
                      {selectedDocs.map(doc => (
                        <div key={doc.id} className="selected-doc-tag">
                          <span className="tag-text">{doc.title}</span>
                          <span 
                            className="tag-close"
                            onClick={(e) => {
                              e.stopPropagation()
                              handleLinkedDocumentToggle(false, doc.id || 0)
                            }}
                          >
                            ×
                          </span>
                        </div>
                      ))}
                    </div>
                  </div>
                )}

                <div className="documents-grid-container">
                  {filteredDocuments.length > 0 ? (
                    <div className="documents-grid">
                      {filteredDocuments.map((doc) => {
                        const isSelected = selectedLinkedDocumentIds.includes(doc.id || 0)
                        return (
                          <div 
                            key={doc.id} 
                            className={`document-card ${isSelected ? 'selected' : ''}`}
                            onClick={() => handleLinkedDocumentToggle(!isSelected, doc.id || 0)}
                          >
                            <div className="doc-card-header">
                              <div className="doc-icon">
                                <FileTextOutlined />
                              </div>
                              <Checkbox
                                checked={isSelected}
                                className="doc-checkbox"
                              />
                            </div>
                            <div className="doc-card-body">
                              <div className="doc-title" title={doc.title}>{doc.title || '未命名文档'}</div>
                            </div>
                          </div>
                        )
                      })}
                    </div>
                  ) : (
                    <div className="empty-state">
                      <div className="empty-icon">
                        <FolderOpenOutlined />
                      </div>
                      <div className="empty-text">
                        {searchKeyword ? '未找到匹配的文档' : '当前分类下暂无文档'}
                      </div>
                    </div>
                  )}
                </div>
              </div>
            </div>
          </div>
        </div>
        
        <div className="modal-footer" style={{ justifyContent: 'space-between', alignItems: 'center' }}>
          {selectedLinkedDocumentIds.length > 0 ? (
            <div style={{ color: '#64748b', fontSize: '13px', display: 'flex', alignItems: 'center', gap: '8px' }}>
              <span>已选择 {selectedLinkedDocumentIds.length} 项</span>
              <Button 
                type="link" 
                size="small" 
                danger 
                onClick={() => onSelectLinkedDocuments?.([])}
                style={{ padding: 0 }}
              >
                清空
              </Button>
            </div>
          ) : (
            <div />
          )}
          <Button
            className="modal-action-btn primary"
            onClick={() => {
              setIsLinkedModalVisible(false)
              setSearchKeyword('')
              setSelectedFolderId(null)
            }}
          >
            完成
          </Button>
        </div>
      </Modal>

      {/* 写作模板选择弹窗 */}
      <TemplateLibraryModal
        open={isWritingStyleModalVisible}
        onClose={() => setIsWritingStyleModalVisible(false)}
        selectedStyleId={selectedWritingStyleId}
        onSelectStyle={handleSelectTemplateStyle}
        onTemplatesSynced={handleTemplatesSynced}
        currentModelName={selectedModelTitle}
        category={templateCategory}
      />

      {/* 模型选择弹窗 */}
      <Modal
        open={isModelModalVisible}
        onCancel={() => {
          setIsModelModalVisible(false)
          setShowAdvancedSettings(false)
        }}
        footer={null}
        width={600}
        centered
        closable={false}
        title={null}
        className="model-selection-modal"
        styles={{
          content: { padding: 0, borderRadius: 16, overflow: 'hidden' },
          body: { padding: 0 }
        }}
      >
        {/* 标题区 */}
        <div className="modal-header">
          <div className="modal-title-group">
            <div className="modal-title">选择模型</div>
            <div className="modal-subtitle">选择适合你创作需求的 AI 模型</div>
          </div>
          <div 
            className="modal-close-btn"
            onClick={() => {
              setIsModelModalVisible(false)
              setShowAdvancedSettings(false)
            }}
          >
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
              <path d="M18 6L6 18M6 6l12 12" />
            </svg>
          </div>
        </div>

        {/* 模型列表 */}
        <div className="modal-body">
          <div className="model-list">
            {availableModels.map((model) => {
              const isSelected = String(model.id) === selectedModel
              const multiplier = model.costMultiplier || 1

              return (
                <div
                  key={model.id}
                  onClick={() => onModelChange?.(String(model.id))}
                  className={`model-item-card ${isSelected ? 'selected' : ''}`}
                >
                  <div className="model-card-content">
                    <div className="model-info-header">
                      <span className="model-name">{model.displayName}</span>
                      <span className={`model-tag ${multiplier >= 3 ? 'high-cost' : multiplier >= 2 ? 'medium-cost' : 'low-cost'}`}>
                        {multiplier}x 消耗
                      </span>
                    </div>
                    <div className="model-desc">
                      {model.description || '快速响应，适合日常创作任务'}
                    </div>
                  </div>
                  <div className="model-status-icon">
                    {isSelected && <CheckOutlined />}
                  </div>
                </div>
              )
            })}
          </div>

          {/* 高级设置展开区 */}
          {showAdvancedSettings && (
            <div className="advanced-settings-panel">
              <div className="setting-row">
                <div className="setting-label">
                  <span className="setting-name">温度 (Temperature)</span>
                  <span className="setting-desc">控制生成内容的随机性与创造力</span>
                </div>
                <div className="setting-value">
                  {localTemperature.toFixed(1)}
                </div>
              </div>
              <Slider
                min={0}
                max={2}
                step={0.1}
                value={localTemperature}
                onChange={(val) => {
                  setLocalTemperature(val)
                  onTemperatureChange?.(val)
                }}
                className="custom-slider"
              />
              <div className="slider-labels">
                <span>精确严谨</span>
                <span>平衡</span>
                <span>创意发散</span>
              </div>
            </div>
          )}
        </div>

        {/* 底部操作栏 */}
        <div className="modal-footer">
          <Button
            type="text"
            icon={<SettingOutlined />}
            onClick={() => setShowAdvancedSettings(!showAdvancedSettings)}
            className={`advanced-btn ${showAdvancedSettings ? 'active' : ''}`}
          >
            高级设置
          </Button>
          <Button
            className="modal-action-btn primary"
            onClick={() => {
              setIsModelModalVisible(false)
              setShowAdvancedSettings(false)
            }}
          >
            确认
          </Button>
        </div>
      </Modal>
    </div>
  )
}

export default ToolPanel
