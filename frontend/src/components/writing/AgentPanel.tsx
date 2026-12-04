import React, { useEffect, useMemo, useRef, useState } from 'react'
import { Button, Input, Modal, Spin, Tag, message } from 'antd'
import {
  CheckOutlined,
  CheckCircleOutlined,
  DownOutlined,
  FileTextOutlined,
  EditOutlined,
  FolderAddOutlined,
  HistoryOutlined,
  LinkOutlined,
  LoadingOutlined,
  NodeIndexOutlined,
  BookOutlined,
  BulbOutlined,
  PlusOutlined,
  SearchOutlined,
  SendOutlined,
  StopOutlined,
  ThunderboltFilled,
  ToolOutlined,
  UpOutlined,
  WarningOutlined,
} from '@ant-design/icons'
import type { AgentRun, AgentRunArtifact, AgentRunEvent } from '@/services/agentRunService'
import type { AgentSkill } from '@/services/agentSkillService'
import creditService, { type AIModel } from '@/services/creditService'
import type { NovelDocument } from '@/services/documentService'
import type { NovelFolder } from '@/services/folderService'
import MarkdownRenderer from '@/components/MarkdownRenderer'
import './ToolPanel.css'
import './AgentPanel.css'

const { TextArea } = Input

export interface AgentActionRequest {
  key: string
  label: string
  stepKey?: string
  description?: string
}

type TranscriptItem =
  | {
      id: string
      type: 'user'
      text: string
      time?: string
      runStatus?: string
    }
  | {
      id: string
      type: 'assistant'
      title: string
      text: string
      tone?: 'default' | 'working' | 'success' | 'error'
      time?: string
      status?: string
    }
  | {
      id: string
      type: 'tool'
      title: string
      text?: string
      status?: string
      eventType?: string
      time?: string
    }
  | {
      id: string
      type: 'artifact'
      title: string
      text?: string
      artifactType: string
      documentId?: number | null
      time?: string
    }

interface AgentPanelProps {
  loading?: boolean
  activeRun: AgentRun | null
  runs?: AgentRun[]
  requestValue: string
  onRequestChange: (value: string) => void
  onSend: () => Promise<void>
  onCancelRun: () => Promise<void>
  onNewThread?: () => void
  modelLabel?: string
  onShowGraph?: () => void
  onShowInspiration?: () => void
  onShowHistory?: () => void
  onSwitchMode?: () => void
  onOpenSkills?: () => void
  selectedModel?: string
  onModelChange?: (model: string) => void
  skills?: AgentSkill[]
  selectedSkillIds?: number[]
  onSelectedSkillIdsChange?: (ids: number[]) => void
  folders?: NovelFolder[]
  documentsMap?: Record<number, NovelDocument[]>
  selectedLinkedDocumentIds?: number[]
  onSelectLinkedDocuments?: (ids: number[]) => void
  generation?: {
    visible: boolean
    generating: boolean
    targetChapterNumber?: number | null
    content: string
    phases: string[]
    collapsed: boolean
    onToggleCollapse: () => void
  }
}

const formatTime = (value?: string) => {
  if (!value) return ''
  return value.replace('T', ' ').slice(5, 16)
}

const formatStatusLabel = (status?: string) => {
  if (!status) return ''
  if (status === 'running') return '运行中'
  if (status === 'completed') return '已完成'
  if (status === 'failed') return '失败'
  if (status === 'cancelled') return '已停止'
  if (status === 'queued') return '等待中'
  return status
}

const mapEventToTranscript = (event: AgentRunEvent): TranscriptItem | null => {
  const normalizedStatus = (event.status || '').toLowerCase()

  if (event.eventType === 'assistant') {
    return {
      id: `event-${event.id}`,
      type: 'assistant',
      title: event.title,
      text: event.content || '',
      time: event.createdAt,
      status: event.status,
      tone:
        normalizedStatus === 'completed'
          ? 'success'
          : normalizedStatus === 'failed'
          ? 'error'
          : normalizedStatus === 'running'
          ? 'working'
          : 'default',
    }
  }

  if (event.eventType !== 'tool') {
    return null
  }

  return {
    id: `event-${event.id}`,
    type: 'tool',
    title: event.title,
    text: event.content,
    status: event.status,
    eventType: event.eventType,
    time: event.createdAt,
  }
}

