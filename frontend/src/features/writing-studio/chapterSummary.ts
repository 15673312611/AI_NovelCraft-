import type { Chapter } from '@/services/chapterServiceForStudio'
import type { SummaryViewData } from '@/components/writing/studio/SummaryDrawer'

export const buildChapterSummaryViewData = (
    chapter: Chapter,
    extra?: { characterCount?: number; eventCount?: number; message?: string }
  ): SummaryViewData => ({
    mode: 'chapter',
    chapterId: chapter.id,
    chapterNumber: chapter.chapterNumber,
    title: chapter.title || (chapter.chapterNumber != null ? `第 ${chapter.chapterNumber} 章` : '当前章节'),
    summary: chapter.summary || '',
    wordCount: chapter.wordCount || String(chapter.content || '').replace(/\s+/g, '').length,
    updatedAt: chapter.updatedAt || chapter.createdAt || '',
    characterCount: extra?.characterCount,
    eventCount: extra?.eventCount,
    message: extra?.message || '',
  })
