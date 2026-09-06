import request from './request'

export interface QimaoNovel {
  id: number
  novelTitle: string
  author: string
  category: string
  chapterCount: number
  status: string
  scrapedAt: string
  coverUrl?: string
  description?: string
  wordCount?: number
}

export interface QimaoStats {
  totalCount: number
  totalChapterCount: number
  totalWordCount: number
  todayCount: number
}

export const qimaoAPI = {
  getQimaoNovels: (params: {
    keyword?: string
    category?: string
    status?: string
    page?: number
    size?: number
  }) => request.get('/qimao/novels', { params }),

  getQimaoNovelById: (id: number) => request.get(`/qimao/novels/${id}`),

  getQimaoStats: (params?: { category?: string }) => request.get<QimaoStats>('/qimao/stats', { params }),
}
