import { withAIConfig } from '@/utils/aiRequest'
import { extractSseEvents } from '@/utils/sse'
import { extractHttpErrorMessage } from '@/utils/errorHandler'

interface RewriteRequest {
  content: string
  requirements?: string
  concise?: boolean
  documentMode?: boolean
  promptTemplateId?: string | number
  referenceFileIds?: number[]
  linkedDocumentIds?: number[]
  chapterNumber?: number  // 章节号（用于获取上下文）
}

type StreamChunkHandler = (chunk: string) => void
type StreamErrorHandler = (error: string) => void
type StreamDoneHandler = () => void

const rewriteService = {
  /**
   * 流式重写章节
   * @param novelId 小说ID
   * @param req 重写请求
   * @param onChunk 接收内容块的处理器
   * @param onError 错误处理器
   * @param onDone 完成处理器
   */
  async rewriteChapterStream(
    novelId: number,
    req: RewriteRequest,
    onChunk: StreamChunkHandler,
    onError?: StreamErrorHandler,
    onDone?: StreamDoneHandler,
    signal?: AbortSignal,
  ): Promise<void> {
    const requestBody = withAIConfig(req)
    const token = localStorage.getItem('token')
    
    const response = await fetch(`/api/novels/${novelId}/rewrite/stream`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'Accept': 'text/event-stream',
        'Cache-Control': 'no-cache',
        ...(token ? { 'Authorization': `Bearer ${token}` } : {})
      },
      body: JSON.stringify(requestBody),
      signal,
    })
    
    if (!response.ok) {
      throw new Error(await extractHttpErrorMessage(response, `修改请求失败 (${response.status})`))
    }
    
    const reader = response.body?.getReader()
    const decoder = new TextDecoder()
    
    if (!reader) {
      throw new Error('无法获取响应流')
    }
    
    let buffer = ''
    let completed = false
    try {
      while (true) {
        const { done, value } = await reader.read()
        buffer += decoder.decode(value, { stream: !done })
        if (done && buffer.trim()) buffer += '\n\n'
        const parsedEvents = extractSseEvents(buffer)
        buffer = parsedEvents.remaining
        for (const event of parsedEvents.events) {
          if (event.event === 'error') {
            let reason = event.data
            try { reason = JSON.parse(event.data).message || reason } catch { /* Plain error text. */ }
            onError?.(reason)
            throw new Error(reason)
          }
          if (event.data === '[DONE]') { completed = true; continue }
          if (event.event !== 'message') continue
          let text = event.data
          try {
            const parsed = JSON.parse(event.data)
            text = typeof parsed === 'string' ? parsed : parsed.content || ''
          } catch { /* Legacy plain text chunks. */ }
          if (text) onChunk(text)
        }
        if (done) break
      }
      if (!completed) throw new Error('修改结果未完整返回，请重试；原文已保留')
      onDone?.()
    } finally {
      await reader.cancel().catch(() => {})
      reader.releaseLock()
    }

  },
}

export default rewriteService


