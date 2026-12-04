import novelVolumeService from './novelVolumeService'
import { getImportedNovelStatus } from './novelImportService'

interface WritingEntryNovel {
  id: number
  wordCount?: number
  creationStage?: string
}

export async function getNovelWritingEntry(novel: WritingEntryNovel): Promise<string> {
  const planningPath = `/novels/${novel.id}/volumes`
  const writingPath = `/novels/${novel.id}/writing-studio`

  // Imported prose can exist with a missing or stale creation stage.
  if (Number(novel.wordCount) > 0) {
    const status = await getImportedNovelStatus(novel.id).catch(() => null)
    return status?.setupNeeded ? planningPath : writingPath
  }
  if (!novel.creationStage || ['OUTLINE_PENDING', 'OUTLINE_CONFIRMED'].includes(novel.creationStage)) {
    return planningPath
  }

  const volumes = await novelVolumeService.getVolumesByNovelId(String(novel.id))
  // Let the studio restore the active volume from saved progress and chapters.
  return volumes.length > 0 ? writingPath : planningPath
}
