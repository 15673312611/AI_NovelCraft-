import { extractSseEvents } from './sse'

/** Only a completed response can be applied to a manuscript. */
export async function readTaskStream(response: Response, onContent: (content: string) => void, onReplace?: (content: string) => void): Promise<string> {
  const reader = response.body?.getReader()
  if (!reader) throw new Error('无法获取响应流')
  const decoder = new TextDecoder()
  let buffer = ''
  let content = ''
  let completed = false
  try {
    while (true) {
      const { done, value } = await reader.read()
      buffer += decoder.decode(value, { stream: !done })
      if (done && buffer.trim()) buffer += '\n\n'
      // A network chunk may end between CR and LF. Keep CR until the next
      // read so normalizing line endings cannot invent a blank event boundary.
      const trailingCR = !done && buffer.endsWith('\r') ? '\r' : ''
      const parsed = extractSseEvents(trailingCR ? buffer.slice(0, -1) : buffer)
      buffer = parsed.remaining + trailingCR
      for (const event of parsed.events) {
        if (event.event === 'error') {
          let reason = event.data
          try { reason = JSON.parse(event.data).message || reason } catch { /* Plain text error. */ }
          throw new Error(reason)
        }
        if (event.data === '[DONE]') { completed = true; continue }
        if (event.event === 'replace' && !completed && onReplace) {
          let replacement: unknown
          try { replacement = JSON.parse(event.data)?.content } catch { throw new Error('校对结果格式错误，初稿已保留') }
          if (typeof replacement !== 'string' || !replacement.trim()) throw new Error('校对结果为空，初稿已保留')
          onReplace(replacement)
          content = replacement
          continue
        }
        if (event.event !== 'message' || completed) continue
        let chunk = event.data
        try {
          const value = JSON.parse(event.data)
          chunk = typeof value === 'string' ? value : value.content || value.text || ''
        } catch { /* Legacy plain text. */ }
        if (typeof chunk === 'string' && chunk) { content += chunk; onContent(content) }
      }
      if (done) break
    }
    if (!completed) throw new Error('响应未完整返回，请重试；原文已保留')
    if (!content.trim()) throw new Error('模型未返回有效文本，请重试')
    return content
  } finally {
    await reader.cancel().catch(() => {})
    reader.releaseLock()
  }
}
