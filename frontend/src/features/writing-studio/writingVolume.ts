import type { NovelVolume } from '@/services/novelVolumeService'
import type { VolumeChapterOutline } from '@/services/volumeChapterOutlineService'

// The global chapter is stable across volume transitions. Older outlines may
// have stored it in chapterInVolume as well, so never add the offset twice.
export function normalizeVolumePlanningOutlines(volume: NovelVolume | null, outlines: VolumeChapterOutline[]): VolumeChapterOutline[] {
  if (!volume) return []
  const start = Number(volume.chapterStart) || 1
  return outlines.filter(item => Number(item.volumeId) === Number(volume.id) && item.status !== 'ABANDONED')
    .map(item => {
      const global = Number(item.globalChapterNumber)
      const chapterInVolume = global > 0 ? global - start + 1 : Number(item.chapterInVolume)
      return { ...item, chapterInVolume, globalChapterNumber: start + chapterInVolume - 1 }
    })
    .filter(item => item.chapterInVolume > 0 && (volume.status !== 'COMPLETED' || item.globalChapterNumber <= Number(volume.chapterEnd)))
    .sort((a, b) => a.chapterInVolume - b.chapterInVolume)
}

export function lastWrittenChapterInVolume(volume: NovelVolume | null, chapters: Array<{ chapterNumber?: number | null; content?: string | null; wordCount?: number | null }>): number {
  if (!volume) return 0
  const start = Number(volume.chapterStart)
  const end = Number(volume.chapterEnd)
  return chapters.reduce((last, chapter) => {
    const number = Number(chapter.chapterNumber)
    return number >= start && number <= end && (Number(chapter.wordCount) > 0 || Boolean(chapter.content?.trim()))
      ? Math.max(last, number - start + 1) : last
  }, 0)
}

export function resolveVolumeOutlineBatch(volume: NovelVolume | null, outlines: VolumeChapterOutline[], chapters: Parameters<typeof lastWrittenChapterInVolume>[1], batchSize: number, nextVolume: NovelVolume | null) {
  const normalized = normalizeVolumePlanningOutlines(volume, outlines)
  const lastOutline = normalized.reduce((last, item) => Math.max(last, item.chapterInVolume || 0), 0)
  const lastWritten = lastWrittenChapterInVolume(volume, chapters)
  const outlined = new Set(normalized.map(item => item.chapterInVolume))
  let startCiv = lastWritten + 1
  while (outlined.has(startCiv)) startCiv++
  const volumeStart = Number(volume?.chapterStart) || 1
  const totalChapters = volume && Number(volume.chapterEnd) >= volumeStart
    ? Number(volume.chapterEnd) - volumeStart + 1 : null
  const isExtension = !!totalChapters && startCiv > totalChapters
  let endCiv = startCiv + batchSize - 1
  if (totalChapters && !isExtension) endCiv = Math.min(endCiv, totalChapters)
  if (nextVolume) endCiv = Math.min(endCiv, Number(nextVolume.chapterStart) - volumeStart)
  if (volume?.status === 'COMPLETED' && totalChapters) endCiv = Math.min(endCiv, totalChapters)
  for (const item of normalized) {
    if (item.chapterInVolume! > startCiv) endCiv = Math.min(endCiv, item.chapterInVolume! - 1)
  }
  return {
    totalChapters, startCiv, endCiv, isExtension,
    isFirstBatch: lastOutline === 0 && lastWritten === 0,
    isComplete: endCiv < startCiv,
    count: Math.max(0, endCiv - startCiv + 1),
    startGlobal: volumeStart + startCiv - 1,
    endGlobal: volumeStart + endCiv - 1,
  }
}

// A planned endpoint is a pacing target. Only an explicitly closed volume
// or an existing successor prevents continuing the latest volume.
export function resolveChapterWritingVolume(chapterNumber: number, volumes: NovelVolume[]): NovelVolume | null {
  if (!Number.isFinite(chapterNumber) || chapterNumber <= 0) return null
  const sorted = [...volumes].filter(volume => Number(volume.chapterStart) > 0)
    .sort((a, b) => Number(a.chapterStart) - Number(b.chapterStart))
  const matched = sorted.find(volume => chapterNumber >= Number(volume.chapterStart)
    && chapterNumber <= Number(volume.chapterEnd))
  if (matched) return matched
  const latest = sorted[sorted.length - 1]
  if (latest && latest.status !== 'COMPLETED' && chapterNumber >= Number(latest.chapterStart)) return latest
  return null
}
