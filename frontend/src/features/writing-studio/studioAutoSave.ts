import { autoSaveChapter } from '@/services/chapterServiceForStudio'
import { autoSaveDocument } from '@/services/documentService'

export interface StudioSaveTarget { type: 'chapter' | 'document'; id: number }
export interface StudioSaveState { saving: boolean; pending: boolean; error: string; lastSaveTime: string }
interface SaveEntry {
  target: StudioSaveTarget
  content?: string
  version: number
  timer: number | null
  running: Promise<void> | null
  retries: number
  error: string
  lastSaveTime: string
}

const targetKey = (target: StudioSaveTarget) => `${target.type}:${target.id}`
const savedTime = () => {
  const now = new Date()
  const pad = (value: number) => String(value).padStart(2, '0')
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())} ${pad(now.getHours())}:${pad(now.getMinutes())}:${pad(now.getSeconds())}`
}

/** Each body has its own debounce and serial writer. Failed drafts stay pending. */
export function createStudioAutoSaveQueue() {
  const entries = new Map<string, SaveEntry>()
  const listeners = new Set<() => void>()
  const notify = () => listeners.forEach(listener => listener())
  const clearTimer = (entry: SaveEntry) => {
    if (entry.timer !== null) window.clearTimeout(entry.timer)
    entry.timer = null
  }
  const run = async (entry: SaveEntry): Promise<void> => {
    clearTimer(entry)
    if (entry.running) {
      await entry.running
      return
    }
    if (entry.content === undefined) return
    const work = (async () => {
      while (entry.content !== undefined) {
        const content = entry.content
        const version = entry.version
        try {
          if (entry.target.type === 'chapter') await autoSaveChapter(entry.target.id, content)
          else await autoSaveDocument(entry.target.id, content)
          entry.lastSaveTime = savedTime()
          entry.error = ''
          entry.retries = 0
          if (entry.version === version) entry.content = undefined
        } catch (cause: any) {
          entry.error = cause?.message || '保存失败，请重试'
          // One quiet retry handles a brief interruption without an endless loop.
          if (entry.retries++ === 0) entry.timer = window.setTimeout(() => { void run(entry) }, 2000)
          break
        }
      }
    })()
    entry.running = work
    notify()
    try { await work } finally {
      entry.running = null
      notify()
    }
  }
  const getState = (target: StudioSaveTarget | null): StudioSaveState => {
    const entry = target && entries.get(targetKey(target))
    return {
      saving: !!entry && (!!entry.running || (entry.timer !== null && !entry.error)),
      pending: !!entry && entry.content !== undefined,
      error: entry?.error || '',
      lastSaveTime: entry?.lastSaveTime || '',
    }
  }
  return {
    subscribe(listener: () => void) { listeners.add(listener); return () => { listeners.delete(listener) } },
    getState,
    pendingContent(target: StudioSaveTarget) { return entries.get(targetKey(target))?.content },
    hasPending() { return [...entries.values()].some(entry => entry.content !== undefined) },
    schedule(target: StudioSaveTarget, content: string) {
      const key = targetKey(target)
      let entry = entries.get(key)
      if (!entry) {
        entry = { target, version: 0, timer: null, running: null, retries: 0, error: '', lastSaveTime: '' }
        entries.set(key, entry)
      }
      clearTimer(entry)
      entry.content = content
      entry.version++
      entry.error = ''
      entry.retries = 0
      const scheduledEntry = entry
      if (!entry.running) entry.timer = window.setTimeout(() => { void run(scheduledEntry) }, 1000)
      notify()
    },
    async flush(target?: StudioSaveTarget): Promise<boolean> {
      const pending = target ? [entries.get(targetKey(target))].filter((entry): entry is SaveEntry => !!entry) : [...entries.values()]
      await Promise.all(pending.map(run))
      return pending.every(entry => entry.content === undefined)
    },
    forget(target: StudioSaveTarget) {
      const entry = entries.get(targetKey(target))
      if (entry) clearTimer(entry)
      entries.delete(targetKey(target))
      notify()
    },
  }
}
