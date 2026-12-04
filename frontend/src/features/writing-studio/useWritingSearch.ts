import { useEffect, useRef, useState } from 'react'
import { searchWriting, type WritingSearchResult } from '@/services/writingSearchService'

export function useWritingSearch(novelId: number) {
  const [keyword, setKeyword] = useState('')
  const [result, setResult] = useState<WritingSearchResult | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [attempt, setAttempt] = useState(0)
  const version = useRef(0)

  useEffect(() => {
    const request = ++version.current
    setResult(null)
    setError('')
    if (!keyword || !novelId) { setLoading(false); return }
    setLoading(true)
    const controller = new AbortController()
    const timer = window.setTimeout(async () => {
      try {
        const data = await searchWriting(novelId, keyword, controller.signal)
        if (request === version.current) setResult(data)
      } catch (cause: any) {
        if (!controller.signal.aborted && request === version.current) setError(cause?.message || '搜索失败，请重试')
      } finally {
        if (request === version.current) setLoading(false)
      }
    }, 250)
    return () => { window.clearTimeout(timer); controller.abort(); version.current++ }
  }, [novelId, keyword, attempt])

  return {
    keyword, result, loading, error,
    search(value: string) { version.current++; setKeyword(value.trim()); setResult(null); setAttempt(value => value + 1) },
    clear() { version.current++; setKeyword(''); setResult(null); setError(''); setLoading(false) },
    async refresh() {
      if (!keyword) return
      const request = ++version.current
      setLoading(true)
      try {
        const data = await searchWriting(novelId, keyword)
        if (request === version.current) { setResult(data); setError('') }
      } catch (cause: any) {
        if (request === version.current) setError(cause?.message || '搜索失败，请重试')
      } finally {
        if (request === version.current) setLoading(false)
      }
    },
  }
}
