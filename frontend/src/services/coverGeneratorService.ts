import api from './api'

export interface AIImageModelInfo {
  id: number
  modelId: string
  displayName: string
  provider: string
  costCredits: number
  defaultSize: string
  supportedSizes?: string
  promptTemplate?: string
  available: boolean
  isDefault: boolean
  sortOrder: number
  description?: string
}

export interface GenerateCoverPayload {
  novelId?: number
  novelTitle: string
  authorName?: string
  novelDescription?: string
  prompt?: string
  modelId?: string
  aspectRatio?: string // "3:4", "9:16", "1:1", "16:9"
  count?: number // 1 ~ 4
}

export interface GenerateCoverResult {
  imageUrls: string[]
  prompts?: string[]
  prompt: string
  enhancedPrompt: string
  modelId: string
  modelName: string
  costCredits: number
  historyId: number
  createdAt: string
}

export interface TestCoverPromptResult {
  rawOutput: string
}

export interface CoverHistoryRecord {
  id: number
  userId: number
  novelId?: number
  novelTitle: string
  novelDescription?: string
  prompt: string
  enhancedPrompt?: string
  modelId: string
  imageUrls: string // JSON array
  aspectRatio: string
  costCredits: number
  status: string
  createdAt: string
}

export const coverGeneratorService = {
  getAvailableModels: async (): Promise<AIImageModelInfo[]> => {
    const res: any = await api.get('/ai/image-models/available')
    if (res.success && res.data) {
      return res.data
    }
    return []
  },

  generateCover: async (payload: GenerateCoverPayload): Promise<GenerateCoverResult> => {
    const res: any = await api.post('/ai/cover/generate', payload)
    if (res.success && res.data) {
      return res.data
    }
    throw new Error(res.message || '生成封面失败')
  },

  testCoverPrompt: async (payload: GenerateCoverPayload): Promise<TestCoverPromptResult> => {
    const res: any = await api.post('/ai/cover/test-prompt', payload)
    if (res.success && res.data) {
      return res.data
    }
    throw new Error(res.message || '测试提示词失败')
  },

  getHistory: async (page = 1, size = 20): Promise<{ records: CoverHistoryRecord[]; total: number }> => {
    const res: any = await api.get('/ai/cover/history', { params: { page, size } })
    if (res.success && res.data) {
      return res.data
    }
    return { records: [], total: 0 }
  },

  applyCoverToNovel: async (novelId: number, imageUrl: string): Promise<void> => {
    const res: any = await api.post(`/novels/${novelId}/apply-cover`, { imageUrl })
    if (!res.success) {
      throw new Error(res.message || '应用封面失败')
    }
  },
}