const mapArtifactToTranscript = (artifact: AgentRunArtifact): TranscriptItem => ({
  id: `artifact-${artifact.id}`,
  type: 'artifact',
  title: artifact.title,
  text: artifact.summary,
  artifactType: artifact.artifactType,
  documentId: artifact.documentId,
  time: artifact.createdAt,
})

const starterPrompts = [
  {
    icon: <SearchOutlined />,
    title: '查找角色线索',
    prompt: '帮我查找主角和关键配角的情感线推进，按章节列出重要片段和变化。',
  },
  {
    icon: <FileTextOutlined />,
    title: '整理章节问题',
    prompt: '通读当前关联内容，找出剧情逻辑、节奏和人物动机上的问题，并给出修改建议。',
  },
  {
    icon: <FolderAddOutlined />,
    title: '建立资料目录',
    prompt: '在工作区创建适合这本小说的资料文件夹，并整理角色、设定、伏笔和待办文档结构。',
  },
  {
    icon: <EditOutlined />,
    title: '细化下一步',
    prompt: '根据当前章节和大纲，规划下一批章节的冲突、情绪转折和伏笔回收。',
  },
]

const AgentPanel: React.FC<AgentPanelProps> = ({
  loading = false,
  activeRun,
  runs = [],
  requestValue,
  onRequestChange,
  onSend,
  onCancelRun,
  onNewThread,
  modelLabel,
  onShowGraph,
  onShowInspiration,
  onShowHistory,
  onSwitchMode,
  onOpenSkills,
  selectedModel,
  onModelChange,
  skills = [],
  selectedSkillIds = [],
  onSelectedSkillIdsChange,
  folders = [],
  documentsMap = {},
  selectedLinkedDocumentIds = [],
  onSelectLinkedDocuments,
  generation,
}) => {
  const transcriptRef = useRef<HTMLDivElement | null>(null)
  const composerRef = useRef<{ focus: () => void } | null>(null)
  const [isModelModalVisible, setIsModelModalVisible] = useState(false)
  const [isLinkedModalVisible, setIsLinkedModalVisible] = useState(false)
  const [isSkillsModalVisible, setIsSkillsModalVisible] = useState(false)
  const [linkedSearchKeyword, setLinkedSearchKeyword] = useState('')
  const [linkedFolderId, setLinkedFolderId] = useState<number | null>(null)
  const [availableModels, setAvailableModels] = useState<AIModel[]>([])
  const [loadingModels, setLoadingModels] = useState(false)

  const transcriptItems = useMemo<TranscriptItem[]>(() => {
    const sourceRuns = [...runs]
    if (activeRun && !sourceRuns.some((run) => run.id === activeRun.id)) {
      sourceRuns.push(activeRun)
    }

    const sortedRuns = sourceRuns
      .filter((run) => run.mode === 'agent')
      .sort((a, b) => (a.createdAt || '').localeCompare(b.createdAt || ''))

    if (sortedRuns.length === 0) {
      return []
    }

    const items: Array<TranscriptItem & { sortKey: string }> = []

    sortedRuns.forEach((run) => {
      const runSortPrefix = run.createdAt || ''
      items.push({
        id: `run-user-${run.id}`,
        type: 'user',
        text: run.userRequest || run.title,
        time: run.createdAt,
        runStatus: run.status,
        sortKey: `${runSortPrefix}-00000000-user`,
      })

      const eventItems = (run.events || []).flatMap((event) => {
        const item = mapEventToTranscript(event)
        if (!item) {
          return []
        }
        return [{
          ...item,
          sortKey: `${event.createdAt || runSortPrefix}-${String(event.id).padStart(8, '0')}`,
        }]
      })

      const artifactItems = (run.artifacts || []).map((artifact) => ({
        ...mapArtifactToTranscript(artifact),
        sortKey: `${artifact.createdAt || runSortPrefix}-${String(artifact.id).padStart(8, '0')}`,
      }))

      items.push(...eventItems, ...artifactItems)

      if (run.status !== 'running' && run.resultSummary) {
        items.push({
          id: `run-result-${run.id}`,
          type: 'assistant',
          title: 'Agent',
          text: run.resultSummary,
          tone: run.status === 'completed' ? 'success' : run.status === 'failed' ? 'error' : 'default',
          time: run.completedAt || run.updatedAt,
          status: run.status,
          sortKey: `${run.completedAt || run.updatedAt || run.createdAt || ''}-${String(run.id).padStart(8, '0')}-result`,
        })
      }
    })

    return items
      .sort((a, b) => a.sortKey.localeCompare(b.sortKey))
      .map(({ sortKey: _sortKey, ...item }) => item)
  }, [activeRun, runs])

  const conversationItems = transcriptItems

  useEffect(() => {
    const node = transcriptRef.current
    if (!node) return
    node.scrollTop = node.scrollHeight
  }, [transcriptItems.length, loading, generation?.content?.length, generation?.visible])

  useEffect(() => {
    let cancelled = false

    const loadModels = async () => {
      setLoadingModels(true)
      try {
        const models = await creditService.getAvailableModels()
        if (!cancelled) {
          setAvailableModels(models)
        }
      } catch (error) {
        if (!cancelled) {
          console.warn('加载 Agent 模型列表失败', error)
        }
      } finally {
        if (!cancelled) {
          setLoadingModels(false)
        }
      }
    }

    loadModels()

    return () => {
      cancelled = true
    }
  }, [])

  const handleComposerKeyDown = (event: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key === 'Enter' && !event.shiftKey) {
      event.preventDefault()
      void onSend()
    }
  }

  const handleNewThreadClick = () => {
    onNewThread?.()
    window.setTimeout(() => composerRef.current?.focus(), 0)
  }

  const handleStarterClick = (prompt: string) => {
    onRequestChange(prompt)
    window.setTimeout(() => composerRef.current?.focus(), 0)
  }

  const isRunning = activeRun?.status === 'running'
  const hasTranscript = conversationItems.length > 0
  const hasAgentGeneration = Boolean(generation?.visible)
  const showHero = !hasTranscript && !isRunning && !loading && !hasAgentGeneration
  const activeRunHasAssistantResponse =
    Boolean(activeRun?.resultSummary) ||
    Boolean(activeRun?.events?.some((event) => event.eventType === 'assistant'))
  const activeRunHasTool = Boolean(activeRun?.events?.some((event) => event.eventType === 'tool'))
  const isWaitingForFirstResponse = isRunning && !activeRunHasAssistantResponse && !activeRunHasTool
  const selectedModelName =
    availableModels.find((model) => String(model.id) === selectedModel)?.displayName ||
    modelLabel ||
    '专业模型'
  const hasRequest = requestValue.trim().length > 0
  const availableFolders = folders.filter((folder) => folder.id !== -999)
  const allDocuments = Object.values(documentsMap).flat()
  const currentLinkedDocuments =
    linkedFolderId === null ? allDocuments : documentsMap[linkedFolderId] || []
  const filteredLinkedDocuments = currentLinkedDocuments.filter((document) => {
    const keyword = linkedSearchKeyword.trim().toLowerCase()
    if (!keyword) {
      return true
    }

    return (
      (document.title || '').toLowerCase().includes(keyword) ||
      (document.content || '').toLowerCase().includes(keyword)
    )
  })
  const selectedLinkedDocuments = allDocuments.filter((document) =>
    selectedLinkedDocumentIds.includes(document.id || 0)
  )

  const toggleLinkedDocument = (documentId: number) => {
    const next = new Set(selectedLinkedDocumentIds)
    if (next.has(documentId)) {
      next.delete(documentId)
    } else {
      next.add(documentId)
    }
    onSelectLinkedDocuments?.(Array.from(next))
  }

  const toggleSkill = (skillId: number) => {
    const next = new Set(selectedSkillIds)
    if (next.has(skillId)) {
      next.delete(skillId)
    } else {
      next.add(skillId)
    }
    onSelectedSkillIdsChange?.(Array.from(next))
  }

  return (
    <div className="agent-chat-panel">
      <div className="agent-page-shell">
        <div className="tool-panel-toolbar">
          <div className="tp-mode-switch">
            <button
              type="button"
              className="tp-mode-btn"
              onClick={onSwitchMode}
            >
              生成
            </button>
            <button type="button" className="tp-mode-btn active">
              Agent
            </button>
          </div>
          {onShowInspiration && <button className="tp-tool-btn" onClick={onShowInspiration} title="灵感池">
            <BulbOutlined className="tp-tool-icon" />
            <span>灵感</span>
          </button>}
          <button className="tp-tool-btn" onClick={onShowGraph} title="叙事账本">
            <BookOutlined className="tp-tool-icon" />
            <span>账本</span>
          </button>
          <button className="tp-tool-btn" onClick={onShowHistory} title="历史版本">
            <HistoryOutlined className="tp-tool-icon" />
            <span>历史</span>
          </button>
          <button
            type="button"
            className="tp-tool-btn agent-new-thread-btn"
            onClick={handleNewThreadClick}
            title="新建对话"
          >
            <PlusOutlined className="tp-tool-icon" />
            <span>新对话</span>
          </button>
          <div className="tp-outline-mode">
            <span className="tp-outline-mode-label">大纲</span>
            <div className="tp-outline-mode-segment" role="group" aria-label="大纲上下文模式">
              <button type="button" className="tp-outline-mode-option">
                精简
              </button>
              <button type="button" className="tp-outline-mode-option active">
                完整
              </button>
            </div>
          </div>
        </div>

        <div className="agent-page-body">
          {showHero ? (
            <div className="agent-empty-stage">
              <div className="agent-starter">
                <div className="agent-starter-kicker">
                  <ThunderboltFilled />
                  <span>Agent 工作区</span>
                </div>
                <h3 className="agent-starter-title">要处理哪部分小说？</h3>
                <div className="agent-starter-grid">
                  {starterPrompts.map((item) => (
                    <button
                      key={item.title}
                      type="button"
                      className="agent-starter-action"
                      onClick={() => handleStarterClick(item.prompt)}
                    >
                      <span className="agent-starter-action-icon">{item.icon}</span>
                      <span>{item.title}</span>
                    </button>
                  ))}
                </div>
              </div>
            </div>
          ) : (
            <div className="agent-chat-transcript" ref={transcriptRef}>
              <div className="agent-chat-transcript-inner">
                {isWaitingForFirstResponse ? (
                  <div className="agent-thinking-line">
                    <span className="agent-thinking-orbit" aria-hidden="true">
                      <span />
                      <span />
                      <span />
                    </span>
                    <span className="agent-thinking-copy">正在判断是否需要读取上下文</span>
                  </div>
                ) : null}

                <div className="agent-chat-list">
                  {conversationItems.map((item) => {
                    if (item.type === 'user') {
                      return (
                        <div key={item.id} className="agent-message agent-message-user">
                          <div className="agent-bubble agent-bubble-user">{item.text}</div>
                        </div>
                      )
                    }

                    if (item.type === 'assistant') {
                      return (
                        <div key={item.id} className="agent-message agent-message-assistant">
                          <div className={`agent-answer-block is-${item.tone || 'default'}`}>
                            {item.text ? <MarkdownRenderer content={item.text} /> : null}
                          </div>
                        </div>
                      )
                    }

                    if (item.type === 'tool') {
                      const isCompleted = item.status === 'completed'
                      const isFailed = item.status === 'failed'
                      const isActive = item.status === 'running'
                      const icon = isCompleted ? (
                        <CheckCircleOutlined />
                      ) : isFailed ? (
                        <WarningOutlined />
                      ) : isActive ? (
                        <LoadingOutlined />
                      ) : (
                        <ToolOutlined />
                      )

                      return (
                        <div
                          key={item.id}
                          className={`agent-tool-step agent-tool-step-inline ${isCompleted ? 'completed' : ''} ${isFailed ? 'failed' : ''} ${isActive ? 'active' : ''}`}
                        >
                          <div className="agent-tool-step-index">›</div>
                          <div className="agent-tool-step-body">
                            <div className="agent-tool-step-title">
                              <span className="agent-tool-step-icon">{icon}</span>
                              <span>{item.title}</span>
                            </div>
                            {item.text ? <div className="agent-tool-step-desc">{item.text}</div> : null}
                          </div>
                          {item.status ? (
                            <span className="agent-tool-step-status">{formatStatusLabel(item.status)}</span>
                          ) : null}
                        </div>
                      )
                    }

                    return (
                      <div key={item.id} className="agent-inline-card agent-inline-artifact">
                        <div className="agent-inline-card-head">
                          <div className="agent-inline-card-title">
                            <span className="agent-inline-card-icon">
                              <FileTextOutlined />
                            </span>
                            <span>{item.title}</span>
                          </div>
                          <div className="agent-inline-card-tags">
                            <Tag color="purple">{item.artifactType}</Tag>
                            {item.documentId ? <Tag color="blue">文档 #{item.documentId}</Tag> : null}
                          </div>
                        </div>
                        {item.text ? <div className="agent-inline-card-text">{item.text}</div> : null}
                        {item.time ? <div className="agent-inline-card-time">{formatTime(item.time)}</div> : null}
                      </div>
                    )
                  })}

                  {generation?.visible ? (
                    <div className={`agent-generation-result ${generation.collapsed ? 'collapsed' : ''}`}>
                      <button
                        type="button"
                        className="agent-generation-head"
                        onClick={generation.onToggleCollapse}
                      >
                        <span className="agent-generation-head-main">
                          <span className="agent-generation-dot" />
                          <span>
                            {generation.targetChapterNumber
                              ? `专业生成 · 第 ${generation.targetChapterNumber} 章`
                              : '专业章节生成'}
                          </span>
                        </span>
                        <span className="agent-generation-head-meta">
                          {generation.generating ? '生成中' : generation.content.trim() ? '已完成' : '准备中'}
                          {generation.collapsed ? <DownOutlined /> : <UpOutlined />}
                        </span>
                      </button>

                      {!generation.collapsed ? (
                        <div className="agent-generation-body">
                          {generation.phases.length > 0 ? (
                            <div className="agent-generation-phases">
                              {generation.phases.slice(-4).map((phase, index) => (
                                <div key={`${phase}-${index}`} className="agent-generation-phase">
                                  {phase}
                                </div>
                              ))}
                            </div>
                          ) : null}

                          {generation.content.trim() ? (
                            <div className="agent-generation-content">{generation.content}</div>
                          ) : (
                            <div className="agent-generation-empty">
                              {generation.generating ? '正在调用专业章节生成链路...' : '等待生成正文'}
                            </div>
                          )}
                        </div>
                      ) : null}
                    </div>
                  ) : null}

                  {loading ? (
                    <div className="agent-loading-row">
                      <LoadingOutlined />
                      <span>Agent 正在编排执行链路...</span>
                    </div>
                  ) : null}
                </div>
              </div>
            </div>
          )}
        </div>

        <div className="ai-input-section premium-ui-redesign agent-input-section">
          <div className="premium-top-bar">
            <button
              type="button"
              className={`premium-tool-chip ${selectedLinkedDocumentIds.length > 0 ? 'active' : ''}`}
              onClick={() => setIsLinkedModalVisible(true)}
            >
              <div className="chip-icon blue">
                <LinkOutlined />
              </div>
              <span className="chip-label">上下文</span>
              {selectedLinkedDocumentIds.length > 0 && (
                <span className="chip-badge">{selectedLinkedDocumentIds.length}</span>
              )}
            </button>

            {activeRun?.status ? (
              <div className="agent-run-status">
                {formatStatusLabel(activeRun.status)}
              </div>
            ) : null}
          </div>

          <div className="premium-input-wrapper">
              <TextArea
                ref={composerRef as any}
                className="premium-textarea"
                value={requestValue}
                onChange={(event) => onRequestChange(event.target.value)}
                onKeyDown={handleComposerKeyDown}
                autoSize={{ minRows: 2, maxRows: 4 }}
                placeholder="向 Agent 描述你要做的事..."
              />
            </div>

          <div className="premium-bottom-bar">
            <div className="bottom-left-group">
              <button
                type="button"
                className="premium-capsule-btn template-selector"
                onClick={() => setIsSkillsModalVisible(true)}
                title={selectedSkillIds.length > 0 ? `已选 ${selectedSkillIds.length} 个 skills` : 'skills'}
              >
                <span className="capsule-text">
                  {selectedSkillIds.length > 0 ? `skills (${selectedSkillIds.length})` : 'skills'}
                </span>
              </button>

              <button
                type="button"
                className="premium-capsule-btn model-selector"
                onClick={() => setIsModelModalVisible(true)}
                disabled={loadingModels}
                title={selectedModelName}
              >
                <span className="capsule-text">{selectedModelName}</span>
              </button>
            </div>

            <div className="bottom-right-group">
              {isRunning ? (
                <Button danger className="agent-inline-stop-btn" onClick={() => void onCancelRun()}>
                  <StopOutlined />
                  <span>停止</span>
                </Button>
              ) : null}

              <Button
                type="primary"
                onClick={() => void onSend()}
                loading={loading}
                disabled={!hasRequest}
                className="premium-send-btn"
              >
                {!loading && <SendOutlined />}
                <span>{loading ? '发送中...' : '发送'}</span>
              </Button>
            </div>
          </div>
        </div>
      </div>

      <Modal
        open={isSkillsModalVisible}
        onCancel={() => setIsSkillsModalVisible(false)}
        footer={null}
        width={620}
        centered
        title={null}
        className="agent-skills-modal"
        styles={{
          content: { padding: 0, borderRadius: 16, overflow: 'hidden' },
          body: { padding: 0 },
        }}
      >
        <div className="agent-model-modal-header">
          <div>
            <div className="agent-model-modal-title">选择 Skills</div>
            <div className="agent-model-modal-subtitle">选择本次 Agent 任务要优先调用的技能。</div>
          </div>
          <button
            type="button"
            className="agent-model-modal-close"
            onClick={() => setIsSkillsModalVisible(false)}
            aria-label="关闭"
          >
            ×
          </button>
        </div>

        <div className="agent-skills-modal-body">
          {skills.length > 0 ? (
            <div className="agent-skills-list">
              {skills.map((skill) => {
                const isSelected = selectedSkillIds.includes(skill.id)

                return (
                  <button
                    key={skill.id}
                    type="button"
                    className={`agent-skill-option ${isSelected ? 'selected' : ''}`}
                    onClick={() => toggleSkill(skill.id)}
                  >
                    <div className="agent-skill-main">
                      <div className="agent-skill-title-row">
                        <span className="agent-skill-name">{skill.name}</span>
                        <span className="agent-skill-category">{skill.category || '通用'}</span>
                      </div>
                      <div className="agent-skill-desc">{skill.description || '暂无描述'}</div>
                    </div>
                    <div className="agent-skill-check">{isSelected ? <CheckOutlined /> : null}</div>
                  </button>
                )
              })}
            </div>
          ) : (
            <div className="agent-model-empty">暂无可用 skills</div>
          )}

          <div className="agent-skills-footer">
            {onOpenSkills ? (
              <button type="button" className="agent-skills-manage" onClick={onOpenSkills}>
                管理 skills
              </button>
            ) : <span />}
            <button
              type="button"
              className="agent-skills-done"
              onClick={() => setIsSkillsModalVisible(false)}
            >
              完成
            </button>
          </div>
        </div>
      </Modal>

      <Modal
        open={isModelModalVisible}
        onCancel={() => setIsModelModalVisible(false)}
        footer={null}
        width={560}
        centered
        title={null}
        className="agent-model-modal"
        styles={{
          content: { padding: 0, borderRadius: 16, overflow: 'hidden' },
          body: { padding: 0 },
        }}
      >
        <div className="agent-model-modal-header">
          <div>
            <div className="agent-model-modal-title">选择专业模型</div>
            <div className="agent-model-modal-subtitle">此处只影响 Agent 任务发送，不会触发正文生成。</div>
          </div>
          <button
            type="button"
            className="agent-model-modal-close"
            onClick={() => setIsModelModalVisible(false)}
            aria-label="关闭"
          >
            ×
          </button>
        </div>

        <div className="agent-model-modal-body">
          {loadingModels ? (
            <div className="agent-model-loading">
              <Spin />
              <span>正在加载模型...</span>
            </div>
          ) : availableModels.length > 0 ? (
            <div className="agent-model-list">
              {availableModels.map((model) => {
                const isSelected = String(model.id) === selectedModel

                return (
                  <button
                    key={model.id}
                    type="button"
                    className={`agent-model-option ${isSelected ? 'selected' : ''}`}
                    onClick={() => {
                      onModelChange?.(String(model.id))
                      message.success(`已选择：${model.displayName}`)
                      setIsModelModalVisible(false)
                    }}
                  >
                    <div className="agent-model-option-main">
                      <div className="agent-model-option-title">{model.displayName}</div>
                      <div className="agent-model-option-desc">
                        {model.description || '适合日常 Agent 创作任务'}
                      </div>
                    </div>
                    <div className="agent-model-option-meta">
                      <span>{model.costMultiplier || 1}x</span>
                      {isSelected ? <CheckOutlined /> : null}
                    </div>
                  </button>
                )
              })}
            </div>
          ) : (
            <div className="agent-model-empty">暂无可用模型</div>
          )}
        </div>
      </Modal>

      <Modal
        open={isLinkedModalVisible}
        onCancel={() => setIsLinkedModalVisible(false)}
        footer={null}
        width={860}
        centered
        title={null}
        className="agent-linked-modal"
        styles={{
          content: { padding: 0, borderRadius: 16, overflow: 'hidden' },
          body: { padding: 0 },
        }}
      >
        <div className="agent-linked-modal-header">
          <div>
            <div className="agent-linked-modal-title">关联内容</div>
            <div className="agent-linked-modal-subtitle">选择要给 Agent 参考的文档，选择结果会复用到本页生成链路。</div>
          </div>
          <button
            type="button"
            className="agent-model-modal-close"
            onClick={() => setIsLinkedModalVisible(false)}
            aria-label="关闭"
          >
            ×
          </button>
        </div>

        <div className="agent-linked-modal-body">
          <aside className="agent-linked-sidebar">
            <button
              type="button"
              className={`agent-linked-folder ${linkedFolderId === null ? 'active' : ''}`}
              onClick={() => setLinkedFolderId(null)}
            >
              <span>全部文档</span>
              <span>{allDocuments.length}</span>
            </button>
            {availableFolders.map((folder) => (
              <button
                key={folder.id}
                type="button"
                className={`agent-linked-folder ${linkedFolderId === folder.id ? 'active' : ''}`}
                onClick={() => setLinkedFolderId(folder.id)}
              >
                <span>{folder.folderName}</span>
                <span>{documentsMap[folder.id]?.length || 0}</span>
              </button>
            ))}
          </aside>

          <main className="agent-linked-main">
            <div className="agent-linked-search-row">
              <Input
                value={linkedSearchKeyword}
                onChange={(event) => setLinkedSearchKeyword(event.target.value)}
                placeholder="搜索文档标题或内容..."
                allowClear
              />
              {selectedLinkedDocumentIds.length > 0 ? (
                <button
                  type="button"
                  className="agent-linked-clear"
                  onClick={() => onSelectLinkedDocuments?.([])}
                >
                  清空
                </button>
              ) : null}
            </div>

            {selectedLinkedDocuments.length > 0 ? (
              <div className="agent-linked-selected">
                <span>已选 {selectedLinkedDocuments.length} 项</span>
                <div className="agent-linked-selected-tags">
                  {selectedLinkedDocuments.map((document) => (
                    <button
                      key={document.id}
                      type="button"
                      className="agent-linked-tag"
                      onClick={() => toggleLinkedDocument(document.id || 0)}
                    >
                      {document.title || '未命名文档'} ×
                    </button>
                  ))}
                </div>
              </div>
            ) : null}

            <div className="agent-linked-grid">
              {filteredLinkedDocuments.length > 0 ? (
                filteredLinkedDocuments.map((document) => {
                  const documentId = document.id || 0
                  const isSelected = selectedLinkedDocumentIds.includes(documentId)

                  return (
                    <button
                      key={documentId}
                      type="button"
                      className={`agent-linked-card ${isSelected ? 'selected' : ''}`}
                      onClick={() => toggleLinkedDocument(documentId)}
                    >
                      <span className="agent-linked-card-icon">
                        <FileTextOutlined />
                      </span>
                      <span className="agent-linked-card-title">{document.title || '未命名文档'}</span>
                      <span className="agent-linked-card-check">{isSelected ? <CheckOutlined /> : null}</span>
                    </button>
                  )
                })
              ) : (
                <div className="agent-linked-empty">暂无可关联文档</div>
              )}
            </div>

            <div className="agent-linked-footer">
              <button
                type="button"
                className="agent-linked-done"
                onClick={() => setIsLinkedModalVisible(false)}
              >
                完成
              </button>
            </div>
          </main>
        </div>
      </Modal>
    </div>
  )
}

export default AgentPanel
