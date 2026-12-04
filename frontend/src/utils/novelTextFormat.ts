/** Preserve authored paragraph boundaries when assigning JSON Lines IDs. */
export const splitSourceParagraphs = (text: string): string[] =>
  text.replace(/\r\n?/g, '\n').split('\n').map(line => line.trim()).filter(Boolean)

export const formatTraceParagraphs = (paragraphs: string[]): string =>
  paragraphs.map(text => `    ${text.trim()}`).join('\n\n')

/**
 * 小说正文文本规范化与流式输出格式化。
 *
 * 从 WritingStudioPage 抽出的纯函数：负责章节标题识别、
 * 对话引号感知的段落切分、以及 AI 流式输出的小说排版。
 */

const CHAPTER_HEADING_LINE_PATTERN = /^第\s*(?:\d+|[零〇一二两三四五六七八九十百千万]+)\s*章(?:\s*[：:·\-—]\s*|\s+)[^\n]{1,40}$/u
const INLINE_CHAPTER_HEADING_PATTERN = /^(第\s*(?:\d+|[零〇一二两三四五六七八九十百千万]+)\s*章)(\s*[：:·\-—]\s*|\s+)(.+)$/u
const INLINE_CHAPTER_HEADING_SPLIT_PATTERN =
  /^(第\s*(?:\d+|[零〇一二两三四五六七八九十百千万]+)\s*章(?:\s*[：:·\-—]\s*|\s+).+?)(?:\s{2,}|\s+(?=[^\s]{1,8}[，。！？?!；：…])|\s+(?=[“‘「『"']))(.+)$/u
const INLINE_BODY_PUNCTUATION_PATTERN = /[，。！？?!；：…]/u
const INLINE_OPENING_QUOTE_PATTERN = /^[“‘「『"']/u

const DIALOGUE_LEFT_QUOTES = new Set(['“', '‘', '「', '『'])
const DIALOGUE_RIGHT_QUOTES = new Set(['”', '’', '」', '』'])
const SENTENCE_ENDING_CHARS = new Set(['。', '！', '？', '!', '?', '…'])
const STRUCTURED_TEXT_PATTERN = /(^|\n)\s*(#{1,6}\s|[-*+]\s|>\s|\d+\.\s|```|~~~|\|.+\|)/m

const extractLeadingLine = (text: string): { line: string; rest: string } => {
  const normalized = text.replace(/\r\n?/g, '\n').trimStart()
  const newlineIndex = normalized.indexOf('\n')

  if (newlineIndex === -1) {
    return {
      line: normalized.trim(),
      rest: '',
    }
  }

  return {
    line: normalized.slice(0, newlineIndex).trim(),
    rest: normalized.slice(newlineIndex).replace(/^\n+/, '').trimStart(),
  }
}

const findInlineHeadingBodySplitIndex = (text: string): number => {
  const whitespacePattern = /\s+/g
  let match: RegExpExecArray | null

  while ((match = whitespacePattern.exec(text)) !== null) {
    const boundary = match.index ?? -1

    if (boundary <= 0) {
      continue
    }

    const titlePart = text.slice(0, boundary).trim()
    const bodyPart = text.slice(boundary + match[0].length).trim()

    if (!titlePart || !bodyPart || titlePart.length > 40) {
      continue
    }

    if (INLINE_OPENING_QUOTE_PATTERN.test(bodyPart)) {
      return boundary
    }

    const punctuationIndex = bodyPart.search(INLINE_BODY_PUNCTUATION_PATTERN)

    if (punctuationIndex >= 1 && punctuationIndex <= 8) {
      return boundary
    }
  }

  return -1
}

const splitInlineChapterHeading = (line: string): { heading: string; body: string } => {
  const directMatch = line.match(INLINE_CHAPTER_HEADING_SPLIT_PATTERN)

  if (directMatch) {
    const [, heading, body] = directMatch

    if (heading.trim() && body.trim()) {
      return {
        heading: heading.trim(),
        body: body.trim(),
      }
    }
  }

  const match = line.match(INLINE_CHAPTER_HEADING_PATTERN)

  if (!match) {
    return { heading: '', body: '' }
  }

  const [, prefix, separator, remainder] = match
  const splitIndex = findInlineHeadingBodySplitIndex(remainder)

  if (splitIndex === -1) {
    return { heading: '', body: '' }
  }

  const titlePart = remainder.slice(0, splitIndex).trim()
  const bodyPart = remainder.slice(splitIndex).trim()

  if (!titlePart || !bodyPart) {
    return { heading: '', body: '' }
  }

  return {
    heading: `${prefix}${separator}${titlePart}`.trim(),
    body: bodyPart,
  }
}

export const extractChapterTitleFromHeading = (heading: string): string => {
  if (!heading) {
    return ''
  }

  const inlineMatch = heading.match(INLINE_CHAPTER_HEADING_PATTERN)

  if (inlineMatch) {
    return inlineMatch[3].trim()
  }

  return heading.trim()
}

export const extractGeneratedChapterTitleAndBody = (content: string): { title: string; content: string } => {
  const normalized = String(content || '').replace(/\r\n?/g, '\n').trimStart()
  const { heading, body } = extractLeadingChapterHeading(normalized)
  const title = extractChapterTitleFromHeading(heading)

  return {
    title,
    content: heading ? body.trimStart() : normalized,
  }
}

const isWhitespace = (char: string | undefined): boolean =>
  !char || char === ' ' || char === '\n' || char === '\r' || char === '\t' || char === '\u3000'

const getPreviousNonWhitespaceChar = (text: string, fromIndex: number): string => {
  for (let i = fromIndex - 1; i >= 0; i -= 1) {
    if (!isWhitespace(text[i])) {
      return text[i]
    }
  }

  return ''
}

const getNextNonWhitespaceIndex = (text: string, fromIndex: number): number => {
  for (let i = fromIndex; i < text.length; i += 1) {
    if (!isWhitespace(text[i])) {
      return i
    }
  }

  return -1
}

const isLikelyOpeningAsciiQuote = (text: string, index: number): boolean => {
  const previousChar = getPreviousNonWhitespaceChar(text, index)

  if (!previousChar) {
    return true
  }

  return /[([{<（【《〈「『“‘，。！？?!；：、…,:;-]/u.test(previousChar)
}

const isLeftQuoteChar = (text: string, index: number): boolean => {
  const char = text[index]

  if (DIALOGUE_LEFT_QUOTES.has(char)) {
    return true
  }

  return (char === '"' || char === "'") && isLikelyOpeningAsciiQuote(text, index)
}

const isRightQuoteChar = (text: string, index: number): boolean => {
  const char = text[index]

  if (DIALOGUE_RIGHT_QUOTES.has(char)) {
    return true
  }

  return (char === '"' || char === "'") && !isLikelyOpeningAsciiQuote(text, index)
}

const isSentenceEndingChar = (char: string): boolean => SENTENCE_ENDING_CHARS.has(char)

const getPreviousSentenceContextChar = (text: string, fromIndex: number): string => {
  for (let i = fromIndex - 1; i >= 0; i -= 1) {
    if (isWhitespace(text[i]) || isRightQuoteChar(text, i)) {
      continue
    }

    return text[i]
  }

  return ''
}

const shouldPreserveStructuredText = (text: string): boolean => STRUCTURED_TEXT_PATTERN.test(text)

const normalizeNovelText = (text: string): string => {
  let normalized = text.replace(/\r\n?/g, '\n')

  normalized = normalized.replace(
    /[ \t\u3000]*\n+[ \t\u3000]*(?=[，。！？?!；：、…》」』】）〉”’"'])/gu,
    ''
  )
  normalized = normalized.replace(/\n{3,}/g, '\n\n')

  return normalized.trim()
}

const normalizeNovelBlock = (block: string): string =>
  block
    .replace(/[ \t\u3000]*\n+[ \t\u3000]*/gu, '')
    .replace(/[ \t\u3000]{2,}/gu, ' ')
    .trim()

export const extractLeadingChapterHeading = (text: string): { heading: string; body: string } => {
  const { line, rest } = extractLeadingLine(text)

  const inlineHeading = splitInlineChapterHeading(line)

  if (inlineHeading.heading) {
    return {
      heading: inlineHeading.heading,
      body: [inlineHeading.body, rest].filter(Boolean).join('\n').trim(),
    }
  }

  if (CHAPTER_HEADING_LINE_PATTERN.test(line)) {
    return {
      heading: line,
      body: rest,
    }
  }

  return {
    heading: '',
    body: text,
  }
}

const splitNovelBlockIntoParagraphs = (block: string): string[] => {
  const flattenedBlock = normalizeNovelBlock(block)

  if (!flattenedBlock) {
    return []
  }

  const paragraphs: string[] = []
  let current = ''
  let quoteDepth = 0

  const pushCurrentParagraph = () => {
    const trimmed = current.trim()

    if (trimmed) {
      paragraphs.push(trimmed)
    }

    current = ''
  }

  for (let i = 0; i < flattenedBlock.length; i += 1) {
    const char = flattenedBlock[i]
    current += char

    if (isLeftQuoteChar(flattenedBlock, i)) {
      quoteDepth += 1
      continue
    }

    if (isRightQuoteChar(flattenedBlock, i)) {
      quoteDepth = Math.max(0, quoteDepth - 1)

      const previousContextChar = getPreviousSentenceContextChar(flattenedBlock, i)
      const nextIndex = getNextNonWhitespaceIndex(flattenedBlock, i + 1)

      if (
        isSentenceEndingChar(previousContextChar) &&
        (nextIndex === -1 || isLeftQuoteChar(flattenedBlock, nextIndex))
      ) {
        pushCurrentParagraph()
      }

      continue
    }

    if (!isSentenceEndingChar(char)) {
      continue
    }

    while (i + 1 < flattenedBlock.length && isSentenceEndingChar(flattenedBlock[i + 1])) {
      current += flattenedBlock[i + 1]
      i += 1
    }

    const nextIndex = getNextNonWhitespaceIndex(flattenedBlock, i + 1)

    if (quoteDepth > 0) {
      continue
    }

    if (nextIndex !== -1 && isRightQuoteChar(flattenedBlock, nextIndex)) {
      continue
    }

    pushCurrentParagraph()
  }

  pushCurrentParagraph()

  return paragraphs
}

const formatNovelParagraphs = (paragraphs: string[]): string =>
  paragraphs
    .map(paragraph => paragraph.trim())
    .filter(Boolean)
    .map(paragraph => `  ${paragraph}`)
    .join('\n\n')

/**
 * 格式化流式输出文本 - 按照小说段落格式
 * 每段之间有空行，每段开头有两个空格缩进
 */
const formatStreamOutput = (text: string): string => {
  if (!text) return ''

  const normalized = normalizeNovelText(text)

  if (!normalized) {
    return ''
  }

  if (shouldPreserveStructuredText(normalized)) {
    return normalized
  }

  const { heading, body } = extractLeadingChapterHeading(normalized)
  const paragraphs = body
    .split(/\n{2,}/)
    .map(splitNovelBlockIntoParagraphs)
    .flat()

  if (heading && !paragraphs.length) {
    return heading
  }

  if (!paragraphs.length) {
    return formatNovelParagraphs([normalizeNovelBlock(body)])
  }

  const formattedBody = formatNovelParagraphs(paragraphs)

  if (heading) {
    return `${heading}\n\n${formattedBody}`
  }

  return formattedBody
}

export const safeFormatStreamOutput = (text: string): string => {
  try {
    return formatStreamOutput(text)
  } catch (error) {
    console.error('formatStreamOutput failed, fallback to raw text:', error)
    return text
  }
}

/** Literal global replacement: punctuation, dollar signs and backslashes are text. */
export function replaceLiteralText(content: string, keyword: string, replacement: string): string {
  return keyword ? content.split(keyword).join(replacement) : content
}
