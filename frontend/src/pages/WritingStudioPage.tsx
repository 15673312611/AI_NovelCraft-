import ChapterContinuationModal from '@/components/writing/studio/ChapterContinuationModal'
import VersionHistoryModal from '@/components/writing/studio/VersionHistoryModal'
import NovelOutlineModal from '@/components/writing/studio/NovelOutlineModal'
import VolumeOutlineModal from '@/components/writing/studio/VolumeOutlineModal'
import VolumePlanningModal from '@/components/writing/studio/VolumePlanningModal'
import NextVolumeConfirmModal from '@/components/writing/studio/NextVolumeConfirmModal'
import NextVolumeBlueprintModal from '@/components/writing/studio/NextVolumeBlueprintModal'
import ProfileDetailModal from '@/components/writing/studio/ProfileDetailModal'
import OutlineDetailModal from '@/components/writing/studio/OutlineDetailModal'
import OutlineRegenerationModal from '@/components/writing/studio/OutlineRegenerationModal'
import ChapterOutlineModal from '@/components/writing/studio/ChapterOutlineModal'
import HistoryPreviewDrawer from '@/components/writing/studio/HistoryPreviewDrawer'
import OutlineMissingModal from '@/components/writing/studio/OutlineMissingModal'
import ProfileGenerationModal from '@/components/writing/studio/ProfileGenerationModal'
import OutlineGenerationModal from '@/components/writing/studio/OutlineGenerationModal'
import StoryMemorySyncModal from '@/components/writing/studio/StoryMemorySyncModal'
import { useStoryMemoryGate } from '@/features/writing-studio/useStoryMemoryGate'
import { getImportedNovelStatus } from '@/services/novelImportService'
import { getStoryMemoryStatus } from '@/services/storyMemoryService'
import { useStudioAutoSave } from '@/features/writing-studio/useStudioAutoSave'
import { useWritingSearch } from '@/features/writing-studio/useWritingSearch'
import { searchWriting, replaceWriting } from '@/services/writingSearchService'
import { resolveChapterWritingVolume, normalizeVolumePlanningOutlines, resolveVolumeOutlineBatch } from '@/features/writing-studio/writingVolume'
import { buildChapterSummaryViewData } from '@/features/writing-studio/chapterSummary'
import { VOLUME_PROFILE_EDITABLE_FIELDS } from '@/features/writing-studio/planningViewData'
import { normalizeVolumeCharacterProfile, mapOutlineToEditingForm } from '@/features/writing-studio/planningViewData'
import ManuscriptReviewDrawer from '@/components/writing/studio/ManuscriptReviewDrawer'
import TraceRemovalDrawer from '@/components/writing/studio/TraceRemovalDrawer'
import SummaryDrawer, { type SummaryViewData } from '@/components/writing/studio/SummaryDrawer'
import { readTaskStream } from '@/utils/taskStream'
import { readTraceRemovalStream, type TraceRemovalMode } from '@/utils/traceRemoval'
import React, { useCallback, useEffect, useMemo, useState, useRef } from 'react'
import { useLocation, useNavigate, useParams } from 'react-router-dom'
import { App, Layout, Spin, Button, Drawer } from 'antd'
import { ExportOutlined, RocketOutlined, UploadOutlined } from '@ant-design/icons'
import FileTree from '@/components/writing/FileTree'
import ExportModal from '@/components/writing/ExportModal'
import EditorPanel from '@/components/writing/EditorPanel'
import ToolPanel from '@/components/writing/ToolPanel'
import AgentPanel from '@/components/writing/AgentPanel'
import GraphDataModal from '@/components/graph/GraphDataModal'
import InspirationPoolModal from '@/components/writing/studio/InspirationPoolModal'
import type { NovelFolder } from '@/services/folderService'
import type { NovelDocument } from '@/services/documentService'
import type { ReferenceFile } from '@/services/referenceFileService'
import type { Chapter } from '@/services/chapterServiceForStudio'
import { getFoldersByNovelId, createFolder, deleteFolder, updateFolder } from '@/services/folderService'
import { getDocumentsByFolder, getDocumentById, createDocument, updateDocument, deleteDocument, initDefaultFolders } from '@/services/documentService'
import { getChaptersByNovel, getChapterById, getChapterSummaryById, createChapter, updateChapter, saveStylisticChapterEdit, deleteChapter } from '@/services/chapterServiceForStudio'
import { getReferenceFiles, uploadReferenceFile, deleteReferenceFile } from '@/services/referenceFileService'
import { getAIConversations, clearAIConversations } from '@/services/aiConversationService'
import type { AIConversation } from '@/services/aiConversationService'
import { getAllGenerators, AiGenerator } from '@/services/aiGeneratorService'
import novelService from '@/services/novelService'
import novelVolumeService, { NovelVolume } from '@/services/novelVolumeService'
import { getChapterOutline, getChapterOutlinesByVolume, updateChapterOutline as updateVolumeChapterOutline, deleteChapterOutline, createChapterOutline, generateVolumeChapterOutlines, regenerateVolumeChapterOutlines, type VolumeChapterOutline } from '@/services/volumeChapterOutlineService'
import { getVolumeCharacterProfiles, syncVolumeCharacterProfiles, generateVolumeCharacterProfiles, createVolumeCharacterProfile, updateVolumeCharacterProfile, deleteVolumeCharacterProfile, type VolumeCharacterProfile } from '@/services/volumeCharacterProfileService'
import { getChapterHistory, getDocumentHistory, type WritingVersionHistory } from '@/services/writingHistoryService'
import novelOutlineService from '@/services/novelOutlineService'
import api from '@/services/api'
import agentSkillService, { type AgentSkill } from '@/services/agentSkillService'
import agentRunService, { type AgentRun } from '@/services/agentRunService'
import { withAIConfig, checkAIConfig, AI_CONFIG_ERROR_MESSAGE } from '@/utils/aiRequest'
import { extractHttpErrorMessage, formatAIErrorMessage, formatErrorMessage } from '@/utils/errorHandler'
import { extractSseEvents } from '@/utils/sse'
import streamChapterContinuation from '@/services/chapterContinuationService'
import { readWritingActiveVolumeId, saveWritingActiveVolumeId, readWritingStudioPreferences, writeWritingStudioPreferences, writingTraceDraftKey, readWritingTraceDraft, writeWritingTraceDraft, type WritingTraceDraft } from '@/utils/writingStudioStorage'
import { extractNextVolumeStreamText, decodeWritingMessageChunk } from '@/utils/writingStreamChunks'
import { extractChapterTitleFromHeading, extractGeneratedChapterTitleAndBody, extractLeadingChapterHeading, replaceLiteralText } from '@/utils/novelTextFormat'
import './WritingStudioPage.css'

const { Sider, Content } = Layout

const VOLUME_PLANNING_MODAL_Z_INDEX = 1200
const VOLUME_PLANNING_DETAIL_MODAL_Z_INDEX = VOLUME_PLANNING_MODAL_Z_INDEX + 20
const VOLUME_PLANNING_REGEN_MODAL_Z_INDEX = VOLUME_PLANNING_DETAIL_MODAL_Z_INDEX + 20
const VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX = VOLUME_PLANNING_REGEN_MODAL_Z_INDEX + 20

type OutlineGenerationSegment = {
  volumeId: number
  volumeNumber: number | null
  volumeTitle: string
  count: number
}





// Agent 功能暂时不启用，前端先隐藏入口和面板，保留代码便于后续恢复。
const AGENT_FEATURE_ENABLED = false

