import request from './request'

export interface NovelListItem {
  id: number
  title: string
  subtitle: string
  authorName: string
  genre: string
  status: string
  creationStage: string
  outlineStatus: string
  isPublic: boolean
  wordCount: number
  chapterCount: number
  volumeCount: number
  targetTotalChapters: number
  plannedVolumeCount: number
  totalWordTarget: number
  characterCount: number
  characterProfileCount: number
  chapterOutlineCount: number
  foreshadowingCount: number
  chronicleCount: number
  worldTermCount: number
  description: string
  lastWritingAt?: string
  latestActivityAt?: string
  createdAt?: string
  updatedAt?: string
}

export interface NovelOverview {
  id: number
  title: string
  subtitle: string
  authorId: number
  createdBy: number
  authorName: string
  description: string
  coverImageUrl: string
  genre: string
  tags: string
  targetAudience: string
  status: string
  creationStage: string
  isPublic: boolean
  wordCount: number
  chapterCount: number
  targetTotalChapters: number
  wordsPerChapter: number
  plannedVolumeCount: number
  totalWordTarget: number
  rating: number
  ratingCount: number
  outline: string
  startedAt?: string
  completedAt?: string
  estimatedCompletion?: string
  createdAt?: string
  updatedAt?: string
}

export interface NovelOutlineDetail {
  id: number
  novelId: number
  title: string
  genre: string
  basicIdea: string
  coreTheme: string
  mainCharacters: string
  plotStructure: string
  worldSetting: string
  keyElements: string
  conflictTypes: string
  targetWordCount: number
  targetChapterCount: number
  status: string
  feedbackHistory: string
  revisionCount: number
  isAiGenerated: boolean
  lastModifiedByAi: string
  createdBy: number
  createdAt?: string
  updatedAt?: string
}

export interface NovelVolumeDetail {
  id: number
  novelId: number
  outlineId: number
  title: string
  theme: string
  description: string
  contentOutline: string
  volumeNumber: number
  chapterStart: number
  chapterEnd: number
  estimatedWordCount: number
  actualWordCount: number
  keyEvents: string
  characterDevelopment: string
  plotThreads: string
  status: string
  isAiGenerated: boolean
  lastModifiedByAi: string
  createdBy: number
  createdAt?: string
  updatedAt?: string
}

export interface ChapterDetail {
  id: number
  novelId: number
  title: string
  subtitle: string
  content: string
  simpleContent: string
  orderNum: number
  status: string
  wordCount: number
  chapterNumber: number
  summary: string
  notes: string
  isPublic: boolean
  publishedAt?: string
  readingTimeMinutes: number
  previousChapterId: number
  nextChapterId: number
  createdAt?: string
  updatedAt?: string
}

export interface VolumeChapterOutlineDetail {
  id: number
  novelId: number
  volumeId: number
  volumeNumber: number
  chapterInVolume: number
  globalChapterNumber: number
  direction: string
  keyPlotPoints: string
  emotionalTone: string
  foreshadowAction: string
  foreshadowDetail: string
  subplot: string
  antagonism: string
  status: string
  createdAt?: string
  updatedAt?: string
}

export interface CharacterDetail {
  id: number
  novelId: number
  name: string
  alias: string
  description: string
  appearance: string
  personality: string
  background: string
  motivation: string
  goals: string
  conflicts: string
  relationships: string
  characterArc: string
  isProtagonist: boolean
  isAntagonist: boolean
  isMajorCharacter: boolean
  firstAppearanceChapter: number
  lastAppearanceChapter: number
  appearanceCount: number
  characterType: string
  status: string
  importanceScore: number
  tags: string
  characterImageUrl: string
  createdAt?: string
  updatedAt?: string
}

export interface CharacterProfileDetail {
  id: number
  novelId: number
  name: string
  firstAppearance: number
  lastAppearance: number
  appearanceCount: number
  status: string
  statusChangeChapter: number
  personalityTraits: string
  keyEvents: string
  relationships: string
  actionsHistory: string
  importanceScore: number
  createdTime?: string
  updatedTime?: string
}

export interface ForeshadowingDetail {
  id: number
  novelId: number
  content: string
  plantedChapter: number
  resolvedChapter: number
  status: string
  type: string
  priority: number
  contextInfo: string
  createdTime?: string
  resolvedTime?: string
}

