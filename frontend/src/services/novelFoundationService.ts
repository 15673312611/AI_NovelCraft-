import { withAIConfig } from '../utils/aiRequest'
import { extractSseEvents } from '../utils/sse'
import api from './api'

export type FoundationAsset = 'world' | 'characters' | 'satisfaction'
export type FoundationStreamAsset = FoundationAsset | 'highlights'

export interface CharacterProfile {
  name: string
  summary: string
  description: string
}

export interface CharacterArchive {
  id: number
  name: string
  summary: string
  description: string
  currentState?: string
  introducedVolumeNumber: number
  isActive: boolean
}

export interface NovelFoundation {
  foundation: {
    worldContent?: string
    worldStatus?: string
    satisfactionContent?: string
    satisfactionStatus?: string
    highlightsContent?: string
    highlightsStatus?: string
    charactersContent?: string
  }
  characters: CharacterArchive[]
}

export const getNovelFoundation = async (novelId: number): Promise<NovelFoundation> =>
  api.get(`/novels/${novelId}/foundation?_=${Date.now()}`) as Promise<NovelFoundation>

export const updateFoundationAsset = async (
  novelId: number,
  asset: Exclude<FoundationAsset, 'characters'>,
  content: string
): Promise<NovelFoundation> => api.put(`/novels/${novelId}/foundation/${asset}`, { content }) as Promise<NovelFoundation>

export const updateFoundationCharacter = async (
  novelId: number,
  profileId: number,
  profile: CharacterProfile
): Promise<NovelFoundation> => api.put(`/novels/${novelId}/foundation/characters/${profileId}`, { profile }) as Promise<NovelFoundation>

export const streamFoundationAsset = async (
  novelId: number,
  asset: FoundationStreamAsset,
  model: string | undefined,
  requirement: string | undefined,
  promptTemplateId: number | undefined,
  handlers: {
    onChunk?: (chunk: string) => void
    onResult?: (result: NovelFoundation) => void
  },
  regenerationMode: 'fresh' | 'refine' = 'fresh'
): Promise<void> => {
  const response = await fetch(`/api/novels/${novelId}/foundation/${asset}/stream`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'text/event-stream',
      ...(localStorage.getItem('token') ? { Authorization: `Bearer ${localStorage.getItem('token')}` } : {}),
    },
    body: JSON.stringify(withAIConfig({ userRequirement: requirement?.trim() || undefined, promptTemplateId, regenerationMode }, { model })),
  })
  if (!response.ok || !response.body) {
    throw new Error(`生成设定失败 (${response.status})`)
  }
  const contentType = response.headers.get('content-type') || ''
  if (!contentType.toLowerCase().includes('text/event-stream')) {
    throw new Error('生成设定未连接到小说生成服务：服务未返回流式响应。请确认小说后端已启动在 localhost:8080。')
  }

  const reader = response.body.getReader()
  const decoder = new TextDecoder('utf-8')
  let buffer = ''
  let receivedResult = false
  while (true) {
    const { done, value } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true })
    const parsed = extractSseEvents(buffer)
    buffer = parsed.remaining
    for (const event of parsed.events) {
      if (event.event === 'chunk') {
        handlers.onChunk?.(event.data)
      } else if (event.event === 'result') {
        receivedResult = true
        handlers.onResult?.(JSON.parse(event.data) as NovelFoundation)
      } else if (event.event === 'error') {
        throw new Error(event.data || '生成设定失败')
      }
    }
  }
  if (!receivedResult) {
    throw new Error('生成设定失败：服务未返回生成结果')
  }
}
