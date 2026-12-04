import { useEditorContentHistory } from '@/features/writing-editor/useEditorContentHistory'
import PolishModal from '@/components/writing/editor/PolishModal'
import SmartEditModal from '@/components/writing/editor/SmartEditModal'
import ChapterNameModal from '@/components/writing/editor/ChapterNameModal'
import ProofreadModal, { type ProofreadError } from '@/components/writing/editor/ProofreadModal'
import SuggestionModal from '@/components/writing/editor/SuggestionModal'
import React, { useEffect, useState, useRef, useCallback } from 'react'
import { message, Modal, Input, Button, Spin } from 'antd'
import { SearchOutlined, FormOutlined, BarChartOutlined, BulbOutlined, FileTextOutlined, SafetyCertificateOutlined, DeleteOutlined, FontSizeOutlined, AppstoreOutlined, UndoOutlined, RedoOutlined } from '@ant-design/icons'
import type { NovelDocument } from '@/services/documentService'
import rewriteService from '@/services/rewriteService'
import aiService from '@/services/aiService'
import smartSuggestionService, { type SmartSuggestion } from '@/services/smartSuggestionService'
import api from '@/services/api'
import { checkAIConfig, AI_CONFIG_ERROR_MESSAGE } from '@/utils/aiRequest'
import { formatErrorMessage } from '@/utils/errorHandler'
import './EditorPanel.css'

export interface EditorPanelProps {
  storyNovelId?: number
  storyPromptTemplateId?: string | number
  storyReferenceIds?: number[]
  storyDocumentIds?: number[]
  document?: NovelDocument | null
  loading?: boolean
  onChangeContent: (content: string) => void
  onSave?: (document: NovelDocument) => Promise<void>
  onTitleChange?: (title: string) => void
  onShowNovelOutline?: () => void
  onShowVolumeOutline?: () => void
  onShowVolumePlanning?: () => void
  onShowSummary?: () => void
  onShowHistory?: () => void
  onReviewManuscript?: () => void
  onRemoveAITrace?: () => void
  onContinueFromPosition?: (request: {
    position: number
    prefix: string
    suffix: string
  }) => void
  lastSaveTime?: string
  isSaving?: boolean
  saveError?: string
  onRetrySave?: () => void
  chapterNumber?: number | null
}

