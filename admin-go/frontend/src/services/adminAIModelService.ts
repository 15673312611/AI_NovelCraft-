import request from './request'

export interface AIModel {
  id: number
  modelId: string
  displayName: string
  provider: string
  apiBaseUrl?: string
  apiKeyRef?: string
  maxTokens: number
  costPer1k?: number
  inputPricePer1k: number
  outputPricePer1k: number
  costMultiplier?: number
  temperature?: number
  available: boolean
  isDefault: boolean
  sortOrder: number
  description?: string
  createdAt: string
  updatedAt: string
}

export interface SystemAIConfig {
  id: number
  configKey: string
  configValue: string
  description?: string
  isEncrypted: boolean
  createdAt: string
  updatedAt: string
}

export interface APIConfig {
  apiKey: string
  baseUrl: string
  configured: string
}

export interface AIModelHealthSegment {
  bucketStart: string
  total: number
  successCount: number
  failureCount: number
  successRate: number
}

export interface AIModelHealthSeries {
  modelId: string
  displayName: string
  total: number
  successCount: number
  failureCount: number
  successRate: number
  segments: AIModelHealthSegment[]
}

export interface AIModelFailureLog {
  modelId: string
  displayName: string
  sceneLabel: string
  taskType: string
  attemptType: string
  errorType: string
  errorMessage: string
  durationMs: number
  createdAt: string
}

export interface AIModelHealthOverview {
  errorsOnly: boolean
  windowHours: number
  bucketMinutes: number
  buckets: string[]
  models: AIModelHealthSeries[]
  recentFailures: AIModelFailureLog[]
  totalRequests: number
  totalFailures: number
}

export interface TestConnectivityResult {
  success: boolean
  latency: number
  latencyMs?: number
  message: string
  statusCode?: number
  responseSnippet?: string
}

export const adminAIModelService = {
  getAllModels: () => {
    return request.get<AIModel[]>('/ai-models')
  },

  getAvailableModels: () => {
    return request.get<AIModel[]>('/ai-models/available')
  },

  getModel: (id: number) => {
    return request.get<AIModel>(`/ai-models/${id}`)
  },

  createModel: (data: Partial<AIModel>) => {
    return request.post<AIModel>('/ai-models', data)
  },

  updateModel: (id: number, data: Partial<AIModel>) => {
    return request.put(`/ai-models/${id}`, data)
  },

  deleteModel: (id: number) => {
    return request.delete(`/ai-models/${id}`)
  },

  setDefaultModel: (id: number) => {
    return request.post(`/ai-models/${id}/set-default`)
  },

  toggleAvailable: (id: number) => {
    return request.post(`/ai-models/${id}/toggle-available`)
  },

  getAllConfigs: () => {
    return request.get<SystemAIConfig[]>('/ai-models/configs')
  },

  getAPIConfigs: () => {
    return request.get<Record<string, APIConfig>>('/ai-models/api-configs')
  },

  updateAPIConfig: (provider: string, data: { apiKey?: string; baseUrl?: string }) => {
    return request.post(`/ai-models/api-configs/${provider}`, data)
  },

  getSystemSettings: () => {
    return request.get<Record<string, string>>('/ai-models/system-settings')
  },

  updateSystemSettings: (settings: Record<string, string>) => {
    return request.post('/ai-models/system-settings', settings)
  },

  getHealthOverview: (params?: { hours?: number; bucketMinutes?: number }) => {
    return request.get<AIModelHealthOverview>('/ai-models/health', { params })
  },

  testConnectivity: (id: number) => {
    return request.post<TestConnectivityResult>(`/ai-models/${id}/test-connection`)
  },
}
