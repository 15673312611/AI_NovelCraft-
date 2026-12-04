import { extractHttpErrorMessage } from '@/utils/errorHandler'
import { withAIConfig } from '@/utils/aiRequest'
import { extractSseEvents, type SseEventMessage } from '@/utils/sse'

export interface ChapterContinuationRequest {
  novelId: number
  chapterNumber: number
  continuationPrefix: string
  userRequirement?: string
  promptTemplateId?: number | null
  referenceFileIds?: number[]
  linkedDocumentIds?: number[]
  model?: string
  temperature?: number
}

export interface ChapterContinuationStreamHandlers {
  onChunk?: (chunk: string) => void
  onPhase?: (phase: string) => void
  onComplete?: (message: string) => void
  onWarning?: (message: string) => void
}

const extractStreamText = (data: string): string => {
  const trimmed = data.trim()
  if (!trimmed || trimmed === '[DONE]') return ''

  try {
    const parsed = JSON.parse(trimmed) as unknown
    if (typeof parsed === 'string') return parsed
    if (parsed && typeof parsed === 'object') {
      const value = parsed as Record<string, unknown>
      for (const key of ['chunk', 'content', 'text']) {
        if (typeof value[key] === 'string') return value[key] as string
      }
    }
  } catch {
    // The compatibility endpoint may emit raw text for older providers.
  }

  return data
}

const getStreamErrorMessage = (data: string): string => {
  try {
    const parsed = JSON.parse(data) as Record<string, any>
    return String(parsed.message || parsed.error || '续写失败')
  } catch {
    return data || '续写失败'
  }
}

const handleEvents = (
  events: SseEventMessage[],
  handlers: ChapterContinuationStreamHandlers,
): boolean => {
  let completed = false

  for (const event of events) {
    if (event.data === '[DONE]' || event.event === 'done') {
      completed = true
      continue
    }
    switch (event.event) {
      case 'message':
      case 'chunk':
      case 'content': {
        const chunk = extractStreamText(event.data)
        if (chunk) handlers.onChunk?.(chunk)
        break
      }
      case 'phase':
      case 'status':
        handlers.onPhase?.(event.data)
        break
      case 'warning':
        handlers.onWarning?.(event.data)
        break
      case 'complete':
        completed = true
        handlers.onComplete?.(event.data)
        break
      case 'keepalive':
        break
      case 'error':
        throw new Error(getStreamErrorMessage(event.data))
      default:
        break
    }
  }

  return completed
}

export const streamChapterContinuation = async (
  request: ChapterContinuationRequest,
  handlers: ChapterContinuationStreamHandlers,
  signal?: AbortSignal,
): Promise<void> => {
  const token = localStorage.getItem('token')
  const response = await fetch(`/api/novel-craft/${request.novelId}/continue-chapter-stream`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'text/event-stream',
      'Cache-Control': 'no-cache',
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
    },
    signal,
    body: JSON.stringify(withAIConfig({
      novelId: request.novelId,
      chapterNumber: request.chapterNumber,
      continuationMode: true,
      continuationPrefix: request.continuationPrefix,
      userAdjustment: request.userRequirement?.trim() || undefined,
      promptTemplateId: request.promptTemplateId ?? undefined,
      referenceFileIds: request.referenceFileIds?.length ? request.referenceFileIds : undefined,
      linkedDocumentIds: request.linkedDocumentIds?.length ? request.linkedDocumentIds : undefined,
    }, {
      model: request.model,
      temperature: request.temperature,
    })),
  })

  if (!response.ok) {
    throw new Error(await extractHttpErrorMessage(response, `续写请求失败 (${response.status})`))
  }
  if (!response.body) {
    throw new Error('浏览器未收到续写流')
  }

  const reader = response.body.getReader()
  const decoder = new TextDecoder('utf-8')
  let buffer = ''
  let completed = false

  try {
    while (true) {
      const { done, value } = await reader.read()
      if (done) break

      buffer += decoder.decode(value, { stream: true })
      const parsed = extractSseEvents(buffer)
      buffer = parsed.remaining
      completed = handleEvents(parsed.events, handlers) || completed
    }

    buffer += decoder.decode()
    if (buffer.trim()) {
      completed = handleEvents(extractSseEvents(`${buffer}\n\n`).events, handlers) || completed
    }
    if (!completed) throw new Error('续写连接已中断，已有内容已保留，请检查后使用或重试')
  } finally {
    // 关闭底层连接，避免连接泄漏（对已完成的流是 no-op）
    try {
      await reader.cancel()
    } catch {
      // Ignore a reader that was already closed by an aborted request.
    }
    reader.releaseLock()
  }
}

export default streamChapterContinuation
