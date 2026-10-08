/**
 * 写作工作室的 localStorage 偏好存取。
 *
 * 从 WritingStudioPage 抽出的纯函数：当前激活分卷记忆，
 * 以及按小说维度保存的模型/风格/温度等写作偏好。
 */

const getWritingActiveVolumeStorageKey = (novelId: number): string =>
  `novel_${novelId}_writing_active_volume`

export const readWritingActiveVolumeId = (novelId: number): number | null => {
  if (!novelId) return null
  try {
    const value = Number(localStorage.getItem(getWritingActiveVolumeStorageKey(novelId)) || 0)
    return Number.isFinite(value) && value > 0 ? value : null
  } catch {
    return null
  }
}

export const saveWritingActiveVolumeId = (novelId: number, volumeId: number | string | null | undefined) => {
  if (!novelId || !volumeId) return
  try {
    localStorage.setItem(getWritingActiveVolumeStorageKey(novelId), String(volumeId))
  } catch {
    // Ignore storage failures; the server-side volume state remains authoritative.
  }
}

const WRITING_STUDIO_PREFERENCES_KEY_PREFIX = 'writing-studio.preferences.'

export type WritingStudioPreferences = {
  selectedModel?: string
  writingStyleId?: number | null
  temperature?: number
  batchGenerationEnabled?: boolean
}

const getWritingStudioPreferencesKey = (novelId: number): string =>
  `${WRITING_STUDIO_PREFERENCES_KEY_PREFIX}${novelId}`

export const readWritingStudioPreferences = (novelId: number): WritingStudioPreferences => {
  if (!Number.isFinite(novelId) || novelId <= 0 || typeof window === 'undefined') {
    return {}
  }

  try {
    const raw = window.localStorage.getItem(getWritingStudioPreferencesKey(novelId))
    if (!raw) {
      return {}
    }

    const parsed = JSON.parse(raw) as WritingStudioPreferences

    return {
      selectedModel: typeof parsed.selectedModel === 'string' ? parsed.selectedModel : undefined,
      writingStyleId:
        parsed.writingStyleId === null
          ? null
          : typeof parsed.writingStyleId === 'number' && Number.isFinite(parsed.writingStyleId)
          ? parsed.writingStyleId
          : undefined,
      temperature:
        typeof parsed.temperature === 'number' && Number.isFinite(parsed.temperature)
          ? parsed.temperature
          : undefined,
      batchGenerationEnabled: parsed.batchGenerationEnabled === true,
    }
  } catch (error) {
    console.warn('读取写作工作室偏好失败', error)
    return {}
  }
}

export const writeWritingStudioPreferences = (
  novelId: number,
  preferences: WritingStudioPreferences
): void => {
  if (!Number.isFinite(novelId) || novelId <= 0 || typeof window === 'undefined') {
    return
  }

  try {
    const next: WritingStudioPreferences = {}

    if (typeof preferences.selectedModel === 'string' && preferences.selectedModel.trim()) {
      next.selectedModel = preferences.selectedModel.trim()
    }

    if (preferences.writingStyleId === null) {
      next.writingStyleId = null
    } else if (
      typeof preferences.writingStyleId === 'number' &&
      Number.isFinite(preferences.writingStyleId)
    ) {
      next.writingStyleId = preferences.writingStyleId
    }

    if (typeof preferences.temperature === 'number' && Number.isFinite(preferences.temperature)) {
      next.temperature = preferences.temperature
    }

    next.batchGenerationEnabled = preferences.batchGenerationEnabled === true

    window.localStorage.setItem(getWritingStudioPreferencesKey(novelId), JSON.stringify(next))
  } catch (error) {
    console.warn('保存写作工作室偏好失败', error)
  }
}
