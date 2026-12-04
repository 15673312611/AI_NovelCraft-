import { useEffect, useRef, useState } from 'react'
import { App } from 'antd'
import { getStoryMemoryStatus, prepareStoryMemoryStatus, rebuildStoryMemory, type StoryMemoryStatus } from '@/services/storyMemoryService'

export interface StoryMemorySyncProgress {
  kind: 'import' | 'chapter'
  totalChars: number
  completedChars: number
  batchNumber: number
  phase: string
}

export function useStoryMemoryGate(novelId: number, model: string, saving: boolean, flushPending?: () => Promise<boolean>) {
  const { message } = App.useApp()
  const [open, setOpen] = useState(false)
  const [status, setStatus] = useState<StoryMemoryStatus | null>(null)
  const [syncing, setSyncing] = useState(false)
  const [error, setError] = useState('')
  const [syncProgress, setSyncProgress] = useState<StoryMemorySyncProgress | null>(null)
  const beforeRef = useRef(0)
  const activeRef = useRef<AbortController | null>(null)
  const initialCheckRef = useRef<AbortController | null>(null)
  const mountedRef = useRef(true)
  const scopeRef = useRef(novelId)
  scopeRef.current = novelId

  useEffect(() => {
    const controller = new AbortController()
    initialCheckRef.current = controller
    mountedRef.current = true
    setOpen(false)
    setStatus(null)
    setError('')
    setSyncProgress(null)
    setSyncing(false)
    beforeRef.current = 0
    if (novelId > 0) {
      // Import existing graph memory before prompting; never extract on mount.
      void prepareStoryMemoryStatus(novelId, 0, controller.signal).then(current => {
        if (controller.signal.aborted) return
        setStatus(current)
      }).catch((cause: any) => {
        if (controller.signal.aborted) return
        setError(cause?.message || '无法确认账本状态，已暂停生成')
      })
    }
    return () => {
      mountedRef.current = false
      controller.abort()
      activeRef.current?.abort()
      activeRef.current = null
    }
  }, [novelId])

  const showRequired = (current: StoryMemoryStatus, beforeChapter = 0) => {
    initialCheckRef.current?.abort()
    beforeRef.current = beforeChapter
    setStatus(current)
    setError('')
    setSyncProgress(null)
    setOpen(true)
  }

  const synchronize = async (beforeChapter = beforeRef.current, manualRetry = false): Promise<boolean> => {
    if (saving) {
      message.warning('请等待正文保存完成后再同步账本')
      return false
    }
    if (activeRef.current) return false
    if (flushPending && !await flushPending()) return false
    if (activeRef.current) return false
    initialCheckRef.current?.abort()
    const controller = new AbortController()
    activeRef.current = controller
    const isCurrent = () => mountedRef.current && !controller.signal.aborted && scopeRef.current === novelId
    setSyncing(true)
    setError('')
    setSyncProgress(null)
    setOpen(true)
    try {
      let current = await getStoryMemoryStatus(novelId, beforeChapter, controller.signal)
      if (!isCurrent()) return false
      setStatus(current)
      const importTotalChars = current.importPreparation?.pendingChars || 0
      let importBatchNumber = 0
      // Imported prose uses large resumable batches. Continue those on one
      // click; ordinary chapter repairs retain their existing batch limit.
      while (current.pendingCount > 0) {
        if (current.chapters.some(chapter => chapter.state === 'running')) {
          throw new Error('账本正在另一项请求中同步，请稍后点击「重新检查」')
        }
        const previous = current
        const importedBatch = !!current.importPreparation?.pendingCount
        if (importedBatch) {
          importBatchNumber += 1
          setSyncProgress({
            kind: 'import',
            totalChars: importTotalChars,
            completedChars: Math.max(0, importTotalChars - (current.importPreparation?.pendingChars || 0)),
            batchNumber: importBatchNumber,
            phase: `正在整理第 ${importBatchNumber} 批导入正文（批次完成后更新进度）`,
          })
        }
        // 自动补账只用基础模型。用户点击同步/重试后，才允许后端在基础模型失败时切换。
        current = await rebuildStoryMemory(novelId, beforeChapter, model, controller.signal, manualRetry)
        if (!isCurrent()) return false
        setStatus(current)
        if (importedBatch) {
          setSyncProgress({
            kind: 'import',
            totalChars: importTotalChars,
            completedChars: Math.max(0, importTotalChars - (current.importPreparation?.pendingChars || 0)),
            batchNumber: importBatchNumber,
            phase: current.importPreparation?.pendingCount ? `第 ${importBatchNumber} 批已入账，继续下一批` : `第 ${importBatchNumber} 批已入账`,
          })
        }
        if (current.pendingCount > 0 && current.pendingCount >= previous.pendingCount && current.pendingFrom <= previous.pendingFrom) {
          throw new Error('账本尚未同步成功，已暂停，请查看错误后重试')
        }
        if (!importedBatch || !current.importPreparation?.pendingCount) break
      }
      // Recheck after the last batch in case prose changed during extraction.
      current = await getStoryMemoryStatus(novelId, beforeChapter, controller.signal)
      if (!isCurrent()) return false
      setStatus(current)
      if (importTotalChars > 0) {
        setSyncProgress({
          kind: 'import', totalChars: importTotalChars,
          completedChars: Math.max(0, importTotalChars - (current.importPreparation?.pendingChars || 0)),
          batchNumber: importBatchNumber, phase: '所有账本批次已整理完成',
        })
      }
      if (current.pendingCount > 0) {
        message.info(`本批同步完成，还剩 ${current.pendingCount} 章；后续生成继续暂停`)
        return false
      }
      setOpen(false)
      message.success('账本同步完成，可以继续写作')
      return true
    } catch (cause: any) {
      if (isCurrent()) {
        setError(cause?.message || '账本同步失败，请重试')
        try {
          const current = await getStoryMemoryStatus(novelId, beforeChapter, controller.signal)
          if (isCurrent()) {
            setStatus(current)
            setSyncProgress(progress => progress?.kind === 'import' ? {
              ...progress,
              completedChars: Math.max(0, progress.totalChars - (current.importPreparation?.pendingChars || 0)),
              phase: `第 ${progress.batchNumber} 批未完成，可重试`,
            } : progress)
          }
        } catch { /* Keep the original error visible. */ }
      }
      return false
    } finally {
      if (activeRef.current === controller) {
        activeRef.current = null
        setSyncing(false)
      }
    }
  }

  const ensureReady = async (beforeChapter = 0, automatic = true): Promise<boolean> => {
    initialCheckRef.current?.abort()
    if (saving || activeRef.current) {
      message.warning(saving ? '请等待正文保存完成' : '请等待账本同步完成')
      return false
    }
    if (flushPending && !await flushPending()) return false
    try {
      const current = await prepareStoryMemoryStatus(novelId, beforeChapter)
      if (!mountedRef.current || scopeRef.current !== novelId) return false
      if (current.pendingCount === 0) return true
      showRequired(current, beforeChapter)
      // Preserve automatic repair for small backlogs, with visible progress
      // and a retry button. Generation starts only after repair succeeds.
      if (automatic && current.pendingCount <= 3 && !current.chapters.some(chapter => chapter.state === 'running')) {
        return await synchronize(beforeChapter)
      }
    } catch (cause: any) {
      if (mountedRef.current && scopeRef.current === novelId) {
        beforeRef.current = beforeChapter
        setError(cause?.message || '无法确认账本状态，已暂停生成')
        setOpen(true)
      }
    }
    return false
  }

  const recheck = async () => {
    if (await ensureReady(beforeRef.current, false)) {
      setOpen(false)
      message.success('账本已同步，可以继续写作')
    }
  }

  return {
    ensureReady,
    showRequired,
    modalProps: {
      open, status, syncing, error, saving, syncProgress,
      onClose: () => { if (!activeRef.current) setOpen(false) },
      onSync: () => { void synchronize(beforeRef.current, true) },
      onRecheck: () => { void recheck() },
    },
  }
}
