import { useState } from 'react'
import { Button, Input } from 'antd'
import { SwapOutlined } from '@ant-design/icons'
import type { WritingSearchResult } from '@/services/writingSearchService'

interface Props {
  keyword: string
  result?: WritingSearchResult | null
  loading?: boolean
  error?: string
  busy?: boolean
  onReplace?: (replacement: string) => void
  onRetry?: () => void
}

export default function NovelSearchControls({ keyword, result, loading, error, busy, onReplace, onRetry }: Props) {
  const [expanded, setExpanded] = useState(false)
  const [replacement, setReplacement] = useState('')

  return (
    <div className="novel-search-controls">
      <div className="novel-search-summary" aria-live="polite">
        <span>{loading ? '搜索中…' : error ? '搜索失败' : result ? `${result.totalMatches} 处 · ${result.totalItems} 篇` : '全书章节与文档'}</span>
        {onReplace && <Button type="text" size="small" icon={<SwapOutlined />} aria-expanded={expanded} onClick={() => setExpanded(value => !value)}>{expanded ? '收起' : '替换'}</Button>}
      </div>
      {error && <div className="novel-search-error">{error}<Button type="link" size="small" onClick={onRetry}>重试</Button></div>}
      {expanded && <div className="novel-search-replace">
        <Input
          aria-label="替换为"
          placeholder="替换为…"
          value={replacement}
          maxLength={1000}
          disabled={busy}
          onChange={event => setReplacement(event.target.value)}
          onPressEnter={() => { if (result?.totalMatches && !loading && !busy && replacement !== keyword) onReplace?.(replacement) }}
        />
        <div className="novel-search-replace-action">
          <span>{replacement === '' ? '留空则删除匹配文字' : '区分大小写 · 按原文匹配'}</span>
          <Button size="small" loading={busy} disabled={!keyword || !result?.totalMatches || loading || !!error || replacement === keyword} onClick={() => onReplace?.(replacement)}>全部替换</Button>
        </div>
      </div>}
      <div className="novel-search-scope">当前小说 · 标题及正文</div>
      {result && result.totalItems > result.items.length && <div className="novel-search-scope">显示前 {result.items.length} 篇，全部替换覆盖所有 {result.totalItems} 篇</div>}
    </div>
  )
}

export function SearchMatch({ text, keyword }: { text: string; keyword: string }) {
  if (!keyword || !text.includes(keyword)) return <>{text}</>
  const parts = text.split(keyword)
  return <>{parts.map((part, index) => <span key={index}>{index > 0 && <mark>{keyword}</mark>}{part}</span>)}</>
}
