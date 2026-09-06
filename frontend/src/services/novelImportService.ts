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
  samplingStrategy?: string
  usedFallbackVolumes?: boolean
  enhanced?: boolean
  profileGeneratedCount?: number
  profileGeneratedVolumes?: number
  profileGenerationWarnings?: string[]
  warnings?: string[]
  message?: string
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
  }
): Promise<ImportedNovelFinalizeResult> => {
  return await api.post(`/novels/${novelId}/import/finalize`, payload)
}
