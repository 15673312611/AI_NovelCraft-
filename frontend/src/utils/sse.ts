export interface SseEventMessage {
  event: string
  data: string
}

const KNOWN_SSE_FIELD_PATTERN = /^(event|data|id|retry):/i

const stripFieldPrefix = (line: string, prefix: string) => {
  const value = line.slice(prefix.length)
  return value.startsWith(' ') ? value.slice(1) : value
}

const parseSseEvent = (chunk: string): SseEventMessage | null => {
  let event = 'message'
  const dataLines: string[] = []

  for (const line of chunk.split('\n')) {
    if (!line || line.startsWith(':')) {
      continue
    }

    if (line.startsWith('event:')) {
      event = stripFieldPrefix(line, 'event:').trim() || 'message'
      continue
    }

    if (line.startsWith('data:')) {
      dataLines.push(stripFieldPrefix(line, 'data:'))
      continue
    }

    if (KNOWN_SSE_FIELD_PATTERN.test(line)) {
      continue
    }

    if (dataLines.length > 0) {
      dataLines.push(line)
    }
  }

  if (event === 'message' && dataLines.length === 0) {
    return null
  }

  return {
    event,
    data: dataLines.join('\n'),
  }
}

export const extractSseEvents = (buffer: string) => {
  // A packet may split CRLF. Preserve its final CR until the next packet.
  const trailingCR = buffer.endsWith('\r') ? '\r' : ''
  const normalizedBuffer = (trailingCR ? buffer.slice(0, -1) : buffer).replace(/\r\n/g, '\n').replace(/\r/g, '\n')
  const chunks = normalizedBuffer.split('\n\n')
  const remaining = chunks.pop() || ''

  return {
    remaining: remaining + trailingCR,
    events: chunks
      .map(parseSseEvent)
      .filter((event): event is SseEventMessage => event !== null),
  }
}
