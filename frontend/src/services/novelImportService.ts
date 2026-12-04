import api from './api'
import {
  ChapterImportPreviewResponse,
} from './chapterServiceForStudio'

export interface ImportedNovelFinalizeResult {
  novelId: number
  outlineId?: number
  importedChapterCount: number
  importedWordCount: number
  targetTotalChapters: number
  plannedVolumeCount: number
  volumeCount: number
  activeVolumeId?: number | null
  activeVolumeNumber?: number | null
  nextChapterNumber?: number
  samplingStrategy?: string
  usedFallbackVolumes?: boolean
  enhanced?: boolean
  profileGeneratedCount?: number
  profileGeneratedVolumes?: number
  profileGenerationWarnings?: string[]
  warnings?: string[]
  message?: string
}

export interface ImportedNovelStatus {
  imported: boolean
  throughChapter: number
  outlineReady: boolean
  setupNeeded: boolean
}

export const previewNovelImport = async (
  file: File
): Promise<ChapterImportPreviewResponse> => {
  const formData = new FormData()
  formData.append('file', file)

  return await api.post('/novels/import/preview', formData, {
    headers: {
      'Content-Type': 'multipart/form-data',
    },
  })
}

export const finalizeImportedNovel = async (
  novelId: number,
  payload: {
    chapterIds: number[]
    preferredModel?: string
    maxTokens?: number
    basicIdea?: string
    regenerationRequirement?: string
    templateId?: number
    draft?: boolean
  }
): Promise<ImportedNovelFinalizeResult> => {
  return await api.post(`/novels/${novelId}/import/finalize`, payload)
}

export const prepareImportedNovel = async (novelId: number): Promise<ImportedNovelFinalizeResult> => {
  return await api.post(`/novels/${novelId}/import/prepare`, {})
}

export const getImportedNovelStatus = async (novelId: number): Promise<ImportedNovelStatus> => {
  return await api.get(`/novels/${novelId}/import/status`)
}