const WritingStudioPage: React.FC = () => {
  const { novelId } = useParams<{ novelId: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const novelIdNumber = Number(novelId)
  const initialVolumeId = Number((location.state as any)?.initialVolumeId || 0)
  const initialChapterNumber = Number((location.state as any)?.initialChapterNumber || 0)
  const isAgentDisabled = !AGENT_FEATURE_ENABLED
  const { message, modal } = App.useApp()

  const [loading, setLoading] = useState(true)
  const importSetupCheckedRef = useRef(0)
  const [novelTitle, setNovelTitle] = useState('')
  const [viewportWidth, setViewportWidth] = useState(() =>
    typeof window === 'undefined' ? 1440 : window.innerWidth
  )
  const [toolsDrawerVisible, setToolsDrawerVisible] = useState(false)
  const [assistantMode, setAssistantMode] = useState<'generate' | 'agent'>('generate')

  useEffect(() => {
    if (isAgentDisabled && assistantMode === 'agent') {
      setAssistantMode('generate')
    }
  }, [assistantMode, isAgentDisabled])

  // 章节相关状态
  const [chapters, setChapters] = useState<Chapter[]>([])
  const [selectedChapter, setSelectedChapter] = useState<Chapter | null>(null)

  // 同步当前编辑选择到 ref，供生成完成回调检查用户是否已切换选择（避免强制覆盖）
  const selectedChapterRef = useRef<Chapter | null>(null)
  const editingTypeRef = useRef<'chapter' | 'document'>('chapter')
  const selectionRequestRef = useRef(0)

  // 文档相关状态
  const [folders, setFolders] = useState<NovelFolder[]>([])
  const [documentsMap, setDocumentsMap] = useState<Record<number, NovelDocument[]>>({})
  const [selectedDocument, setSelectedDocument] = useState<NovelDocument | null>(null)

  // 编辑类型：'chapter' 或 'document'
  const [editingType, setEditingType] = useState<'chapter' | 'document'>('chapter')

  // 同步当前编辑选择到 ref，供生成完成回调检查用户是否已切换选择（避免强制覆盖）
  selectedChapterRef.current = selectedChapter
  editingTypeRef.current = editingType
  const selectedDocumentRef = useRef(selectedDocument)
  selectedDocumentRef.current = selectedDocument

  // 其他状态
  const [referenceFiles, setReferenceFiles] = useState<ReferenceFile[]>([])
  const [selectedReferenceIds, setSelectedReferenceIds] = useState<number[]>([])
  const [selectedLinkedIds, setSelectedLinkedIds] = useState<number[]>([])
  const [selectedModel, setSelectedModel] = useState<string>(
    () => readWritingStudioPreferences(novelIdNumber).selectedModel ?? ''
  )
  const [temperature, setTemperature] = useState<number>(
    () => readWritingStudioPreferences(novelIdNumber).temperature ?? 1.0
  )
  const [batchGenerationEnabled, setBatchGenerationEnabled] = useState<boolean>(
    () => readWritingStudioPreferences(novelIdNumber).batchGenerationEnabled === true
  )
  const [batchGenerationConfigVisible, setBatchGenerationConfigVisible] = useState(false)
  const [batchGenerationPreparing, setBatchGenerationPreparing] = useState(false)
  const [batchGenerationCount, setBatchGenerationCount] = useState(1)
  const [batchGenerationStart, setBatchGenerationStart] = useState<number | null>(null)
  const [batchGenerationTargetNumbers, setBatchGenerationTargetNumbers] = useState<number[]>([])
  const [batchGenerationProgress, setBatchGenerationProgress] = useState<{
    current: number
    total: number
    chapterNumber: number | null
    status: string
  }>({ current: 0, total: 0, chapterNumber: null, status: '' })
  const [batchGenerationRunning, setBatchGenerationRunning] = useState(false)
  const batchGenerationCancelRef = useRef(false)

  useEffect(() => {
    return () => {
      batchGenerationCancelRef.current = true
    }
  }, [])
  const [writingStyleId, setWritingStyleId] = useState<number | null>(
    () => readWritingStudioPreferences(novelIdNumber).writingStyleId ?? null
  )
  const [aiHistory, setAIHistory] = useState<AIConversation[]>([])
  const [aiInput, setAIInput] = useState('')
  const [aiOutput, setAIOutput] = useState('')
  const [isGenerating, setIsGenerating] = useState(false)
  const [generationStatus, setGenerationStatus] = useState<'idle' | 'generating' | 'complete' | 'memory_pending' | 'interrupted' | 'error'>('idle')
  const generationSourceRef = useRef<{ type: 'chapter' | 'document'; id: number; content: string; savedContent?: string } | null>(null)
  const generationPreflightRef = useRef(false)
  const generationOutcomeRef = useRef<'failed' | 'memory_pending' | 'complete'>('failed')
  const [generatorId, setGeneratorId] = useState<number | null>(null)
  const [generators, setGenerators] = useState<AiGenerator[]>([])
  const writingSearch = useWritingSearch(novelIdNumber)
  const searchResults = writingSearch.result?.items ?? []
  const isSearching = !!writingSearch.keyword
  const [replaceBusy, setReplaceBusy] = useState(false)
  const replaceBusyRef = useRef(false)
  const [generationPhases, setGenerationPhases] = useState<string[]>([])
  const [hasContentStarted, setHasContentStarted] = useState(false)
  const [selectedFolderId, setSelectedFolderId] = useState<number | null>(null)
  const [selectedTreeKey, setSelectedTreeKey] = useState<string>('root')
  const hasInitialized = useRef<Record<string, boolean>>({})
  const isApplyingStudioPreferencesRef = useRef(false)
  const pendingAiOutputRef = useRef('')
  const aiOutputFlushTimerRef = useRef<number | null>(null)

  // 自动保存相关状态
  const saveTarget = editingType === 'chapter'
    ? selectedChapter && { type: 'chapter' as const, id: selectedChapter.id }
    : selectedDocument && { type: 'document' as const, id: selectedDocument.id }
  const autoSave = useStudioAutoSave(novelIdNumber, saveTarget)
  const [manualSaving, setIsSaving] = useState(false)
  const isSaving = manualSaving || autoSave.saving
  const lastSaveTime = autoSave.lastSaveTime
  const flushPendingSaves = useCallback(async () => {
    const saved = await autoSave.queue.flush()
    if (!saved) message.warning('正文尚未保存成功，内容已保留，请重试保存后继续')
    return saved
  }, [autoSave.queue, message])
  const memoryGate = useStoryMemoryGate(novelIdNumber, selectedModel, manualSaving, flushPendingSaves)

  useEffect(() => {
    if (loading || novelIdNumber <= 0 || importSetupCheckedRef.current === novelIdNumber) return
    importSetupCheckedRef.current = novelIdNumber
    void getImportedNovelStatus(novelIdNumber).then(async status => {
      if (status.setupNeeded) {
        navigate(`/novels/${novelIdNumber}/volumes`, { replace: true, state: { importedNovel: true, nextChapterNumber: status.throughChapter + 1 } })
        return
      }
      if (!status.imported) return
      const memory = await getStoryMemoryStatus(novelIdNumber)
      if (memory.importPreparation?.pendingCount) memoryGate.showRequired(memory)
    }).catch(error => {
      console.warn('读取导入初始化状态失败', error)
    })
  }, [loading, novelIdNumber])

  // 正文历史版本相关状态
  const [historyModalVisible, setHistoryModalVisible] = useState(false)
  const [historyLoading, setHistoryLoading] = useState(false)
  const [versionHistory, setVersionHistory] = useState<WritingVersionHistory[]>([])
  const [historyPreviewVisible, setHistoryPreviewVisible] = useState(false)
  const [historyPreviewItem, setHistoryPreviewItem] = useState<WritingVersionHistory | null>(null)

  // 写作阶段统一读取和编辑已确认的全书大纲。
  const [novelOutlineModalVisible, setNovelOutlineModalVisible] = useState(false)
  const [novelOutlineLoading, setNovelOutlineLoading] = useState(false)
  const [novelOutlineSaving, setNovelOutlineSaving] = useState(false)
  const [novelOutlineContent, setNovelOutlineContent] = useState('')
  const [editingNovelOutline, setEditingNovelOutline] = useState(false)
  const [novelOutlineDraft, setNovelOutlineDraft] = useState('')
  const [volumeOutlineDrawerVisible, setVolumeOutlineDrawerVisible] = useState(false)
  const [outlineLoading, setOutlineLoading] = useState(false)
  const [volumeOutlineLoaded, setVolumeOutlineLoaded] = useState(false)
  const [currentVolume, setCurrentVolume] = useState<NovelVolume | null>(null)
  const [volumes, setVolumes] = useState<NovelVolume[]>([])

  // 章纲弹窗相关状态（使用编辑内容/加载状态作为显隐条件）
  const [chapterOutlineLoading, setChapterOutlineLoading] = useState(false)
  const [chapterOutlineListLoading, setChapterOutlineListLoading] = useState(false)
  const [chapterOutlineVolumeId, setChapterOutlineVolumeId] = useState<number | null>(null)
  const [chapterOutlineList, setChapterOutlineList] = useState<VolumeChapterOutline[]>([])
  const [chapterOutlineListVisible, setChapterOutlineListVisible] = useState(false)
  const [editingChapterOutline, setEditingChapterOutline] = useState<{
    outlineId?: number
    globalChapterNumber?: number
    chapterInVolume?: number
    volumeNumber?: number
    direction: string
    foreshadowAction?: string
    foreshadowDetail?: string
    status?: string
    // 兼容字段：keyPlotPoints 作为剧情方向来源
    keyPlotPoints?: string
    emotionalTone?: string
    subplot?: string
    antagonism?: string
  } | null>(null)

  // 章纲缺失提醒弹窗状态
  const [outlineMissingModalVisible, setOutlineMissingModalVisible] = useState(false)
  // 标记提醒弹窗的来源：'generate' 从生成按钮进入（优先引导卷规划并保留“继续生成”），'outline' 从章纲按钮进入（直接引导生成细纲）
  const [outlineMissingSource, setOutlineMissingSource] = useState<'generate' | 'outline'>('generate')
  const [outlineGenerateModalVisible, setOutlineGenerateModalVisible] = useState(false)
  const [isGeneratingOutline, setIsGeneratingOutline] = useState(false)
  const [outlineGenerateProgress, setOutlineGenerateProgress] = useState<string>('')
  const [outlineGeneratePercent, setOutlineGeneratePercent] = useState<number>(0)
  const [outlineBatchSize, setOutlineBatchSize] = useState<number>(5)
  const [outlineReminderInfo, setOutlineReminderInfo] = useState<{
    volumeId?: number
    lastOutlineChapterInVolume: number
    currentChapterInVolume?: number
    totalChapters?: number
  } | null>(null)
  const [profileGenerateModalVisible, setProfileGenerateModalVisible] = useState(false)
  const [profileGenerateMode, setProfileGenerateMode] = useState<'replace' | 'append'>('replace')
  const [profileAppendCount, setProfileAppendCount] = useState(3)
  const [profileGenerationRequirement, setProfileGenerationRequirement] = useState('')
  const [outlineGenerationRequirement, setOutlineGenerationRequirement] = useState('')
  const [planningVolumeId, setPlanningVolumeId] = useState<number | null>(null)
  const [manualPlanningVolumeId, setManualPlanningVolumeId] = useState<number | null>(null)
  const [isGeneratingNextVolume, setIsGeneratingNextVolume] = useState(false)
  const [nextVolumeComplete, setNextVolumeComplete] = useState(false)
  const [nextVolumeGenerationStatus, setNextVolumeGenerationStatus] = useState('')
  const [nextVolumeBlueprintModalVisible, setNextVolumeBlueprintModalVisible] = useState(false)
  const [nextVolumeBlueprint, setNextVolumeBlueprint] = useState('')
  const [nextVolumeBlueprintEditing, setNextVolumeBlueprintEditing] = useState(false)
  const [nextVolumeIdea, setNextVolumeIdea] = useState('')
  const [nextVolumeSourceVolumeId, setNextVolumeSourceVolumeId] = useState<number | null>(null)
  const [nextVolumeConfirmVisible, setNextVolumeConfirmVisible] = useState(false)
  const [nextVolumePendingSourceVolumeId, setNextVolumePendingSourceVolumeId] = useState<number | null>(null)
  const [isSavingNextVolumeBlueprint, setIsSavingNextVolumeBlueprint] = useState(false)
  const nextVolumeStreamAbortRef = useRef<AbortController | null>(null)
  const nextVolumeGenerationRequestRef = useRef(0)
  const nextVolumeSourceRevisionRef = useRef('')
  const generateStreamAbortRef = useRef<AbortController | null>(null)
  const traceRemovalAbortRef = useRef<AbortController | null>(null)
  const traceSourceRef = useRef<{ id: number; type: string; content: string } | null>(null)
  const reviewStreamAbortRef = useRef<AbortController | null>(null)
  const outlineGenerateIntervalRef = useRef<number | null>(null)
  const outlineGenerateTimeoutRef = useRef<number | null>(null)

  const [continuationModalVisible, setContinuationModalVisible] = useState(false)
  const [continuationGenerating, setContinuationGenerating] = useState(false)
  const [continuationRequirement, setContinuationRequirement] = useState('')
  const [continuationOutput, setContinuationOutput] = useState('')
  const [continuationPhase, setContinuationPhase] = useState('')
  const [continuationSource, setContinuationSource] = useState<{
    chapterId: number
    position: number
    prefix: string
    suffix: string
    originalContent: string
  } | null>(null)
  const continuationAbortRef = useRef<AbortController | null>(null)
  const continuationGenerationRequestRef = useRef(0)
  const [continuationComplete, setContinuationComplete] = useState(false)

  useEffect(() => {
    return () => {
      nextVolumeStreamAbortRef.current?.abort()
      continuationAbortRef.current?.abort()
      generateStreamAbortRef.current?.abort()
      traceRemovalAbortRef.current?.abort()
      reviewStreamAbortRef.current?.abort()
      if (outlineGenerateIntervalRef.current !== null) {
        window.clearInterval(outlineGenerateIntervalRef.current)
        outlineGenerateIntervalRef.current = null
      }
      if (outlineGenerateTimeoutRef.current !== null) {
        window.clearTimeout(outlineGenerateTimeoutRef.current)
        outlineGenerateTimeoutRef.current = null
      }
    }
  }, [])
  const [profileCount, setProfileCount] = useState<number | null>(null)
  const [isGeneratingProfiles, setIsGeneratingProfiles] = useState(false)
  const [volumePlanningVisible, setVolumePlanningVisible] = useState(false)
  const [planningProfiles, setPlanningProfiles] = useState<VolumeCharacterProfile[]>([])
  const [planningProfilesLoading, setPlanningProfilesLoading] = useState(false)
  const [planningOutlinesLoading, setPlanningOutlinesLoading] = useState(false)
  const [profileDetailVisible, setProfileDetailVisible] = useState(false)
  const [profileSaving, setProfileSaving] = useState(false)
  const [isSyncingProfiles, setIsSyncingProfiles] = useState(false)
  const [profileDeletingId, setProfileDeletingId] = useState<number | null>(null)
  const [editingProfile, setEditingProfile] = useState<VolumeCharacterProfile | null>(null)
  const [outlineDetailVisible, setOutlineDetailVisible] = useState(false)
  const [outlineDetailLoading, setOutlineDetailLoading] = useState(false)
  const [detailProfile, setDetailProfile] = useState<VolumeCharacterProfile | null>(null)
  const [detailOutline, setDetailOutline] = useState<VolumeChapterOutline | null>(null)
  const [detailOutlineEditing, setDetailOutlineEditing] = useState(false)
  const [detailOutlineSaving, setDetailOutlineSaving] = useState(false)
  const [outlineDeletingId, setOutlineDeletingId] = useState<number | null>(null)
  const [editingDetailFields, setEditingDetailFields] = useState<Partial<VolumeChapterOutline>>({})
  // 重新生成细纲相关
  const [regenModalVisible, setRegenModalVisible] = useState(false)
  const [regenFrom, setRegenFrom] = useState<number>(1)
  const [regenTo, setRegenTo] = useState<number>(10)
  const [isRegenerating, setIsRegenerating] = useState(false)

  // AI审稿相关状态
  const [outlineTaskModel, setOutlineTaskModel] = useState('')
  const [outlineTaskTemplate, setOutlineTaskTemplate] = useState<number>(0)
  const [traceTaskModel, setTraceTaskModel] = useState('')
  const [traceTaskTemplate, setTraceTaskTemplate] = useState<number>(0)
  const [reviewTaskModel, setReviewTaskModel] = useState('')
  const [reviewTaskTemplate, setReviewTaskTemplate] = useState<number>(0)
  const [reviewDrawerVisible, setReviewDrawerVisible] = useState(false)
  const [reviewResult, setReviewResult] = useState<string>('')
  const [reviewInput, setReviewInput] = useState('')
  const [isReviewing, setIsReviewing] = useState(false)

  // 导出相关状态
  const [exportVisible, setExportVisible] = useState(false)
  const [exportModalTab, setExportModalTab] = useState<'export' | 'import'>('export')

  // AI消痕相关状态
  const [traceRemovalDrawerVisible, setTraceRemovalDrawerVisible] = useState(false)
  const [processedContent, setProcessedContent] = useState<string>('')
  const [traceInput, setTraceInput] = useState('')
  const [isRemovingTrace, setIsRemovingTrace] = useState(false)
  const [traceMode, setTraceMode] = useState<TraceRemovalMode>('normal')
  const [traceResultComplete, setTraceResultComplete] = useState(false)

  const traceTargetId = editingType === 'chapter' ? selectedChapter?.id : selectedDocument?.id
  const traceTargetContent = (editingType === 'chapter' ? selectedChapter?.content : selectedDocument?.content) || ''

  const traceCacheKey = writingTraceDraftKey(novelIdNumber, editingType, traceTargetId, traceMode)
  const [traceLoadedKey, setTraceLoadedKey] = useState('')
  const traceDraftSnapshotRef = useRef<{ key: string; draft: WritingTraceDraft } | null>(null)
  useEffect(() => {
    const previous = traceDraftSnapshotRef.current
    if (previous) writeWritingTraceDraft(previous.key, previous.draft)
    traceDraftSnapshotRef.current = null
    traceRemovalAbortRef.current?.abort()
    traceRemovalAbortRef.current = null
    const cached = readWritingTraceDraft(traceCacheKey)
    const sameTarget = previous?.key.slice(0, previous.key.lastIndexOf('.')) === traceCacheKey.slice(0, traceCacheKey.lastIndexOf('.'))
    const resultMatchesChapter = !cached?.source || cached.source.content === traceTargetContent
    const cachedResult = resultMatchesChapter ? cached?.result || '' : ''
    traceSourceRef.current = cachedResult ? cached?.source || null : null
    setIsRemovingTrace(false)
    setProcessedContent(cachedResult)
    setTraceInput((cachedResult ? cached?.input : undefined) ?? (sameTarget ? previous?.draft.input : undefined) ?? traceTargetContent)
    setTraceResultComplete(!!cachedResult && cached?.complete === true)
    setTraceTaskModel(cached?.model || '')
    setTraceTaskTemplate(cached?.templateId || 0)
    setTraceLoadedKey(traceCacheKey)
  }, [traceCacheKey])

  useEffect(() => {
    if (!traceCacheKey || traceLoadedKey !== traceCacheKey) return
    const snapshot = { key: traceCacheKey, draft: {
      input: traceInput, result: processedContent, complete: traceResultComplete,
      model: traceTaskModel, templateId: traceTaskTemplate,
      source: traceSourceRef.current, updatedAt: Date.now(),
    } }
    traceDraftSnapshotRef.current = snapshot
    const timer = window.setTimeout(() => writeWritingTraceDraft(snapshot.key, snapshot.draft), 350)
    return () => window.clearTimeout(timer)
  }, [traceCacheKey, traceLoadedKey, traceInput, processedContent, traceResultComplete, traceTaskModel, traceTaskTemplate])

  useEffect(() => {
    const persist = () => {
      const snapshot = traceDraftSnapshotRef.current
      if (snapshot) writeWritingTraceDraft(snapshot.key, snapshot.draft)
    }
    window.addEventListener('pagehide', persist)
    window.addEventListener('beforeunload', persist)
    return () => {
      persist()
      window.removeEventListener('pagehide', persist)
      window.removeEventListener('beforeunload', persist)
    }
  }, [])

  // 概要相关状态
  const [summaryDrawerVisible, setSummaryDrawerVisible] = useState(false)
  const [summaryLoading, setSummaryLoading] = useState(false)
  const [summaryGenerating, setSummaryGenerating] = useState(false)
  const [summaryData, setSummaryData] = useState<SummaryViewData | null>(null)
  const [graphModalVisible, setGraphModalVisible] = useState(false)
  const [inspirationModalVisible, setInspirationModalVisible] = useState(false)
  const [agentSkills, setAgentSkills] = useState<AgentSkill[]>([])
  const [selectedAgentSkillIds, setSelectedAgentSkillIds] = useState<number[]>([])
  const [agentRuns, setAgentRuns] = useState<AgentRun[]>([])
  const [activeAgentRun, setActiveAgentRun] = useState<AgentRun | null>(null)
  const [agentThreadRunIds, setAgentThreadRunIds] = useState<number[] | null>(null)
  const [agentRequest, setAgentRequest] = useState('')
  const [agentLoading, setAgentLoading] = useState(false)
  const [agentGenerationView, setAgentGenerationView] = useState<{
    visible: boolean
    collapsed: boolean
    targetChapterNumber: number | null
    request: string
  }>({
    visible: false,
    collapsed: false,
    targetChapterNumber: null,
    request: '',
  })
  const activeAgentRunRef = useRef<AgentRun | null>(null)
  const agentStreamAbortRef = useRef<AbortController | null>(null)

  useEffect(() => {
    activeAgentRunRef.current = activeAgentRun
  }, [activeAgentRun])

  const upsertAgentRun = useCallback((run: AgentRun) => {
    setActiveAgentRun(run.status === 'running' ? run : null)
    activeAgentRunRef.current = run.status === 'running' ? run : null
    setAgentRuns((prev) => [run, ...prev.filter((item) => item.id !== run.id)].slice(0, 12))
  }, [])

  const stopAgentEventStream = useCallback(() => {
    if (agentStreamAbortRef.current) {
      agentStreamAbortRef.current.abort()
      agentStreamAbortRef.current = null
    }
  }, [])

  const refreshAgentWorkspaceTree = useCallback(async () => {
    if (!novelIdNumber) {
      return
    }
    try {
      const latestFolders = await getFoldersByNovelId(novelIdNumber)
      setFolders(latestFolders)

      const targetFolders = latestFolders.filter((folder) => folder.id !== -999)
      const results = await Promise.allSettled(
        targetFolders.map((folder) => getDocumentsByFolder(folder.id))
      )

      const nextDocumentsMap: Record<number, NovelDocument[]> = {}
      targetFolders.forEach((folder, index) => {
        const result = results[index]
        if (result.status === 'fulfilled') {
          nextDocumentsMap[folder.id] = result.value
        }
      })
      setDocumentsMap(nextDocumentsMap)
    } catch (error) {
      console.warn('刷新 Agent 写入的工作区内容失败', error)
    }
  }, [novelIdNumber])

  const refreshAgentChangedChapters = useCallback(async () => {
    if (!novelIdNumber) {
      return
    }

    try {
      const latestChapters = await getChaptersByNovel(novelIdNumber)
      setChapters(latestChapters)

      const currentChapterNumber =
        editingType === 'chapter' ? selectedChapter?.chapterNumber ?? null : null
      if (currentChapterNumber) {
        const latestSelected = latestChapters.find((chapter) => chapter.chapterNumber === currentChapterNumber)
        if (latestSelected?.id) {
          const detail = await getChapterById(latestSelected.id)
          setSelectedChapter(detail)
          setSelectedTreeKey(`chapter-${latestSelected.id}`)
        }
      }
    } catch (error) {
      console.warn('刷新 Agent 生成的章节失败', error)
    }
  }, [editingType, novelIdNumber, selectedChapter?.chapterNumber])

  useEffect(() => {
    return () => {
      stopAgentEventStream()
    }
  }, [stopAgentEventStream])

  useEffect(() => {
    if (!isAgentDisabled) {
      return
    }

    stopAgentEventStream()
    setActiveAgentRun(null)
    activeAgentRunRef.current = null
    setAgentRuns([])
    setAgentThreadRunIds([])
    setAgentRequest('')
    setAgentLoading(false)
    setAgentGenerationView({
      visible: false,
      collapsed: false,
      targetChapterNumber: null,
      request: '',
    })
  }, [isAgentDisabled, stopAgentEventStream])

  const scheduleAIOutputFlush = useCallback((content: string) => {
    pendingAiOutputRef.current = content

    if (aiOutputFlushTimerRef.current !== null) {
      return
    }

    aiOutputFlushTimerRef.current = window.setTimeout(() => {
      aiOutputFlushTimerRef.current = null
      setAIOutput(pendingAiOutputRef.current)
    }, 48)
  }, [])

  const flushAIOutput = useCallback((content: string) => {
    pendingAiOutputRef.current = content

    if (aiOutputFlushTimerRef.current !== null) {
      clearTimeout(aiOutputFlushTimerRef.current)
      aiOutputFlushTimerRef.current = null
    }

    setAIOutput(content)
  }, [])

  useEffect(() => {
    return () => {
      if (aiOutputFlushTimerRef.current !== null) {
        clearTimeout(aiOutputFlushTimerRef.current)
      }
    }
  }, [])

  useEffect(() => {
    if (!novelIdNumber) {
      return
    }

    const preferences = readWritingStudioPreferences(novelIdNumber)
    const rawTemplateId = new URLSearchParams(location.search).get('templateId')
    const queryTemplateId = rawTemplateId ? Number(rawTemplateId) : NaN
    const resolvedStyleId = Number.isFinite(queryTemplateId) && queryTemplateId > 0
      ? queryTemplateId
      : (preferences.writingStyleId ?? null)

    if (Number.isFinite(queryTemplateId) && queryTemplateId > 0 && preferences.writingStyleId !== queryTemplateId) {
      writeWritingStudioPreferences(novelIdNumber, {
        ...preferences,
        writingStyleId: queryTemplateId,
      })
    }

    isApplyingStudioPreferencesRef.current = true
    setSelectedModel(preferences.selectedModel ?? '')
    setWritingStyleId(resolvedStyleId)
    setTemperature(preferences.temperature ?? 1.0)
    setBatchGenerationEnabled(preferences.batchGenerationEnabled === true)
  }, [location.search, novelIdNumber])

  const loadAgentData = useCallback(async () => {
    if (!novelIdNumber || isAgentDisabled) {
      return
    }
    try {
      const runSummaries = await agentRunService.list(novelIdNumber, 12)
      const runs = await Promise.all(
        runSummaries.map(async (run) => {
          if (run.events || run.artifacts) {
            return run
          }
          try {
            return await agentRunService.get(run.id)
          } catch (error) {
            console.warn('加载 Agent 对话详情失败', error)
            return run
          }
        })
      )
      let skills: AgentSkill[] = []
      if (!hasInitialized.current[`agent-skills-${novelIdNumber}`]) {
        skills = await agentSkillService.list()
        hasInitialized.current[`agent-skills-${novelIdNumber}`] = true
      } else {
        skills = agentSkills
      }
      if (skills !== agentSkills) {
        setAgentSkills(skills)
      }
      setAgentRuns(runs)
      setAgentThreadRunIds((prev) => {
        if (prev !== null) {
          return prev
        }
        const runningRun = runs.find((item) => item.status === 'running')
        const firstRun = runningRun || runs[0]
        return firstRun ? [firstRun.id] : []
      })
      setActiveAgentRun((prev) => {
        const runningRun = runs.find((item) => item.status === 'running')
        if (runningRun) {
          activeAgentRunRef.current = runningRun
          return runningRun
        }
        if (prev?.status === 'running') {
          const latestPrev = runs.find((item) => item.id === prev.id)
          if (latestPrev) {
            activeAgentRunRef.current = latestPrev
            return latestPrev
          }
        }
        activeAgentRunRef.current = null
        return null
      })
    } catch (error) {
      console.error('加载 Agent 数据失败', error)
    }
  }, [agentSkills, isAgentDisabled, novelIdNumber])

  const subscribeAgentRun = useCallback((runId: number) => {
    if (isAgentDisabled) {
      return
    }
    stopAgentEventStream()
    const controller = new AbortController()
    agentStreamAbortRef.current = controller

    void agentRunService.streamEvents(
      runId,
      {
        onRun: upsertAgentRun,
        onDone: (run) => {
          upsertAgentRun(run)
          agentStreamAbortRef.current = null
          void loadAgentData()
          void refreshAgentWorkspaceTree()
          void refreshAgentChangedChapters()
        },
        onError: (error) => {
          if (!controller.signal.aborted) {
            agentStreamAbortRef.current = null
            console.warn('Agent 事件流失败，回退到轮询刷新:', error)
            void loadAgentData()
          }
        },
      },
      controller.signal
    ).catch((error) => {
      if (error?.name !== 'AbortError') {
        agentStreamAbortRef.current = null
        console.warn('Agent 事件流连接失败:', error)
      }
    })
  }, [isAgentDisabled, loadAgentData, refreshAgentChangedChapters, refreshAgentWorkspaceTree, stopAgentEventStream, upsertAgentRun])

  useEffect(() => {
    if (isAgentDisabled) {
      return
    }
    if (activeAgentRun?.id && activeAgentRun.status === 'running' && !agentStreamAbortRef.current) {
      subscribeAgentRun(activeAgentRun.id)
    }
  }, [activeAgentRun?.id, activeAgentRun?.status, isAgentDisabled, subscribeAgentRun])

  useEffect(() => {
    void loadAgentData()
  }, [loadAgentData])

  useEffect(() => {
    if (!novelIdNumber) {
      return
    }

    if (isApplyingStudioPreferencesRef.current) {
      const preferences = readWritingStudioPreferences(novelIdNumber)
      const matchesStoredPreferences =
        (preferences.selectedModel ?? '') === selectedModel &&
        (preferences.writingStyleId ?? null) === writingStyleId &&
        (preferences.temperature ?? 1.0) === temperature
        && (preferences.batchGenerationEnabled === true) === batchGenerationEnabled

      if (!matchesStoredPreferences) {
        return
      }

      isApplyingStudioPreferencesRef.current = false
      return
    }

    writeWritingStudioPreferences(novelIdNumber, {
      selectedModel,
      writingStyleId,
      temperature,
      batchGenerationEnabled,
    })
  }, [batchGenerationEnabled, novelIdNumber, selectedModel, temperature, writingStyleId])

  useEffect(() => {
    let cancelled = false

    const loadInitialData = async () => {
      if (!novelIdNumber) return

      try {
        setLoading(true)
        // 同时加载章节、文件夹、参考文件、卷蓝图、小说信息等
        const [chapterList, folderList, referenceList, history, generatorList, volumeList, novel] = await Promise.all([
          getChaptersByNovel(novelIdNumber),
          getFoldersByNovelId(novelIdNumber),
          getReferenceFiles(novelIdNumber),
          getAIConversations(novelIdNumber),
          getAllGenerators(),
          novelVolumeService.getVolumesByNovelId(novelIdNumber.toString()),
          novelService.getNovelById(novelIdNumber).catch((e) => {
            console.warn('获取小说信息失败', e)
            return null
          }),
        ])
        if (cancelled) return

        if (novel) {
          setNovelTitle(novel.title)
        }

        // 如果没有文件夹或章节，初始化默认结构与第一章（使用 ref 防止重复调用）
        let finalFolders = folderList
        let finalChapters = chapterList
        const studioInitKey = `studio-${novelIdNumber}`
        const needsStudioInit =
          !folderList ||
          folderList.length === 0 ||
          !chapterList ||
          chapterList.length === 0
        if (needsStudioInit && !hasInitialized.current[studioInitKey]) {
          hasInitialized.current[studioInitKey] = true
          console.log('开始初始化写作工作室...')
          try {
            // 已有章节的作品允许保留空目录，避免删除全部文件夹后重新生成。
            if ((!folderList || folderList.length === 0) && (!chapterList || chapterList.length === 0)) {
              await initDefaultFolders(novelIdNumber)
              if (cancelled) return
              finalFolders = await getFoldersByNovelId(novelIdNumber)
            }

            if (!chapterList || chapterList.length === 0) {
              finalChapters = await getChaptersByNovel(novelIdNumber)
              if (cancelled) return
              if (!finalChapters || finalChapters.length === 0) {
                try {
                  await createChapter(novelIdNumber, {
                    title: '新章节1',
                    content: '',
                    chapterNumber: 1,
                  })
                } catch (createError: any) {
                  const errorMessage = String(createError?.message || createError?.response?.data?.message || '')
                  if (!errorMessage.includes('章节编号已存在')) {
                    throw createError
                  }
                }
                finalChapters = await getChaptersByNovel(novelIdNumber)
              }
            }
            if (cancelled) return
            console.log('初始化完成，文件夹数量:', finalFolders.length, '章节数量:', finalChapters.length)
          } catch (err: any) {
            console.error('初始化写作工作室失败', err)
            hasInitialized.current[studioInitKey] = false
          }
        }
        if (cancelled) return

        setChapters(finalChapters)
        setFolders(finalFolders)
        setReferenceFiles(referenceList)
        setAIHistory(history)
        setGenerators(generatorList)
        setVolumes(volumeList || [])
        if (volumeList && volumeList.length > 0) {
          const sortedVolumes = [...volumeList].sort((a, b) => {
            const aStart = Number((a as any).chapterStart ?? 0)
            const bStart = Number((b as any).chapterStart ?? 0)
            if (aStart !== bStart) return aStart - bStart
            return Number((a as any).volumeNumber ?? 0) - Number((b as any).volumeNumber ?? 0)
          })
          const latestChapterNumber = finalChapters && finalChapters.length > 0
            ? Math.max(...finalChapters.map((chapter) => Number(chapter.chapterNumber || 0)))
            : 0
          const matchedInitialVolume = initialVolumeId > 0
            ? sortedVolumes.find((volume) => Number(volume.id) === initialVolumeId)
            : null
          const persistedActiveVolume = readWritingActiveVolumeId(novelIdNumber)
          const matchedPersistedVolume = persistedActiveVolume
            ? sortedVolumes.find((volume) => Number(volume.id) === persistedActiveVolume)
            : null
          const matchedChapterVolume = latestChapterNumber > 0
            ? sortedVolumes.find((volume) => {
              const start = Number((volume as any).chapterStart)
              const end = Number((volume as any).chapterEnd)
              return Number.isFinite(start) && Number.isFinite(end) && latestChapterNumber >= start && latestChapterNumber <= end
            })
            : null
          const inProgressVolume = sortedVolumes.find((volume) => volume.status === 'IN_PROGRESS')
          const completedChapterVolume = matchedChapterVolume?.status === 'COMPLETED'
            ? sortedVolumes.find((volume) => Number(volume.volumeNumber || 0) > Number(matchedChapterVolume.volumeNumber || 0))
            : null
          const activeVolume = matchedInitialVolume
            || matchedPersistedVolume
            || inProgressVolume
            || completedChapterVolume
            || matchedChapterVolume
            || sortedVolumes[0]
          setCurrentVolume(activeVolume)
          saveWritingActiveVolumeId(novelIdNumber, activeVolume.id)
          setChapterOutlineVolumeId(Number(activeVolume.id))
          setPlanningVolumeId(Number(activeVolume.id))

          // A next volume may have been created by an older flow without a
          // placeholder chapter. Create its first empty chapter on reload so
          // the left tree and the active volume remain aligned.
          const activeChapterStart = Number(activeVolume.chapterStart)
          const entryChapter = initialChapterNumber > latestChapterNumber && initialChapterNumber >= activeChapterStart && initialChapterNumber <= Number(activeVolume.chapterEnd)
            ? initialChapterNumber : activeChapterStart
          if (entryChapter > latestChapterNumber && !finalChapters.some((chapter) => Number(chapter.chapterNumber) === entryChapter)) {
            try {
              const placeholderChapter = await createChapter(novelIdNumber, {
                title: `新章节${entryChapter}`,
                content: '',
                chapterNumber: entryChapter,
              })
              if (cancelled) return
              finalChapters = [...finalChapters, placeholderChapter]
              setChapters(finalChapters)
            } catch (placeholderError: any) {
              const errorMessage = String(placeholderError?.message || '')
              if (errorMessage.includes('章节编号已存在')) {
                try {
                  finalChapters = await getChaptersByNovel(novelIdNumber)
                  if (cancelled) return
                  setChapters(finalChapters)
                } catch (refreshPlaceholderError) {
                  console.warn('刷新已有下一卷起始章节失败', refreshPlaceholderError)
                }
              } else {
                console.warn('刷新时创建下一卷起始空章节失败', placeholderError)
              }
            }
          }
        }
        if (cancelled) return
        writingSearch.clear()

        // 自动加载最新的章节
        if (finalChapters && finalChapters.length > 0) {
          try {
            const sortedChapters = [...finalChapters].sort((a, b) => (b.chapterNumber || 0) - (a.chapterNumber || 0))
            const latestChapter = sortedChapters[0]
            const detail = await getChapterById(latestChapter.id)
            if (cancelled) return
            setSelectedChapter(detail)
            setEditingType('chapter')
            setSelectedTreeKey(`chapter-${latestChapter.id}`)
            console.log('自动加载最新章节:', latestChapter.title)
          } catch (err) {
            console.warn('自动加载章节失败', err)
          }
        }

        // 预加载所有文件夹的文档，确保 FileTree 能正确显示内容
        loadAllFoldersDocuments(finalFolders)
      } catch (error: any) {
        if (!cancelled) {
          message.error(error?.message || '加载数据失败')
        }
      } finally {
        if (!cancelled) {
          setLoading(false)
        }
      }
    }

    loadInitialData()

    return () => {
      cancelled = true
    }
  }, [initialVolumeId, initialChapterNumber, novelIdNumber])

  const loadFullNovelOutline = async () => {
    if (!novelIdNumber) return
    setNovelOutlineLoading(true)
    try {
      const result = await novelOutlineService.getOutlineByNovelId(String(novelIdNumber))
      const content = result?.plotStructure || result?.outline || ''
      setNovelOutlineContent(content)
      setNovelOutlineDraft(content)
      setEditingNovelOutline(false)
    } catch (error: any) {
      console.error('加载全书大纲失败:', error)
      message.error(formatAIErrorMessage(error))
    } finally {
      setNovelOutlineLoading(false)
    }
  }

  const handleSaveFullNovelOutline = async () => {
    if (!novelIdNumber) return
    const content = novelOutlineDraft.trim()
    if (!content) {
      message.warning('全书大纲不能为空')
      return
    }

    setNovelOutlineSaving(true)
    try {
      await novelOutlineService.updateOutline(String(novelIdNumber), content)
      setNovelOutlineContent(content)
      setNovelOutlineDraft(content)
      setEditingNovelOutline(false)
      message.success('全书大纲已保存')
    } catch (error: any) {
      console.error('保存全书大纲失败:', error)
      message.error(formatAIErrorMessage(error))
    } finally {
      setNovelOutlineSaving(false)
    }
  }

  const closeNovelOutlineModal = () => {
    setNovelOutlineDraft(novelOutlineContent)
    setEditingNovelOutline(false)
    setNovelOutlineModalVisible(false)
  }

  // 加载卷大纲
  const loadVolumeOutline = async () => {
    if (!novelIdNumber) return
    setVolumeOutlineLoaded(false)
    try {
      const volumeList = await novelVolumeService.getVolumesByNovelId(novelIdNumber.toString())
      if (volumeList && volumeList.length > 0) {
        const sortedVolumes = sortVolumesByRange(volumeList)
        setVolumes(sortedVolumes)
        const persistedId = readWritingActiveVolumeId(novelIdNumber)
        const activeVolume = sortedVolumes.find((volume) => Number(volume.id) === Number(currentVolume?.id))
          || sortedVolumes.find((volume) => Number(volume.id) === Number(persistedId))
          || sortedVolumes.find((volume) => volume.status === 'IN_PROGRESS')
          || sortedVolumes[0]
        setCurrentVolume(activeVolume)
        saveWritingActiveVolumeId(novelIdNumber, activeVolume.id)
        setVolumeOutlineLoaded(true)
      } else {
        message.warning('暂无卷信息')
      }
    } catch (error: any) {
      console.error('加载卷大纲失败:', error)
      message.error(formatErrorMessage(error, '加载卷大纲失败，请稍后重试'))
    }
  }

  // 保存卷大纲
  const handleSaveVolumeOutline = async (volume: NovelVolume, content: string) => {
    if (!volumeOutlineLoaded) return
    setOutlineLoading(true)
    try {
      await api.put(`/volumes/${volume.id}`, {
        contentOutline: content
      })
      setVolumes((previous) => previous.map((item) => (
        Number(item.id) === Number(volume.id) ? { ...item, contentOutline: content } : item
      )))
      message.success('卷大纲已保存')
    } catch (error: any) {
      console.error('保存卷大纲失败:', error)
      message.error(formatErrorMessage(error, '保存卷大纲失败，请稍后重试'))
    } finally {
      setOutlineLoading(false)
    }
  }



  const syncChapterSummaryState = (chapterId: number, summary: string) => {
    setSelectedChapter((prev) => {
      if (!prev || prev.id !== chapterId) {
        return prev
      }

      return {
        ...prev,
        summary,
      }
    })

    setChapters((prev) =>
      prev.map((chapter) =>
        chapter.id === chapterId
          ? {
              ...chapter,
              summary,
            }
          : chapter
      )
    )
  }

  const loadSummary = async () => {
    setSummaryLoading(true)
    try {
      if (editingType === 'document') {
        if (!selectedDocument) {
          message.warning('请先选择一个文档')
          setSummaryData(null)
          return
        }

        setSummaryData({
          mode: 'document',
          title: selectedDocument.title || '当前文档',
          wordCount: String(selectedDocument.content || '').replace(/\s+/g, '').length,
          updatedAt: selectedDocument.updatedAt || selectedDocument.createdAt || '',
          preview: (selectedDocument.content || '').trim(),
          message: '当前“概要”仅支持章节内容。请切换到章节后使用。',
        })
        return
      }

      if (!selectedChapter?.id) {
        message.warning('请先选择一个章节')
        setSummaryData(null)
        return
      }

      const summaryResult = await getChapterSummaryById(selectedChapter.id)
      if (editingTypeRef.current !== 'chapter' || selectedChapterRef.current?.id !== selectedChapter.id) return
      const chapterWithSummary = {
        ...selectedChapter,
        summary: summaryResult.summary || '',
      }

      syncChapterSummaryState(selectedChapter.id, chapterWithSummary.summary)
      setSummaryData(buildChapterSummaryViewData(chapterWithSummary))
    } catch (error: any) {
      console.error('加载概要失败:', error)
      message.error(error?.message || '加载概要失败')
      setSummaryData(null)
    } finally {
      setSummaryLoading(false)
    }
  }

  const handleGenerateSummary = async () => {
    if (editingType !== 'chapter' || !selectedChapter?.id) {
      message.warning('概要仅支持章节')
      return
    }

    if (!selectedChapter.content || !selectedChapter.content.trim()) {
      message.warning('当前章节没有内容，无法生成概要')
      return
    }

    setSummaryGenerating(true)
    try {
      if (!await flushPendingSaves()) return
      const result: any = await api.post(`/chapters/${selectedChapter.id}/summarize`, withAIConfig({}))
      let latestSummary = typeof result?.summary === 'string' ? result.summary : ''

      if (!latestSummary.trim()) {
        const summaryResult = await getChapterSummaryById(selectedChapter.id)
        latestSummary = summaryResult.summary || ''
      }

      syncChapterSummaryState(selectedChapter.id, latestSummary)
      if (editingTypeRef.current !== 'chapter' || selectedChapterRef.current?.id !== selectedChapter.id) return

      const chapterWithSummary = {
        ...selectedChapter,
        summary: latestSummary,
      }

      setSummaryData(
        buildChapterSummaryViewData(chapterWithSummary, {
          characterCount: Number(result?.characterCount ?? 0),
          eventCount: Number(result?.eventCount ?? 0),
          message: result?.message || '章节概要完成',
        })
      )

      message.success(result?.message || '章节概要完成')
    } catch (error: any) {
      console.error('生成概要失败:', error)
      message.error(formatErrorMessage(error, '生成概要失败，请稍后重试'))
    } finally {
      setSummaryGenerating(false)
    }
  }

  const findVolumeForChapter = (chapterNumber: number | null): NovelVolume | null => {
    if (!chapterNumber) {
      return currentVolume || null
    }

    // Resolve ownership separately from the planned chapter count. The latest
    // unclosed volume can receive further outline batches beyond that target.
    const candidates = [...(volumes || [])]
    if (currentVolume && !candidates.some((volume) => Number(volume.id) === Number(currentVolume.id))) {
      candidates.push(currentVolume)
    }
    return resolveChapterWritingVolume(chapterNumber, candidates)
  }

  const resolveTotalChaptersInVolume = (volume: NovelVolume | null): number | null => {
    if (!volume) return null
    const start = Number((volume as any).chapterStart)
    const end = Number((volume as any).chapterEnd)
    if (Number.isFinite(start) && Number.isFinite(end) && end >= start) {
      return end - start + 1
    }
    const count = Number((volume as any).chapterCount)
    if (Number.isFinite(count) && count > 0) return count
    return null
  }

  const sortVolumesByRange = useCallback((volumeList: NovelVolume[]): NovelVolume[] => {
    return [...volumeList].sort((a, b) => {
      const startA = Number((a as any).chapterStart ?? 0)
      const startB = Number((b as any).chapterStart ?? 0)
      if (startA !== startB) return startA - startB
      const numA = Number((a as any).volumeNumber ?? 0)
      const numB = Number((b as any).volumeNumber ?? 0)
      return numA - numB
    })
  }, [])

  const findNextVolume = useCallback((volumeId: number, volumeList: NovelVolume[]): NovelVolume | null => {
    const sorted = sortVolumesByRange(volumeList)
    const index = sorted.findIndex((item) => Number(item.id) === Number(volumeId))
    if (index < 0 || index + 1 >= sorted.length) {
      return null
    }
    return sorted[index + 1] || null
  }, [sortVolumesByRange])

  const resolveWritingVolume = (): NovelVolume | null => {
    const candidateId = manualPlanningVolumeId || planningVolumeId || chapterOutlineVolumeId || currentVolume?.id
    if (candidateId) {
      const matched = volumes.find((volume) => Number(volume.id) === Number(candidateId))
      if (matched) return matched
    }
    return currentVolume || sortVolumesByRange(volumes)[0] || null
  }

  const volumeHasWrittenContent = (volume: NovelVolume): boolean => {
    const start = Number(volume.chapterStart)
    const end = Number(volume.chapterEnd)
    const inRange = (chapterNumber: number | null | undefined) => {
      const number = Number(chapterNumber || 0)
      return Number.isFinite(number) && number >= start && (end <= 0 || number <= end)
    }
    return chapters.some((chapter) => inRange(chapter.chapterNumber) && (
      Number(chapter.wordCount || 0) > 0 || Boolean(String(chapter.content || '').trim())
    )) || Boolean(
      selectedChapter
      && inRange(selectedChapter.chapterNumber)
      && (Number(selectedChapter.wordCount || 0) > 0 || Boolean(String(selectedChapter.content || '').trim()))
    )
  }

  const activateVolumeAndPrepareChapter = async (volume: NovelVolume, selectStartChapter = true) => {
    const volumeId = Number(volume.id)
    if (!Number.isFinite(volumeId) || volumeId <= 0) return

    saveWritingActiveVolumeId(novelIdNumber, volumeId)
    setCurrentVolume(volume)
    setManualPlanningVolumeId(volumeId)
    setPlanningVolumeId(volumeId)
    setChapterOutlineVolumeId(volumeId)
    setOutlineReminderInfo(null)

    if (!selectStartChapter || !novelIdNumber) return
    const chapterStart = Number(volume.chapterStart)
    if (!Number.isFinite(chapterStart) || chapterStart <= 0) return

    let startChapter = chapters.find((chapter) => Number(chapter.chapterNumber) === chapterStart) || null
    if (!startChapter) {
      try {
        startChapter = await createChapter(novelIdNumber, {
          title: `新章节${chapterStart}`,
          content: '',
          chapterNumber: chapterStart,
        })
        setChapters((previous) => {
          if (previous.some((chapter) => Number(chapter.chapterNumber) === chapterStart)) return previous
          return [...previous, startChapter!].sort((a, b) => Number(a.chapterNumber || 0) - Number(b.chapterNumber || 0))
        })
      } catch (error: any) {
        const errorMessage = String(error?.message || '')
        if (!errorMessage.includes('章节编号已存在')) {
          console.warn('创建下一卷起始空章节失败，继续使用卷状态', error)
        }
        try {
          const latestChapters = await getChaptersByNovel(novelIdNumber)
          setChapters(latestChapters)
          startChapter = latestChapters.find((chapter) => Number(chapter.chapterNumber) === chapterStart) || null
        } catch (refreshError) {
          console.warn('刷新下一卷起始章节失败', refreshError)
        }
      }
    }

    if (!startChapter) return
    try {
      const detail = await getChapterById(startChapter.id)
      setSelectedChapter(detail)
    } catch {
      setSelectedChapter(startChapter)
    }
    setSelectedDocument(null)
    setEditingType('chapter')
    setSelectedTreeKey(`chapter-${startChapter.id}`)
  }

  useEffect(() => {
    setManualPlanningVolumeId(null)
  }, [editingType, selectedChapter?.id, selectedChapter?.chapterNumber])

  useEffect(() => {
    try {
      localStorage.setItem('outlineBatchSize', String(outlineBatchSize))
    } catch (e) {
      // ignore
    }
  }, [outlineBatchSize])

  useEffect(() => {
    let cancelled = false

    const refreshPlanningStatus = async () => {
      if (!novelIdNumber || editingType !== 'chapter' || !selectedChapter?.chapterNumber) {
        setOutlineReminderInfo(null)
        return
      }

      let volumeList = volumes
      if (!volumeList || volumeList.length === 0) {
        try {
          volumeList = await novelVolumeService.getVolumesByNovelId(novelIdNumber.toString())
          if (cancelled) return
          setVolumes(volumeList)
        } catch (error) {
          console.warn('加载卷列表失败，无法刷新细纲提醒', error)
          return
        }
      }

      const volumeForChapter = volumeList.find(volume => Number(volume.id) === Number(manualPlanningVolumeId))
        || resolveChapterWritingVolume(selectedChapter.chapterNumber, volumeList)
      if (!volumeForChapter) {
        setOutlineReminderInfo(null)
        return
      }

      const volumeId = Number(volumeForChapter.id)
      setCurrentVolume(volumeForChapter)
      saveWritingActiveVolumeId(novelIdNumber, volumeId)
      setPlanningVolumeId(volumeId)
      setChapterOutlineVolumeId(volumeId)

      const [outlineResult, profileResult] = await Promise.allSettled([
        getChapterOutlinesByVolume(volumeId, true),
        getVolumeCharacterProfiles(volumeId),
      ])
      if (cancelled) return

      let outlineList: VolumeChapterOutline[] = []
      if (outlineResult.status === 'fulfilled') {
        outlineList = outlineResult.value
      } else {
        console.warn('获取细纲列表失败，继续写作流程', outlineResult.reason)
      }
      setChapterOutlineList(outlineList)

      const volumeStart = Number((volumeForChapter as any).chapterStart ?? 1)
      const currentCiv = selectedChapter.chapterNumber - volumeStart + 1
      const totalChapters = resolveTotalChaptersInVolume(volumeForChapter)
      if (currentCiv < 1 || (totalChapters != null && currentCiv > totalChapters)) {
        // The selected chapter is outside this volume. Do not display a
        // misleading progress fraction while volume data catches up.
        setOutlineReminderInfo(null)
        return
      }
      outlineList = normalizeVolumePlanningOutlines(volumeForChapter, outlineList)
      const lastOutlineCiv = outlineList.reduce((max, item) => {
        const civ = Number(item.chapterInVolume ?? 0)
        return civ > max ? civ : max
      }, 0)

      setOutlineReminderInfo({
        volumeId,
        lastOutlineChapterInVolume: lastOutlineCiv,
        currentChapterInVolume: currentCiv,
        totalChapters: totalChapters ?? undefined,
      })

      if (profileResult.status === 'fulfilled') {
        setProfileCount(profileResult.value.count ?? 0)
      } else {
        console.warn('获取本卷人设失败', profileResult.reason)
      }
    }

    refreshPlanningStatus()

    return () => {
      cancelled = true
    }
  }, [novelIdNumber, editingType, selectedChapter?.chapterNumber, volumes, isGeneratingOutline, manualPlanningVolumeId])




  const buildKeyPlotPointsPayload = (rawText?: string): string | undefined => {
    if (!rawText) return undefined
    const trimmed = rawText.trim()
    if (!trimmed) return undefined
    if (trimmed.startsWith('[') || trimmed.startsWith('{') || trimmed.startsWith('"')) {
      try {
        JSON.parse(trimmed)
        return trimmed
      } catch (error) {
        // fallthrough
      }
    }
    const lines = trimmed
      .split(/\r?\n+/)
      .map((line) => line.trim())
      .filter(Boolean)
    if (lines.length === 0) return undefined
    return JSON.stringify(lines)
  }















  const handleShowChapterOutline = async () => {
    if (!novelIdNumber) return
    if (editingType !== 'chapter' || !selectedChapter || selectedChapter.chapterNumber == null) {
      message.warning('请先在左侧选择一个章节')
      return
    }

    const chapterNumber = selectedChapter.chapterNumber

    setChapterOutlineLoading(true)
    try {
      let volumeList = volumes
      if (!volumeList || volumeList.length === 0) {
        volumeList = await novelVolumeService.getVolumesByNovelId(novelIdNumber.toString())
        setVolumes(volumeList)
      }

      const volumeForChapter = findVolumeForChapter(chapterNumber)
      const volumeId = volumeForChapter ? Number(volumeForChapter.id) : null
      setChapterOutlineVolumeId(volumeId)
      // 列表数据改为在点击“展开列表”按钮时按需加载，这里只确定所属卷

      // 当前章节章纲详情
      const res = await getChapterOutline(novelIdNumber, chapterNumber)
      console.log('📋 章纲数据:', res)
      if (res.hasOutline && res.outline) {
        console.log('🔮 伏笔字段:', {
          foreshadowAction: res.outline.foreshadowAction,
          foreshadowDetail: res.outline.foreshadowDetail
        })
        setEditingChapterOutline(mapOutlineToEditingForm(res.outline, chapterNumber))
      } else {
        // 章纲不存在，弹出提示询问是否生成（标记来源为 'outline'，不显示“继续生成”按钮）
        console.log('[章纲] 章纲不存在，弹出生成提示')
        setChapterOutlineLoading(false)
        setOutlineMissingSource('outline')
        setOutlineMissingModalVisible(true)
        return
      }

      // 此处不再单独维护显隐状态，由 editingChapterOutline / loading 状态驱动
    } catch (error: any) {
      console.error('加载章节章纲失败:', error)
      message.error(error?.message || '加载章节章纲失败')
    } finally {
      setChapterOutlineLoading(false)
    }
  }

  const handleSelectOutlineChapter = async (globalChapterNumber: number | undefined) => {
    if (!novelIdNumber || !globalChapterNumber) return

    setChapterOutlineLoading(true)
    try {
      const res = await getChapterOutline(novelIdNumber, globalChapterNumber)
      if (res.hasOutline && res.outline) {
        setEditingChapterOutline(mapOutlineToEditingForm(res.outline, globalChapterNumber))
      } else {
        message.info('该章节暂未生成章纲')
      }
    } catch (error: any) {
      console.error('切换章纲失败:', error)
      message.error(error?.message || '切换章纲失败')
    } finally {
      setChapterOutlineLoading(false)
    }
  }

  const handleSaveChapterOutline = async () => {
    if (!editingChapterOutline) {
      message.warning('没有可保存的章纲数据')
      return
    }

    // 新增章纲需要 volumeId，从当前卷获取
    if (!editingChapterOutline.outlineId) {
      // 新增模式
      if (!chapterOutlineVolumeId || !editingChapterOutline.globalChapterNumber) {
        message.warning('缺少所属卷或章节序号信息，暂时无法创建章纲')
        return
      }
    }
    const directionText = (editingChapterOutline.direction ?? '').trim()

    setChapterOutlineLoading(true)
    try {
      let result: VolumeChapterOutline

      if (editingChapterOutline.outlineId) {
        // 更新模式
        const payload = {
          direction: directionText,
          // 细纲已改为 direction 单字段纯文本；清空遗留的 keyPlotPoints，避免前端预览出现 JSON。
          keyPlotPoints: '',
          foreshadowAction: editingChapterOutline.foreshadowAction,
          foreshadowDetail: editingChapterOutline.foreshadowDetail,
        }
        result = await updateVolumeChapterOutline(
          editingChapterOutline.outlineId,
          payload
        )
        message.success('章纲已保存')
      } else {
        // 新增模式
        const payload = {
          novelId: novelIdNumber,
          volumeId: chapterOutlineVolumeId!,
          globalChapterNumber: editingChapterOutline.globalChapterNumber!,
          chapterInVolume: editingChapterOutline.chapterInVolume,
          volumeNumber: editingChapterOutline.volumeNumber,
          direction: directionText,
          foreshadowAction: editingChapterOutline.foreshadowAction,
          foreshadowDetail: editingChapterOutline.foreshadowDetail,
        }
        result = await createChapterOutline(payload)
        message.success('章纲已创建')
      }

      setEditingChapterOutline(mapOutlineToEditingForm(result))
    } catch (error: any) {
      console.error('保存章纲失败:', error)
      message.error(error?.message || '保存章纲失败')
    } finally {
      setChapterOutlineLoading(false)
    }
  }

  // 所有辅助文档（不包括章节）
  const allDocuments = useMemo(() => {
    return Object.values(documentsMap).flat()
  }, [documentsMap])

  const leftSidebarWidth = useMemo(() => {
    const adaptiveWidth = Math.round(viewportWidth * 0.17)
    return Math.min(Math.max(adaptiveWidth, 200), 240)
  }, [viewportWidth])

  const toolsSidebarWidth = useMemo(() => {
    const adaptiveWidth = Math.round(viewportWidth * 0.3)
    return Math.min(Math.max(adaptiveWidth, 340), 520)
  }, [viewportWidth])

  const shouldUseToolsDrawer = viewportWidth - leftSidebarWidth - toolsSidebarWidth < 600

  const toolsDrawerWidth = useMemo(() => {
    const adaptiveWidth = Math.min(Math.max(Math.round(viewportWidth * 0.42), 320), 420)
    return Math.min(adaptiveWidth, Math.max(viewportWidth - 24, 280))
  }, [viewportWidth])

  const aiHistoryItems = useMemo(
    () =>
      aiHistory.map((item) => ({
        id: item.id,
        content: item.assistantMessage,
        createdAt: item.createdAt,
      })),
    [aiHistory]
  )

  const handleCopyAIOutput = useCallback(() => {
    navigator.clipboard.writeText(aiOutput)
    message.success('已复制到剪贴板')
  }, [aiOutput])

  const handleClearAIHistory = useCallback(() => {
    return clearAIConversations(novelIdNumber).then(() => {
      setAIHistory([])
      setAIOutput('')
    })
  }, [novelIdNumber])

  useEffect(() => {
    if (isAgentDisabled) {
      return
    }
    const currentRunId = activeAgentRun?.id
    if (!currentRunId || activeAgentRun.status !== 'running') {
      return
    }
    if (agentStreamAbortRef.current) {
      return
    }

    let cancelled = false
    const timer = window.setInterval(async () => {
      try {
        const detail = await agentRunService.get(currentRunId)
        if (cancelled) return
        setActiveAgentRun(detail)
        activeAgentRunRef.current = detail
        setAgentRuns((prev) => [detail, ...prev.filter((item) => item.id !== detail.id)].slice(0, 12))
        if (detail.status !== 'running') {
          const runs = await agentRunService.list(novelIdNumber, 12)
          if (!cancelled) {
            const detailedRuns = await Promise.all(
              runs.map(async (run) => {
                if (run.id === detail.id) {
                  return detail
                }
                try {
                  return await agentRunService.get(run.id)
                } catch (error) {
                  console.warn('加载 Agent 对话详情失败', error)
                  return run
                }
              })
            )
            setAgentRuns(detailedRuns)
            setActiveAgentRun(null)
            activeAgentRunRef.current = null
            void refreshAgentWorkspaceTree()
            void refreshAgentChangedChapters()
          }
        }
      } catch (error) {
        console.warn('刷新 Agent 运行状态失败', error)
      }
    }, 1800)

    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [
    activeAgentRun?.id,
    activeAgentRun?.status,
    isAgentDisabled,
    novelIdNumber,
    refreshAgentChangedChapters,
    refreshAgentWorkspaceTree,
  ])

  useEffect(() => {
    const handleResize = () => {
      setViewportWidth(window.innerWidth)
    }

    handleResize()
    window.addEventListener('resize', handleResize)

    return () => {
      window.removeEventListener('resize', handleResize)
    }
  }, [])

  useEffect(() => {
    if (!shouldUseToolsDrawer) {
      setToolsDrawerVisible(false)
    }
  }, [shouldUseToolsDrawer])

  const loadFolderDocuments = useCallback(
    async (folderId: number) => {
      // 如果已经有数据，不重复加载，但允许强制刷新（这里先保留旧逻辑）
      if (documentsMap[folderId]) return

      try {
        const docs = await getDocumentsByFolder(folderId)
        setDocumentsMap((current) => ({ ...current, [folderId]: docs }))
      } catch (error: any) {
        message.error(error?.message || '加载文件夹文档失败')
      }
    },
    [documentsMap]
  )

  // 批量加载所有文件夹的文档
  const loadAllFoldersDocuments = useCallback(async (folderList: NovelFolder[]) => {
    if (!folderList || folderList.length === 0) return

    // 预加载所有文件夹（包含系统文件夹），主要内容为前端虚拟节点不在这里处理
    const targetFolders = folderList.filter(f => f.id !== -999)
    if (targetFolders.length === 0) return

    try {
      const results = await Promise.allSettled(
        targetFolders.map(folder => getDocumentsByFolder(folder.id))
      )

      setDocumentsMap(prev => {
        const next = { ...prev }
        targetFolders.forEach((folder, index) => {
          const r = results[index]
          if (r.status === 'fulfilled') {
            next[folder.id] = r.value
          }
        })
        return next
      })
    } catch (error) {
      console.warn('批量加载文档失败', error)
    }
  }, [])

  // 选择章节
  const handleSelectChapter = async (chapter: Chapter) => {
    syncSelectedChapterToList(selectedChapter)
    const requestId = ++selectionRequestRef.current
    try {
      if (saveTarget) await autoSave.queue.flush(saveTarget)
      const detail = await getChapterById(chapter.id)
      if (selectionRequestRef.current !== requestId) return
      const pending = autoSave.queue.pendingContent({ type: 'chapter', id: chapter.id })
      setSelectedChapter(pending === undefined ? detail : { ...detail, content: pending })
      setSelectedDocument(null)
      setEditingType('chapter')
      setSelectedTreeKey(`chapter-${chapter.id}`)
      const selectedVolume = findVolumeForChapter(detail.chapterNumber ?? chapter.chapterNumber ?? null)
      if (selectedVolume) {
        setCurrentVolume(selectedVolume)
        saveWritingActiveVolumeId(novelIdNumber, selectedVolume.id)
      }
    } catch (error: any) {
      if (selectionRequestRef.current === requestId) message.error(error?.message || '加载章节失败')
    }
  }

  // 选择文档或搜索结果（当前搜索结果实际为章节列表）
  const handleSelectDocument = async (doc: NovelDocument) => {
    // 如果没有 folderId，说明这是从左侧搜索返回的“章节”结果，
    // 需要走章节详情接口而不是文档接口
    if (doc.documentType === 'chapter' || doc.folderId == null) {
      await handleSelectChapter(doc as unknown as Chapter)
      return
    }

    // 正常文档节点
    syncSelectedChapterToList(selectedChapter)
    const requestId = ++selectionRequestRef.current
    try {
      if (saveTarget) await autoSave.queue.flush(saveTarget)
      await loadFolderDocuments(doc.folderId)
      const detail = await getDocumentById(doc.id)
      if (selectionRequestRef.current !== requestId) return
      const pending = autoSave.queue.pendingContent({ type: 'document', id: doc.id })
      setSelectedDocument(pending === undefined ? detail : { ...detail, content: pending })
      setSelectedChapter(null)
      setEditingType('document')
      setSelectedFolderId(doc.folderId)
      setSelectedTreeKey(`doc-${doc.id}`)
    } catch (error: any) {
      if (selectionRequestRef.current === requestId) message.error(error?.message || '加载文档失败')
    }
  }

  const handleCancelAgentRun = useCallback(async () => {
    if (isAgentDisabled) {
      return
    }
    const currentRun = activeAgentRunRef.current
    if (!currentRun?.id) {
      return
    }
    try {
      setAgentLoading(true)
      stopAgentEventStream()
      const run = await agentRunService.cancel(currentRun.id)
      setActiveAgentRun(run)
      activeAgentRunRef.current = run
      await loadAgentData()
      message.success('Agent 运行已停止')
    } catch (error: any) {
      message.error(error?.message || '停止 Agent 运行失败')
    } finally {
      setAgentLoading(false)
    }
  }, [isAgentDisabled, loadAgentData, message, stopAgentEventStream])

  const handleSendAgentMessage = useCallback(async () => {
    if (isAgentDisabled) {
      message.warning('Agent 功能暂未开放')
      return
    }
    const request = agentRequest.trim()
    if (!request) {
      message.warning('请先输入 Agent 任务')
      return
    }

    try {
      setAgentLoading(true)
      setAssistantMode('agent')

      const createdRun = await agentRunService.create({
        novelId: novelIdNumber,
        chapterId: editingType === 'chapter' ? selectedChapter?.id ?? null : null,
        documentId: editingType === 'document' ? selectedDocument?.id ?? null : null,
        title: request.slice(0, 40),
        userRequest: request,
        selectedSkillIds: selectedAgentSkillIds,
        linkedDocumentIds: selectedLinkedIds,
        selectedModel: selectedModel || undefined,
      })

      setAgentThreadRunIds((prev) => [...(prev || []), createdRun.id])
      setActiveAgentRun(createdRun)
      activeAgentRunRef.current = createdRun
      setAgentRuns((prev) => [createdRun, ...prev.filter((item) => item.id !== createdRun.id)].slice(0, 12))
      const startedRun = await agentRunService.start(createdRun.id)
      setActiveAgentRun(startedRun)
      activeAgentRunRef.current = startedRun
      setAgentRuns((prev) => [startedRun, ...prev.filter((item) => item.id !== startedRun.id)].slice(0, 12))
      subscribeAgentRun(startedRun.id)
      setAgentRequest('')
      message.success('已发送')
    } catch (error: any) {
      console.error('Agent 启动失败:', error)
      message.error(error?.message || 'Agent 启动失败')
    } finally {
      setAgentLoading(false)
    }
  }, [
    agentRequest,
    editingType,
    isAgentDisabled,
    message,
    novelIdNumber,
    selectedAgentSkillIds,
    selectedChapter,
    selectedDocument,
    selectedLinkedIds,
    selectedModel,
    subscribeAgentRun,
  ])

  const handleNewAgentThread = useCallback(() => {
    if (isAgentDisabled) {
      return
    }
    setAgentRequest('')
    setAgentThreadRunIds([])
    setAgentGenerationView({
      visible: false,
      collapsed: false,
      targetChapterNumber: null,
      request: '',
    })
  }, [isAgentDisabled])

  const handleCreateFolder = useCallback(
    async (parentFolder: NovelFolder | null = null, folderName?: string) => {
      try {
        let finalFolderName = folderName
        if (!finalFolderName) {
          const inputName = window.prompt('输入文件夹名称', '新文件夹')
          if (!inputName || !inputName.trim()) return
          finalFolderName = inputName.trim()
        }

        const newFolder = await createFolder(novelIdNumber, {
          folderName: finalFolderName,
          parentId: parentFolder?.id ?? null,
        })
        setFolders((prev) => [...prev, newFolder])
        setSelectedFolderId(newFolder.id)
        setSelectedTreeKey(`folder-${newFolder.id}`)
        message.success('文件夹创建成功')
      } catch (error: any) {
        message.error(error?.message || '创建文件夹失败')
      }
    },
    [novelIdNumber]
  )

  const handleCreateDocument = useCallback(
    async (folder: NovelFolder, documentName?: string) => {
      try {
        let title = documentName
        if (!title) {
          title = window.prompt('输入文档标题', '新文档') || undefined
          if (!title || !title.trim()) return
        }
        const newDocument = await createDocument(folder.id, {
          novelId: novelIdNumber,
          title: title.trim(),
          content: '',
        })
        setDocumentsMap((prev) => ({
          ...prev,
          [folder.id]: [...(prev[folder.id] || []), newDocument],
        }))
        setSelectedDocument(newDocument)
        setSelectedChapter(null)
        setEditingType('document')
        setSelectedFolderId(folder.id)
        setSelectedTreeKey(`doc-${newDocument.id}`)
      } catch (error: any) {
        message.error(error?.message || '创建文档失败')
      }
    },
    [novelIdNumber]
  )

  // 快速添加章节（主要内容文件夹的"+"按钮）
  const handleQuickAddChapter = useCallback(
    async () => {
      try {
        // 计算新章节序号
        const chapterNumbers = chapters
          .map(ch => ch.chapterNumber || 0)
          .filter(num => num > 0)

        const maxChapter = chapterNumbers.length > 0 ? Math.max(...chapterNumbers) : 0
        const newChapterNum = maxChapter + 1

        // 中文数字映射
        const numToChinese = (num: number): string => {
          if (num <= 10) {
            return ['', '一', '二', '三', '四', '五', '六', '七', '八', '九', '十'][num]
          } else if (num < 20) {
            return '十' + ['', '一', '二', '三', '四', '五', '六', '七', '八', '九'][num - 10]
          } else if (num < 100) {
            const tens = Math.floor(num / 10)
            const ones = num % 10
            return ['', '一', '二', '三', '四', '五', '六', '七', '八', '九'][tens] + 
                   '十' + 
                   (ones > 0 ? ['', '一', '二', '三', '四', '五', '六', '七', '八', '九'][ones] : '')
          }
          return String(num)
        }

        // 只存储章节名称，不包含"第X章"
        const chapterName = `新章节${newChapterNum}`  // 或者让用户输入

        const newChapter = await createChapter(novelIdNumber, {
          title: chapterName,
          content: '',
          chapterNumber: newChapterNum,
        })

        setChapters((prev) => [...prev, newChapter])
        setSelectedChapter(newChapter)
        setSelectedDocument(null)
        setEditingType('chapter')
        setSelectedTreeKey(`chapter-${newChapter.id}`)
        message.success(`创建第${numToChinese(newChapterNum)}章成功`)
      } catch (error: any) {
        message.error(error?.message || '创建章节失败')
      }
    },
    [novelIdNumber, chapters]
  )

  const syncSelectedChapterToList = useCallback((chapter: Chapter | null) => {
    if (!chapter) return
    setChapters((previous) => {
      const target = previous.find((item) => item.id === chapter.id)
      if (!target || target.content === chapter.content) return previous
      return previous.map((item) => (item.id === chapter.id ? { ...item, content: chapter.content } : item))
    })
  }, [])

  // 内容改变（章节或文档）
  const handleContentChange = (content: string) => {
    if (editingType === 'chapter' && selectedChapter) {
      setSelectedChapter((prev) =>
        prev?.id === selectedChapter.id ? { ...prev, content, wordCount: content.replace(/\s+/g, '').length } : prev
      )
    } else if (editingType === 'document' && selectedDocument) {
      setSelectedDocument((prev) =>
        prev?.id === selectedDocument.id ? { ...prev, content, wordCount: content.replace(/\s+/g, '').length } : prev
      )
    }
  }

  const handleUploadReference = async (file: File) => {
    if (!novelIdNumber) return
    const result = await uploadReferenceFile(novelIdNumber, file)
    setReferenceFiles((prev) => [result, ...prev])
  }

  const handleDeleteReference = async (id: number) => {
    if (!novelIdNumber) return
    await deleteReferenceFile(novelIdNumber, id)
    setReferenceFiles((prev) => prev.filter((file) => file.id !== id))
    setSelectedReferenceIds((prev) => prev.filter((item) => item !== id))
  }

  const handleDeleteFolder = async (folder: NovelFolder) => {
    if (!novelIdNumber) return
    try {
      modal.confirm({
        title: '确认删除',
        content: `确定要删除文件夹"${folder.folderName}"吗？这将同时删除所有子文件夹和文档，且无法恢复。`,
        okText: '删除',
        okType: 'danger',
        cancelText: '取消',
        onOk: async () => {
          try {
            await deleteFolder(novelIdNumber, folder.id)
          } catch (error: any) {
            message.error(error?.message || '删除文件夹失败')
            throw error
          }
          const deletedFolderIds = new Set([folder.id])
          let previousSize = 0
          while (previousSize !== deletedFolderIds.size) {
            previousSize = deletedFolderIds.size
            folders.forEach(item => {
              if (item.parentId != null && deletedFolderIds.has(item.parentId)) deletedFolderIds.add(item.id)
            })
          }
          setFolders((prev) => prev.filter((f) => !deletedFolderIds.has(f.id)))
          setDocumentsMap((prev) => {
            const newMap = { ...prev }
            deletedFolderIds.forEach(id => { delete newMap[id] })
            return newMap
          })
          if (isSearching) void writingSearch.refresh()
          if ((selectedFolderId != null && deletedFolderIds.has(selectedFolderId)) ||
              (selectedDocument && deletedFolderIds.has(selectedDocument.folderId))) {
            setSelectedFolderId(null)
            setSelectedDocument(null)
            setSelectedTreeKey('root')
          }
          message.success('文件夹删除成功')
        },
      })
    } catch (error: any) {
      message.error(error?.message || '删除文件夹失败')
    }
  }

  const handleDeleteDocument = async (document: NovelDocument) => {
    try {
      modal.confirm({
        title: '确认删除',
        content: `确定要删除文档"${document.title}"吗？`,
        okText: '删除',
        okType: 'danger',
        cancelText: '取消',
        onOk: async () => {
          try {
            await autoSave.queue.flush({ type: 'document', id: document.id })
            await deleteDocument(document.id)
            autoSave.queue.forget({ type: 'document', id: document.id })
          } catch (error: any) {
            message.error(error?.message || '删除文档失败')
            throw error
          }
          setDocumentsMap((prev) => {
            const newMap = { ...prev }
            if (newMap[document.folderId]) {
              newMap[document.folderId] = newMap[document.folderId].filter((d) => d.id !== document.id)
            }
            return newMap
          })
          if (selectedDocument?.id === document.id) {
            setSelectedDocument(null)
            setSelectedTreeKey(`folder-${document.folderId}`)
          }
          message.success('文档删除成功')
        },
      })
    } catch (error: any) {
      message.error(error?.message || '删除文档失败')
    }
  }

  // 删除章节
  const handleDeleteChapter = async (chapter: Chapter) => {
    try {
      modal.confirm({
        title: '确认删除',
        content: `确定要删除章节"${chapter.title}"吗？`,
        okText: '删除',
        okType: 'danger',
        cancelText: '取消',
        onOk: async () => {
          try {
            await autoSave.queue.flush({ type: 'chapter', id: chapter.id })
            await deleteChapter(chapter.id)
            autoSave.queue.forget({ type: 'chapter', id: chapter.id })
          } catch (error: any) {
            message.error(error?.message || '删除章节失败')
            throw error
          }
          setChapters((prev) => prev.filter((c) => c.id !== chapter.id))
          if (selectedChapter?.id === chapter.id) {
            setSelectedChapter(null)
            setSelectedTreeKey('root')
          }
          message.success('章节删除成功')
        },
      })
    } catch (error: any) {
      message.error(error?.message || '删除章节失败')
    }
  }

  const handleRenameFolder = async (folder: NovelFolder, newName: string) => {
    if (!novelIdNumber) return
    try {
      await updateFolder(novelIdNumber, folder.id, { folderName: newName })
      setFolders((prev) => prev.map((f) => (f.id === folder.id ? { ...f, folderName: newName } : f)))
      message.success('文件夹重命名成功')
    } catch (error: any) {
      message.error(error?.message || '重命名失败')
    }
  }

  const handleRenameDocument = async (document: NovelDocument, newName: string) => {
    try {
      await updateDocument(document.id, { title: newName })
      setDocumentsMap((prev) => {
        const newMap = { ...prev }
        if (newMap[document.folderId]) {
          newMap[document.folderId] = newMap[document.folderId].map((d) =>
            d.id === document.id ? { ...d, title: newName } : d
          )
        }
        return newMap
      })
      if (selectedDocument?.id === document.id) {
        setSelectedDocument((prev) => (prev ? { ...prev, title: newName } : prev))
      }
      message.success('文档重命名成功')
    } catch (error: any) {
      message.error(error?.message || '重命名失败')
    }
  }

  // 重命名章节
  const handleRenameChapter = async (chapter: Chapter, newName: string) => {
    try {
      await updateChapter(chapter.id, { title: newName })
      setChapters((prev) => prev.map((c) => (c.id === chapter.id ? { ...c, title: newName } : c)))
      if (selectedChapter?.id === chapter.id) {
        setSelectedChapter((prev) => (prev ? { ...prev, title: newName } : prev))
      }
      message.success('章节重命名成功')
    } catch (error: any) {
      message.error(error?.message || '重命名失败')
    }
  }

  function hasCachedOutlineForCurrentChapter() {
    if (editingType !== 'chapter' || !selectedChapter?.chapterNumber) {
      return true
    }

    const chapterNumber = selectedChapter.chapterNumber
    const currentChapterInVolume = outlineReminderInfo?.currentChapterInVolume

    return chapterOutlineList.some((item) => {
      if (item.globalChapterNumber != null) {
        return Number(item.globalChapterNumber) === chapterNumber
      }

      if (currentChapterInVolume != null && item.chapterInVolume != null) {
        return Number(item.chapterInVolume) === currentChapterInVolume
      }

      return false
    })
  }

  async function ensureChapterOutlineBeforeGenerate(chapterNumber: number | null | undefined) {
    if (!chapterNumber) {
      return true
    }

    let hasChapterOutline = false

    try {
      const outlineRes = await getChapterOutline(novelIdNumber, chapterNumber)
      hasChapterOutline = Boolean(outlineRes.hasOutline && outlineRes.outline)
    } catch (error) {
      console.warn('章纲暂时未能查询，继续由服务端准备写作上下文', error)
      return true
    }

    if (!hasChapterOutline) {
      setOutlineMissingSource('generate')
      setOutlineMissingModalVisible(true)
      return false
    }

    return true
  }

  function isChapterBeyondCurrentVolume(chapterNumber: number | null | undefined) {
    if (!chapterNumber || !currentVolume) {
      return false
    }
    if (findVolumeForChapter(chapterNumber)) {
      return false
    }
    const currentEnd = Number((currentVolume as any).chapterEnd)
    return Number.isFinite(currentEnd) && chapterNumber > currentEnd
  }

  const openVolumePlanningFromGeneratePrompt = async () => {
    setOutlineMissingModalVisible(false)
    await handleOpenVolumePlanning()
  }

  async function executeAIRequest(override?: {
    userMessage?: string
    startChapter?: number | null
    silent?: boolean
  }): Promise<boolean> {
    const targetChapter = override?.startChapter ?? (editingType === 'chapter' ? selectedChapter?.chapterNumber : null)
    // Rewriting replaces this chapter, so only earlier chapters need memory.
    const beforeChapter = targetChapter || 0
    if (generateStreamAbortRef.current) return false
    let accumulatedContent = ''
    let hasStreamContent = false

    const controller = new AbortController()
    generateStreamAbortRef.current = controller

    try {
      setIsGenerating(true)
      generationOutcomeRef.current = 'failed'
      if (!await memoryGate.ensureReady(beforeChapter) || controller.signal.aborted) return false
      // 重置所有状态，确保每次生成都是全新的
      setIsGenerating(true)
      flushAIOutput('')
      setGenerationPhases([])
      setHasContentStarted(false)
      setGenerationStatus('generating')
      const target = targetChapter
        ? (selectedChapterRef.current?.chapterNumber === targetChapter ? selectedChapterRef.current : chapters.find(chapter => chapter.chapterNumber === targetChapter))
        : selectedDocument
      generationSourceRef.current = target ? { type: targetChapter ? 'chapter' : 'document', id: target.id, content: target.content || '' } : null

      const userMessage = override?.userMessage?.trim() || aiInput.trim() || '开始'
      const currentChapterNumber =
        override?.startChapter ?? (editingType === 'chapter' ? selectedChapter?.chapterNumber : null)

      const refreshGeneratedChapter = async () => {
        const originalSelection = selectedChapterRef.current
        const latestChapters = await getChaptersByNovel(novelIdNumber)
        setChapters(latestChapters)
        if (currentChapterNumber) {
          // 用户在生成期间切换了编辑对象时，跳过选中项更新，保留用户当前编辑
          const stillOnTarget =
            editingTypeRef.current === 'chapter'
            && selectedChapterRef.current?.chapterNumber === currentChapterNumber
          if (!stillOnTarget) {
            return
          }
          const latestTarget = latestChapters.find((chapter) => chapter.chapterNumber === currentChapterNumber)
          if (latestTarget?.id) {
            const detail = await getChapterById(latestTarget.id)
            // The backend extracts the title before saving and syncing memory.
            // Refresh must not rewrite the body and invalidate that memory.
            if (generationSourceRef.current?.type === 'chapter') generationSourceRef.current = { ...generationSourceRef.current, id: detail.id, savedContent: detail.content || '' }
            if (editingTypeRef.current !== 'chapter'
              || selectedChapterRef.current?.id !== latestTarget.id
              || selectedChapterRef.current?.content !== originalSelection?.content
              || selectedChapterRef.current?.content !== generationSourceRef.current?.content
              || autoSave.queue.getState({ type: 'chapter', id: latestTarget.id }).pending) return
            setSelectedChapter(previous => previous?.id === detail.id ? detail : previous)
            setChapters((previous) => previous.map((chapter) => (
              chapter.id === detail.id ? { ...chapter, ...detail } : chapter
            )))
            setSelectedDocument(null)
            setEditingType('chapter')
            setSelectedTreeKey(`chapter-${latestTarget.id}`)
          }
        }
      }

      const token = localStorage.getItem('token')
      const requestBody = withAIConfig(
        {
          novelId: novelIdNumber,
          startChapter: currentChapterNumber,
          count: 1,
          userAdjustment: userMessage,
          promptTemplateId: writingStyleId,
          // Context resources are resolved and authorized by the backend.
          referenceFileIds: selectedReferenceIds.length > 0 ? selectedReferenceIds : undefined,
          linkedDocumentIds: selectedLinkedIds.length > 0 ? selectedLinkedIds : undefined,
        },
        {
          model: selectedModel,
          temperature: temperature,
        }
      )

      const response = await fetch('/api/agentic/generate-chapters-stream', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'Accept': 'text/event-stream',
          'Cache-Control': 'no-cache',
          ...(token ? { 'Authorization': `Bearer ${token}` } : {}),
        },
        body: JSON.stringify(requestBody),
        signal: controller.signal,
      })

      if (!response.ok) {
        const errorMessage = await extractHttpErrorMessage(response, `HTTP error! status: ${response.status}`)
        throw new Error(errorMessage)
      }

      const reader = response.body?.getReader()
      const decoder = new TextDecoder()

      if (!reader) {
        throw new Error('无法获取响应流')
      }

      let buffer = ''
      let receivedComplete = false
      let receivedError = false
      let postProcessingFailed = false
      const phases: string[] = []

      const processSseEvent = (eventName: string, data: string) => {
        const normalizedEvent = eventName || 'message'

        if (!data || data === '[DONE]' || normalizedEvent === 'keepalive') {
          return
        }

        if (normalizedEvent === 'memory_required') {
          try { memoryGate.showRequired(JSON.parse(data), beforeChapter) } catch { /* The error event follows. */ }
          return
        }

        if (normalizedEvent === 'error') {
          receivedError = true
          setGenerationStatus('error')
          message.error(formatAIErrorMessage(data))
          return
        }

        if (normalizedEvent === 'context') {
          return
        }

        if (normalizedEvent === 'chapter_saved') {
          try {
            const saved = JSON.parse(data)
            generationSourceRef.current = { type: 'chapter', id: Number(saved.chapterId), content: generationSourceRef.current?.content || '', savedContent: extractGeneratedChapterTitleAndBody(accumulatedContent).content }
          } catch { /* Older servers still confirm saving in complete. */ }
          return
        }
        if (normalizedEvent === 'memory_pending') {
          postProcessingFailed = true
          return
        }

        if (normalizedEvent === 'complete') {
          receivedComplete = true
          if (data.includes('账本同步未完成') || data.includes('故事记忆待重试')) {
            postProcessingFailed = true
          }
          return
        }

        if (normalizedEvent === 'warning') {
          phases.push(`⚠️ ${data}`)
          setGenerationPhases([...phases])
          if (data.includes('章节概要生成失败') || data.includes('图谱更新失败') || data.includes('账本滚动更新异常')) {
            postProcessingFailed = true
          }
          if (!override?.silent) {
            message.warning(data)
          }
          return
        }

        if (normalizedEvent === 'phase' || normalizedEvent === 'outline') {
          phases.push(data)
          setGenerationPhases([...phases])
          return
        }

        if (normalizedEvent === 'message') {
          const chunk = decodeWritingMessageChunk(data)
          accumulatedContent += chunk
          if (!hasStreamContent) {
            hasStreamContent = true
            setHasContentStarted(true)
          }
          scheduleAIOutputFlush(accumulatedContent)
        }
      }

      while (true) {
        const { done, value } = await reader.read()

        if (done) {
          break
        }

        if (!value) {
          continue
        }

        buffer += decoder.decode(value, { stream: true })

        const parsed = extractSseEvents(buffer)
        buffer = parsed.remaining

        for (const event of parsed.events) {
          processSseEvent(event.event, event.data)

          if (receivedError) {
            break
          }
        }

        if (receivedError) {
          try {
            await reader.cancel()
          } catch (cancelError) {
            console.warn('取消异常流读取失败', cancelError)
          }
          break
        }
      }

      if (!receivedError && buffer.trim()) {
        const parsed = extractSseEvents(`${buffer}\n\n`)
        for (const event of parsed.events) {
          processSseEvent(event.event, event.data)
          if (receivedError) {
            break
          }
        }
      }

      if (receivedError) {
        if (!hasStreamContent) {
          setHasContentStarted(false)
        }
        return false
      }

      if (receivedComplete) {
        if (accumulatedContent.trim()) {
          flushAIOutput(extractGeneratedChapterTitleAndBody(accumulatedContent).content)
          try { await refreshGeneratedChapter() } catch (error) {
            console.warn('正文已生成，刷新编辑器失败', error)
            if (!override?.silent) message.info('正文已保存，编辑器暂未刷新，可重新打开该章节查看')
          }
          if (postProcessingFailed) {
            generationOutcomeRef.current = 'memory_pending'
            setGenerationStatus('memory_pending')
            await memoryGate.ensureReady(currentChapterNumber ? currentChapterNumber + 1 : 0, false)
            return false
          }
          setGenerationStatus('complete')
          generationOutcomeRef.current = 'complete'
          if (!override?.silent) {
            message.success('AI写作完成')
          }
          return true
        } else {
          setGenerationStatus('error')
          setHasContentStarted(false)
          if (!override?.silent) {
            message.warning('生成已结束，但未收到正文内容')
          }
          return false
        }
      }

      if (accumulatedContent.trim()) {
        setGenerationStatus('interrupted')
        flushAIOutput(extractGeneratedChapterTitleAndBody(accumulatedContent).content)
        await refreshGeneratedChapter()
        if (!override?.silent) {
          message.warning('网络或服务连接中断，本轮结果已保留，请确认当前正文后重试')
        }
        return false
      } else {
        setGenerationStatus('interrupted')
        setHasContentStarted(false)
        if (!override?.silent) {
          message.error('流式生成已中断，请重试')
        }
        return false
      }
    } catch (error: any) {
      setIsGenerating(false)

      if (error?.name === 'AbortError') {
        setGenerationStatus('interrupted')
        // 流被中止（组件卸载或新请求），不弹错误提示
        return false
      }

      console.error('AI生成失败:', error)
      setGenerationStatus('error')
      if (!override?.silent) {
        message.error(formatAIErrorMessage(error))
      }

      if (!hasStreamContent) {
        flushAIOutput('')
        setGenerationPhases([])
        setHasContentStarted(false)
      }
      return false
    } finally {
      if (generateStreamAbortRef.current === controller) {
        generateStreamAbortRef.current = null
        setIsGenerating(false)
      }
    }
  }

  const openBatchGenerationModal = async () => {
    if (editingType !== 'chapter' || !selectedChapter?.chapterNumber) {
      message.warning('批量生成仅支持从章节开始，请先选择章节')
      return
    }

    setBatchGenerationConfigVisible(true)
    setBatchGenerationPreparing(true)

    try {
      const volumeId = await resolvePlanningVolumeId()
      if (!volumeId) {
        setBatchGenerationConfigVisible(false)
        message.error('无法确定当前章节所属卷')
        return
      }
      const outlines = await getChapterOutlinesByVolume(volumeId, true)
      if (editingTypeRef.current !== 'chapter' || selectedChapterRef.current?.id !== selectedChapter.id) {
        setBatchGenerationConfigVisible(false)
        return
      }
      const startChapter = Number(selectedChapter.chapterNumber)
      const outlinedNumbers = outlines
        .map((outline) => Number(outline.globalChapterNumber ?? 0))
        .filter((chapterNumber) => Number.isFinite(chapterNumber) && chapterNumber >= startChapter)
        .sort((a, b) => a - b)

      const targetNumbers = Array.from(new Set(outlinedNumbers))

      if (targetNumbers.length === 0) {
        setBatchGenerationConfigVisible(false)
        message.warning('当前章节之后没有可用章纲，请先生成章纲')
        return
      }

      setBatchGenerationTargetNumbers(targetNumbers)
      setBatchGenerationStart(startChapter)
      setBatchGenerationCount(targetNumbers.length)
      setBatchGenerationPreparing(false)
    } catch (error: any) {
      setBatchGenerationConfigVisible(false)
      setBatchGenerationPreparing(false)
      message.error(error?.message || '获取章纲数量失败')
    } finally {
      setBatchGenerationPreparing(false)
    }
  }

  const startBatchGeneration = async () => {
    const targetNumbers = batchGenerationTargetNumbers.slice(0, batchGenerationCount)
    if (targetNumbers.length === 0) {
      message.warning('没有可生成的章节')
      return
    }

    batchGenerationCancelRef.current = false
    setBatchGenerationConfigVisible(false)
    setBatchGenerationRunning(true)
    setBatchGenerationProgress({
      current: 0,
      total: targetNumbers.length,
      chapterNumber: targetNumbers[0] ?? null,
      status: '正在准备批量生成...',
    })

    let successCount = 0
    let memoryPaused = false
    try {
      for (const [index, chapterNumber] of targetNumbers.entries()) {
        if (batchGenerationCancelRef.current) {
          break
        }

        setBatchGenerationProgress({
          current: index,
          total: targetNumbers.length,
          chapterNumber,
          status: `正在生成第 ${chapterNumber} 章正文...`,
        })

        const success = await executeAIRequest({
          startChapter: chapterNumber,
          userMessage: aiInput.trim() || '开始',
          silent: true,
        })

        if (!success) {
          if (generationOutcomeRef.current === 'memory_pending') {
            successCount++
            memoryPaused = true
            break
          }
          throw new Error(`第 ${chapterNumber} 章生成失败，批量任务已停止`)
        }

        successCount += 1
        setBatchGenerationProgress({
          current: index + 1,
          total: targetNumbers.length,
          chapterNumber,
          status: `第 ${chapterNumber} 章正文、概要和叙事账本已完成`,
        })
      }

      if (memoryPaused) {
        message.info(`已保存 ${successCount} 章正文，账本待同步；可切换模型重试同步后继续生成`)
      } else if (batchGenerationCancelRef.current) {
        message.info(`批量生成已停止，已完成 ${successCount} 章`)
      } else {
        message.success(`批量生成完成，共完成 ${successCount} 章`)
      }
    } catch (error: any) {
      message.error(formatErrorMessage(error, '批量生成失败，请稍后重试'))
    } finally {
      setBatchGenerationRunning(false)
      setBatchGenerationConfigVisible(false)
      setBatchGenerationProgress({ current: 0, total: 0, chapterNumber: null, status: '' })
    }
  }

  const cancelBatchGenerationSetup = () => {
    if (batchGenerationPreparing) {
      return
    }
    setBatchGenerationConfigVisible(false)
    setBatchGenerationTargetNumbers([])
    setBatchGenerationStart(null)
  }

  const stopBatchGeneration = () => {
    if (!batchGenerationRunning) {
      return
    }
    batchGenerationCancelRef.current = true
    setBatchGenerationProgress((previous) => ({
      ...previous,
      status: '正在停止，当前章节完成后不再继续下一章...',
    }))
  }

  const handleSendAIRequest = async (skipPlanningCheck?: boolean | React.MouseEvent) => {
    if (generationPreflightRef.current || isGenerating || batchGenerationRunning) return
    generationPreflightRef.current = true
    const selectionVersion = selectionRequestRef.current
    try {
    if (!selectedChapter && !selectedDocument) {
      message.warning('请选择要编辑的内容')
      return
    }

    if (!novelIdNumber) return

    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return
    }

    const shouldSkipPlanningCheck = typeof skipPlanningCheck === 'boolean'
      ? skipPlanningCheck
      : false

    if (batchGenerationEnabled) {
      if (editingType !== 'chapter') {
        message.warning('批量生成仅支持章节正文')
        return
      }
      if (selectedChapter?.chapterNumber != null) {
        if (isChapterBeyondCurrentVolume(selectedChapter.chapterNumber)) {
          message.warning('当前章节已超出当前卷范围，请先开启下一卷')
          return
        }
        if (!shouldSkipPlanningCheck) {
          const canGenerate = await ensureChapterOutlineBeforeGenerate(selectedChapter.chapterNumber)
          if (!canGenerate) return
        }
      }
      if (selectionRequestRef.current !== selectionVersion) return
      await openBatchGenerationModal()
      return
    }

    if (!shouldSkipPlanningCheck && editingType === 'chapter' && selectedChapter?.chapterNumber != null) {
      if (isChapterBeyondCurrentVolume(selectedChapter.chapterNumber)) {
        modal.confirm({
          title: '当前卷已经结束',
          content: '当前章节已经超出当前卷范围。请先结束当前卷并开启下一卷，再继续写作。',
          okText: '开启下一卷',
          cancelText: '取消',
          onOk: () => {
            handleGenerateNextVolumeBlueprint(true)
          }
        })
        return
      }
      const canGenerate = await ensureChapterOutlineBeforeGenerate(selectedChapter.chapterNumber)
      if (!canGenerate) {
        return
      }
    }

    if (selectionRequestRef.current !== selectionVersion) return
    await executeAIRequest()
    } finally {
      generationPreflightRef.current = false
    }
  }

  const handleStopGeneration = () => {
    generateStreamAbortRef.current?.abort()
    setGenerationStatus('interrupted')
  }

  const handleOpenChapterContinuation = (request: {
    position: number
    prefix: string
    suffix: string
  }) => {
    if (editingType !== 'chapter' || !selectedChapter?.chapterNumber) {
      message.warning('请先选择章节正文')
      return
    }
    if (isGenerating || batchGenerationRunning) {
      message.info('当前章节正在生成，请等待生成完成后再续写')
      return
    }

    continuationGenerationRequestRef.current += 1
    continuationAbortRef.current?.abort()
    setContinuationSource({
      ...request,
      chapterId: selectedChapter.id,
      originalContent: request.prefix + request.suffix,
    })
    setContinuationRequirement('')
    setContinuationOutput('')
    setContinuationComplete(false)
    setContinuationPhase('')
    setContinuationModalVisible(true)
  }

  const handleStartChapterContinuation = async () => {
    if (!continuationSource || !selectedChapter?.chapterNumber || continuationGenerating) {
      return
    }
    if (continuationSource.chapterId !== selectedChapter.id) {
      message.warning('当前章节已切换，请重新从目标位置续写')
      return
    }
    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return
    }

    if (!await memoryGate.ensureReady(selectedChapter.chapterNumber + 1)) return

    const controller = new AbortController()
    const requestId = continuationGenerationRequestRef.current + 1
    continuationGenerationRequestRef.current = requestId
    continuationAbortRef.current = controller
    let generated = ''
    setContinuationGenerating(true)
    setContinuationComplete(false)
    setContinuationOutput('')
    setContinuationPhase('正在准备续写上下文...')

    try {
      await streamChapterContinuation(
        {
          novelId: novelIdNumber,
          chapterNumber: selectedChapter.chapterNumber,
          continuationPrefix: continuationSource.prefix,
          userRequirement: continuationRequirement,
          promptTemplateId: writingStyleId,
          referenceFileIds: selectedReferenceIds,
          linkedDocumentIds: selectedLinkedIds,
          model: selectedModel,
          temperature,
        },
        {
          onChunk: (chunk) => {
            if (continuationGenerationRequestRef.current !== requestId) return
            generated += chunk
            setContinuationOutput(generated)
          },
          onPhase: (phase) => {
            if (continuationGenerationRequestRef.current === requestId) setContinuationPhase(phase)
          },
          onWarning: (warning) => {
            if (continuationGenerationRequestRef.current === requestId) setContinuationPhase(`注意：${warning}`)
          },
          onComplete: (completeMessage) => {
            if (continuationGenerationRequestRef.current === requestId) {
              setContinuationPhase(completeMessage || '续写预览完成，可检查后替换正文')
            }
          },
        },
        controller.signal,
      )

      if (!generated.trim()) {
        throw new Error('AI未生成续写内容，请稍后重试')
      }
      if (continuationGenerationRequestRef.current === requestId) {
        setContinuationComplete(true)
        setContinuationPhase('续写预览完成，可检查后替换正文')
        message.success('续写预览已生成')
      }
    } catch (error: any) {
      if (continuationGenerationRequestRef.current !== requestId) {
        return
      }
      if (error?.name === 'AbortError') {
        setContinuationPhase('已停止生成，当前结果未写入正文')
      } else {
        console.error('章节局部续写失败:', error)
        setContinuationPhase('续写失败')
        message.error(formatAIErrorMessage(error))
        await memoryGate.ensureReady(selectedChapter.chapterNumber + 1, false)
      }
    } finally {
      if (continuationGenerationRequestRef.current === requestId && continuationAbortRef.current === controller) {
        continuationAbortRef.current = null
        setContinuationGenerating(false)
      }
    }
  }

  const handleStopChapterContinuation = () => {
    if (!continuationAbortRef.current) return
    continuationGenerationRequestRef.current += 1
    continuationAbortRef.current.abort()
    continuationAbortRef.current = null
    setContinuationGenerating(false)
    setContinuationPhase('已停止生成，当前结果未写入正文')
  }

  const handleCloseChapterContinuation = () => {
    continuationGenerationRequestRef.current += 1
    continuationAbortRef.current?.abort()
    continuationAbortRef.current = null
    setContinuationGenerating(false)
    setContinuationModalVisible(false)
    setContinuationSource(null)
    setContinuationOutput('')
    setContinuationRequirement('')
    setContinuationPhase('')
  }

  const handleApplyChapterContinuation = () => {
    if (!continuationSource || !continuationOutput.trim()) {
      message.warning('请先生成续写预览')
      return
    }
    if (continuationGenerating) {
      message.info('请等待本次续写完成')
      return
    }

    const currentContent = selectedChapter?.content || ''
    if (
      continuationSource.chapterId !== selectedChapter?.id
      || currentContent !== continuationSource.originalContent
    ) {
      message.warning('正文在生成期间发生了变化，请重新从目标位置续写')
      return
    }

    const apply = () => {
      if (selectedChapterRef.current?.id !== continuationSource.chapterId || selectedChapterRef.current.content !== continuationSource.originalContent) {
        message.info('正文已经变化，续写结果已保留供查看')
        return
      }
      const replacementContent = continuationSource.prefix + continuationOutput
      onContentChange(replacementContent)
      message.success('已用续写内容替换光标下方正文')
      handleCloseChapterContinuation()
    }
    if (!continuationComplete) {
      modal.confirm({ title: '续写尚未完整生成', content: '当前结果可能不完整，确定使用已有内容替换光标下方正文吗？', okText: '使用当前内容', cancelText: '继续检查', onOk: apply })
    } else apply()
  }

  const handleReplaceContent = async () => {
    if (!selectedChapter && !selectedDocument) return
    if (isGenerating || !['complete', 'memory_pending'].includes(generationStatus)) return
    const source = generationSourceRef.current
    const target = editingType === 'chapter' ? selectedChapter : selectedDocument
    if (!source || !target || source.type !== editingType || source.id !== target.id) {
      const sourceChapter = source?.type === 'chapter'
        ? chapters.find((item) => item.id === source.id)
        : null
      const sourceLabel = sourceChapter?.chapterNumber
        ? `第 ${sourceChapter.chapterNumber} 章`
        : (source?.type === 'document' ? '原文档' : '原章节')
      message.info(`该结果属于${sourceLabel}，已保留供复制，可切回对应位置再替换`)
      return
    }
    const replacementContent = aiOutput
    if (target.content === replacementContent) {
      message.info('正文已自动保存，无需再次替换')
      return
    }
    if (target.content !== source.content && target.content !== source.savedContent) {
      message.info('正文已有新的修改，生成结果已保留供复制')
      return
    }
    modal.confirm({
      title: '替换当前正文', content: '将用本次生成结果替换当前正文，是否继续？',
      okText: '替换正文', cancelText: '保留当前正文',
      onOk: () => {
        const current = source.type === 'chapter' ? selectedChapterRef.current : selectedDocumentRef.current
        if (editingTypeRef.current !== source.type || current?.id !== source.id || current.content !== target.content) {
          message.info('正文已经变化，生成结果已保留供复制')
          return
        }
        onContentChange(replacementContent)
      },
    })
  }

  // 统一的内容改变处理（自动保存）
  const onContentChange = (content: string) => {
    const previous = editingType === 'chapter' ? selectedChapter?.content : selectedDocument?.content
    if (!saveTarget || previous === content || previous === undefined) return
    handleContentChange(content)
    autoSave.queue.schedule(saveTarget, content)
  }

  // 打开历史版本弹窗
  const handleShowHistory = async () => {
    if (editingType === 'chapter' && selectedChapter) {
      try {
        setHistoryLoading(true)
        const list = await getChapterHistory(selectedChapter.id)
        if (editingTypeRef.current !== 'chapter' || selectedChapterRef.current?.id !== selectedChapter.id) return
        setVersionHistory(list)
        setHistoryModalVisible(true)
      } catch (error: any) {
        message.error(error?.message || '加载章节历史版本失败')
      } finally {
        setHistoryLoading(false)
      }
    } else if (editingType === 'document' && selectedDocument) {
      try {
        setHistoryLoading(true)
        const list = await getDocumentHistory(selectedDocument.id)
        if (editingTypeRef.current !== 'document' || selectedDocumentRef.current?.id !== selectedDocument.id) return
        setVersionHistory(list)
        setHistoryModalVisible(true)
      } catch (error: any) {
        message.error(error?.message || '加载文档历史版本失败')
      } finally {
        setHistoryLoading(false)
      }
    } else {
      message.warning('请先选择要编辑的章节或文档')
    }
  }

  const handleSearchDocuments = (keyword: string) => writingSearch.search(keyword)
  const clearSearchResults = () => writingSearch.clear()

  const handleReplaceAll = async (replacement: string) => {
    if (replaceBusyRef.current || !writingSearch.keyword) return
    if (isGenerating || batchGenerationRunning || isRemovingTrace) {
      message.info('请等待当前生成或消痕完成后再替换')
      return
    }
    const keyword = writingSearch.keyword
    replaceBusyRef.current = true
    setReplaceBusy(true)
    try {
      if (!(await flushPendingSaves())) return
      // Include the latest saved draft in the count shown for confirmation.
      const preview = await searchWriting(novelIdNumber, keyword)
      if (!preview.totalMatches) { message.info('已没有匹配内容'); void writingSearch.refresh(); return }
      await modal.confirm({
        title: `替换全书 ${preview.totalMatches} 处匹配内容？`,
        content: <div style={{ lineHeight: 1.8, overflowWrap: 'anywhere' }}>
          <p>将“{keyword}”{replacement === '' ? '全部删除' : <>替换为“{replacement}”</>}。</p>
          <p>涉及 {preview.chapterCount} 个章节、{preview.documentCount} 篇文档的标题及正文。替换前后的正文会保留历史版本。</p>
        </div>,
        okText: '确认全部替换', cancelText: '取消',
        onOk: async () => {
          replaceBusyRef.current = true
          setReplaceBusy(true)
          try {
            if (!(await flushPendingSaves())) throw new Error('请先保存正文后重试')
            selectionRequestRef.current++
            const receipt = await replaceWriting(novelIdNumber, keyword, replacement, preview.revision)
            // Replace local copies immediately, so a failed refresh cannot leave
            // stale editor text that a later autosave could write back.
            const update = <T extends { title: string; content: string; wordCount: number }>(item: T): T => {
              const content = replaceLiteralText(item.content || '', keyword, replacement)
              return { ...item, title: replaceLiteralText(item.title, keyword, replacement), content, wordCount: content.replace(/\s+/g, '').length }
            }
            setSelectedChapter(previous => previous ? update(previous) : previous)
            setSelectedDocument(previous => previous ? update(previous) : previous)
            setChapters(previous => previous.map(update))
            setDocumentsMap(previous => Object.fromEntries(Object.entries(previous).map(([key, docs]) => [key, docs.map(update)])))
            message.success(`已替换 ${receipt.totalMatches} 处，涉及 ${receipt.totalItems} 篇`)
            const refreshes = await Promise.allSettled([
              getChaptersByNovel(novelIdNumber).then(setChapters),
              ...Object.keys(documentsMap).map(async key => {
                const docs = await getDocumentsByFolder(Number(key))
                setDocumentsMap(previous => ({ ...previous, [key]: docs }))
              }),
              writingSearch.refresh(),
            ])
            if (refreshes.some(result => result.status === 'rejected')) message.info('替换已保存，部分目录信息可刷新页面后查看')
          } catch (error: any) {
            message.error(error?.message || '替换失败，请重新搜索后重试')
            void writingSearch.refresh()
            throw error
          } finally {
            replaceBusyRef.current = false
            setReplaceBusy(false)
          }
        },
      })
    } catch (error: any) {
      message.error(error?.message || '准备替换失败')
    } finally {
      replaceBusyRef.current = false
      setReplaceBusy(false)
    }
  }

  // AI消痕处理 - 第一次点击打开抽屉
  const handleRemoveAITrace = () => {
    if (!isRemovingTrace && !checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return
    }

    // 打开时取编辑器中的最新正文，避免空草稿或旧缓存挡住当前章节。
    // 生成中的任务和同一份原文的结果保持不变。
    if (!isRemovingTrace && traceTargetId && traceInput !== traceTargetContent) {
      setTraceInput(traceTargetContent)
      setProcessedContent('')
      setTraceResultComplete(false)
      traceSourceRef.current = null
    }

    // 第一次点击：打开抽屉，不请求接口
    setReviewDrawerVisible(false) // 关闭AI审稿抽屉
    setTraceRemovalDrawerVisible(true)
  }

  // 执行AI消痕的实际逻辑
  const executeRemoveAITrace = async () => {
    if (isRemovingTrace) return
    const currentContent = traceInput

    if (!currentContent.trim()) {
      message.warning('请粘贴需要消痕的文本')
      return
    }
    const controller = new AbortController()
    traceRemovalAbortRef.current = controller
    const previousResult = { content: processedContent, complete: traceResultComplete, source: traceSourceRef.current }
    let receivedUpdate = false
    traceSourceRef.current = { id: Number(editingType === 'chapter' ? selectedChapter?.id : selectedDocument?.id), type: editingType, content: (editingType === 'chapter' ? selectedChapter?.content : selectedDocument?.content) || '' }

    try {
      setIsRemovingTrace(true)
      setTraceResultComplete(false)
      setTraceRemovalDrawerVisible(true)

      const token = localStorage.getItem('token')
      // 直接传递内容，后端使用系统配置的AI模型
      const requestBody = {
        content: currentContent,
        ...(editingType === 'chapter' ? { novelId: novelIdNumber, chapterNumber: selectedChapter?.chapterNumber, promptTemplateId: writingStyleId, referenceFileIds: selectedReferenceIds, linkedDocumentIds: selectedLinkedIds } : {}),
        model: traceTaskModel || selectedModel,
        taskPromptTemplateId: traceTaskTemplate,
        traceMode,
        ...(traceMode === 'strong' ? { outputFormat: 'jsonl' } : {})
      }

      const response = await fetch('/api/ai/remove-trace-stream', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'Accept': 'text/event-stream',
          'Cache-Control': 'no-cache',
          ...(token ? { 'Authorization': `Bearer ${token}` } : {})
        },
        body: JSON.stringify(requestBody),
        signal: controller.signal
      })

      if (!response.ok) {
        const errorMessage = await extractHttpErrorMessage(response, `HTTP error! status: ${response.status}`)
        throw new Error(errorMessage)
      }

      await readTraceRemovalStream(response, traceMode, currentContent, update => {
        if (traceRemovalAbortRef.current === controller && !controller.signal.aborted) {
          if (update.content) {
            receivedUpdate = true
            setProcessedContent(update.content)
          }
        }
      })
      if (traceRemovalAbortRef.current !== controller || controller.signal.aborted) return
      setTraceResultComplete(true)
      message.success('AI消痕完成')
    } catch (error: any) {
      if (traceRemovalAbortRef.current !== controller || controller.signal.aborted) return
      console.error('AI消痕失败:', error)
      if (!receivedUpdate) {
        setProcessedContent(previousResult.content)
        setTraceResultComplete(previousResult.complete)
        traceSourceRef.current = previousResult.source
      }
      if (error?.name !== 'AbortError') {
        message.error(formatAIErrorMessage(error))
      }
    } finally {
      if (traceRemovalAbortRef.current === controller) {
        traceRemovalAbortRef.current = null
        setIsRemovingTrace(false)
      }
    }
  }

  const handleApplyTraceResult = async () => {
    if (isRemovingTrace || !traceResultComplete || !processedContent.trim()) return
    if (manualSaving || !await flushPendingSaves()) return
    const targetId = editingType === 'chapter' ? selectedChapter?.id : selectedDocument?.id
    const currentText = editingType === 'chapter' ? selectedChapter?.content : selectedDocument?.content
    if (traceSourceRef.current?.id !== targetId || traceSourceRef.current?.type !== editingType || traceSourceRef.current?.content !== currentText) {
      message.warning('正文已经变化，改写结果已保留，可复制或导出；重新生成后可替换正文')
      return
    }
    setIsSaving(true)
    try {
      if (editingType === 'chapter' && selectedChapter) {
        const saved = await saveStylisticChapterEdit(selectedChapter.id, currentText || '', processedContent)
        setSelectedChapter(prev => prev?.id === saved.id && prev.content === currentText ? { ...prev, ...saved } : prev)
        setChapters(previous => previous.map(chapter => chapter.id === saved.id ? { ...chapter, ...saved } : chapter))
      } else if (editingType === 'document' && selectedDocument) {
        await updateDocument(selectedDocument.id, { content: processedContent })
        setSelectedDocument(prev => prev && prev.id === targetId && prev.content === currentText ? { ...prev, content: processedContent } : prev)
      }
      message.success('已替换并保存正文')
      setTraceRemovalDrawerVisible(false)
    } catch (error: any) {
      message.error(formatAIErrorMessage(error))
    } finally {
      setIsSaving(false)
    }
  }

  // AI审稿处理 - 第一次点击打开弹窗
  const handleReviewManuscript = () => {
    const currentContent = editingType === 'chapter' ? selectedChapter?.content : selectedDocument?.content
    if (isReviewing) { setReviewDrawerVisible(true); return }
    setReviewInput(currentContent || '')

    // 第一次点击：打开弹窗，不请求接口
    setReviewResult('')
    setTraceRemovalDrawerVisible(false) // 关闭AI消痕抽屉
    setReviewDrawerVisible(true)
  }

  // 执行AI审稿的实际逻辑
  const executeReviewManuscript = async () => {
    if (isReviewing) return
    const currentContent = reviewInput

    if (!currentContent.trim()) {
      message.warning('请粘贴需要审稿的文本')
      return
    }

    const controller = new AbortController()
    reviewStreamAbortRef.current = controller

    try {
      setIsReviewing(true)
      setReviewResult('')

      const token = localStorage.getItem('token')
      // 直接传递内容，后端使用系统配置的AI模型
      const requestBody = {
        content: currentContent,
        ...(editingType === 'chapter' ? { novelId: novelIdNumber, chapterNumber: selectedChapter?.chapterNumber, promptTemplateId: writingStyleId, referenceFileIds: selectedReferenceIds, linkedDocumentIds: selectedLinkedIds } : {}),
        model: reviewTaskModel || selectedModel,
        taskPromptTemplateId: reviewTaskTemplate
      }

      const response = await fetch('/api/ai/review-manuscript-stream', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'Accept': 'text/event-stream',
          'Cache-Control': 'no-cache',
          ...(token ? { 'Authorization': `Bearer ${token}` } : {})
        },
        body: JSON.stringify(requestBody),
        signal: controller.signal
      })

      if (!response.ok) {
        const errorMessage = await extractHttpErrorMessage(response, `HTTP error! status: ${response.status}`)
        throw new Error(errorMessage)
      }

      await readTaskStream(response, content => setReviewResult(content))
      setIsReviewing(false)
      message.success('AI审稿完成')
    } catch (error: any) {
      console.error('AI审稿失败:', error)
      setIsReviewing(false)
      if (error?.name !== 'AbortError') {
        message.error(formatAIErrorMessage(error))
      }
    } finally {
      if (reviewStreamAbortRef.current === controller) {
        reviewStreamAbortRef.current = null
      }
    }
  }

  const handleStopReviewManuscript = () => {
    if (reviewStreamAbortRef.current) {
      reviewStreamAbortRef.current.abort()
      reviewStreamAbortRef.current = null
    }
    setIsReviewing(false)
  }

  const handleStopRemoveAITrace = () => {
    if (traceRemovalAbortRef.current) {
      traceRemovalAbortRef.current.abort()
      traceRemovalAbortRef.current = null
    }
    setIsRemovingTrace(false)
  }

  // 处理章纲生成
  const handleGenerateChapterOutline = async (countOverride?: number) => {
    let volumeId = manualPlanningVolumeId || planningVolumeId || chapterOutlineVolumeId || Number(currentVolume?.id)

    // 如果还没有确定卷ID，尝试加载并确定
    if (!volumeId) {
      if (novelIdNumber) {
        try {
          let volumeList = volumes
          if (!volumeList || volumeList.length === 0) {
            volumeList = await novelVolumeService.getVolumesByNovelId(novelIdNumber.toString())
            setVolumes(volumeList)
          }

          if (volumeList && volumeList.length > 0) {
            if (selectedChapter?.chapterNumber) {
              // 按章节范围查找
              const matched = volumeList.find((v) => {
                const start = Number(v.chapterStart)
                const end = Number(v.chapterEnd)
                if (!Number.isFinite(start) || !Number.isFinite(end)) return false
                return selectedChapter.chapterNumber! >= start && selectedChapter.chapterNumber! <= end
              })
              const owner = matched || resolveChapterWritingVolume(selectedChapter.chapterNumber, volumeList)
              volumeId = Number(owner?.id) || 0
            } else {
              volumeId = Number(volumeList[0].id)
            }
            setChapterOutlineVolumeId(volumeId)
          }
        } catch (error) {
          console.error('加载卷列表失败:', error)
        }
      }
    }

    if (!volumeId) {
      message.error('暂未识别到当前章节所属卷，请重新选择章节或刷新页面后重试')
      return
    }

    // 检查AI配置
    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return
    }

    if (!await memoryGate.ensureReady()) return

    setIsGeneratingOutline(true)
    setOutlineGenerateProgress('正在初始化...')
    setOutlineGeneratePercent(0)

    // 模拟进度条（因为实际接口不返回进度）
    const progressMessages = [
      { percent: 5, msg: '正在分析卷蓝图...' },
      { percent: 15, msg: '正在规划细纲结构...' },
      { percent: 30, msg: '正在生成章节方向...' },
      { percent: 45, msg: '正在设计情节要点...' },
      { percent: 60, msg: '正在构建情感基调...' },
      { percent: 75, msg: '正在编排伏笔线索...' },
      { percent: 85, msg: '正在优化细纲内容...' },
      { percent: 92, msg: '即将完成...' },
    ]

    let progressIndex = 0
    const progressInterval = window.setInterval(() => {
      if (progressIndex < progressMessages.length) {
        const { percent, msg } = progressMessages[progressIndex]
        setOutlineGeneratePercent(percent)
        setOutlineGenerateProgress(msg)
        progressIndex++
      }
    }, 15000) // 每15秒更新一次进度
    outlineGenerateIntervalRef.current = progressInterval

    try {
      const targetCount = typeof countOverride === 'number' && Number.isFinite(countOverride)
        ? countOverride
        : outlineBatchSize
      let volumeList = volumes
      if ((!volumeList || volumeList.length === 0) && novelIdNumber) {
        volumeList = await novelVolumeService.getVolumesByNovelId(novelIdNumber.toString())
        setVolumes(volumeList)
      }
      volumeList = sortVolumesByRange(volumeList)

      let remaining = targetCount
      let currentTargetVolumeId = volumeId
      let lastGeneratedVolumeId = volumeId
      let emptyResultMessage = ''
      const segments: OutlineGenerationSegment[] = []

      while (remaining > 0 && currentTargetVolumeId) {
        const targetVolume = volumeList.find((item) => Number(item.id) === Number(currentTargetVolumeId))
        if (!targetVolume) {
          break
        }

        const volumeLabel = targetVolume.volumeNumber ? `第${targetVolume.volumeNumber}卷` : '当前卷'
        setOutlineGenerateProgress(`正在生成${volumeLabel}细纲...`)

        const result = await generateVolumeChapterOutlines(
          currentTargetVolumeId,
          remaining,
          outlineTaskModel || selectedModel,
          outlineGenerationRequirement,
          outlineTaskTemplate
        )

        const generatedCount = Math.max(0, Number(result.count ?? 0))
        if (generatedCount > 0 && result.inspirationWarning) message.warning(result.inspirationWarning, 6)
        if (generatedCount === 0) emptyResultMessage = result.message || '本次未生成章纲，请重试或检查当前卷规划'
        if (generatedCount > 0) {
          segments.push({
            volumeId: Number(targetVolume.id),
            volumeNumber: targetVolume.volumeNumber ?? null,
            volumeTitle: targetVolume.title || volumeLabel,
            count: generatedCount,
          })
          lastGeneratedVolumeId = Number(targetVolume.id)
          remaining -= generatedCount
        }

        if (remaining <= 0) {
          break
        }

        break
      }

      clearInterval(progressInterval)
      if (outlineGenerateIntervalRef.current === progressInterval) {
        outlineGenerateIntervalRef.current = null
      }
      setOutlineGeneratePercent(100)
      setOutlineGenerateProgress('生成完成！')

      const completionTimer = window.setTimeout(() => {
        outlineGenerateTimeoutRef.current = null
        const totalGenerated = segments.reduce((sum, item) => sum + item.count, 0)
        const summaryText = segments
          .map((item) => `${item.volumeNumber ? `第${item.volumeNumber}卷` : item.volumeTitle}${item.count}章`)
          .join('，')

        if (totalGenerated <= 0) {
          message.warning(emptyResultMessage || '本次未生成章纲，请重试或检查当前卷规划')
        } else if (segments.length > 1) {
          const lastSegment = segments[segments.length - 1]
          const volumeLabel = lastSegment?.volumeNumber ? `第${lastSegment.volumeNumber}卷` : '当前卷'
          message.success(`已生成 ${volumeLabel} ${totalGenerated} 个细纲：${summaryText}`)
        } else {
          message.success(`成功生成 ${totalGenerated} 个细纲`)
        }

        if (remaining > 0 && totalGenerated > 0) {
          message.info(`本次生成 ${totalGenerated} 章细纲，尚有 ${remaining} 章未生成，可继续检查并生成章纲`)
        }

        setOutlineGenerateModalVisible(false)
        setOutlineMissingModalVisible(false)
        setOutlineGenerateProgress('')
        setOutlineGeneratePercent(0)
      }, 500)
      outlineGenerateTimeoutRef.current = completionTimer

      if (lastGeneratedVolumeId) {
        setManualPlanningVolumeId(lastGeneratedVolumeId)
        setPlanningVolumeId(lastGeneratedVolumeId)
        setChapterOutlineVolumeId(lastGeneratedVolumeId)
      }

      // 刷新当前实际生成卷的章纲列表，不再自动切换到后续卷
      try {
        if (lastGeneratedVolumeId) {
          const list = await getChapterOutlinesByVolume(lastGeneratedVolumeId, true)
          setChapterOutlineList(list)
          void refreshPlanningProfiles(lastGeneratedVolumeId, true)
          if (novelIdNumber) {
            const updatedVolumes = await novelVolumeService.getVolumesByNovelId(novelIdNumber.toString())
            setVolumes(updatedVolumes)
            setCurrentVolume((previous) => updatedVolumes.find((item) => Number(item.id) === Number(previous?.id)) || previous)
          }
        }
      } catch (refreshError) {
        console.warn('章纲已生成，列表刷新失败', refreshError)
        message.info('章纲已生成，列表暂未刷新，可重新打开查看')
      }
    } catch (error: any) {
      clearInterval(progressInterval)
      if (outlineGenerateIntervalRef.current === progressInterval) {
        outlineGenerateIntervalRef.current = null
      }
      console.error('生成细纲失败:', error)
      message.error(formatAIErrorMessage(error))
      setOutlineGenerateProgress('')
      setOutlineGeneratePercent(0)
    } finally {
      setIsGeneratingOutline(false)
    }
  }

  const streamNextVolumeBlueprint = async (
    userRequirement = '',
    currentDraft = '',
    sourceVolumeOverride?: NovelVolume | null,
  ) => {
    const sourceVolume = sourceVolumeOverride
      || volumes.find((volume) => Number(volume.id) === Number(nextVolumeSourceVolumeId))
      || currentVolume
    if (!novelIdNumber || !sourceVolume?.id) {
      message.error('无法确定当前卷，请刷新页面后重试')
      setIsGeneratingNextVolume(false)
      return
    }

    if (!await memoryGate.ensureReady()) {
      setIsGeneratingNextVolume(false)
      return
    }

    const requestId = nextVolumeGenerationRequestRef.current + 1
    nextVolumeGenerationRequestRef.current = requestId
    nextVolumeSourceRevisionRef.current = ''
    const controller = new AbortController()
    nextVolumeStreamAbortRef.current = controller

    try {
      const token = localStorage.getItem('token')
      const response = await fetch(`/api/novels/${novelIdNumber}/next-volume-blueprint-stream`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Accept: 'text/event-stream',
          'Cache-Control': 'no-cache',
          ...(token ? { Authorization: `Bearer ${token}` } : {}),
        },
        signal: controller.signal,
        body: JSON.stringify(withAIConfig({
          generationMode: 'next_volume',
          previewOnly: true,
          forceCloseCurrentVolume: true,
          forceCloseVolumeId: sourceVolume.id,
          nextVolumeIdea: userRequirement,
          userRequirement,
          currentBlueprint: currentDraft,
        }, { model: selectedModel })),
      })

      if (!response.ok) {
        const errorText = await response.text()
        throw new Error(`生成下一卷蓝图失败 (${response.status})${errorText ? `：${errorText}` : ''}`)
      }
      const contentType = response.headers.get('content-type') || ''
      if (!contentType.toLowerCase().includes('text/event-stream')) {
        throw new Error('生成下一卷蓝图失败：服务未返回流式响应，请确认后端已启动')
      }
      if (!response.body) {
        throw new Error('生成下一卷蓝图失败：浏览器未收到流式响应内容')
      }

      const reader = response.body.getReader()
      const decoder = new TextDecoder('utf-8')
      let buffer = ''
      let generatedBlueprint = ''
      let completed = false

      const appendBlueprintChunk = (rawData: string) => {
        if (nextVolumeGenerationRequestRef.current !== requestId) return
        const chunk = extractNextVolumeStreamText(rawData)
        if (!chunk) return
        generatedBlueprint += chunk
        setNextVolumeBlueprint(generatedBlueprint)
        setNextVolumeGenerationStatus('正在输出下一卷蓝图...')
      }

      const processEvents = (events: Array<{ event: string; data: string }>) => {
        for (const event of events) {
          if (nextVolumeGenerationRequestRef.current !== requestId) return
          if (event.event === 'done' || event.event === 'complete' || event.data === '[DONE]') {
            completed = true
            continue
          }
          if (event.event === 'chunk' || event.event === 'content' || event.event === 'message') {
            appendBlueprintChunk(event.data)
          } else if (event.event === 'status') {
            setNextVolumeGenerationStatus(event.data || '正在生成下一卷蓝图...')
          } else if (event.event === 'source_revision') {
            nextVolumeSourceRevisionRef.current = event.data.trim()
          } else if (event.event === 'error') {
            throw new Error(event.data || '生成下一卷蓝图失败')
          }
        }
      }

      while (true) {
        const { done, value } = await reader.read()
        if (done) break
        buffer += decoder.decode(value, { stream: true })
        const parsed = extractSseEvents(buffer)
        buffer = parsed.remaining
        processEvents(parsed.events)
      }

      buffer += decoder.decode()

      if (buffer.trim()) {
        const parsed = extractSseEvents(`${buffer}\n\n`)
        processEvents(parsed.events)
      }

      if (!generatedBlueprint.trim()) {
        throw new Error('生成的下一卷蓝图为空，请稍后重试')
      }
      if (!completed) throw new Error('蓝图连接已中断，已有内容已保留，可检查后使用或重新生成')
      if (nextVolumeGenerationRequestRef.current === requestId) {
        setNextVolumeComplete(true)
        setNextVolumeGenerationStatus('生成完成，可直接修改蓝图或重新生成')
      }
    } catch (error: any) {
      if (error?.name === 'AbortError') {
        return
      }
      console.error('流式生成下一卷蓝图失败:', error)
      if (nextVolumeGenerationRequestRef.current === requestId) {
        setNextVolumeGenerationStatus('生成失败')
        message.error(formatAIErrorMessage(error))
      }
    } finally {
      if (nextVolumeStreamAbortRef.current === controller) {
        nextVolumeStreamAbortRef.current = null
      }
      if (nextVolumeGenerationRequestRef.current === requestId) {
        setIsGeneratingNextVolume(false)
      }
    }
  }

  const startNextVolumeBlueprintGeneration = (sourceVolume: NovelVolume) => {
    setNextVolumeSourceVolumeId(Number(sourceVolume.id))
    setNextVolumeBlueprintModalVisible(true)
    setNextVolumeBlueprint('')
    setNextVolumeComplete(false)
    setNextVolumeBlueprintEditing(false)
    setNextVolumeIdea('')
    setIsGeneratingNextVolume(true)
    setNextVolumeGenerationStatus('正在请求下一卷蓝图...')
    void streamNextVolumeBlueprint('', '', sourceVolume)
  }

  const handleGenerateNextVolumeBlueprint = (skipConfirmation = false) => {
    if (!novelIdNumber || isGeneratingNextVolume || isSavingNextVolumeBlueprint) return
    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return
    }
    const sourceVolume = resolveWritingVolume()
    if (!sourceVolume?.id) {
      message.error('无法确定当前卷，请刷新页面后重试')
      return
    }

    // The selected chapter can belong to an older volume after a refresh. If
    // that volume already has a successor, switch to the existing volume
    // instead of asking the server to create a duplicate and showing an error.
    const existingNextVolume = findNextVolume(Number(sourceVolume.id), volumes)
    if (existingNextVolume) {
      void activateVolumeAndPrepareChapter(existingNextVolume, true)
      message.info(`第${existingNextVolume.volumeNumber || ''}卷已存在，已切换到该卷继续写作`)
      return
    }

    if (!volumeHasWrittenContent(sourceVolume)) {
      message.info('当前卷还没有已写正文，请先写完本卷内容后再开启下一卷')
      return
    }

    if (skipConfirmation) {
      startNextVolumeBlueprintGeneration(sourceVolume)
      return
    }

    setNextVolumePendingSourceVolumeId(Number(sourceVolume.id))
    setNextVolumeConfirmVisible(true)
  }

  const handleConfirmNextVolumeGeneration = () => {
    if (isGeneratingNextVolume || isSavingNextVolumeBlueprint) return
    const sourceVolume = volumes.find((volume) => Number(volume.id) === Number(nextVolumePendingSourceVolumeId))
      || currentVolume
    setNextVolumeConfirmVisible(false)
    setNextVolumePendingSourceVolumeId(null)
    if (!sourceVolume?.id) {
      message.error('无法确定当前卷，请刷新页面后重试')
      return
    }
    startNextVolumeBlueprintGeneration(sourceVolume)
  }

  const handleRegenerateNextVolumeBlueprint = () => {
    if (isGeneratingNextVolume || isSavingNextVolumeBlueprint) return
    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return
    }
    const currentDraft = nextVolumeBlueprint
    setNextVolumeComplete(false)
    setNextVolumeBlueprintEditing(false)
    setIsGeneratingNextVolume(true)
    setNextVolumeGenerationStatus('正在根据调整要求重新生成...')
    void streamNextVolumeBlueprint(nextVolumeIdea.trim(), currentDraft)
  }

  const handleCloseNextVolumeBlueprintModal = () => {
    if (isSavingNextVolumeBlueprint) return
    nextVolumeStreamAbortRef.current?.abort()
    nextVolumeStreamAbortRef.current = null
    nextVolumeGenerationRequestRef.current += 1
    setIsGeneratingNextVolume(false)
    setNextVolumeBlueprintModalVisible(false)
    setNextVolumeSourceVolumeId(null)
  }

  const handleSaveNextVolumeBlueprint = async (allowPartial = false) => {
    const sourceVolume = volumes.find((volume) => Number(volume.id) === Number(nextVolumeSourceVolumeId)) || currentVolume
    if (!novelIdNumber || !sourceVolume?.id || !nextVolumeBlueprint.trim() || isSavingNextVolumeBlueprint) return
    if (!nextVolumeComplete && !allowPartial) {
      modal.confirm({ title: '蓝图尚未完整生成', content: '请确认当前内容已经满足开卷需要，再保存并开启下一卷。', okText: '使用当前蓝图', cancelText: '继续检查', onOk: () => handleSaveNextVolumeBlueprint(true) })
      return
    }
    setIsSavingNextVolumeBlueprint(true)
    setNextVolumeGenerationStatus('正在保存蓝图并开启下一卷...')
    let blueprintSaved = false
    try {
      const response: any = await api.post(
        `/novels/${novelIdNumber}/confirm-next-volume-blueprint`,
        withAIConfig({
          blueprint: nextVolumeBlueprint,
          sourceRevision: nextVolumeSourceRevisionRef.current || undefined,
          currentVolumeId: sourceVolume.id,
          forceCloseVolumeId: sourceVolume.id,
          nextVolumeIdea,
        }, { model: selectedModel })
      )
      if (Number(response?.code) >= 400) {
        throw new Error(response?.message || '保存下一卷蓝图失败')
      }
      blueprintSaved = true

      const raw = response?.data ?? response
      const savedVolume = raw?.volume ?? raw?.data?.volume ?? raw
      const savedVolumeId = Number(savedVolume?.id || 0)
      const volumeList = sortVolumesByRange(await novelVolumeService.getVolumesByNovelId(novelIdNumber.toString()))
      setVolumes(volumeList)
      const completedVolumeNumber = Number(sourceVolume.volumeNumber || 0)
      const nextVolume = volumeList.find((volume) => Number(volume.id) === savedVolumeId)
        || volumeList.find((volume) => Number(volume.volumeNumber || 0) > completedVolumeNumber)
      if (!nextVolume) {
        throw new Error('蓝图已保存，但未找到下一卷，请刷新后检查卷列表')
      }

      const nextVolumeId = Number(nextVolume.id)
      saveWritingActiveVolumeId(novelIdNumber, nextVolumeId)
      setCurrentVolume(nextVolume)
      setManualPlanningVolumeId(nextVolumeId)
      setPlanningVolumeId(nextVolumeId)
      setChapterOutlineVolumeId(nextVolumeId)
      setChapterOutlineList([])
      setOutlineReminderInfo(null)
      setNextVolumeSourceVolumeId(null)
      setNextVolumeBlueprintModalVisible(false)
      setNextVolumeBlueprint('')
      setNextVolumeIdea('')
      await activateVolumeAndPrepareChapter(nextVolume, true)
      message.success('当前卷已结束，下一卷已开启')
      if (savedVolume?.character_state_warning || savedVolume?.character_profile_warning) {
        message.warning('部分角色资料尚未同步，可以在本卷角色档案中补充。')
      }
    } catch (error: any) {
      console.error('保存下一卷蓝图失败:', error)
      if (blueprintSaved) {
        setNextVolumeBlueprintModalVisible(false)
        message.info('下一卷蓝图已保存，页面暂未刷新，请重新打开卷列表继续写作')
      } else {
        setNextVolumeGenerationStatus('保存失败，可继续修改后重试')
        message.error(formatAIErrorMessage(error))
      }
    } finally {
      setIsSavingNextVolumeBlueprint(false)
    }
  }

  // 重新生成指定范围的细纲
  const handleRegenerateChapterOutline = async (fromChapter: number, toChapter: number) => {
    const volumeId = manualPlanningVolumeId || planningVolumeId || chapterOutlineVolumeId || Number(currentVolume?.id)
    if (!volumeId) { message.error('暂未识别到当前章节所属卷，请刷新页面后重试'); return }
    if (!checkAIConfig()) { message.error(AI_CONFIG_ERROR_MESSAGE); return }
    if (!await memoryGate.ensureReady()) return

    setIsRegenerating(true)
    try {
      const result = await regenerateVolumeChapterOutlines(
        volumeId,
        fromChapter,
        toChapter,
        outlineTaskModel || selectedModel,
        outlineGenerationRequirement,
        outlineTaskTemplate
      )
      const actualStart = result.batchStartInVolume ?? fromChapter
      const actualEnd = result.batchEndInVolume ?? toChapter
      message.success(`已重新生成卷内第 ${actualStart} - ${actualEnd} 章细纲，共 ${result.count} 个`)
      if (result.inspirationWarning) message.warning(result.inspirationWarning, 6)
      setRegenModalVisible(false)
      try {
        const list = await getChapterOutlinesByVolume(volumeId, true)
        setChapterOutlineList(list)
      } catch (refreshError) {
        console.warn('章纲已更新，列表刷新失败', refreshError)
        message.info('章纲已更新，可重新打开列表查看')
      }
    } catch (error: any) {
      message.error(formatAIErrorMessage(error))
    } finally {
      setIsRegenerating(false)
    }
  }

  const isOutlineChapterWritten = (chapterNumber: number): boolean => {
    if (!Number.isFinite(chapterNumber) || chapterNumber <= 0) return false
    const knownChapters = selectedChapter ? [...chapters, selectedChapter] : chapters
    return knownChapters.some(chapter => Number(chapter.chapterNumber) === chapterNumber
      && (Number(chapter.wordCount || 0) > 0 || Boolean(String(chapter.content || '').trim())))
  }

  const handleDeletePlanningOutline = async (outline: VolumeChapterOutline) => {
    const outlineId = Number(outline.id)
    if (!Number.isFinite(outlineId) || outlineId <= 0 || outlineDeletingId !== null || isGeneratingOutline || isRegenerating) return
    const chapterLabel = outline.globalChapterNumber ?? outline.chapterInVolume ?? '-'
    if (isOutlineChapterWritten(Number(outline.globalChapterNumber ?? chapterLabel))) {
      message.warning('该章已有正文，不能删除细纲；如需调整，请使用“重新生成”')
      return
    }
    modal.confirm({
      title: `删除第 ${chapterLabel} 章细纲？`,
      content: '只删除这条未写章节的细纲，正文和故事记忆不会受影响。后续生成会从最早缺口开始补纲。',
      okText: '删除细纲',
      okButtonProps: { danger: true },
      cancelText: '取消',
      centered: true,
      zIndex: VOLUME_PLANNING_DETAIL_MODAL_Z_INDEX + 10,
      onOk: async () => {
        setOutlineDeletingId(outlineId)
        try {
          await deleteChapterOutline(outlineId)
          setChapterOutlineList(previous => previous.filter(item => Number(item.id) !== outlineId))
          const volumeId = Number(outline.volumeId || planningVolume?.id || manualPlanningVolumeId || planningVolumeId || chapterOutlineVolumeId)
          if (Number.isFinite(volumeId) && volumeId > 0) {
            try {
              const refreshed = await getChapterOutlinesByVolume(volumeId, true)
              setChapterOutlineList(refreshed)
            } catch (refreshError) {
              console.warn('细纲已删除，列表刷新失败', refreshError)
              message.info('细纲已删除，列表暂未刷新，可稍后重新打开查看')
            }
          }
          setDetailOutline(previous => Number(previous?.id) === outlineId ? null : previous)
          setEditingChapterOutline(previous => Number(previous?.outlineId) === outlineId ? null : previous)
          if (Number(detailOutline?.id) === outlineId) {
            setOutlineDetailVisible(false)
            setDetailOutlineEditing(false)
            setEditingDetailFields({})
          }
          message.success('细纲已删除')
        } catch (error: any) {
          message.error(formatAIErrorMessage(error))
          throw error
        } finally {
          setOutlineDeletingId(null)
        }
      },
    })
  }

  // 保存细纲详情编辑
  const handleSaveDetailOutline = async () => {
    if (!detailOutline?.id) return
    setDetailOutlineSaving(true)
    try {
      const updated = await updateVolumeChapterOutline(detailOutline.id, {
        direction: editingDetailFields.direction,
        // direction is the current canonical outline body. Clear legacy points
        // so they cannot mask the newly saved content in the detail view.
        keyPlotPoints: '',
      })
      setDetailOutline({ ...detailOutline, ...updated })
      setChapterOutlineList((prev) =>
        prev.map((o) => (o.id === detailOutline.id ? { ...o, ...updated } : o))
      )
      setDetailOutlineEditing(false)
      message.success('细纲已保存')
    } catch (error: any) {
      message.error(formatErrorMessage(error, '保存失败，请重试'))
    } finally {
      setDetailOutlineSaving(false)
    }
  }


  const handleGenerateVolumeProfiles = async () => {
    const volumeId = manualPlanningVolumeId || planningVolumeId || chapterOutlineVolumeId || Number(currentVolume?.id)
    if (!volumeId) {
      message.error('暂未识别到当前章节所属卷，请重新选择章节或刷新页面后重试')
      return
    }

    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE)
      return
    }

    setIsGeneratingProfiles(true)
    try {
      const existingProfilesContext = planningProfiles
        .map((profile, index) => {
          const normalized = normalizeVolumeCharacterProfile(profile)
          return [
            `${index + 1}. ${normalized.name || normalized.characterName || '未命名角色'}`,
            normalized.summary ? `摘要：${normalized.summary}` : '',
          ].filter(Boolean).join('\n')
        })
        .join('\n\n')
      const result = await generateVolumeCharacterProfiles(
        volumeId,
        selectedModel,
        profileGenerationRequirement,
        profileGenerateMode === 'append'
          ? { appendOnly: true, appendCount: profileAppendCount, existingProfiles: existingProfilesContext }
          : { existingProfiles: existingProfilesContext }
      )
      const count = Number(result.count ?? 0)
      setProfileCount(profileGenerateMode === 'append' ? planningProfiles.length + count : count)
      if (Array.isArray(result.profiles)) {
        const normalizedProfiles = result.profiles.map((item) => normalizeVolumeCharacterProfile(item))
        if (profileGenerateMode === 'append') {
          setPlanningProfiles((prev) => [...prev, ...normalizedProfiles])
        } else {
          setPlanningProfiles(normalizedProfiles)
        }
      } else {
        if (profileGenerateMode !== 'append') {
          setPlanningProfiles([])
        }
      }
      setProfileGenerateModalVisible(false)
      message.success(profileGenerateMode === 'append'
        ? (count > 0 ? `AI新增人设完成（${count}人）` : '没有发现需要新增的人设')
        : (count > 0 ? `生成人设完成（${count}人）` : '人设生成完成'))
    } catch (error: any) {
      console.error('生成人设失败:', error)
      message.error(formatAIErrorMessage(error))
    } finally {
      setIsGeneratingProfiles(false)
    }
  }

  const handleOpenCreateProfile = () => {
    const volumeId = manualPlanningVolumeId || planningVolumeId || chapterOutlineVolumeId || Number(currentVolume?.id)
    if (!volumeId) {
      message.error('暂未识别到当前章节所属卷，请重新选择章节或刷新页面后重试')
      return
    }

    const currentPlanningVolume = volumes.find((item) => Number(item.id) === Number(volumeId)) || planningVolume || null
    const emptyProfile: VolumeCharacterProfile = {
      volumeId,
      volumeNumber: currentPlanningVolume?.volumeNumber,
      name: '',
      characterName: '',
      summary: '',
      description: '',
      rawProfile: '',
    }

    setDetailProfile(emptyProfile)
    setEditingProfile(emptyProfile)
    setProfileDetailVisible(true)
  }

  const handleSyncProfilesFromArchive = async () => {
    const volumeId = manualPlanningVolumeId || planningVolumeId || chapterOutlineVolumeId || Number(currentVolume?.id)
    if (!volumeId) {
      message.error('暂未识别到当前章节所属卷，请重新选择章节或刷新页面后重试')
      return
    }
    setIsSyncingProfiles(true)
    try {
      const result = await syncVolumeCharacterProfiles(volumeId)
      const count = Number(result.count ?? 0)
      setProfileCount(count)
      setPlanningProfiles(
        Array.isArray(result.profiles) ? result.profiles.map((item) => normalizeVolumeCharacterProfile(item)) : []
      )
      message.success(count > 0 ? `已从全书设定同步 ${count} 个人设` : '全书角色档案中暂无可用角色')
    } catch (error: any) {
      message.error(formatAIErrorMessage(error))
    } finally {
      setIsSyncingProfiles(false)
    }
  }

  const handleSaveDetailProfile = async () => {
    if (!detailProfile || !editingProfile) return

    const trimmedCharacterName = typeof (editingProfile.name ?? editingProfile.characterName) === 'string'
      ? String(editingProfile.name ?? editingProfile.characterName).trim()
      : ''
    if (!detailProfile.id && !trimmedCharacterName) {
      message.warning('请先填写角色名')
      return
    }

    const payload = VOLUME_PROFILE_EDITABLE_FIELDS.reduce((acc, field) => {
      const rawValue = editingProfile[field.key]
      acc[field.key] = typeof rawValue === 'string' ? rawValue.trim() : ''
      return acc
    }, {} as Partial<VolumeCharacterProfile>)

    if (!detailProfile.id) {
      payload.name = trimmedCharacterName
      payload.characterName = trimmedCharacterName
    }

    setProfileSaving(true)
    try {
      let savedProfile: VolumeCharacterProfile
      if (detailProfile.id) {
        savedProfile = await updateVolumeCharacterProfile(detailProfile.id, payload)
      } else {
        const volumeId = Number(detailProfile.volumeId ?? manualPlanningVolumeId ?? planningVolumeId ?? chapterOutlineVolumeId ?? currentVolume?.id)
        if (!Number.isFinite(volumeId) || volumeId <= 0) {
          throw new Error('无法确定卷ID，请刷新页面重试')
        }
        savedProfile = await createVolumeCharacterProfile(volumeId, payload)
      }

      const nextProfile = normalizeVolumeCharacterProfile({
        ...detailProfile,
        ...savedProfile,
        rawProfile: '',
      })

      setDetailProfile(nextProfile)
      setPlanningProfiles((prev) => {
        const exists = nextProfile.id != null && prev.some((item) => item.id === nextProfile.id)
        if (exists) {
          return prev.map((item) => (item.id === nextProfile.id ? nextProfile : item))
        }
        return [...prev, nextProfile]
      })
      setProfileCount((prev) => {
        if (detailProfile.id) {
          return prev
        }
        const nextCount = (prev ?? planningProfiles.length) + 1
        return nextCount
      })
      setEditingProfile(null)
      message.success(detailProfile.id ? '人设已保存' : '人设已新增')
    } catch (error: any) {
      message.error(formatAIErrorMessage(error))
    } finally {
      setProfileSaving(false)
    }
  }

  const handleDeletePlanningProfile = async (profile: VolumeCharacterProfile) => {
    const profileId = Number(profile.id)
    if (!Number.isFinite(profileId) || profileId <= 0) {
      message.warning('未保存的人设无法删除')
      return
    }

    const profileName = profile.characterName?.trim() || '未命名角色'
    modal.confirm({
      title: '确认删除',
      content: `确定要删除人设“${profileName}”吗？`,
      okText: '删除',
      okButtonProps: { danger: true },
      cancelText: '取消',
      centered: true,
      onOk: async () => {
        setProfileDeletingId(profileId)
        try {
          await deleteVolumeCharacterProfile(profileId)
          let nextProfileCount = 0
          setPlanningProfiles((prev) => {
            const next = prev.filter((item) => item.id !== profileId)
            nextProfileCount = next.length
            return next
          })
          setProfileCount(nextProfileCount)

          if (detailProfile?.id === profileId) {
            setProfileDetailVisible(false)
            setDetailProfile(null)
            setEditingProfile(null)
          }

          message.success('人设删除成功')
        } catch (error: any) {
          message.error(formatAIErrorMessage(error))
        } finally {
          setProfileDeletingId(null)
        }
      },
    })
  }

  const refreshPlanningProfiles = async (volumeIdOverride?: number, silent = false) => {
    const volumeId = volumeIdOverride || manualPlanningVolumeId || planningVolumeId || chapterOutlineVolumeId || Number(currentVolume?.id)
    if (!volumeId) return
    setPlanningProfilesLoading(true)
    try {
      const result = await getVolumeCharacterProfiles(volumeId)
      const count = Number(result.count ?? 0)
      setProfileCount(count)
      setPlanningProfiles(
        Array.isArray(result.profiles) ? result.profiles.map((item) => normalizeVolumeCharacterProfile(item)) : []
      )
    } catch (error: any) {
      console.warn('获取本卷人设失败', error)
      if (!silent) message.error(formatAIErrorMessage(error))
    } finally {
      setPlanningProfilesLoading(false)
    }
  }

  const refreshPlanningOutlines = async (volumeIdOverride?: number) => {
    const volumeId = volumeIdOverride || manualPlanningVolumeId || planningVolumeId || chapterOutlineVolumeId || Number(currentVolume?.id)
    if (!volumeId) return
    setPlanningOutlinesLoading(true)
    try {
      const list = await getChapterOutlinesByVolume(volumeId, true)
      setChapterOutlineList(list)
    } catch (error) {
      console.warn('获取细纲列表失败', error)
      message.error('获取细纲列表失败')
    } finally {
      setPlanningOutlinesLoading(false)
    }
  }

  const resolvePlanningVolumeId = async (): Promise<number | null> => {
    if (!novelIdNumber) return null
    let volumeList = volumes
    if (!volumeList || volumeList.length === 0) {
      try {
        volumeList = await novelVolumeService.getVolumesByNovelId(novelIdNumber.toString())
        setVolumes(volumeList)
      } catch (error) {
        console.warn('加载卷列表失败', error)
        return null
      }
    }
    if (!volumeList || volumeList.length === 0) return null
    const manualVolume = manualPlanningVolumeId
      ? volumeList.find((item) => Number(item.id) === Number(manualPlanningVolumeId))
      : null
    const volumeForChapter = manualVolume || findVolumeForChapter(selectedChapter?.chapterNumber ?? null)
    const volumeId = Number(volumeForChapter?.id ?? volumeList[0].id)
    if (!Number.isFinite(volumeId)) return null
    if (volumeForChapter) {
      setCurrentVolume(volumeForChapter)
      saveWritingActiveVolumeId(novelIdNumber, volumeForChapter.id)
    }
    setPlanningVolumeId(volumeId)
    setChapterOutlineVolumeId(volumeId)
    return volumeId
  }

  const handleOpenVolumePlanning = async () => {
    if (editingType !== 'chapter' || !selectedChapter) {
      message.warning('请先在左侧选择一个章节')
      return
    }
    const volumeId = await resolvePlanningVolumeId()
    if (!volumeId) {
      message.error('未检测到当前章节所属卷，请先补充卷规划后再试')
      return
    }
    setDetailProfile(null)
    setDetailOutline(null)
    setVolumePlanningVisible(true)
    refreshPlanningProfiles(volumeId)
    refreshPlanningOutlines(volumeId)
  }

  const openProfileGenerateModal = async (mode: 'replace' | 'append' = 'replace') => {
    const volumeId = await resolvePlanningVolumeId()
    if (!volumeId) {
      message.error('暂未识别到当前章节所属卷，请重新选择章节或刷新页面后重试')
      return
    }
    setProfileGenerateMode(mode)
    if (mode === 'append') {
      setProfileAppendCount(3)
      if (!profileGenerationRequirement.trim()) {
        setProfileGenerationRequirement('请基于当前本卷剧情和已有人设，继续补充缺失但有剧情作用的新角色。')
      }
    }
    setProfileGenerateModalVisible(true)
  }

  // 打开章纲生成弹窗
  const openOutlineGenerateModal = async () => {
    const volumeId = await resolvePlanningVolumeId()
    if (!volumeId) {
      message.error('暂未识别到当前章节所属卷，请重新选择章节或刷新页面后重试')
      return
    }

    await refreshPlanningOutlines(volumeId)
    setOutlineMissingModalVisible(false)
    setOutlineGenerateModalVisible(true)
  }

  const planningVolume = useMemo(() => {
    const candidateId = manualPlanningVolumeId || planningVolumeId || chapterOutlineVolumeId || currentVolume?.id
    if (candidateId && volumes && volumes.length > 0) {
      const matched = volumes.find((v) => Number(v.id) === Number(candidateId))
      if (matched) return matched
    }
    return currentVolume || volumes[0] || null
  }, [manualPlanningVolumeId, planningVolumeId, chapterOutlineVolumeId, currentVolume, volumes])

  const nextVolumeSourceVolume = useMemo(() => {
    if (nextVolumeSourceVolumeId) {
      return volumes.find((volume) => Number(volume.id) === Number(nextVolumeSourceVolumeId)) || currentVolume
    }
    return currentVolume
  }, [currentVolume, nextVolumeSourceVolumeId, volumes])

  const sortedOutlineList = useMemo(() => {
    return normalizeVolumePlanningOutlines(planningVolume, chapterOutlineList)
  }, [chapterOutlineList, planningVolume])

  const nextOutlineBatchInfo = useMemo(() => {
    const nextVolume = planningVolume ? findNextVolume(Number(planningVolume.id), volumes) : null
    const { isFirstBatch, startCiv, endCiv, isExtension, isComplete, count, startGlobal, endGlobal } = resolveVolumeOutlineBatch(
      planningVolume, sortedOutlineList, selectedChapter ? [...chapters, selectedChapter] : chapters, outlineBatchSize, nextVolume,
    )

    if (isComplete) {
      return {
        isComplete: true,
        isFirstBatch: false,
        startCiv,
        endCiv,
        count: 0,
        rangeLabel: '',
        buttonLabel: '本卷细纲已全部生成',
        shortButtonLabel: '细纲已覆盖全卷',
        fullDescription: '本卷所有章节细纲已生成完毕',
      }
    }

    // 全局章节范围计算（结合分卷在全书中的起始章节偏移）
    const volumeStart = Number(planningVolume?.chapterStart ?? 0)
    let rangeLabel = ''
    if (volumeStart > 0) {
      rangeLabel = startGlobal === endGlobal ? `第${startGlobal}章` : `第${startGlobal}-${endGlobal}章`
    } else {
      rangeLabel = startCiv === endCiv ? `第${startCiv}章` : `第${startCiv}-${endCiv}章`
    }

    const actionPrefix = isExtension
      ? `继续补写${count}章细纲`
      : isFirstBatch
      ? '生成首批细纲'
      : (count < outlineBatchSize ? `生成剩余${count}章细纲` : `生成后${count}章细纲`)

    const buttonLabel = `${actionPrefix} (${rangeLabel})`
    const shortButtonLabel = isExtension ? `补写细纲 (${count}章)` : isFirstBatch ? `首批细纲 (${count}章)` : `后${count}章细纲`

    return {
      isComplete: false,
      isFirstBatch,
      startCiv,
      endCiv,
      count,
      rangeLabel,
      actionPrefix,
      buttonLabel,
      shortButtonLabel,
      fullDescription: isExtension
        ? `本次将补写 ${rangeLabel}（共 ${count} 章）细纲，延长当前卷并承接已有剧情。可填写要求调整结局。`
        : `本次将连续规划 ${rangeLabel}（卷内第 ${startCiv}-${endCiv} 章，共 ${count} 章）细纲，自动承接前文角色与情节伏笔。`,
    }
  }, [sortedOutlineList, planningVolume, outlineBatchSize, volumes, chapters, selectedChapter])

  const outlineRangeText = useMemo(() => {
    if (nextOutlineBatchInfo.isComplete || !nextOutlineBatchInfo.rangeLabel) return ''
    return `待规划: ${nextOutlineBatchInfo.rangeLabel} (${nextOutlineBatchInfo.count}章)`
  }, [nextOutlineBatchInfo])

  const profileReady = (profileCount ?? 0) > 0
  const volumeTitle = planningVolume?.title || (planningVolume?.volumeNumber ? `第${planningVolume.volumeNumber}卷` : '当前卷')
  const volumeRangeText = planningVolume?.chapterStart && planningVolume?.chapterEnd
    ? `第 ${planningVolume.chapterStart} - ${planningVolume.chapterEnd} 章`
    : '章节范围待定'
  const outlineCoverageText = useMemo(() => {
    const maxCivFromList = sortedOutlineList.reduce((max, item) => {
      const civ = Number(item.chapterInVolume ?? 0)
      return civ > max ? civ : max
    }, 0)
    const maxCiv = maxCivFromList
    if (maxCiv > 0) {
      const globalChapter = Number(planningVolume?.chapterStart || 1) + maxCiv - 1
      return `已覆盖到全书第 ${globalChapter} 章（卷内第 ${maxCiv} 章）`
    }
    return '尚未生成细纲'
  }, [sortedOutlineList, planningVolume])
  const planningCurrentCiv = selectedChapter && planningVolume
    && Number(findVolumeForChapter(selectedChapter.chapterNumber ?? null)?.id) === Number(planningVolume.id)
    ? Number(selectedChapter.chapterNumber) - Number(planningVolume.chapterStart) + 1 : 0
  const planningTotalChapters = resolveTotalChaptersInVolume(planningVolume)
  const planningOutlineReminderInfo = planningVolume ? {
    volumeId: Number(planningVolume.id),
    lastOutlineChapterInVolume: sortedOutlineList.reduce((max, item) => Math.max(max, item.chapterInVolume || 0), 0),
    currentChapterInVolume: planningCurrentCiv > 0 ? planningCurrentCiv : undefined,
    totalChapters: planningTotalChapters ?? undefined,
  } : null
  const progressText = planningCurrentCiv > 0 && planningTotalChapters && planningCurrentCiv <= planningTotalChapters
    ? `当前进度 ${planningCurrentCiv}/${planningTotalChapters}`
    : planningCurrentCiv > 0
    ? `当前进度 第 ${planningCurrentCiv} 章`
    : '当前进度待定'
  const visibleAgentRuns = useMemo(() => {
    if (agentThreadRunIds === null) {
      return agentRuns
    }
    const visibleIds = new Set(agentThreadRunIds)
    return agentRuns.filter((run) => visibleIds.has(run.id))
  }, [agentRuns, agentThreadRunIds])

  const visibleActiveAgentRun = useMemo(() => {
    if (!activeAgentRun) {
      return null
    }
    if (agentThreadRunIds === null) {
      return activeAgentRun
    }
    return agentThreadRunIds.includes(activeAgentRun.id) ? activeAgentRun : null
  }, [activeAgentRun, agentThreadRunIds])

  const handleOpenPlanningOutlineDetail = async (item: VolumeChapterOutline) => {
                                setDetailOutline(item)
                                setDetailOutlineEditing(false)
                                setEditingDetailFields({})
                                setOutlineDetailVisible(true)
                                // 拉完整数据（summary=false）
                                try {
                                  const detailVolumeId = Number(
                                    item.volumeId ?? manualPlanningVolumeId ?? planningVolumeId ?? chapterOutlineVolumeId ?? currentVolume?.id
                                  )
                                  if (!Number.isFinite(detailVolumeId) || detailVolumeId <= 0) {
                                    return
                                  }
                                  const full = await getChapterOutlinesByVolume(detailVolumeId, false)
                                  const found = full.find((o) => o.id === item.id)
                                  if (found) setDetailOutline(found)
                                } catch { /* 保持已有数据 */ }
                              }

  const toolPanelNode = (
    <div className="writing-assistant-shell">
      <div className="writing-assistant-body">
        {assistantMode === 'generate' || isAgentDisabled ? (
          <ToolPanel
            isGenerating={isGenerating}
            generatorId={generatorId}
            onGeneratorChange={setGeneratorId}
            selectedModel={selectedModel}
            onModelChange={setSelectedModel}
            temperature={temperature}
            onTemperatureChange={setTemperature}
            referenceFiles={referenceFiles}
            onUploadReferenceFile={handleUploadReference}
            onDeleteReferenceFile={handleDeleteReference}
            onSelectReferenceFiles={setSelectedReferenceIds}
            selectedReferenceFileIds={selectedReferenceIds}
            linkedDocuments={allDocuments}
            onSelectLinkedDocuments={setSelectedLinkedIds}
            selectedLinkedDocumentIds={selectedLinkedIds}
            writingStyleId={writingStyleId}
            onWritingStyleChange={setWritingStyleId}
            aiInputValue={aiInput}
            onChangeAIInput={setAIInput}
            onSendAIRequest={handleSendAIRequest}
            aiOutput={aiOutput}
            generationPhases={generationPhases}
            hasContentStarted={hasContentStarted}
            folders={folders}
            documentsMap={documentsMap}
            onCopyAIOutput={handleCopyAIOutput}
            onReplaceWithAIOutput={handleReplaceContent}
            generationStatus={generationStatus}
            canReplaceAIOutput={['complete', 'memory_pending'].includes(generationStatus) && generationSourceRef.current?.type === editingType && generationSourceRef.current?.id === (editingType === 'chapter' ? selectedChapter?.id : selectedDocument?.id)}
            onStopGeneration={handleStopGeneration}
            aiHistory={aiHistoryItems}
            onClearAIHistory={handleClearAIHistory}
            generators={generators}
            searchResults={searchResults}
            onSelectSearchResult={handleSelectDocument}
            novelId={novelIdNumber}
            novelTitle={novelTitle}
            chapters={chapters}
            onLoadChapter={async (chapterId) => getChapterById(chapterId)}
            currentChapterNumber={
              editingType === 'chapter' ? selectedChapter?.chapterNumber ?? null : null
            }
            currentVolumeId={currentVolume ? Number(currentVolume.id) : null}
            currentVolumeNumber={currentVolume?.volumeNumber ?? null}
            onShowGraph={() => setGraphModalVisible(true)}
            onShowInspiration={() => setInspirationModalVisible(true)}
            onShowHistory={handleShowHistory}
            batchGenerationEnabled={batchGenerationEnabled}
            onBatchGenerationEnabledChange={setBatchGenerationEnabled}
            batchGenerationConfigVisible={batchGenerationConfigVisible}
            batchGenerationPreparing={batchGenerationPreparing}
            batchGenerationRunning={batchGenerationRunning}
            batchGenerationStart={batchGenerationStart}
            batchGenerationTargetCount={batchGenerationTargetNumbers.length}
            batchGenerationCount={batchGenerationCount}
            batchGenerationProgress={batchGenerationProgress}
            onBatchGenerationCountChange={setBatchGenerationCount}
            onStartBatchGeneration={() => void startBatchGeneration()}
            onCancelBatchGenerationSetup={cancelBatchGenerationSetup}
            onStopBatchGeneration={stopBatchGeneration}
            assistantMode={assistantMode}
            onAssistantModeChange={setAssistantMode}
            showAgentMode={!isAgentDisabled}
          />
        ) : (
          <>
            <AgentPanel
              loading={agentLoading}
              activeRun={visibleActiveAgentRun}
              runs={visibleAgentRuns}
              requestValue={agentRequest}
              onRequestChange={setAgentRequest}
              modelLabel="专业模型"
              selectedModel={selectedModel}
              onModelChange={setSelectedModel}
              onSend={handleSendAgentMessage}
              onCancelRun={handleCancelAgentRun}
              onNewThread={handleNewAgentThread}
              onShowGraph={() => setGraphModalVisible(true)}
              onShowInspiration={() => setInspirationModalVisible(true)}
              onShowHistory={handleShowHistory}
              onSwitchMode={() => setAssistantMode('generate')}
              onOpenSkills={() => navigate('/agent-skills')}
              skills={agentSkills}
              selectedSkillIds={selectedAgentSkillIds}
              onSelectedSkillIdsChange={setSelectedAgentSkillIds}
              folders={folders}
              documentsMap={documentsMap}
              selectedLinkedDocumentIds={selectedLinkedIds}
              onSelectLinkedDocuments={setSelectedLinkedIds}
              generation={{
                visible: agentGenerationView.visible,
                generating: isGenerating,
                targetChapterNumber: agentGenerationView.targetChapterNumber,
                content: aiOutput,
                phases: generationPhases,
                collapsed: agentGenerationView.collapsed,
                onToggleCollapse: () =>
                  setAgentGenerationView((prev) => ({
                    ...prev,
                    collapsed: !prev.collapsed,
                  })),
              }}
            />
          </>
        )}
      </div>
    </div>
  )

  const editorDocument = useMemo(() => {
    if (editingType === 'chapter' && selectedChapter) {
      return {
        id: selectedChapter.id,
        title: selectedChapter.title,
        content: selectedChapter.content || '',
        wordCount: selectedChapter.wordCount || 0,
        novelId: selectedChapter.novelId,
        folderId: 0,
        documentType: 'chapter' as any,
        sortOrder: 0,
        createdAt: selectedChapter.createdAt || '',
        updatedAt: selectedChapter.updatedAt || '',
      }
    }
    return selectedDocument
  }, [editingType, selectedChapter, selectedDocument])

  if (loading) {
    return (
      <div className="writing-studio-loading">
        <Spin size="large" />
      </div>
    )
  }

  return (
    <Layout className="writing-studio">
      <Sider width={leftSidebarWidth} className="writing-sidebar" theme="light">
        <div className="writing-sidebar-shell">
          <div className="writing-sidebar-tree">
            <FileTree
              novelTitle={novelTitle}
              folders={folders}
              chapters={chapters}
              documents={isSearching ? searchResults : allDocuments}
              selectedKey={selectedTreeKey}
              onSelectChapter={handleSelectChapter}
              onSelectDocument={handleSelectDocument}
              onSelectFolder={async (folder) => {
                if (!folder) {
                  setSelectedFolderId(null)
                  setSelectedTreeKey('root')
                  return
                }
                setSelectedFolderId(folder.id)
                setSelectedTreeKey(`folder-${folder.id}`)
                // “主要内容”是前端用于承载章节的虚拟目录，没有对应的
                // novel_folder 记录；不要拿 -999 去请求受权限校验的文档接口。
                if (folder.id !== -999) {
                  await loadFolderDocuments(folder.id)
                }
              }}
              onExpandFolder={(folder) => { if (folder.id > 0) void loadFolderDocuments(folder.id) }}
              onCreateFolder={handleCreateFolder}
              onCreateDocument={handleCreateDocument}
              onQuickAddChapter={handleQuickAddChapter}
              onSearch={handleSearchDocuments}
              onSearchClear={clearSearchResults}
              searchResult={writingSearch.result}
              searchLoading={writingSearch.loading}
              searchError={writingSearch.error}
              replaceBusy={replaceBusy}
              onSearchRetry={() => { void writingSearch.refresh() }}
              onReplaceAll={handleReplaceAll}
              onToolbarCreateFolder={() => {
                if (selectedFolderId) {
                  const folder = folders.find((f) => f.id === selectedFolderId)
                  handleCreateFolder(folder ?? null)
                } else {
                  handleCreateFolder(null)
                }
              }}
              onDeleteFolder={handleDeleteFolder}
              onDeleteDocument={handleDeleteDocument}
              onDeleteChapter={handleDeleteChapter}
              onRenameFolder={handleRenameFolder}
              onRenameDocument={handleRenameDocument}
              onRenameChapter={handleRenameChapter}
              onToolbarCreateDocument={() => {
                if (selectedFolderId) {
                  const folder = folders.find((f) => f.id === selectedFolderId)
                  if (folder) {
                    handleCreateDocument(folder)
                    return
                  }
                }
                message.info('请先在左侧目录选中一个文件夹（如“角色设定”“世界观”等），再新建文档')
              }}
            />
          </div>
          <div className="writing-transfer-wrap">
            <div className="writing-transfer-panel">
              <div className="writing-transfer-actions">
                <button
                  type="button"
                  className="writing-transfer-btn writing-transfer-btn-import"
                  onClick={() => {
                    syncSelectedChapterToList(selectedChapter)
                    setExportModalTab('import')
                    setExportVisible(true)
                  }}
                >
                  <span className="writing-transfer-btn-icon">
                    <UploadOutlined />
                  </span>
                  <span className="writing-transfer-btn-title">导入</span>
                </button>
                <button
                  type="button"
                  className="writing-transfer-btn writing-transfer-btn-export"
                  onClick={() => {
                    syncSelectedChapterToList(selectedChapter)
                    setExportModalTab('export')
                    setExportVisible(true)
                  }}
                >
                  <span className="writing-transfer-btn-icon">
                    <ExportOutlined />
                  </span>
                  <span className="writing-transfer-btn-title">导出</span>
                </button>
              </div>
            </div>
          </div>
        </div>
      </Sider>
      <Content className="writing-editor">
        {shouldUseToolsDrawer && !toolsDrawerVisible && (
          <div className="writing-tools-trigger">
            <Button
              type="primary"
              icon={<RocketOutlined />}
              onClick={() => setToolsDrawerVisible(true)}
            >
              {assistantMode === 'agent' && !isAgentDisabled ? 'Agent 助手' : 'AI助手'}
            </Button>
          </div>
        )}
        <EditorPanel
          storyNovelId={editingType === 'chapter' ? novelIdNumber : undefined}
          storyPromptTemplateId={writingStyleId ?? undefined}
          storyReferenceIds={selectedReferenceIds}
          storyDocumentIds={selectedLinkedIds}
          document={editorDocument}
          loading={loading}
          onChangeContent={onContentChange}
          onSave={async (doc) => {
            // 根据类型调用不同的保存接口，并清理队列中已过时的自动保存任务
            if (editingType === 'chapter' && selectedChapter) {
              await updateChapter(selectedChapter.id, {
                title: doc.title,
                content: doc.content,
              })
              autoSave.queue.forget({ type: 'chapter', id: selectedChapter.id })
            } else if (editingType === 'document' && selectedDocument) {
              await updateDocument(selectedDocument.id, {
                title: doc.title,
                content: doc.content,
              })
              autoSave.queue.forget({ type: 'document', id: selectedDocument.id })
            }
          }}
          lastSaveTime={lastSaveTime}
          isSaving={isSaving}
          saveError={autoSave.error}
          onRetrySave={() => { void flushPendingSaves() }}
          onShowHistory={handleShowHistory}
          onShowNovelOutline={async () => {
            setNovelOutlineModalVisible(true)
            await loadFullNovelOutline()
          }}
          onShowVolumeOutline={async () => {
            await loadVolumeOutline()
            setVolumeOutlineDrawerVisible(true)
          }}
          onShowVolumePlanning={editingType === 'chapter' ? handleOpenVolumePlanning : undefined}
          onShowSummary={async () => {
            await loadSummary()
            setSummaryDrawerVisible(true)
          }}
          onReviewManuscript={handleReviewManuscript}
          onRemoveAITrace={handleRemoveAITrace}
          onContinueFromPosition={editingType === 'chapter' && !isGenerating && !batchGenerationRunning
            ? handleOpenChapterContinuation
            : undefined}
          onTitleChange={async (newTitle) => {
            if (editingType === 'chapter' && selectedChapter) {
              await updateChapter(selectedChapter.id, { title: newTitle })
              setSelectedChapter((prev) => prev?.id === selectedChapter.id ? { ...prev, title: newTitle } : prev)
              setChapters((prev) => prev.map((c) => c.id === selectedChapter.id ? { ...c, title: newTitle } : c))
            } else if (editingType === 'document' && selectedDocument) {
              await updateDocument(selectedDocument.id, { title: newTitle })
              setSelectedDocument((prev) => prev?.id === selectedDocument.id ? { ...prev, title: newTitle } : prev)
            }
          }}
          chapterNumber={
            editingType === 'chapter' ? selectedChapter?.chapterNumber ?? null : null
          }
        />
      </Content>
      {!shouldUseToolsDrawer && (
        <Sider width={toolsSidebarWidth} className="writing-tools" theme="light">
          <div style={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
            {toolPanelNode}
          </div>
        </Sider>
      )}
      {shouldUseToolsDrawer && (
        <Drawer
          title={assistantMode === 'agent' && !isAgentDisabled ? 'Agent 写作工作台' : 'AI写作助手'}
          placement="right"
          width={toolsDrawerWidth}
          mask={false}
          open={toolsDrawerVisible}
          onClose={() => setToolsDrawerVisible(false)}
          className="writing-tools-drawer"
          styles={{ body: { padding: 0, height: '100%' } }}
        >
          <div className="writing-tools-drawer-body">
            {toolPanelNode}
          </div>
        </Drawer>
      )}

      <ChapterContinuationModal
        continuationModalVisible={continuationModalVisible}
        continuationGenerating={continuationGenerating}
        handleCloseChapterContinuation={handleCloseChapterContinuation}
        handleStopChapterContinuation={handleStopChapterContinuation}
        handleStartChapterContinuation={handleStartChapterContinuation}
        continuationOutput={continuationOutput}
        handleApplyChapterContinuation={handleApplyChapterContinuation}
        continuationSource={continuationSource}
        continuationRequirement={continuationRequirement}
        setContinuationRequirement={setContinuationRequirement}
        continuationPhase={continuationPhase}
      />

      {/* 正文历史版本弹窗 */}
      <VersionHistoryModal
        editingType={editingType}
        historyModalVisible={historyModalVisible}
        setHistoryModalVisible={setHistoryModalVisible}
        historyLoading={historyLoading}
        versionHistory={versionHistory}
        setHistoryPreviewItem={setHistoryPreviewItem}
        setHistoryPreviewVisible={setHistoryPreviewVisible}
        selectedChapter={selectedChapter}
        setSelectedChapter={setSelectedChapter}
        selectedDocument={selectedDocument}
        setSelectedDocument={setSelectedDocument}
        onContentChange={onContentChange}
        message={message}
      />

      {/* 全书大纲 */}
      <NovelOutlineModal
        novelOutlineModalVisible={novelOutlineModalVisible}
        closeNovelOutlineModal={closeNovelOutlineModal}
        editingNovelOutline={editingNovelOutline}
        setNovelOutlineDraft={setNovelOutlineDraft}
        novelOutlineContent={novelOutlineContent}
        setEditingNovelOutline={setEditingNovelOutline}
        novelOutlineSaving={novelOutlineSaving}
        handleSaveFullNovelOutline={handleSaveFullNovelOutline}
        novelOutlineLoading={novelOutlineLoading}
        novelOutlineDraft={novelOutlineDraft}
      />

      {/* 卷大纲弹窗 */}
      <VolumeOutlineModal
        currentVolume={currentVolume}
        volumes={volumes}
        volumeOutlineDrawerVisible={volumeOutlineDrawerVisible}
        setVolumeOutlineDrawerVisible={setVolumeOutlineDrawerVisible}
        handleSaveVolumeOutline={handleSaveVolumeOutline}
        outlineLoading={outlineLoading}
      />

      {/* 卷规划弹窗 */}
      <VolumePlanningModal
        volumePlanningVisible={volumePlanningVisible}
        setVolumePlanningVisible={setVolumePlanningVisible}
        VOLUME_PLANNING_MODAL_Z_INDEX={VOLUME_PLANNING_MODAL_Z_INDEX}
        volumeTitle={volumeTitle}
        volumeRangeText={volumeRangeText}
        outlineCoverageText={outlineCoverageText}
        progressText={progressText}
        outlineRangeText={outlineRangeText}
        isGeneratingNextVolume={isGeneratingNextVolume}
        handleGenerateNextVolumeBlueprint={handleGenerateNextVolumeBlueprint}
        profileCount={profileCount}
        openProfileGenerateModal={openProfileGenerateModal}
        isGeneratingProfiles={isGeneratingProfiles}
        profileReady={profileReady}
        planningProfilesLoading={planningProfilesLoading}
        handleOpenCreateProfile={handleOpenCreateProfile}
        refreshPlanningProfiles={refreshPlanningProfiles}
        planningProfiles={planningProfiles}
        setDetailProfile={setDetailProfile}
        setEditingProfile={setEditingProfile}
        setProfileDetailVisible={setProfileDetailVisible}
        handleDeletePlanningProfile={handleDeletePlanningProfile}
        profileDeletingId={profileDeletingId}
        handleSyncProfilesFromArchive={handleSyncProfilesFromArchive}
        isSyncingProfiles={isSyncingProfiles}
        nextOutlineBatchInfo={nextOutlineBatchInfo}
        outlineBatchSize={outlineBatchSize}
        setOutlineBatchSize={setOutlineBatchSize}
        openOutlineGenerateModal={openOutlineGenerateModal}
        isGeneratingOutline={isGeneratingOutline}
        sortedOutlineList={sortedOutlineList}
        outlineReminderInfo={planningOutlineReminderInfo}
        setRegenFrom={setRegenFrom}
        setRegenTo={setRegenTo}
        setRegenModalVisible={setRegenModalVisible}
        isRegenerating={isRegenerating}
        planningOutlinesLoading={planningOutlinesLoading}
        refreshPlanningOutlines={refreshPlanningOutlines}
        outlineGenerateProgress={outlineGenerateProgress}
        outlineGeneratePercent={outlineGeneratePercent}
        handleOpenPlanningOutlineDetail={handleOpenPlanningOutlineDetail}
        handleDeletePlanningOutline={handleDeletePlanningOutline}
        isOutlineChapterWritten={isOutlineChapterWritten}
        outlineDeletingId={outlineDeletingId}
      />

      {/* 结束当前卷确认弹窗。使用受控 Modal，确保确认按钮稳定触发下一卷流式请求。 */}
      <NextVolumeConfirmModal
        nextVolumeConfirmVisible={nextVolumeConfirmVisible}
        isGeneratingNextVolume={isGeneratingNextVolume}
        isSavingNextVolumeBlueprint={isSavingNextVolumeBlueprint}
        setNextVolumeConfirmVisible={setNextVolumeConfirmVisible}
        setNextVolumePendingSourceVolumeId={setNextVolumePendingSourceVolumeId}
        handleConfirmNextVolumeGeneration={handleConfirmNextVolumeGeneration}
        VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX={VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX}
        volumes={volumes}
        nextVolumePendingSourceVolumeId={nextVolumePendingSourceVolumeId}
        currentVolume={currentVolume}
      />

      {/* 下一卷蓝图流式生成、编辑与确认弹窗 */}
      <NextVolumeBlueprintModal
        nextVolumeBlueprintModalVisible={nextVolumeBlueprintModalVisible}
        handleCloseNextVolumeBlueprintModal={handleCloseNextVolumeBlueprintModal}
        isSavingNextVolumeBlueprint={isSavingNextVolumeBlueprint}
        VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX={VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX}
        nextVolumeSourceVolume={nextVolumeSourceVolume}
        isGeneratingNextVolume={isGeneratingNextVolume}
        nextVolumeBlueprint={nextVolumeBlueprint}
        nextVolumeBlueprintEditing={nextVolumeBlueprintEditing}
        setNextVolumeBlueprintEditing={setNextVolumeBlueprintEditing}
        setNextVolumeBlueprint={setNextVolumeBlueprint}
        nextVolumeGenerationStatus={nextVolumeGenerationStatus}
        nextVolumeIdea={nextVolumeIdea}
        setNextVolumeIdea={setNextVolumeIdea}
        handleRegenerateNextVolumeBlueprint={handleRegenerateNextVolumeBlueprint}
        handleSaveNextVolumeBlueprint={handleSaveNextVolumeBlueprint}
      />

      {/* 人设详情弹窗 */}
      <ProfileDetailModal
        profileDetailVisible={profileDetailVisible}
        setProfileDetailVisible={setProfileDetailVisible}
        setDetailProfile={setDetailProfile}
        setEditingProfile={setEditingProfile}
        VOLUME_PLANNING_DETAIL_MODAL_Z_INDEX={VOLUME_PLANNING_DETAIL_MODAL_Z_INDEX}
        detailProfile={detailProfile}
        editingProfile={editingProfile}
        profileSaving={profileSaving}
        handleSaveDetailProfile={handleSaveDetailProfile}
      />

      {/* 细纲详情/编辑弹窗 */}
      <OutlineDetailModal
        outlineDetailVisible={outlineDetailVisible}
        setOutlineDetailVisible={setOutlineDetailVisible}
        setDetailOutlineEditing={setDetailOutlineEditing}
        setEditingDetailFields={setEditingDetailFields}
        VOLUME_PLANNING_DETAIL_MODAL_Z_INDEX={VOLUME_PLANNING_DETAIL_MODAL_Z_INDEX}
        detailOutline={detailOutline}
        detailOutlineEditing={detailOutlineEditing}
        detailOutlineSaving={detailOutlineSaving}
        handleSaveDetailOutline={handleSaveDetailOutline}
        editingDetailFields={editingDetailFields}
      />

      {/* 重新生成细纲弹窗 */}
      <OutlineRegenerationModal
        regenModalVisible={regenModalVisible}
        setRegenModalVisible={setRegenModalVisible}
        VOLUME_PLANNING_REGEN_MODAL_Z_INDEX={VOLUME_PLANNING_REGEN_MODAL_Z_INDEX}
        isRegenerating={isRegenerating}
        handleRegenerateChapterOutline={handleRegenerateChapterOutline}
        regenFrom={regenFrom}
        regenTo={regenTo}
        outlineCoverageText={outlineCoverageText}
        outlineReminderInfo={planningOutlineReminderInfo}
        sortedOutlineList={sortedOutlineList}
        setRegenFrom={setRegenFrom}
        setRegenTo={setRegenTo}
        outlineTaskModel={outlineTaskModel}
        outlineTaskTemplate={outlineTaskTemplate}
        setOutlineTaskModel={setOutlineTaskModel}
        setOutlineTaskTemplate={setOutlineTaskTemplate}
        outlineGenerationRequirement={outlineGenerationRequirement}
        setOutlineGenerationRequirement={setOutlineGenerationRequirement}
      />


      {/* 章节章纲弹窗 (Modernized) */}
      <ChapterOutlineModal
        chapterOutlineLoading={chapterOutlineLoading}
        editingChapterOutline={editingChapterOutline}
        chapterOutlineListVisible={chapterOutlineListVisible}
        setChapterOutlineListVisible={setChapterOutlineListVisible}
        setChapterOutlineVolumeId={setChapterOutlineVolumeId}
        setEditingChapterOutline={setEditingChapterOutline}
        chapterOutlineListLoading={chapterOutlineListLoading}
        chapterOutlineVolumeId={chapterOutlineVolumeId}
        chapterOutlineList={chapterOutlineList}
        handleSelectOutlineChapter={handleSelectOutlineChapter}
        setChapterOutlineListLoading={setChapterOutlineListLoading}
        setChapterOutlineList={setChapterOutlineList}
        handleSaveChapterOutline={handleSaveChapterOutline}
      />

      {/* 历史版本预览抽屉 */}
      <HistoryPreviewDrawer
        historyPreviewVisible={historyPreviewVisible}
        setHistoryPreviewVisible={setHistoryPreviewVisible}
        setHistoryPreviewItem={setHistoryPreviewItem}
        historyPreviewItem={historyPreviewItem}
      />

      <ManuscriptReviewDrawer
        open={reviewDrawerVisible}
        onOpenChange={setReviewDrawerVisible}
        loading={isReviewing}
        result={reviewResult}
        model={reviewTaskModel}
        defaultModel={selectedModel}
        templateId={reviewTaskTemplate}
        onModelChange={setReviewTaskModel}
        onTemplateChange={setReviewTaskTemplate}
        input={reviewInput}
        onInputChange={setReviewInput}
        onStart={executeReviewManuscript}
        onStop={handleStopReviewManuscript}
        onResultChange={setReviewResult}
        message={message}
      />
      <TraceRemovalDrawer
        open={traceRemovalDrawerVisible}
        onOpenChange={setTraceRemovalDrawerVisible}
        loading={isRemovingTrace}
        mode={traceMode}
        onModeChange={setTraceMode}
        resultComplete={traceResultComplete}
        result={processedContent}
        model={traceTaskModel}
        defaultModel={selectedModel}
        templateId={traceTaskTemplate}
        onModelChange={setTraceTaskModel}
        onTemplateChange={setTraceTaskTemplate}
        input={traceInput}
        onInputChange={value => {
          traceRemovalAbortRef.current?.abort()
          traceRemovalAbortRef.current = null
          setIsRemovingTrace(false)
          if (value !== traceInput) {
            setTraceInput(value)
            setTraceResultComplete(false)
          }
        }}
        onStart={executeRemoveAITrace}
        onStop={handleStopRemoveAITrace}
        message={message}
        onApply={handleApplyTraceResult}
      />

      <StoryMemorySyncModal {...memoryGate.modalProps} model={selectedModel} onModelChange={setSelectedModel} />
      <GraphDataModal
        visible={graphModalVisible}
        novelId={novelIdNumber}
        novelTitle={novelTitle || ''}
        model={selectedModel}
        proseSaving={manualSaving}
        beforeSync={flushPendingSaves}
        onClose={() => setGraphModalVisible(false)}
      />
      <InspirationPoolModal
        visible={inspirationModalVisible}
        novelId={novelIdNumber}
        onClose={() => setInspirationModalVisible(false)}
      />

      {/* 概要抽屉 */}
      <SummaryDrawer
        data={summaryData}
        open={summaryDrawerVisible}
        onOpenChange={setSummaryDrawerVisible}
        loading={summaryLoading}
        generating={summaryGenerating}
        onGenerate={handleGenerateSummary}
      />

      <ExportModal
        visible={exportVisible}
        onCancel={() => setExportVisible(false)}
        novelId={novelIdNumber}
        novelTitle={novelTitle}
        chapters={chapters}
        initialTab={exportModalTab}
        onImportSuccess={async () => {
          const refreshedChapters = await getChaptersByNovel(novelIdNumber)
          setChapters(refreshedChapters)

          if (refreshedChapters.length > 0) {
            const latestChapter = [...refreshedChapters].sort(
              (a, b) => (b.chapterNumber || 0) - (a.chapterNumber || 0)
            )[0]
            const detail = await getChapterById(latestChapter.id)
            setEditingType('chapter')
            setSelectedChapter(detail)
          }
        }}
      />

      {/* 细纲缺失提醒弹窗 - 美化版 */}
      <OutlineMissingModal
        outlineMissingModalVisible={outlineMissingModalVisible}
        setOutlineMissingModalVisible={setOutlineMissingModalVisible}
        outlineMissingSource={outlineMissingSource}
        selectedChapter={selectedChapter}
        openVolumePlanningFromGeneratePrompt={openVolumePlanningFromGeneratePrompt}
        openOutlineGenerateModal={openOutlineGenerateModal}
        nextOutlineBatchInfo={nextOutlineBatchInfo}
        outlineBatchSize={outlineBatchSize}
        handleSendAIRequest={handleSendAIRequest}
      />

      <ProfileGenerationModal
        profileGenerateModalVisible={profileGenerateModalVisible}
        isGeneratingProfiles={isGeneratingProfiles}
        setProfileGenerateModalVisible={setProfileGenerateModalVisible}
        VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX={VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX}
        profileGenerateMode={profileGenerateMode}
        profileReady={profileReady}
        volumeTitle={volumeTitle}
        volumeRangeText={volumeRangeText}
        profileAppendCount={profileAppendCount}
        setProfileAppendCount={setProfileAppendCount}
        profileGenerationRequirement={profileGenerationRequirement}
        setProfileGenerationRequirement={setProfileGenerationRequirement}
        handleGenerateVolumeProfiles={handleGenerateVolumeProfiles}
      />

      {/* 细纲生成配置 */}
      <OutlineGenerationModal
        outlineGenerateModalVisible={outlineGenerateModalVisible}
        isGeneratingOutline={isGeneratingOutline}
        setOutlineGenerateModalVisible={setOutlineGenerateModalVisible}
        VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX={VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX}
        volumes={volumes}
        manualPlanningVolumeId={manualPlanningVolumeId}
        chapterOutlineVolumeId={chapterOutlineVolumeId}
        nextOutlineBatchInfo={nextOutlineBatchInfo}
        outlineBatchSize={outlineBatchSize}
        outlineGenerateProgress={outlineGenerateProgress}
        outlineGeneratePercent={outlineGeneratePercent}
        outlineTaskModel={outlineTaskModel}
        outlineTaskTemplate={outlineTaskTemplate}
        setOutlineTaskModel={setOutlineTaskModel}
        setOutlineTaskTemplate={setOutlineTaskTemplate}
        outlineGenerationRequirement={outlineGenerationRequirement}
        setOutlineGenerationRequirement={setOutlineGenerationRequirement}
        handleGenerateChapterOutline={handleGenerateChapterOutline}
      />
    </Layout>
  )
}

export default WritingStudioPage
