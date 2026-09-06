import request from './request'

export interface AIImageModel {
  id: number
  modelId: string
  displayName: string
  provider: string
  apiBaseUrl?: string
  apiKey?: string
  costCredits: number
  defaultSize?: string
  supportedSizes?: string
  promptTemplate?: string
  available: boolean
  isDefault: boolean
  sortOrder: number
  description?: string
  createdAt: string
  updatedAt: string
}

export interface TestImageConnectivityResult {
  success: boolean
  latencyMs?: number
  message: string
  statusCode?: number
  responseSnippet?: string
}

export const adminAIImageModelService = {
  getAllModels: () => {
    return request.get<AIImageModel[]>('/ai-image-models')
  },

  getModel: (id: number) => {
    return request.get<AIImageModel>(`/ai-image-models/${id}`)
  },

  createModel: (data: Partial<AIImageModel>) => {
    return request.post<AIImageModel>('/ai-image-models', data)
  },

  updateModel: (id: number, data: Partial<AIImageModel>) => {
    return request.put(`/ai-image-models/${id}`, data)
  },

  deleteModel: (id: number) => {
    return request.delete(`/ai-image-models/${id}`)
  },

  setDefaultModel: (id: number) => {
    return request.post(`/ai-image-models/${id}/set-default`)
  },

  toggleAvailable: (id: number) => {
    return request.post<{ message: string; available: boolean }>(`/ai-image-models/${id}/toggle-available`)
  },

  testConnection: (id: number) => {
    return request.post<TestImageConnectivityResult>(`/ai-image-models/${id}/test-connection`)
  },
}
