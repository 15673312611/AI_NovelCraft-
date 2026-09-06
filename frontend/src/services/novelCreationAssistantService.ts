import api from './api'

export type NovelCreationGenerateField = 'title' | 'description'

export interface GenerateNovelCreationFieldRequest {
  field: NovelCreationGenerateField
  currentTitle?: string
  currentDescription?: string
  model?: string
}

export interface GenerateNovelCreationFieldResult {
  field: NovelCreationGenerateField
  value: string
  keyword?: string
}

interface ApiResult<T> {
  code: number
  message: string
  data: T
}

class NovelCreationAssistantService {
  async generateField(payload: GenerateNovelCreationFieldRequest): Promise<ApiResult<GenerateNovelCreationFieldResult>> {
    return api.post('/ai/generate-novel-creation-field', payload)
  }
}

export const novelCreationAssistantService = new NovelCreationAssistantService()
