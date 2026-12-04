import api from './api'

interface WritingExtractionSettings {
  modelId: number
}

const path = (novelId: number) => `/novels/${novelId}/writing-extraction-settings`

// The server reads this saved setting for both manual and automatic work.
export const writingExtractionSettingsService = {
  get: async (novelId: number, signal: AbortSignal) =>
    (await api.get<{ data: WritingExtractionSettings }>(path(novelId), { signal })).data,
  save: async (novelId: number, modelId: number) =>
    (await api.put<{ data: WritingExtractionSettings }>(path(novelId), { modelId })).data,
}
