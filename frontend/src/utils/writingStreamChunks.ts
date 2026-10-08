/**
 * 写作工作室 AI 流式消息解析。
 *
 * 从 WritingStudioPage 抽出的纯函数：负责从 SSE 数据块中
 * 提取增量文本（兼容 OpenAI / Gemini 等格式）以及容错解码。
 */

import DOMPurify from 'dompurify'

export const normalizeOutlineMarkdown = (content: string): string => {
  let normalized = content.trim()
  normalized = normalized.replace(/^```(?:markdown|md|html|text|plaintext)?\s*(?:\r?\n)?/i, '')
  normalized = normalized.replace(/(?:\r?\n)?```\s*$/, '')
  return DOMPurify.sanitize(normalized, { USE_PROFILES: { html: true } })
}

export const extractNextVolumeStreamText = (rawData: string): string => {
  const raw = String(rawData ?? '')
  const trimmed = raw.trim()
  if (!trimmed || trimmed === '[DONE]') return ''

  const readText = (value: unknown): string => {
    if (typeof value === 'string') return value
    if (!Array.isArray(value)) return ''
    return value.map((item) => {
      if (typeof item === 'string') return item
      if (!item || typeof item !== 'object') return ''
      const part = item as Record<string, unknown>
      return typeof part.text === 'string'
        ? part.text
        : typeof part.content === 'string'
          ? part.content
          : ''
    }).join('')
  }

  try {
    const parsed = JSON.parse(trimmed) as Record<string, unknown>
    const choices = Array.isArray(parsed.choices) ? parsed.choices : []
    const choice = (choices[0] || {}) as Record<string, unknown>
    const delta = (choice.delta || {}) as Record<string, unknown>
    const message = (choice.message || {}) as Record<string, unknown>
    const candidates = Array.isArray(parsed.candidates) ? parsed.candidates : []
    const candidate = (candidates[0] || {}) as Record<string, unknown>
    const candidateContent = (candidate.content || {}) as Record<string, unknown>

    const text = [
      parsed.content,
      parsed.text,
      delta.content,
      delta.text,
      message.content,
      message.text,
      choice.content,
      choice.text,
      candidate.text,
      candidateContent.parts,
    ].map(readText).find(Boolean)

    if (text) return text
  } catch {
    // The backend normally sends raw Markdown. Keep non-JSON chunks as-is.
  }

  return raw
}

export const decodeWritingMessageChunk = (data: string): string => {
  if (!data) {
    return ''
  }

  const trimmed = data.trim()
  if (!trimmed.startsWith('{')) {
    return data
  }

  try {
    const parsed = JSON.parse(trimmed) as { chunk?: unknown }
    if (typeof parsed.chunk === 'string') {
      return parsed.chunk
    }
  } catch (error) {
    console.warn('解析写作流消息失败，回退原始内容', error)
  }

  return data
}

export const isUnexpectedStreamErrorChunk = (chunk: string): boolean => {
  const trimmed = chunk.trim()
  if (!trimmed) {
    return false
  }

  return (
    trimmed.includes('消息流出现异常') ||
    trimmed.includes('stream error') ||
    trimmed.includes('Stream error') ||
    /^❌\s*/.test(trimmed)
  )
}
