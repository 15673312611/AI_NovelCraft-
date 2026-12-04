import { useEffect, useMemo, useState } from 'react'
import { createStudioAutoSaveQueue, type StudioSaveTarget } from './studioAutoSave'

export function useStudioAutoSave(novelId: number, target: StudioSaveTarget | null) {
  const queue = useMemo(() => createStudioAutoSaveQueue(), [novelId])
  const [, update] = useState(0)
  useEffect(() => {
    const unsubscribe = queue.subscribe(() => update(value => value + 1))
    const flush = () => { void queue.flush() }
    const beforeUnload = (event: BeforeUnloadEvent) => {
      if (!queue.hasPending()) return
      flush()
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('online', flush)
    window.addEventListener('beforeunload', beforeUnload)
    window.addEventListener('pagehide', flush)
    return () => {
      unsubscribe()
      window.removeEventListener('online', flush)
      window.removeEventListener('beforeunload', beforeUnload)
      window.removeEventListener('pagehide', flush)
      flush()
    }
  }, [queue])
  return { queue, ...queue.getState(target) }
}