const EditorPanel: React.FC<EditorPanelProps> = ({
  document,
  loading = false,
  onChangeContent,
  onSave: _onSave,
  onShowNovelOutline,
  onShowHistory,
  onShowVolumeOutline,
  onShowVolumePlanning,
  onShowSummary,
  onReviewManuscript,
  onRemoveAITrace,
  onContinueFromPosition,
  onTitleChange,
  lastSaveTime,
  isSaving = false,
  saveError = '',
  onRetrySave,
  chapterNumber,
  storyNovelId,
  storyPromptTemplateId,
  storyReferenceIds,
  storyDocumentIds,
}) => {
  const [content, setContent] = useState('')
  const [editingTitle, setEditingTitle] = useState(false)
  const [titleValue, setTitleValue] = useState('')
  const titleInputRef = useRef<HTMLInputElement>(null)
  const titleMeasureRef = useRef<HTMLSpanElement>(null)
  const [titleInputWidth, setTitleInputWidth] = useState<number>(0)

  // 测量文字宽度
  const measureTitleWidth = useCallback((text: string) => {
    if (titleMeasureRef.current) {
      titleMeasureRef.current.textContent = text || ' '
      setTitleInputWidth(titleMeasureRef.current.offsetWidth + 2)
    }
  }, [])
  const textareaRef = useRef<HTMLTextAreaElement>(null)
  const documentIdentity = document ? `${document.documentType || 'document'}:${document.id}` : null
  const polishSourceRef = useRef<{ content: string; documentId: string | null; selection: {start: number; end: number; text: string} } | null>(null)
  const latestContentRef = useRef(content)
  latestContentRef.current = content
  const storyContext = storyNovelId && chapterNumber ? { novelId: storyNovelId, chapterNumber, promptTemplateId: storyPromptTemplateId, referenceFileIds: storyReferenceIds, linkedDocumentIds: storyDocumentIds } : {}
  const overlayRef = useRef<HTMLDivElement>(null)
  const searchButtonRef = useRef<HTMLButtonElement>(null)
  const [selectionInfo, setSelectionInfo] = useState<{ start: number; end: number; text: string } | null>(null)
  const [showPolishButton, setShowPolishButton] = useState(false)
  const isProgrammaticSelection = useRef(false) // 标记是否为程序自动选择
  const [polishModalVisible, setPolishModalVisible] = useState(false)
  const [polishInstructions, setPolishInstructions] = useState('')
  const [polishResult, setPolishResult] = useState<string | null>(null)
  const [isPolishing, setIsPolishing] = useState(false)

  // 章节取名相关状态
  const [nameModalVisible, setNameModalVisible] = useState(false)
  const [isGeneratingName, setIsGeneratingName] = useState(false)
  const [generatedNames, setGeneratedNames] = useState<string[]>([])

  // 搜索替换相关状态
  const [searchReplaceVisible, setSearchReplaceVisible] = useState(false)
  const [searchText, setSearchText] = useState('')
  const [replaceText, setReplaceText] = useState('')
  const [currentMatchIndex, setCurrentMatchIndex] = useState(0)
  const [matches, setMatches] = useState<Array<{ start: number; end: number }>>([])
  const [caseSensitive, setCaseSensitive] = useState(false)
  const [searchPanelPosition, setSearchPanelPosition] = useState({ top: 0, left: 0 })
  const [contextMenu, setContextMenu] = useState<{
    top: number
    left: number
    position: number
    prefix: string
    suffix: string
  } | null>(null)
  const contextMenuRef = useRef<HTMLDivElement>(null)
  const {
    canUndo,
    canRedo,
    beginContentHistoryTransaction,
    endContentHistoryTransaction,
    commitEditorContent,
    handleUndo,
    handleRedo,
    syncDocumentHistory
  } = useEditorContentHistory({ textareaRef, setContent, onChangeContent, setSelectionInfo, setShowPolishButton })

  // AI纠错相关状态
  const [proofreadModalVisible, setProofreadModalVisible] = useState(false)
  const [isProofreading, setIsProofreading] = useState(false)
  const [proofreadErrors, setProofreadErrors] = useState<ProofreadError[]>([])

  const [smartEditModalVisible, setSmartEditModalVisible] = useState(false)
  const [smartEditInstructions, setSmartEditInstructions] = useState('')
  const [isSmartEditing, setIsSmartEditing] = useState(false)
  // 记录当前文档ID，供流式回调判断目标章节是否被切换
  const documentIdRef = useRef<string | null>(documentIdentity)
  documentIdRef.current = documentIdentity
  const smartEditAbortRef = useRef<AbortController | null>(null)
  const proofreadRequestRef = useRef(0)
  const suggestionRequestRef = useRef(0)

  // AI智能建议相关状态
  const [suggestionModalVisible, setSuggestionModalVisible] = useState(false)
  const [isAnalyzingSuggestions, setIsAnalyzingSuggestions] = useState(false)
  const [suggestions, setSuggestions] = useState<Array<SmartSuggestion & { applied?: boolean }>>([])


  useEffect(() => {
    const nextContent = document?.content || ''
    syncDocumentHistory(documentIdentity, nextContent)
    setContent(nextContent)
  }, [documentIdentity, document?.content])

  useEffect(() => {
    setEditingTitle(false)
    setSelectionInfo(null)
    setShowPolishButton(false)
    setPolishModalVisible(false)
    setPolishInstructions('')
    setPolishResult(null)
    setContextMenu(null)
    setProofreadErrors([])
    setSuggestions([])
    setProofreadModalVisible(false)
    setSuggestionModalVisible(false)
    setIsProofreading(false)
    setIsAnalyzingSuggestions(false)
    proofreadRequestRef.current++
    suggestionRequestRef.current++
    smartEditAbortRef.current?.abort()
    smartEditAbortRef.current = null
    setIsSmartEditing(false)
    setSmartEditModalVisible(false)
    return () => { smartEditAbortRef.current?.abort() }
  }, [documentIdentity])

  useEffect(() => { measureTitleWidth(document?.title || '') }, [document?.title])

  useEffect(() => {
    if (!contextMenu) return

    const closeContextMenu = (event: MouseEvent) => {
      if (!contextMenuRef.current?.contains(event.target as Node)) {
        setContextMenu(null)
      }
    }
    const closeOnKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setContextMenu(null)
      }
    }
    const closeOnScroll = () => setContextMenu(null)
    const closeOnResize = () => setContextMenu(null)

    window.document.addEventListener('mousedown', closeContextMenu)
    window.document.addEventListener('scroll', closeOnScroll, true)
    window.addEventListener('resize', closeOnResize)
    window.document.addEventListener('keydown', closeOnKeyDown)

    return () => {
      window.document.removeEventListener('mousedown', closeContextMenu)
      window.document.removeEventListener('scroll', closeOnScroll, true)
      window.removeEventListener('resize', closeOnResize)
      window.document.removeEventListener('keydown', closeOnKeyDown)
    }
  }, [contextMenu])

  const handleContentChange = (e: React.ChangeEvent<HTMLTextAreaElement>) => {
    const newContent = e.target.value
    commitEditorContent(newContent, 'typing')
    setSelectionInfo(null)
    setShowPolishButton(false)
  }

  const updateSelection = useCallback(() => {
    const textarea = textareaRef.current
    if (!textarea) return

    const start = textarea.selectionStart ?? 0
    const end = textarea.selectionEnd ?? 0

    if (start === end) {
      setSelectionInfo(null)
      setShowPolishButton(false)
      return
    }

    const rawSelection = textarea.value.substring(start, end)
    if (!rawSelection || !rawSelection.trim()) {
      setSelectionInfo(null)
      setShowPolishButton(false)
      return
    }

    setSelectionInfo({ start, end, text: rawSelection })
    setShowPolishButton(true)
  }, [])

  // 同步滚动 - 使用 transform
  useEffect(() => {
    const textarea = textareaRef.current
    const overlay = overlayRef.current
    if (!textarea || !overlay) return

    const handleScroll = () => {
      const scrollTop = textarea.scrollTop
      const scrollLeft = textarea.scrollLeft

      // 使用 transform 移动 overlay 内容
      const overlayContent = overlay.firstChild as HTMLElement
      if (overlayContent) {
        overlayContent.style.transform = `translate(-${scrollLeft}px, -${scrollTop}px)`
      }
    }

    // 初始同步
    handleScroll()

    textarea.addEventListener('scroll', handleScroll)
    return () => {
      textarea.removeEventListener('scroll', handleScroll)
    }
  }, [documentIdentity, loading, selectionInfo, showPolishButton])

  const handleMouseUp = () => {
    // 如果是程序自动选择（如搜索），不处理
    if (isProgrammaticSelection.current) {
      return
    }
    updateSelection()
  }

  const handleKeyUp = () => {
    // 如果是程序自动选择（如搜索），不处理
    if (isProgrammaticSelection.current) {
      return
    }
    updateSelection()
  }

  const handleSelect = () => {
    // 如果是程序自动选择（如搜索），不处理
    if (isProgrammaticSelection.current) {
      return
    }
    updateSelection()
  }

  const handleEditorContextMenu = (event: React.MouseEvent<HTMLTextAreaElement>) => {
    if (!onContinueFromPosition || loading) {
      return
    }

    event.preventDefault()
    const textarea = event.currentTarget
    const start = textarea.selectionStart ?? 0
    const end = textarea.selectionEnd ?? start
    const position = Math.max(start, end)
    const currentContent = textarea.value
    const menuWidth = 220
    const menuHeight = 92

    setContextMenu({
      top: Math.min(event.clientY, Math.max(8, window.innerHeight - menuHeight - 8)),
      left: Math.min(event.clientX, Math.max(8, window.innerWidth - menuWidth - 8)),
      position,
      prefix: currentContent.slice(0, position),
      suffix: currentContent.slice(position),
    })
  }

  const handlePolishSubmit = async () => {
    if (!selectionInfo) {
      message.warning('请重新选中需要润色的内容')
      return
    }

    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return
    }

    const source = { content, documentId: documentIdentity, selection: { ...selectionInfo } }
    polishSourceRef.current = source
    try {
      setIsPolishing(true)
      const response = await aiService.polishSelection({
        ...storyContext,
        fullContent: content,
        selection: selectionInfo.text,
        selectionStart: selectionInfo.start,
        selectionEnd: selectionInfo.end,
        instructions: polishInstructions.trim() || undefined,
        chapterTitle: document?.title,
      })
      if (polishSourceRef.current !== source || documentIdRef.current !== source.documentId) return
      if (!response || response.code !== 200) {
        throw new Error(response?.message || 'AI润色请求失败')
      }
      const polishedText = response.data?.polishedContent || response.polishedContent
      if (!polishedText || !polishedText.trim()) {
        throw new Error('AI未返回润色结果')
      }
      setPolishResult(polishedText.trim())
      message.success('润色完成，请确认修改效果')
    } catch (error: any) {
      if (polishSourceRef.current !== source || documentIdRef.current !== source.documentId) return
      console.error('AI润色失败:', error)
      message.error(formatErrorMessage(error, '润色失败，请稍后重试'))
    } finally {
      if (polishSourceRef.current === source) {
        setIsPolishing(false)
      }
    }
  }

  const handleSmartEdit = async () => {
    if (smartEditAbortRef.current) return
    if (!document || !content || !content.trim()) {
      message.warning('请先输入或加载需要修改的内容')
      return
    }

    const novelId = document.novelId
    if (!novelId) {
      message.error('缺少小说信息，无法进行智能修改')
      return
    }

    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return
    }

    const baseRule =
      '【编辑模式】请在尽量保持原文不变的前提下，只根据“修改要求”对相关片段做最小必要修改。' +
      '未被要求修改的句子一个字都不要改（包括标点和换行），不要增加或删减剧情和信息。'
    const userReq = smartEditInstructions.trim()
    const finalRequirements = userReq ? `${baseRule}\n修改要求：${userReq}` : baseRule

    setIsSmartEditing(true)
    const controller = new AbortController()
    smartEditAbortRef.current = controller
    const historyTransactionId = beginContentHistoryTransaction()

    // 记录流开始时的目标文档/章节，流式期间用户切换章节则丢弃写入，避免改写内容写错章节
    const targetDocumentId = documentIdentity
    const sourceContent = content

    try {
      let accumulated = ''

      await rewriteService.rewriteChapterStream(
        novelId,
        {
          content,
          requirements: finalRequirements,
          chapterNumber: chapterNumber ?? undefined,
          referenceFileIds: storyReferenceIds,
          linkedDocumentIds: storyDocumentIds,
          documentMode: !chapterNumber,
          promptTemplateId: storyPromptTemplateId,
        },
        (chunk) => {
          if (documentIdRef.current !== targetDocumentId) return
          accumulated += chunk
        },
        undefined,
        () => {
          if (smartEditAbortRef.current !== controller || controller.signal.aborted || documentIdRef.current !== targetDocumentId) {
            // 已切换到其他章节，丢弃本次改写结果
            return
          }
          setIsSmartEditing(false)
          setSmartEditModalVisible(false)
          if (accumulated.trim()) {
            Modal.confirm({
              title: '确认智能修改', width: 900,
              content: <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 16 }}><div><strong>原文</strong><pre style={{ whiteSpace: 'pre-wrap', maxHeight: 400, overflow: 'auto' }}>{sourceContent}</pre></div><div><strong>修改后</strong><pre style={{ whiteSpace: 'pre-wrap', maxHeight: 400, overflow: 'auto' }}>{accumulated}</pre></div></div>,
              okText: '应用修改', cancelText: '保留原文',
              onOk: () => {
                if (documentIdRef.current !== targetDocumentId || latestContentRef.current !== sourceContent) {
                  message.warning('原文已变化，请重新生成修改建议'); return Promise.reject(new Error('原文已变化'))
                }
                commitEditorContent(accumulated)
                message.success('已应用修改，保存后生效')
              },
            })
          } else {
            message.warning('AI未返回修改结果')
          }
        },
        controller.signal,
      )
    } catch (error: any) {
      console.error('AI智能修改失败:', error)
      if (!controller.signal.aborted && documentIdRef.current === targetDocumentId) {
        message.error(formatErrorMessage(error, '智能修改失败，请稍后重试'))
      }
      if (smartEditAbortRef.current === controller) setIsSmartEditing(false)
    } finally {
      if (smartEditAbortRef.current === controller) smartEditAbortRef.current = null
      endContentHistoryTransaction(historyTransactionId)
    }
  }

  const handleApplyPolish = () => {
    if (!selectionInfo || !polishResult) {
      message.warning('暂无可替换的润色结果')
      return
    }

    if (polishSourceRef.current?.content !== content || polishSourceRef.current?.documentId !== documentIdentity) {
      message.warning('正文在润色期间发生变化，请重新生成'); return
    }
    const textarea = textareaRef.current
    const savedScrollTop = textarea?.scrollTop || 0

    const { start, end } = polishSourceRef.current.selection
    const replaced = content.substring(0, start) + polishResult + content.substring(end)
    commitEditorContent(replaced)

    const newEnd = start + polishResult.length
    setSelectionInfo({ start, end: newEnd, text: polishResult })
    setShowPolishButton(false)
    setPolishModalVisible(false)
    setPolishResult(null)
    setPolishInstructions('')

    setTimeout(() => {
      if (textareaRef.current) {
        textareaRef.current.focus()
        textareaRef.current.setSelectionRange(start, newEnd)
        textareaRef.current.scrollTop = savedScrollTop
      }
    }, 0)

    message.success('已替换润色内容')
  }

  if (loading) {
    return (
      <div className="editor-panel" style={{ alignItems: 'center', justifyContent: 'center' }}>
        <Spin size="large" />
      </div>
    )
  }

  const openPolishModal = () => {
    if (!selectionInfo) {
      message.info('请先选中文本内容')
      return
    }
    setShowPolishButton(false)
    setPolishResult(null)
    setPolishModalVisible(true)
  }

  const closePolishModal = () => {
    setPolishModalVisible(false)
    setIsPolishing(false)
    setPolishResult(null)
  }

  // AI纠错相关函数
  const openProofreadModal = () => {
    if (!content.trim()) {
      message.warning('请先输入需要纠错的正文')
      return
    }
    setProofreadErrors([])
    setProofreadModalVisible(true)
  }

  const closeProofreadModal = () => {
    proofreadRequestRef.current++
    setProofreadModalVisible(false)
    setIsProofreading(false)
  }

  const handleProofread = async () => {
    const requestId = ++proofreadRequestRef.current
    const targetIdentity = documentIdentity
    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return
    }

    try {
      setIsProofreading(true)
      const response = await aiService.proofread({
        ...storyContext,
        content,
        characterNames: [],
      })
      if (requestId !== proofreadRequestRef.current || documentIdRef.current !== targetIdentity) return

      if (!response || response.code !== 200) {
        throw new Error(response?.message || 'AI纠错请求失败')
      }

      const errors = response.data?.errors || []
      setProofreadErrors(errors.map((err: any) => ({ ...err, applied: false })))

      if (errors.length === 0) {
        message.success('未发现错误，文本质量良好！')
      } else {
        message.success(`发现 ${errors.length} 个可能的错误`)
      }
    } catch (error: any) {
      if (requestId !== proofreadRequestRef.current || documentIdRef.current !== targetIdentity) return
      console.error('AI纠错失败:', error)
      message.error(formatErrorMessage(error, '纠错失败，请稍后重试'))
    } finally {
      if (requestId === proofreadRequestRef.current) setIsProofreading(false)
    }
  }

  const findErrorPosition = (
    fullContent: string,
    error: { position: number; original: string }
  ): number => {
    const { position, original } = error
    if (!original) return -1

    let actualPosition = position

    // 优先尝试使用AI返回的position直接匹配
    if (
      actualPosition < 0 ||
      actualPosition + original.length > fullContent.length ||
      fullContent.substring(actualPosition, actualPosition + original.length) !== original
    ) {
      const searchStart = Math.max(0, position - 50)
      actualPosition = fullContent.indexOf(original, searchStart)

      if (actualPosition === -1) {
        // 兜底：全局搜索
        actualPosition = fullContent.indexOf(original)
      }
    }

    return actualPosition
  }

  const handleApplySingleError = (index: number) => {
    const error = proofreadErrors[index]
    if (!error || error.applied) return

    const { position, original, corrected } = error

    const actualPosition = findErrorPosition(content, { position, original })

    if (actualPosition === -1) {
      message.warning('未找到错误文本，可能已被修改')
      return
    }

    const newContent =
      content.substring(0, actualPosition) +
      corrected +
      content.substring(actualPosition + original.length)

    commitEditorContent(newContent)

    const newErrors = [...proofreadErrors]
    newErrors[index] = { ...error, applied: true }
    setProofreadErrors(newErrors)

    message.success('已应用修改')
  }

  const handleApplyAllErrors = () => {
    if (proofreadErrors.length === 0) return

    let newContent = content
    let appliedCount = 0
    const appliedIndices = new Set<number>()

    // 
    const sortedErrors = proofreadErrors
      .map((err, index) => ({ ...err, index }))
      .filter(err => !err.applied)
      .sort((a, b) => {
        const posA = findErrorPosition(newContent, { position: a.position, original: a.original })
        const posB = findErrorPosition(newContent, { position: b.position, original: b.original })
        return posB - posA
      })

    for (const error of sortedErrors) {
      const actualPosition = findErrorPosition(newContent, { position: error.position, original: error.original })

      if (actualPosition !== -1) {
        newContent =
          newContent.substring(0, actualPosition) +
          error.corrected +
          newContent.substring(actualPosition + error.original.length)
        appliedCount++
        appliedIndices.add(error.index)
      }
    }

    if (appliedCount > 0) {
      commitEditorContent(newContent)

      // 标记所有为已应用
      const newErrors = proofreadErrors.map((err, index) => appliedIndices.has(index) ? { ...err, applied: true } : err)
      setProofreadErrors(newErrors)

      message.success(`已应用 ${appliedCount} 处修改`)
    } else {
      message.warning('没有可应用的修改')
    }
  }

  // AI智能建议相关函数
  const openSuggestionModal = () => {
    if (!content.trim()) {
      message.warning('请先输入需要分析的正文')
      return
    }
    setSuggestions([])
    setSuggestionModalVisible(true)
  }

  const closeSuggestionModal = () => {
    suggestionRequestRef.current++
    setSuggestionModalVisible(false)
    setIsAnalyzingSuggestions(false)
  }

  const handleAnalyzeSuggestions = async () => {
    const requestId = ++suggestionRequestRef.current
    const targetIdentity = documentIdentity
    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return
    }

    try {
      setIsAnalyzingSuggestions(true)
      const response = await smartSuggestionService.getSmartSuggestions(content, storyContext)
      if (requestId !== suggestionRequestRef.current || documentIdRef.current !== targetIdentity) return

      // 处理 Result 格式的响应
      if (!response || (response as any).code !== 200) {
        throw new Error((response as any)?.message || 'AI智能建议请求失败')
      }

      const suggestionList = (response as any).data?.suggestions || []
      setSuggestions(suggestionList.map((suggestion: SmartSuggestion) => ({ ...suggestion, applied: false })))

      if (suggestionList.length > 0) {
        setSuggestions(suggestionList.map((s: any) => ({ ...s, applied: false })))
        message.success(`发现 ${suggestionList.length} 条建议`)
      } else {
        message.info('未发现需要改进的地方，内容很棒！')
      }
    } catch (error: any) {
      if (requestId !== suggestionRequestRef.current || documentIdRef.current !== targetIdentity) return
      console.error('智能建议分析失败:', error)
      message.error(formatErrorMessage(error, '智能建议分析失败，请稍后重试'))
    } finally {
      if (requestId === suggestionRequestRef.current) setIsAnalyzingSuggestions(false)
    }
  }

  // 查找建议的准确位置
  const findSuggestionPosition = (
    fullContent: string,
    suggestion: { position: number; original: string; length: number; action: string }
  ): number => {
    const { position, original, action } = suggestion

    // insert 操作不需要查找 original
    if (action === 'insert') {
      return position >= 0 && position <= fullContent.length ? position : -1
    }

    if (!original) return -1

    let actualPosition = position

    // 优先尝试使用AI返回的position直接匹配
    if (
      actualPosition < 0 ||
      actualPosition + original.length > fullContent.length ||
      fullContent.substring(actualPosition, actualPosition + original.length) !== original
    ) {
      // 在position附近搜索（前后50个字符范围）
      const searchStart = Math.max(0, position - 50)
      actualPosition = fullContent.indexOf(original, searchStart)

      if (actualPosition === -1) {
        // 兜底：全局搜索
        actualPosition = fullContent.indexOf(original)
      }
    }

    return actualPosition
  }

  const handleApplySingleSuggestion = (index: number) => {
    const suggestion = suggestions[index]
    if (!suggestion || suggestion.applied) return

    const { length, action, original, suggested } = suggestion

    // 查找准确位置
    const actualPosition = findSuggestionPosition(content, suggestion)

    if (actualPosition === -1) {
      message.warning('未找到原文，可能已被修改')
      return
    }

    let newContent = content

    if (action === 'replace' && suggested) {
      // 替换操作
      const actualLength = original ? original.length : length
      newContent = content.substring(0, actualPosition) + suggested + content.substring(actualPosition + actualLength)
    } else if (action === 'delete') {
      // 删除操作
      const actualLength = original ? original.length : length
      newContent = content.substring(0, actualPosition) + content.substring(actualPosition + actualLength)
    } else if (action === 'insert' && suggested) {
      // 插入操作
      newContent = content.substring(0, actualPosition) + suggested + content.substring(actualPosition)
    } else {
      message.warning('该建议缺少有效替换内容，无法自动应用')
      return
    }

    commitEditorContent(newContent)

    const newSuggestions = [...suggestions]
    newSuggestions[index] = { ...suggestion, applied: true }
    setSuggestions(newSuggestions)

    message.success('已应用建议')
  }

  const handleApplyAllSuggestions = () => {
    if (suggestions.length === 0) return

    let newContent = content
    let appliedCount = 0
    let skippedCount = 0
    const appliedIndices = new Set<number>()

    // 按position从后往前排序，避免位置偏移
    const sortedSuggestions = suggestions
      .map((sug, index) => ({ ...sug, originalIndex: index }))
      .filter(sug => !sug.applied)
      .sort((a, b) => {
        // 先查找准确位置再排序
        const posA = findSuggestionPosition(newContent, a)
        const posB = findSuggestionPosition(newContent, b)
        return posB - posA
      })

    for (const suggestion of sortedSuggestions) {
      const { action, original, suggested, length } = suggestion

      // 查找准确位置
      const actualPosition = findSuggestionPosition(newContent, suggestion)

      if (actualPosition === -1) {
        console.warn('跳过建议：未找到原文', suggestion)
        skippedCount++
        continue
      }

      if (action === 'replace' && suggested) {
        const actualLength = original ? original.length : length
        newContent = newContent.substring(0, actualPosition) + suggested + newContent.substring(actualPosition + actualLength)
        appliedCount++
        appliedIndices.add(suggestion.originalIndex)
      } else if (action === 'delete') {
        const actualLength = original ? original.length : length
        newContent = newContent.substring(0, actualPosition) + newContent.substring(actualPosition + actualLength)
        appliedCount++
        appliedIndices.add(suggestion.originalIndex)
      } else if (action === 'insert' && suggested) {
        newContent = newContent.substring(0, actualPosition) + suggested + newContent.substring(actualPosition)
        appliedCount++
        appliedIndices.add(suggestion.originalIndex)
      }
    }

    if (appliedCount > 0) {
      commitEditorContent(newContent)

      // 标记所有为已应用
      const newSuggestions = suggestions.map((sug, index) => appliedIndices.has(index) ? { ...sug, applied: true } : sug)
      setSuggestions(newSuggestions)

      if (skippedCount > 0) {
        message.success(`已应用 ${appliedCount} 条建议，跳过 ${skippedCount} 条（原文已变更）`)
      } else {
        message.success(`已应用 ${appliedCount} 条建议`)
      }
    } else {
      message.warning('没有可应用的建议')
    }
  }

  // 打开章节取名弹窗
  const openNameModal = () => {
    if (!content.trim()) {
      message.warning('请先填写正文再生成标题')
      return
    }
    setGeneratedNames([])
    setNameModalVisible(true)
  }

  // 生成章节名
  const handleGenerateNames = async () => {
    if (!content.trim()) {
      message.warning('当前章节正文为空，请先输入一些内容再生成标题')
      return
    }
    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return
    }

    const requestDocumentId = documentIdentity
    try {
      setIsGeneratingName(true)

      // 调用后端接口，仅传递内容和模型ID（使用默认模型）
      const requestBody = {
        content: content
      }

      const response: any = await api.post('/ai/generate-chapter-titles', requestBody)
      if (documentIdRef.current !== requestDocumentId) return

      if (response && response.data && response.data.titles && Array.isArray(response.data.titles)) {
        setGeneratedNames(response.data.titles)
        message.success(`成功生成${response.data.titles.length}个章节标题`)
      } else {
        throw new Error('返回数据格式错误')
      }
    } catch (error: any) {
      if (documentIdRef.current !== requestDocumentId) return
      console.error('生成章节名失败:', error)
      message.error(formatErrorMessage(error, '生成标题失败，请稍后重试'))
    } finally {
      if (documentIdRef.current === requestDocumentId) {
        setIsGeneratingName(false)
      }
    }
  }

  const closeNameModal = () => {
    setNameModalVisible(false)
    setGeneratedNames([])
  }

  // 键盘快捷键
  const handleKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.ctrlKey || e.metaKey) {
      switch (e.key.toLowerCase()) {
        case 'z':
          e.preventDefault()
          if (e.shiftKey) {
            handleRedo()
          } else {
            handleUndo()
          }
          break
        case 'y':
          e.preventDefault()
          handleRedo()
          break
        case 'f':
          e.preventDefault()
          {
            const next = !searchReplaceVisible
            setSearchReplaceVisible(next)
            if (next) {
              // [31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m[31m[1m[0m[39m[22m[0m // 打开搜索时，隐藏AI润色
              setShowPolishButton(false)
              setSelectionInfo(null)
            }
          }
          break
        case 'b':
          e.preventDefault()
          handleFormat('bold')
          break
        case 'i':
          e.preventDefault()
          handleFormat('italic')
          break
        case 'k':
          e.preventDefault()
          handleFormat('link')
          break
        default:
          break
      }
    }
  }

  // 插入 Markdown 格式
  const insertMarkdown = (before: string, after: string = '') => {
    const textarea = textareaRef.current
    if (!textarea) return

    const start = textarea.selectionStart
    const end = textarea.selectionEnd
    const selectedText = content.substring(start, end)
    const newText = content.substring(0, start) + before + selectedText + after + content.substring(end)

    commitEditorContent(newText)

    // 恢复光标位置
    setTimeout(() => {
      textarea.focus()
      const newCursorPos = start + before.length + selectedText.length
      textarea.setSelectionRange(newCursorPos, newCursorPos)
    }, 0)
  }

  const handleFormat = (format: string) => {
    switch (format) {
      case 'bold':
        insertMarkdown('**', '**')
        break
      case 'italic':
        insertMarkdown('*', '*')
        break
      case 'strikethrough':
        insertMarkdown('~~', '~~')
        break
      case 'code':
        insertMarkdown('`', '`')
        break
      case 'link':
        insertMarkdown('[', '](url)')
        break
      case 'h1':
        insertMarkdown('# ')
        break
      case 'h2':
        insertMarkdown('## ')
        break
      case 'h3':
        insertMarkdown('### ')
        break
      case 'quote':
        insertMarkdown('> ')
        break
      case 'list':
        insertMarkdown('- ')
        break
      case 'ordered-list':
        insertMarkdown('1. ')
        break
      default:
        break
    }
  }

  const wordCount = content.replace(/\s+/g, '').length
  const compactWordCount = wordCount >= 10000
    ? `${Number((wordCount / 10000).toFixed(wordCount >= 100000 ? 0 : 1))}w字`
    : `${wordCount}字`

  // 格式化工具函数
  const handleIndent = () => {
    const textarea = textareaRef.current
    if (!textarea) return

    const start = textarea.selectionStart
    const end = textarea.selectionEnd
    const selectedText = content.substring(start, end)

    if (selectedText) {
      // 为选中文本添加段落缩进
      const indentedText = selectedText.split('\n').map(line =>
        line.trim() ? '　　' + line.replace(/^　　/, '') : line
      ).join('\n')

      const newContent = content.substring(0, start) + indentedText + content.substring(end)
      commitEditorContent(newContent)
    } else {
      // 在光标位置插入段落缩进
      const newContent = content.substring(0, start) + '　　' + content.substring(start)
      commitEditorContent(newContent)
      // 设置光标位置
      setTimeout(() => {
        textarea.selectionStart = textarea.selectionEnd = start + 2
        textarea.focus()
      }, 0)
    }
  }

  const handleDialogQuote = () => {
    const textarea = textareaRef.current
    if (!textarea) return

    const start = textarea.selectionStart
    const end = textarea.selectionEnd
    const selectedText = content.substring(start, end)

    if (selectedText) {
      const dialogText = `"${selectedText}"`
      const newContent = content.substring(0, start) + dialogText + content.substring(end)
      commitEditorContent(newContent)
      setTimeout(() => {
        textarea.selectionStart = textarea.selectionEnd = start + dialogText.length
        textarea.focus()
      }, 0)
    } else {
      const dialogText = '""'
      const newContent = content.substring(0, start) + dialogText + content.substring(start)
      commitEditorContent(newContent)
      setTimeout(() => {
        textarea.selectionStart = textarea.selectionEnd = start + 1
        textarea.focus()
      }, 0)
    }
  }

  const handleNewParagraph = () => {
    const textarea = textareaRef.current
    if (!textarea) return

    const start = textarea.selectionStart
    const newContent = content.substring(0, start) + '\n\n　　' + content.substring(start)
    commitEditorContent(newContent)
    setTimeout(() => {
      textarea.selectionStart = textarea.selectionEnd = start + 3
      textarea.focus()
    }, 0)
  }

  const handleOneKeyFormat = () => {
    if (!content || content.trim() === '') {
      message.warning('请先输入或生成内容')
      return
    }
    const textarea = textareaRef.current
    const source = content
    if (textarea) {
      const start = textarea.selectionStart
      const end = textarea.selectionEnd
      if (start !== end) {
        const selected = source.substring(start, end)
        const formatted = formatChineseSentences(selected)
        const newContent = source.substring(0, start) + formatted + source.substring(end)
        commitEditorContent(newContent)
        setTimeout(() => {
          textarea.selectionStart = start
          textarea.selectionEnd = start + formatted.length
          textarea.focus()
        }, 0)
      } else {
        const formatted = formatChineseSentences(source)
        commitEditorContent(formatted)
        setTimeout(() => {
          textarea.focus()
        }, 0)
      }
    } else {
      const formatted = formatChineseSentences(source)
      commitEditorContent(formatted)
    }
    message.success('格式化完成')
  }

  // 一键格式化函数（优化版：对话内容不换行）
  const formatChineseSentences = (input: string): string => {
    if (!input) return ''

    let text = input.replace(/\r\n?/g, '\n')
    let result = ''
    let inQuote = false // 是否在引号内
    let currentLine = ''

    // 左引号字符集（只包括双引号和书名号）
    const leftQuotes = '\u201c\u2018\u300c\u300e'  // “‘「『
    // 右引号字符集  
    const rightQuotes = '\u201d\u2019\u300d\u300f' // ”’」』
    // 句子结尾标点
    const endMarks = '。？！'
    // 所有中文标点符号（用于检查引号后是否跟标点）
    const allPunctuation = '。？！，、；：…—'

    // 半角引号（" 与 '）开闭同形，无法从字符本身区分左右，这里按出现次数的
    // 奇偶配对来判断：已经出现过奇数个，说明当前处在引号内，下一个就是后引号。
    // 英文撇号（don't 里的 '）不算引号。
    const asciiQuoteCount: Record<string, number> = { '"': 0, "'": 0 }
    const classifyAsciiQuote = (char: string, index: number): 'open' | 'close' | null => {
      if (char !== '"' && char !== "'") return null
      const prev = text[index - 1] || ''
      const next = text[index + 1] || ''
      if (char === "'" && /[A-Za-z0-9]/.test(prev) && /[A-Za-z0-9]/.test(next)) {
        return null
      }
      return asciiQuoteCount[char] % 2 === 0 ? 'open' : 'close'
    }

    // index 处是否是“后引号”（中文右引号，或已配对上的半角引号）
    const isClosingQuoteAt = (index: number): boolean => {
      const char = text[index]
      if (!char) return false
      if (rightQuotes.includes(char)) return true
      return classifyAsciiQuote(char, index) === 'close'
    }

    // 从 index 开始向后找到第一个非空白字符的下标，找不到返回 text.length
    const findNextNonWhitespace = (index: number): number => {
      let j = index
      while (j < text.length && (text[j] === '\n' || text[j] === '\r' || text[j] === ' ' || text[j] === '\t')) {
        j++
      }
      return j
    }

    for (let i = 0; i < text.length; i++) {
      const char = text[i]
      currentLine += char

      // 半角引号的开/闭判定（中文引号自带左右之分，不需要）
      const asciiQuoteKind = classifyAsciiQuote(char, i)

      // 检测左引号（进入引号）
      if (leftQuotes.includes(char) || asciiQuoteKind === 'open') {
        if (asciiQuoteKind === 'open') {
          asciiQuoteCount[char] += 1
        }
        inQuote = true
      }
      // 检测右引号（离开引号）
      else if (rightQuotes.includes(char) || asciiQuoteKind === 'close') {
        if (asciiQuoteKind === 'close') {
          asciiQuoteCount[char] += 1
        }
        inQuote = false
        // 检查右引号后是否紧跟任何标点符号
        const nextChar = i + 1 < text.length ? text[i + 1] : ''
        if (allPunctuation.includes(nextChar)) {
          // 如果后面是任何标点，不换行，继续累积
          // 例如：“降维打击”。 或 “你好”，
        } else {
          // 右引号后没有标点，才换行（独立对话）
          result += currentLine.trim() + '\n'
          currentLine = ''
        }
      }
      // 检测句子结尾标点
      else if (endMarks.includes(char)) {
        // 只有在引号外才换行
        if (!inQuote) {
          // 检查后面（跳过换行符和空格）是否是后引号
          const j = findNextNonWhitespace(i + 1)

          // 如果后面紧跟后引号，不换行，继续累积
          if (isClosingQuoteAt(j)) {
            // 例如：这一档了吧？\n"
          } else {
            // 后面没有引号，正常换行
            result += currentLine.trim() + '\n'
            currentLine = ''
          }
        }
        // 引号内不换行，继续累积
      }
      // 检测省略号
      else if (char === '…') {
        // 检查是否是连续的省略号
        if (i + 1 < text.length && text[i + 1] === '…') {
          currentLine += text[i + 1]
          i++ // 跳过下一个省略号
        }
        // 只有在引号外才换行
        if (!inQuote) {
          // 检查后面（跳过换行符和空格）是否是后引号
          const j = findNextNonWhitespace(i + 1)

          // 如果后面紧跟后引号，不换行，继续累积
          if (isClosingQuoteAt(j)) {
            // 例如：天啊…\n"
          } else {
            // 后面没有引号，正常换行
            result += currentLine.trim() + '\n'
            currentLine = ''
          }
        }
      }
      // 已有的换行符
      else if (char === '\n') {
        // 空行是段落硬边界：引号状态在这里强制复位，
        // 避免一个落单的引号把后面整章内容都并进同一行
        if (text[i + 1] === '\n') {
          inQuote = false
        }

        // 如果在引号内，将换行符替换为空格，不换行
        if (inQuote) {
          currentLine = currentLine.slice(0, -1) + ' ' // 移除换行符，添加空格
        } else {
          // 引号外，保留换行：只有空白行才丢弃
          // （单字符行必须保留，例如被断到单独一行的后引号 "\n" 之后那一行）
          if (currentLine.trim()) {
            result += currentLine.trim() + '\n'
          }
          currentLine = ''
        }
      }
    }

    // 添加剩余内容
    if (currentLine.trim()) {
      result += currentLine.trim()
    }

    // 清理：移除多余的连续换行（超过2个）
    result = result.replace(/\n{3,}/g, '\n\n')

    return result.trim()
  }

  // 搜索替换功能
  const handleSearch = useCallback(() => {
    if (!searchText) {
      setMatches([])
      setCurrentMatchIndex(0)
      return
    }

    const searchStr = caseSensitive ? searchText : searchText.toLowerCase()
    const contentStr = caseSensitive ? content : content.toLowerCase()
    const foundMatches: Array<{ start: number; end: number }> = []

    let index = contentStr.indexOf(searchStr)
    while (index !== -1) {
      foundMatches.push({ start: index, end: index + searchStr.length })
      index = contentStr.indexOf(searchStr, index + searchStr.length)
    }

    setMatches(foundMatches)
    setCurrentMatchIndex(0)

    if (foundMatches.length > 0 && textareaRef.current) {
      const first = foundMatches[0]
      isProgrammaticSelection.current = true // 标记为程序自动选择
      // 搜索定位时不显示AI润色按钮，也清空选区信息
      setShowPolishButton(false)
      setSelectionInfo(null)
      textareaRef.current.focus()
      textareaRef.current.setSelectionRange(first.start, first.end)

      // 延迟重置标记，确保所有事件处理完成
      setTimeout(() => {
        isProgrammaticSelection.current = false
      }, 100)
    }
  }, [searchText, caseSensitive, content])

  // 自动搜索
  useEffect(() => {
    if (searchReplaceVisible) {
      handleSearch()
    }
  }, [searchText, caseSensitive, searchReplaceVisible, handleSearch])

  const handleNextMatch = () => {
    if (matches.length === 0) return
    const nextIndex = (currentMatchIndex + 1) % matches.length
    setCurrentMatchIndex(nextIndex)

    if (textareaRef.current) {
      const match = matches[nextIndex]
      isProgrammaticSelection.current = true // 标记为程序自动选择
      // 搜索定位时不显示AI润色按钮，并清空选区
      setShowPolishButton(false)
      setSelectionInfo(null)
      textareaRef.current.focus()
      textareaRef.current.setSelectionRange(match.start, match.end)

      // 延迟重置标记
      setTimeout(() => {
        isProgrammaticSelection.current = false
      }, 100)
    }
  }

  const handlePrevMatch = () => {
    if (matches.length === 0) return
    const prevIndex = currentMatchIndex === 0 ? matches.length - 1 : currentMatchIndex - 1
    setCurrentMatchIndex(prevIndex)

    if (textareaRef.current) {
      const match = matches[prevIndex]
      isProgrammaticSelection.current = true // 标记为程序自动选择
      // 搜索定位时不显示AI润色按钮，并清空选区
      setShowPolishButton(false)
      setSelectionInfo(null)
      textareaRef.current.focus()
      textareaRef.current.setSelectionRange(match.start, match.end)

      // 延迟重置标记
      setTimeout(() => {
        isProgrammaticSelection.current = false
      }, 100)
    }
  }

  const handleReplace = () => {
    if (matches.length === 0) return
    const match = matches[currentMatchIndex]
    const newContent = content.substring(0, match.start) + replaceText + content.substring(match.end)
    commitEditorContent(newContent)
  }

  const handleReplaceAll = () => {
    if (!searchText || matches.length === 0) return

    // 从后往前替换，避免索引偏移
    let newContent = content
    for (let i = matches.length - 1; i >= 0; i--) {
      const match = matches[i]
      newContent = newContent.substring(0, match.start) + replaceText + newContent.substring(match.end)
    }

    commitEditorContent(newContent)
    setMatches([])
    setCurrentMatchIndex(0)
    message.success(`已替换 ${matches.length} 处`)
  }

  const closeSearchReplace = () => {
    setSearchReplaceVisible(false)
    setSearchText('')
    setReplaceText('')
    setMatches([])
    setCurrentMatchIndex(0)
  }

  // 渲染覆盖层内容
  const renderOverlayContent = () => {
    // 优先级 1: 搜索高亮
    if (searchReplaceVisible && matches.length > 0) {
      const result = []
      let lastIndex = 0
      matches.forEach((match, index) => {
        // 匹配前的文本
        if (match.start > lastIndex) {
          result.push(content.substring(lastIndex, match.start))
        }
        // 匹配文本
        const isCurrent = index === currentMatchIndex
        result.push(
          <span
            key={`match-${index}`}
            className={`search-highlight ${isCurrent ? 'current' : ''}`}
            data-match-index={index}
          >
            {content.substring(match.start, match.end)}
          </span>
        )
        lastIndex = match.end
      })
      // 剩余文本
      if (lastIndex < content.length) {
        result.push(content.substring(lastIndex))
      }
      return <div className="editor-overlay-content">{result}</div>
    }

    // 优先级 2: 选区 (润色)
    if (selectionInfo && showPolishButton) {
      return (
        <div className="editor-overlay-content">
          {content.slice(0, selectionInfo.start)}
          <span className="selection-highlight">
            {selectionInfo.text}
          </span>
          <span className="selection-toolbar-inline">
            <span className="selection-word-count">已选 {selectionInfo.text.replace(/\s/g, '').length} 字</span>
            <button
              type="button"
              className="selection-polish-button"
              onClick={openPolishModal}
            >
              AI重写
            </button>
          </span>
          {content.slice(selectionInfo.end)}
        </div>
      )
    }

    return null
  }

  // 自动滚动到当前搜索匹配项
  useEffect(() => {
    if (!searchReplaceVisible || matches.length === 0) return

    // 使用 setTimeout 等待渲染更新
    const timer = setTimeout(() => {
      const overlay = overlayRef.current
      if (!overlay) return

      const currentHighlight = overlay.querySelector(`[data-match-index="${currentMatchIndex}"]`) as HTMLElement
      if (currentHighlight && textareaRef.current) {
        const textarea = textareaRef.current
        const textareaHeight = textarea.clientHeight
        // 计算高亮元素相对于覆盖层内容的偏移
        // 注意：overlayContent 受到 transform 影响，但 offsetTop 是相对于父级（overlayContent）的
        // 我们需要的是它在文档流中的相对位置
        const highlightTop = currentHighlight.offsetTop
        const highlightHeight = currentHighlight.offsetHeight

        // 计算目标滚动位置：将高亮元素置于可视区域中间
        let newScrollTop = highlightTop - (textareaHeight / 2) + (highlightHeight / 2)

        // 边界检查
        newScrollTop = Math.max(0, Math.min(newScrollTop, textarea.scrollHeight - textareaHeight))

        textarea.scrollTop = newScrollTop
      }
    }, 50)

    return () => clearTimeout(timer)
  }, [currentMatchIndex, searchReplaceVisible, matches])

  // 更新搜索面板位置
  useEffect(() => {
    if (searchReplaceVisible) {
      const updatePosition = () => {
        if (searchButtonRef.current) {
          const rect = searchButtonRef.current.getBoundingClientRect()
          setSearchPanelPosition({
            top: rect.bottom,
            left: rect.left
          })
        }
      }

      updatePosition()
      window.addEventListener('resize', updatePosition)
      window.addEventListener('scroll', updatePosition, true)

      return () => {
        window.removeEventListener('resize', updatePosition)
        window.removeEventListener('scroll', updatePosition, true)
      }
    }
  }, [searchReplaceVisible])

  return (
    <div className="editor-panel">
      {document ? (
        <div className="editor-container">
          {/* 标题栏 - 单行布局 */}
          <div className="editor-header">
            {/* 隐藏的测量 span */}
            <span ref={titleMeasureRef} className="editor-title-measure" aria-hidden="true" />
            <div className="editor-header-single-row">
              <div className="editor-title-wrap">
                {editingTitle ? (
                  <input
                    ref={titleInputRef}
                    className="editor-title editor-title-editing"
                    value={titleValue}
                    style={{ width: titleInputWidth > 0 ? titleInputWidth : 'auto' }}
                    onChange={(e) => {
                      setTitleValue(e.target.value)
                      measureTitleWidth(e.target.value)
                    }}
                    onBlur={() => {
                      const trimmed = titleValue.trim()
                      if (trimmed && trimmed !== document.title) {
                        onTitleChange?.(trimmed)
                      }
                      setEditingTitle(false)
                    }}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') {
                        e.currentTarget.blur()
                      } else if (e.key === 'Escape') {
                        setEditingTitle(false)
                      }
                    }}
                    title="点击编辑章节名称"
                  />
                ) : (
                  <button
                    type="button"
                    className="editor-title-display"
                    title={document.title || '点击编辑章节名称'}
                    onClick={() => {
                      setTitleValue(document.title)
                      setEditingTitle(true)
                      measureTitleWidth(document.title)
                      setTimeout(() => titleInputRef.current?.select(), 0)
                    }}
                  >
                    {document.title}
                  </button>
                )}
              </div>
              <span className="word-count" title={`字数: ${wordCount}`}>{compactWordCount}</span>
              <button className="ai-action-btn" onClick={openNameModal} title="AI生成章节标题">
                <FontSizeOutlined />
                <span>章节取名</span>
              </button>
              <button className="ai-action-btn" onClick={onReviewManuscript} title="AI智能审稿">
                <SafetyCertificateOutlined />
                <span>AI审稿</span>
              </button>
              <button className="ai-action-btn" onClick={onRemoveAITrace} title="清除AI痕迹">
                <DeleteOutlined />
                <span>AI消痕</span>
              </button>
              <button className="outline-btn" onClick={onShowNovelOutline}>
                <FileTextOutlined style={{ marginRight: 4, fontSize: 13 }} />
                <span>大纲</span>
              </button>
              <button className="outline-btn" onClick={onShowVolumeOutline}>
                <BarChartOutlined style={{ marginRight: 4, fontSize: 13 }} />
                <span>卷大纲</span>
              </button>
              {onShowVolumePlanning && (
                <button className="outline-btn" onClick={onShowVolumePlanning}>
                  <AppstoreOutlined style={{ marginRight: 4, fontSize: 13 }} />
                  <span>卷规划</span>
                </button>
              )}
              <button className="outline-btn" onClick={onShowSummary}>
                <FileTextOutlined style={{ marginRight: 4, fontSize: 13 }} />
                <span>概要</span>
              </button>
            </div>
          </div>

          {/* 格式化工具栏 */}
          <div className="editor-format-toolbar">
            <div className="toolbar-label">
              <FormOutlined style={{ marginRight: 6 }} />
              格式工具
            </div>
            <div className="editor-history-actions" aria-label="编辑历史">
              <button
                type="button"
                className="format-btn editor-history-btn"
                onClick={handleUndo}
                disabled={!canUndo}
                title="撤销（Ctrl+Z）"
                aria-label="撤销（Ctrl+Z）"
              >
                <UndoOutlined />
                <span>撤销</span>
              </button>
              <button
                type="button"
                className="format-btn editor-history-btn"
                onClick={handleRedo}
                disabled={!canRedo}
                title="重做（Ctrl+Y 或 Ctrl+Shift+Z）"
                aria-label="重做（Ctrl+Y 或 Ctrl+Shift+Z）"
              >
                <RedoOutlined />
                <span>重做</span>
              </button>
            </div>
            <button className="format-btn" onClick={handleIndent}>段落缩进</button>
            <button className="format-btn" onClick={handleDialogQuote}>对话引号</button>
            <button className="format-btn" onClick={handleNewParagraph}>新段落</button>
            <button className="format-btn format-btn-primary" onClick={handleOneKeyFormat}>一键格式化</button>
            <button
              className="format-btn"
              onClick={openProofreadModal}
              title="AI智能纠错"
            >
              <SearchOutlined style={{ marginRight: 6 }} />
              智能纠错
            </button>
            <button
              className="format-btn"
              onClick={openSuggestionModal}
              title="AI智能建议"
            >
              <BulbOutlined style={{ marginRight: 6 }} />
              智能建议
            </button>
            <button
              className="format-btn"
              onClick={() => {
                if (!content.trim()) {
                  message.warning('请先填写需要修改的正文')
                  return
                }
                setSmartEditModalVisible(true)
              }}
            >
              智能修改
            </button>
            <button
              ref={searchButtonRef}
              className={`format-btn ${searchReplaceVisible ? 'format-btn-active' : ''}`}
              onClick={() => {
                const next = !searchReplaceVisible
                setSearchReplaceVisible(next)
                if (next) {
                  // 打开搜索时，隐藏AI润色按钮并清空选区信息
                  setShowPolishButton(false)
                  setSelectionInfo(null)
                }
              }}
              title="搜索替换 (Ctrl+F)"
            >
              <SearchOutlined />
            </button>
            <div className="editor-format-toolbar-spacer" />
            {(isSaving || lastSaveTime || saveError) && (
              <div className="editor-format-toolbar-status">
                {isSaving ? '保存中...' : saveError ? <span title={saveError}>保存未成功 <Button type="link" size="small" onClick={onRetrySave}>重试</Button></span> : `最后保存: ${lastSaveTime}`}
              </div>
            )}
          </div>

          {/* 搜索替换浮动框 - 独立浮动层 */}
          {searchReplaceVisible && (
            <div
              className="search-replace-panel"
              style={{
                top: `${searchPanelPosition.top}px`,
                left: `${searchPanelPosition.left}px`
              }}
              onClick={(e) => e.stopPropagation()}
            >
              <div className="search-panel-header">
                <span className="search-panel-title">查找替换</span>
                <button className="search-close-btn" onClick={closeSearchReplace}>×</button>
              </div>
              <div className="search-panel-body">
                <div className="search-input-group">
                  <Input
                    size="small"
                    value={searchText}


                    onChange={(e) => setSearchText(e.target.value)}
                    onPressEnter={handleSearch}
                    placeholder="查找"
                    autoFocus
                  />
                  <div className="search-controls">
                    <Button size="small" onClick={handlePrevMatch} disabled={matches.length === 0} title="上一个">
                      ↑
                    </Button>
                    <Button size="small" onClick={handleNextMatch} disabled={matches.length === 0} title="下一个">
                      ↓
                    </Button>
                    <span className="search-count">
                      {matches.length > 0 ? `${currentMatchIndex + 1}/${matches.length}` : '0/0'}
                    </span>
                  </div>
                </div>
                <div className="search-input-group">
                  <Input
                    size="small"
                    value={replaceText}
                    onChange={(e) => setReplaceText(e.target.value)}
                    placeholder="替换为"
                  />
                  <div className="search-controls">
                    <Button size="small" onClick={handleReplace} disabled={matches.length === 0}>
                      替换
                    </Button>
                    <Button size="small" onClick={handleReplaceAll} disabled={matches.length === 0}>
                      全部
                    </Button>
                  </div>
                </div>
                <div className="search-options">
                  <label className="search-option-label">
                    <input
                      type="checkbox"
                      checked={caseSensitive}
                      onChange={(e) => setCaseSensitive(e.target.checked)}
                    />
                    <span>区分大小写</span>
                  </label>
                </div>
              </div>
            </div>
          )}

          {/* 编辑区域 */}
          <div className="editor-content-wrapper">


            <textarea
              ref={textareaRef}
              className="editor-textarea"
              value={content}
              onChange={handleContentChange}
              onKeyDown={handleKeyDown}
              onKeyUp={handleKeyUp}
              onMouseUp={handleMouseUp}
              onSelect={handleSelect}
              onContextMenu={handleEditorContextMenu}
              placeholder="在此输入内容，支持 Markdown 格式...&#10;&#10;例如：&#10;# 标题&#10;**粗体** *斜体*&#10;- 列表项&#10;&#10;快捷键：Ctrl+B 粗体，Ctrl+I 斜体，Ctrl+K 链接，Ctrl+Z 撤销，Ctrl+Y / Ctrl+Shift+Z 重做"
              spellCheck={false}
            />
            {/* 文本覆盖层 - 显示选中文本和按钮 */}
            <div ref={overlayRef} className="editor-overlay">
              {renderOverlayContent()}
            </div>
            {contextMenu && onContinueFromPosition && (
              <div
                ref={contextMenuRef}
                className="editor-context-menu"
                style={{ top: contextMenu.top, left: contextMenu.left }}
                onMouseDown={(event) => event.stopPropagation()}
              >
                <div className="editor-context-menu-label">正文操作</div>
                <button
                  type="button"
                  className="editor-context-menu-action"
                  onClick={() => {
                    const target = contextMenu
                    setContextMenu(null)
                    onContinueFromPosition({
                      position: target.position,
                      prefix: target.prefix,
                      suffix: target.suffix,
                    })
                  }}
                >
                  <FormOutlined />
                  <span>从这里续写</span>
                  <span className="editor-context-menu-arrow">›</span>
                </button>
              </div>
            )}
          </div>
        </div>
      ) : (
        <div className="editor-empty-state">
          <div className="empty-placeholder">
            <svg className="empty-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5">
              <path d="M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z" />
            </svg>
            <p>请选择左侧的文档开始编辑</p>
          </div>
        </div>
      )}
      <PolishModal
        open={polishModalVisible}
        onClose={closePolishModal}
        loading={isPolishing}
        onGenerate={handlePolishSubmit}
        result={polishResult}
        onApply={handleApplyPolish}
        instructions={polishInstructions}
        onInstructionsChange={setPolishInstructions}
        selection={selectionInfo}
      />

      <SmartEditModal
        open={smartEditModalVisible}
        loading={isSmartEditing}
        onOpenChange={open => {
          if (!open) {
            smartEditAbortRef.current?.abort()
            smartEditAbortRef.current = null
            setIsSmartEditing(false)
          }
          setSmartEditModalVisible(open)
        }}
        onSubmit={handleSmartEdit}
        instructions={smartEditInstructions}
        onInstructionsChange={setSmartEditInstructions}
      />

      {/* 章节取名弹窗 */}
      <ChapterNameModal
        open={nameModalVisible}
        onClose={closeNameModal}
        loading={isGeneratingName}
        onGenerate={handleGenerateNames}
        contentLength={content.length}
        names={generatedNames}
      />

      {/* AI纠错弹窗 */}
      <ProofreadModal
        open={proofreadModalVisible}
        onClose={closeProofreadModal}
        loading={isProofreading}
        onCheck={handleProofread}
        errors={proofreadErrors}
        onApplyAll={handleApplyAllErrors}
        onApplySingle={handleApplySingleError}
      />

      {/* AI智能建议模态框 */}
      <SuggestionModal
        open={suggestionModalVisible}
        onClose={closeSuggestionModal}
        loading={isAnalyzingSuggestions}
        onAnalyze={handleAnalyzeSuggestions}
        suggestions={suggestions}
        onApplyAll={handleApplyAllSuggestions}
        onApplySingle={handleApplySingleSuggestion}
      />
    </div>
  )
}

export default EditorPanel