export interface ChronicleDetail {
  id: number
  novelId: number
  chapterNumber: number
  events: string
  timelineInfo: string
  eventType: string
  importanceLevel: number
  createdTime?: string
}

export interface WorldDictionaryDetail {
  id: number
  novelId: number
  term: string
  type: string
  firstMention: number
  description: string
  contextInfo: string
  usageCount: number
  isImportant: boolean
  createdTime?: string
  updatedTime?: string
}

export interface NovelStatistics {
  totalWords: number
  totalChapters: number
  publishedChapters: number
  draftChapters: number
  totalVolumes: number
  characterCount: number
  characterProfileCount: number
  foreshadowingCount: number
  openForeshadowingCount: number
  chronicleCount: number
  worldTermCount: number
  chapterOutlineCount: number
  averageChapterWords: number
  volumeProgress: number
}

export interface NovelDetailPayload {
  novel: NovelOverview
  outline?: NovelOutlineDetail | null
  volumes: NovelVolumeDetail[]
  chapters: ChapterDetail[]
  chapterOutlines: VolumeChapterOutlineDetail[]
  characters: CharacterDetail[]
  characterProfiles: CharacterProfileDetail[]
  foreshadowing: ForeshadowingDetail[]
  chronicles: ChronicleDetail[]
  worldDictionary: WorldDictionaryDetail[]
  statistics: NovelStatistics
  availableModules: Record<string, boolean>
}

export const adminNovelService = {
  getNovels: (params?: {
    keyword?: string
    status?: string
    creationStage?: string
    sortBy?: 'latestWriting' | 'updatedAt' | 'createdAt' | 'wordCount' | 'chapterCount'
    sortOrder?: 'ASC' | 'DESC'
    page?: number
    size?: number
  }) =>
    request.get('/novels', { params }),

  getNovelById: (id: number) => request.get<NovelOverview>(`/novels/${id}`),

  getNovelDetail: (id: number) => request.get<NovelDetailPayload>(`/novels/${id}/detail`),

  updateNovel: (id: number, payload: Partial<NovelOverview>) =>
    request.put(`/novels/${id}`, payload),

  updateOutline: (id: number, payload: Partial<NovelOutlineDetail>) =>
    request.put(`/novels/${id}/outline`, payload),

  updateVolume: (novelId: number, volumeId: number, payload: Partial<NovelVolumeDetail>) =>
    request.put(`/novels/${novelId}/volumes/${volumeId}`, payload),

  getChapter: (novelId: number, chapterId: number) =>
    request.get<ChapterDetail>(`/novels/${novelId}/chapters/${chapterId}`),

  updateChapter: (novelId: number, chapterId: number, payload: Partial<ChapterDetail>) =>
    request.put(`/novels/${novelId}/chapters/${chapterId}`, payload),

  updateCharacterProfile: (novelId: number, profileId: number, payload: Partial<CharacterProfileDetail>) =>
    request.put(`/novels/${novelId}/character-profiles/${profileId}`, payload),

  updateForeshadowing: (novelId: number, foreshadowingId: number, payload: Partial<ForeshadowingDetail>) =>
    request.put(`/novels/${novelId}/foreshadowing/${foreshadowingId}`, payload),

  updateChronicle: (novelId: number, chronicleId: number, payload: Partial<ChronicleDetail>) =>
    request.put(`/novels/${novelId}/chronicles/${chronicleId}`, payload),

  updateWorldDictionary: (novelId: number, entryId: number, payload: Partial<WorldDictionaryDetail>) =>
    request.put(`/novels/${novelId}/world-dictionary/${entryId}`, payload),

  quickUpdateStatus: (id: number, status: string) =>
    request.put(`/novels/${id}/status`, { status }),

  batchUpdateStatus: (novelIds: number[], status: string) =>
    request.post('/novels/batch-status', { novelIds, status }),

  batchDeleteNovels: (novelIds: number[]) =>
    request.post('/novels/batch-delete', { novelIds }),

  deleteNovel: (id: number) => request.delete(`/novels/${id}`),

  getNovelStats: (id: number) => request.get<NovelStatistics>(`/novels/${id}/stats`),
}

