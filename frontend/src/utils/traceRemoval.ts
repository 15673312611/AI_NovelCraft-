import { formatTraceParagraphs, splitSourceParagraphs } from './novelTextFormat'
import { readTaskStream } from './taskStream'

export type TraceRemovalMode = 'normal' | 'strong'
export interface TraceParagraph { id: number; text: string }
export interface TraceUpdate { content: string; paragraphs: TraceParagraph[] }

/** Read complete JSON objects once, tolerating common model formatting wrappers. */
export function createTraceJsonlParser(source: string[]) {
  const rows = new Map<number, TraceParagraph>()
  let consumed = 0
  let start = -1
  let depth = 0
  let quoted = false
  let escaped = false
  let invalid = false
  const accept = (raw: string) => {
    try {
      const value = JSON.parse(raw)
      const id = typeof value?.id === 'string' && /^\d+$/.test(value.id.trim()) ? Number(value.id) : value?.id
      if (!Number.isInteger(id) || id < 1 || id > source.length || typeof value.text !== 'string' || !value.text.trim()) {
        invalid = true
        return
      }
      const text = value.text.replace(/\s*[\r\n]+\s*/g, ' ').trim()
      const previous = rows.get(id)
      if (previous && previous.text !== text) invalid = true
      else rows.set(id, { id, text })
    } catch { invalid = true }
  }
  return {
    parse(raw: string, final = false): TraceUpdate {
      for (; consumed < raw.length; consumed++) {
        const character = raw[consumed]
        if (start < 0) {
          if (character === '{') { start = consumed; depth = 1; quoted = false; escaped = false }
          continue
        }
        if (quoted) {
          if (escaped) escaped = false
          else if (character === '\\') escaped = true
          else if (character === '"') quoted = false
        } else if (character === '"') quoted = true
        else if (character === '{') depth++
        else if (character === '}' && --depth === 0) {
          accept(raw.slice(start, consumed + 1))
          start = -1
        }
      }
      const paragraphs: TraceParagraph[] = []
      for (let id = 1; rows.has(id); id++) paragraphs.push(rows.get(id)!)
      if (final && (invalid || start >= 0 || paragraphs.length !== source.length)) {
        throw new Error(invalid ? '部分改写内容未能识别，已有结果已保留，可复制或重试' : '改写尚未完整返回，已有结果已保留，可复制或重试')
      }
      return { content: formatTraceParagraphs(paragraphs.map(row => row.text)), paragraphs: [...paragraphs] }
    },
  }
}

export async function readTraceRemovalStream(response: Response, mode: TraceRemovalMode, source: string, onUpdate: (update: TraceUpdate) => void): Promise<TraceUpdate> {
  if (mode === 'normal') {
    const content = await readTaskStream(response, content => onUpdate({ content, paragraphs: [] }))
    return { content, paragraphs: [] }
  }
  const paragraphs = splitSourceParagraphs(source)
  let parser = createTraceJsonlParser(paragraphs)
  const raw = await readTaskStream(response, accumulated => onUpdate(parser.parse(accumulated)), replacement => {
    // A full review snapshot replaces the initial JSONL; it must not be
    // appended or accepted as conflicting duplicate paragraph IDs.
    const revisedParser = createTraceJsonlParser(paragraphs)
    const revised = revisedParser.parse(replacement, true)
    parser = revisedParser
    onUpdate(revised)
  })
  const result = parser.parse(raw, true)
  onUpdate(result)
  return result
}

export interface DiffPart { text: string; changed: boolean }
export interface ParagraphDiff { original: DiffPart[]; revised: DiffPart[] }

/** Character LCS, bounded per paragraph so long pasted text stays responsive. */
export function diffTraceParagraph(original: string, revised: string): ParagraphDiff {
  const left = Array.from(original), right = Array.from(revised)
  let prefix = 0, suffix = 0
  while (prefix < left.length && prefix < right.length && left[prefix] === right[prefix]) prefix++
  while (suffix < left.length - prefix && suffix < right.length - prefix && left[left.length - 1 - suffix] === right[right.length - 1 - suffix]) suffix++
  const a = left.slice(prefix, left.length - suffix), b = right.slice(prefix, right.length - suffix)
  const result: ParagraphDiff = { original: [], revised: [] }
  const add = (side: DiffPart[], text: string, changed: boolean) => {
    if (!text) return
    if (side[side.length - 1]?.changed === changed) side[side.length - 1].text += text
    else side.push({ text, changed })
  }
  add(result.original, left.slice(0, prefix).join(''), false)
  add(result.revised, right.slice(0, prefix).join(''), false)
  if (a.length * b.length > 600_000) {
    add(result.original, a.join(''), true)
    add(result.revised, b.join(''), true)
  } else {
    const width = b.length + 1
    const table = new Uint32Array((a.length + 1) * width)
    for (let i = a.length - 1; i >= 0; i--) {
      for (let j = b.length - 1; j >= 0; j--) {
        table[i * width + j] = a[i] === b[j] ? table[(i + 1) * width + j + 1] + 1 : Math.max(table[(i + 1) * width + j], table[i * width + j + 1])
      }
    }
    let i = 0, j = 0
    while (i < a.length || j < b.length) {
      if (i < a.length && j < b.length && a[i] === b[j]) {
        add(result.original, a[i++], false); add(result.revised, b[j++], false)
      } else if (i < a.length && (j === b.length || table[(i + 1) * width + j] >= table[i * width + j + 1])) {
        add(result.original, a[i++], true)
      } else { add(result.revised, b[j++], true) }
    }
  }
  const tail = suffix ? left.slice(-suffix).join('') : ''
  add(result.original, tail, false); add(result.revised, tail, false)
  return result
}

export const traceCharacterCount = (value: string): number => Array.from(value.replace(/\s/g, '')).length

export const traceParagraphsToJsonl = (value: string): string =>
  splitSourceParagraphs(value).map((text, index) => JSON.stringify({ id: index + 1, text })).join('\n')
