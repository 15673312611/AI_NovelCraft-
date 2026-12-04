import api from './api'
import type { NovelDocument } from './documentService'

export interface WritingSearchItem extends NovelDocument {
  matches: number
  titleMatches: number
  chapterNumber?: number
}

export interface WritingSearchResult {
  items: WritingSearchItem[]
  totalItems: number
  totalMatches: number
  chapterCount: number
  documentCount: number
  revision: string
}

export const searchWriting = async (novelId: number, keyword: string, signal?: AbortSignal): Promise<WritingSearchResult> => {
  const response = await api.get(`/novels/${novelId}/writing/search`, { params: { keyword }, signal })
  if (!response.success) throw new Error(response.message || '搜索失败')
  return response.data
}

export const replaceWriting = async (novelId: number, keyword: string, replacement: string, revision: string): Promise<WritingSearchResult> => {
  const response = await api.post(`/novels/${novelId}/writing/replace-all`, { keyword, replacement, revision })
  if (!response.success) throw new Error(response.message || '替换失败')
  return response.data
}
