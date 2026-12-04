import api from './api'

export interface MemoryChapterStatus {
  chapterNumber: number
  state: string
  lastError?: string
  legacyThrough?: number
}

export interface StoryMemoryStatus {
  validThrough: number
  pendingFrom: number
  pendingCount: number
  pendingChars: number
  revision: string
  chapters: MemoryChapterStatus[]
  importPreparation?: { throughChapter: number; pendingCount: number; pendingChars: number }
  graphMigration?: { status: string; code: string; throughChapter: number; message: string }
}

export function getStoryMemoryStatus(novelId: number, beforeChapter = 0, signal?: AbortSignal) {
  return api.get<StoryMemoryStatus>(`/novels/${novelId}/memory/status`, {
    params: beforeChapter > 0 ? { beforeChapter } : undefined,
    signal,
  })
}

export async function prepareStoryMemoryStatus(novelId: number, beforeChapter = 0, signal?: AbortSignal): Promise<StoryMemoryStatus> {
  const current = await getStoryMemoryStatus(novelId, beforeChapter, signal)
  if (current.pendingCount === 0 || current.graphMigration?.status === 'migrated' || current.chapters.some(chapter => chapter.state === 'running')) {
    return current
  }
  // This endpoint only imports existing data. It cannot invoke an AI model.
  try {
    return await api.post<StoryMemoryStatus>(`/novels/${novelId}/memory/migrate`, { beforeChapter }, { signal })
  } catch (cause) {
    if (signal?.aborted) throw cause
    // Failed legacy import stays pending and can be repaired from prose.
    return current
  }
}

export function rebuildStoryMemory(novelId: number, beforeChapter = 0, model?: string, signal?: AbortSignal, manualRetry = false) {
  // model 仅作为手动重试失败后的备用模型；自动补账不得使用页面所选模型。
  return api.post<StoryMemoryStatus>(`/novels/${novelId}/memory/rebuild`, { beforeChapter, model, retry: manualRetry }, { signal })
}
