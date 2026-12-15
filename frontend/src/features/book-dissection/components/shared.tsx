import React, { useEffect, useState } from 'react'
import { InputNumber, Popover, Select, Switch, Tooltip, message } from 'antd'
import {
  ArrowPathIcon,
  ArrowRightIcon,
  BookOpenIcon,
  ChevronDownIcon,
  ChevronUpIcon,
  PauseIcon,
  PlayIcon,
  StopIcon,
  XMarkIcon,
} from '@heroicons/react/24/outline'
import type { AIModel } from '@/services/creditService'
import { bdApi } from '../api'
import type { BDJobSnapshot, BookSummary, JobEstimate, JobPlanInput } from '../types'

export function formatCompactWords(count: number): string {
  if (!count || count <= 0) return '0 字'
  if (count >= 10000) return `${(count / 10000).toFixed(1)} 万字`
  return `${count.toLocaleString()} 字`
}

// ================================================================
// 统一模型选择器（默认自动推荐省积分 + 用户随时自选）
// ================================================================
export const ModelSelect: React.FC<{
  models: AIModel[]
  value: string
  onChange: (val: string) => void
  size?: 'small' | 'middle'
  autoLabel?: string
  style?: React.CSSProperties
}> = ({ models, value, onChange, size = 'middle', autoLabel = '系统默认模型', style }) => {
  const options = [
    { value: '', label: autoLabel },
    ...models.map(m => ({
      value: String(m.id),
      label: `${m.displayName}${m.costMultiplier && m.costMultiplier !== 1 ? ` · ${m.costMultiplier}x` : ''}`,
    })),
  ]
  return (
    <Select
      size={size}
      value={value}
      onChange={v => onChange(v ?? '')}
      options={options}
      style={{ minWidth: 215, ...style }}
      popupMatchSelectWidth={false}
    />
  )
}

// ================================================================
// [[第N章]] 章节锚点渲染器（点击直跳精读页）
// ================================================================
const ANCHOR_REGEX = /\[\[第(\d+)章\]\]/g

export const AnchorText: React.FC<{
  text: string
  onJumpChapter: (chapterNo: number) => void
  chapterSummaries?: Record<number, string>
}> = ({ text, onJumpChapter, chapterSummaries }) => {
  if (!text) return null
  const parts: React.ReactNode[] = []
  let lastIndex = 0
  let match: RegExpExecArray | null
  ANCHOR_REGEX.lastIndex = 0

  while ((match = ANCHOR_REGEX.exec(text)) !== null) {
    if (match.index > lastIndex) {
      parts.push(text.slice(lastIndex, match.index))
    }
    const chNo = Number(match[1])
    const summary = chapterSummaries?.[chNo]
    const btn = (
      <button
        key={`${match.index}-${chNo}`}
        type="button"
        className="zp-anchor"
        onClick={e => {
          e.stopPropagation()
          onJumpChapter(chNo)
        }}
      >
        第{chNo}章
      </button>
    )
    parts.push(
      summary ? (
        <Tooltip key={`tip-${match.index}-${chNo}`} title={`第${chNo}章：${summary}`}>
          {btn}
        </Tooltip>
      ) : (
        btn
      ),
    )
    lastIndex = match.index + match[0].length
  }
  if (lastIndex < text.length) {
    parts.push(text.slice(lastIndex))
  }
  return <>{parts}</>
}

// ================================================================
// 现代纯净白色书卡（替代老式竖排封面，信息清晰、点击直接进入）
// ================================================================
export const BookCard: React.FC<{
  book: BookSummary
  onOpen: () => void
  onOpenLinkedNovel?: (novelId: number) => void
  menuNode?: React.ReactNode
}> = ({ book, onOpen, onOpenLinkedNovel, menuNode }) => {
  const curve = book.miniCurve && book.miniCurve.length > 1 ? book.miniCurve : []
  const svgW = 240
  const svgH = 38
  const pathD =
    curve.length > 1
      ? curve
          .map((v, i) => {
            const x = (i / (curve.length - 1)) * svgW
            const y = svgH - 5 - (Math.max(0, Math.min(10, v)) / 10) * (svgH - 10)
            return `${i === 0 ? 'M' : 'L'}${x.toFixed(1)},${y.toFixed(1)}`
          })
          .join(' ')
      : ''

  const statusDot =
    book.status === 'RUNNING' ? 'running' : book.status === 'DONE' ? 'ok' : book.status === 'PARTIAL' ? 'partial' : ''
  const statusText =
    book.status === 'RUNNING'
      ? `正在拆解 ${book.activeJobProgress ?? 0}%`
      : book.status === 'DONE'
      ? `已拆完 · ${book.templateCount} 个模板`
      : book.status === 'PARTIAL'
      ? `已拆 ${book.dissectedChapterCount}/${book.chapterCount} 章`
      : '尚未拆解'

  return (
    <article className="zp-book-card" onClick={onOpen}>
      <div className="zp-book-card-top">
        <div style={{ minWidth: 0, flex: 1 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginBottom: 8 }}>
            <span className="zp-tag zp-tag-zhu">{book.genreTags?.[0] || '参考小说'}</span>
            {book.linkedNovelId && onOpenLinkedNovel && (
              <button
                type="button"
                className="zp-tag zp-tag-ok"
                style={{ cursor: 'pointer' }}
                onClick={e => {
                  e.stopPropagation()
                  onOpenLinkedNovel(book.linkedNovelId!)
                }}
              >
                已开新书 ↗
              </button>
            )}
          </div>
          <h3 className="zp-book-card-title" title={book.title}>{book.title}</h3>
          <div className="zp-book-card-sub">
            {book.author ? `${book.author} · ` : ''}{book.chapterCount} 章 · {formatCompactWords(book.wordCount)}
          </div>
        </div>
        {menuNode && (
          <div onClick={e => e.stopPropagation()} style={{ flexShrink: 0 }}>
            {menuNode}
          </div>
        )}
      </div>

      {/* 现代柔和节奏迷你曲线 */}
      <div className="zp-book-spark">
        {pathD ? (
          <svg width="100%" height={svgH} viewBox={`0 0 ${svgW} ${svgH}`} preserveAspectRatio="none" aria-hidden="true">
            <path d={`${pathD} L${svgW},${svgH} L0,${svgH} Z`} fill="rgba(79, 70, 229, 0.08)" />
            <path d={pathD} fill="none" stroke="#4F46E5" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
        ) : (
          <div style={{ height: svgH, display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: 12, color: 'var(--zp-ink-3)' }}>
            进入后一键拆解，自动绘制节奏曲线
          </div>
        )}
      </div>

      <div className="zp-book-card-foot">
        <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
          <span className={`zp-dot ${statusDot}`} />
          <span>{statusText}</span>
        </span>
        <span className="zp-book-enter">
          进入研究 <ArrowRightIcon style={{ width: 13, height: 13 }} />
        </span>
      </div>
    </article>
  )
}

// ================================================================
// 顶栏任务状态胶囊（TaskPill）
// ================================================================
const STAGE_LABELS: Record<string, string> = {
  L1: '提取逐章结构',
  L2: '整理剧情弧与伏笔',
  L3: '提炼卖点与黄金三章',
  TPL: '生成可复用模板',
  REPORT: '撰写专题报告',
}

export const TaskPill: React.FC<{
  job: BDJobSnapshot | null
  book: BookSummary
  onOpenPlanModal: () => void
  onJobUpdated: () => void
}> = ({ job, book, onOpenPlanModal, onJobUpdated }) => {
  const [busy, setBusy] = useState(false)

  if (!job || job.status === 'DONE' || job.status === 'CANCELLED') {
    const isAllDone = book.dissectedChapterCount >= book.chapterCount && book.chapterCount > 0
    return (
      <button type="button" className={book.dissectedChapterCount === 0 ? 'zp-btn zp-btn-sm zp-btn-primary' : 'zp-btn zp-btn-sm'} onClick={onOpenPlanModal}>
        <span className={`zp-dot ${isAllDone ? 'ok' : book.dissectedChapterCount > 0 ? 'partial' : ''}`} style={book.dissectedChapterCount === 0 ? { background: '#fff' } : undefined} />
        <span>
          {book.dissectedChapterCount === 0
            ? '开始拆解'
            : isAllDone
            ? `已拆全书 ${book.chapterCount} 章`
            : `已拆 ${book.dissectedChapterCount}/${book.chapterCount} 章 · 续拆`}
        </span>
      </button>
    )
  }

  const pct = job.totalItems > 0 ? Math.round((job.doneItems / job.totalItems) * 100) : 0
  const isRunning = job.status === 'RUNNING' || job.status === 'PENDING'
  const failedItems = (job.items || []).filter(i => i.status === 'FAILED')
  const needsRetry = job.status === 'FAILED' || job.status === 'PARTIAL'
  const statusLabel = job.status === 'PARTIAL' ? '部分完成'
    : job.status === 'FAILED' ? '拆解失败'
    : job.status === 'PAUSED_NO_CREDIT' ? '积分不足已暂停'
    : job.status === 'PAUSED' ? '任务已暂停'
    : '后台拆解进行中'

  const doAction = async (fn: () => Promise<void>, tip: string) => {
    setBusy(true)
    try {
      await fn()
      message.success(tip)
      onJobUpdated()
    } catch (e: any) {
      message.error(e?.message || '操作失败')
    } finally {
      setBusy(false)
    }
  }

  const content = (
    <div style={{ width: 320, display: 'flex', flexDirection: 'column', gap: 12 }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <strong style={{ fontSize: 13.5, color: 'var(--zp-ink)' }}>
          {statusLabel}
        </strong>
        <span style={{ fontSize: 12, color: 'var(--zp-ink-3)', fontVariantNumeric: 'tabular-nums' }}>
          {job.doneItems} / {job.totalItems} 项 · {pct}%
        </span>
      </div>

      <div style={{ height: 6, borderRadius: 999, background: '#F1F5F9', overflow: 'hidden' }}>
        <div style={{ height: '100%', width: `${pct}%`, background: 'linear-gradient(90deg, #4F46E5, #6366F1)', transition: 'width 240ms ease' }} />
      </div>

      <div style={{ display: 'flex', flexDirection: 'column', gap: 6, fontSize: 12.5 }}>
        {(['L1', 'L2', 'L3', 'TPL', 'REPORT'] as const).map(st => {
          const stItems = (job.items || []).filter(i => i.stage === st)
          if (stItems.length === 0) return null
          const done = stItems.filter(i => i.status === 'DONE').length
          const active = job.currentStage === st && isRunning
          return (
            <div key={st} style={{ display: 'flex', justifyContent: 'space-between', color: active ? 'var(--zp-ink)' : 'var(--zp-ink-2)' }}>
              <span>{done === stItems.length ? '✓' : active ? '●' : '○'} {STAGE_LABELS[st]}</span>
              <span style={{ fontVariantNumeric: 'tabular-nums', color: 'var(--zp-ink-3)' }}>{done}/{stItems.length}</span>
            </div>
          )
        })}
      </div>

      {needsRetry && failedItems.length > 0 && (
        <div style={{ padding: '8px 10px', borderRadius: 8, background: '#FEF2F2', fontSize: 12, color: '#DC2626', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <span title={failedItems[0]?.errorMsg}>{failedItems.length} 个批次失败</span>
          <button
            type="button"
            className="zp-btn zp-btn-sm"
            disabled={busy}
            onClick={() => void doAction(() => bdApi.retryJob(job.id), '已开始重试失败批次')}
          >
            <ArrowPathIcon style={{ width: 13, height: 13 }} /> 全部重试
          </button>
        </div>
      )}

      <div style={{ display: 'flex', justifyContent: 'space-between', paddingTop: 8, borderTop: '1px solid #F1F5F9' }}>
        {needsRetry ? (
          <button type="button" className="zp-btn zp-btn-sm" disabled={busy} onClick={onOpenPlanModal}>
            选择其他范围
          </button>
        ) : isRunning ? (
          <button type="button" className="zp-btn zp-btn-sm" disabled={busy} onClick={() => void doAction(() => bdApi.pauseJob(job.id), '已暂停拆解')}>
            <PauseIcon style={{ width: 13, height: 13 }} /> 暂停
          </button>
        ) : (
          <button type="button" className="zp-btn zp-btn-sm zp-btn-primary" disabled={busy} onClick={() => void doAction(() => bdApi.resumeJob(job.id), '已恢复拆解')}>
            <PlayIcon style={{ width: 13, height: 13 }} /> 继续
          </button>
        )}
        {!needsRetry && <button type="button" className="zp-btn zp-btn-sm zp-btn-danger-ghost" disabled={busy} onClick={() => void doAction(() => bdApi.cancelJob(job.id), '已取消任务')}>
          <StopIcon style={{ width: 13, height: 13 }} /> 取消任务
        </button>}
      </div>
    </div>
  )

  return (
    <Popover content={content} trigger="click" placement="bottomRight">
      <button type="button" className="zp-btn zp-btn-sm" style={{ borderColor: 'var(--zp-zhu-border)', background: 'var(--zp-zhu-soft)' }}>
        <span className={`zp-dot ${isRunning ? 'running' : 'partial'}`} />
        <span style={{ color: 'var(--zp-zhu)', fontWeight: 600 }}>
          {needsRetry ? statusLabel : STAGE_LABELS[job.currentStage] || '拆解中'} {pct}%
        </span>
      </button>
    </Popover>
  )
}

// ================================================================
// 开拆方案选择器（PlanPicker）
// ================================================================
export const PlanPicker: React.FC<{
  book: BookSummary
  models: AIModel[]
  defaultModel: string
  onModelPreferenceChange: (m: string) => void
  onStart: (input: JobPlanInput) => Promise<void>
  onCancel?: () => void
  cancelText?: string
  starting?: boolean
}> = ({ book, models, defaultModel, onModelPreferenceChange, onStart, onCancel, cancelText = '稍后再拆', starting }) => {
  const defaultPlan: JobPlanInput['plan'] =
    book.dissectedChapterCount > 0 && book.dissectedChapterCount < book.chapterCount
      ? 'extend'
      : book.chapterCount <= 35
      ? 'full'
      : 'standard'
  const [plan, setPlan] = useState<JobPlanInput['plan']>(defaultPlan)
  const [singleModel, setSingleModel] = useState<string>(defaultModel)
  const [showAdvanced, setShowAdvanced] = useState(false)
  const [startNo, setStartNo] = useState<number>(book.dissectedChapterCount > 0 ? Math.min(book.chapterCount, book.dissectedChapterCount + 1) : 1)
  const [endNo, setEndNo] = useState<number>(Math.min(book.chapterCount, (book.dissectedChapterCount > 0 ? book.dissectedChapterCount : 0) + 100))
  const [modelL1, setModelL1] = useState<string>(defaultModel)
  const [modelDeep, setModelDeep] = useState<string>(defaultModel)
  const [includeReports, setIncludeReports] = useState<boolean>(false)
  const [estimate, setEstimate] = useState<JobEstimate | null>(null)
  const [estimating, setEstimating] = useState(false)

  const effectiveL1 = showAdvanced ? modelL1 : singleModel
  const effectiveDeep = showAdvanced ? modelDeep : singleModel

  useEffect(() => {
    let cancelled = false
    setEstimating(true)
    const payload: JobPlanInput = {
      plan,
      startNo: plan === 'custom' ? startNo : undefined,
      endNo: plan === 'custom' ? endNo : undefined,
      modelL1: effectiveL1,
      modelDeep: effectiveDeep,
      includeReports: plan === 'full' ? true : includeReports,
    }
    bdApi
      .estimateJob(book.id, payload)
      .then(res => {
        if (!cancelled) setEstimate(res)
      })
      .catch(() => {})
      .finally(() => {
        if (!cancelled) setEstimating(false)
      })
    return () => {
      cancelled = true
    }
  }, [book.id, plan, startNo, endNo, effectiveL1, effectiveDeep, includeReports])

  const cards: { key: JobPlanInput['plan']; badge?: string; title: string; subtitle: string; items: string[] }[] = [
    {
      key: 'standard',
      badge: '推荐',
      title: '标准拆解',
      subtitle: `拆前 ${Math.min(100, book.chapterCount)} 章，兼顾速度与深度`,
      items: ['已拆范围的作品卖点与开局分析', '剧情弧、爽点链路与伏笔追踪', '按分析结果提炼可复用模板'],
    },
    {
      key: 'quick',
      title: '快速速览',
      subtitle: `拆前 ${Math.min(30, book.chapterCount)} 章，几分钟看懂开局`,
      items: ['核心卖点与节奏心电图', '黄金三章逐章拆解', '开局与金手指模板'],
    },
    {
      key: 'full',
      title: '全书深研',
      subtitle: `全部 ${book.chapterCount} 章 + 核心深度报告`,
      items: ['覆盖全书每一章结构卡', '长线伏笔与人物热力', '附带 4 份深度专题报告'],
    },
  ]

  if (book.dissectedChapterCount > 0 && book.dissectedChapterCount < book.chapterCount) {
    cards.unshift({
      key: 'extend',
      badge: '续拆',
      title: '继续拆后续章节',
      subtitle: '从首个尚未拆解的章节继续，已拆章节自动复用',
      items: ['不重复消耗已有章节积分', '自动更新全书节奏与剧情弧', '补全后续伏笔与人物关系'],
    })
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <div style={{ display: 'grid', gridTemplateColumns: `repeat(${Math.min(cards.length, 3)}, minmax(0, 1fr))`, gap: 14 }}>
        {cards.map(c => {
          const active = plan === c.key
          return (
            <div
              key={c.key}
              onClick={() => setPlan(c.key)}
              style={{
                padding: '18px',
                borderRadius: 12,
                border: active ? '1.5px solid var(--zp-zhu)' : '1px solid #E2E8F0',
                background: active ? '#F5F7FF' : '#FFFFFF',
                cursor: 'pointer',
                transition: 'all 150ms ease',
              }}
            >
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 4 }}>
                <strong style={{ fontSize: 15, color: 'var(--zp-ink)' }}>{c.title}</strong>
                {c.badge && <span className="zp-tag zp-tag-zhu">{c.badge}</span>}
              </div>
              <div style={{ fontSize: 12, color: 'var(--zp-ink-3)', marginBottom: 10 }}>{c.subtitle}</div>
              <ul style={{ margin: 0, paddingLeft: 16, fontSize: 12.5, color: 'var(--zp-ink-2)', lineHeight: 1.85 }}>
                {c.items.map(it => (
                  <li key={it}>{it}</li>
                ))}
              </ul>
            </div>
          )
        })}
      </div>

      {/* 统一模型选择栏 */}
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 12, padding: '12px 16px', borderRadius: 10, background: '#F8FAFC', border: '1px solid #EEF2F6' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
          <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--zp-ink)' }}>AI 模型</span>
          <ModelSelect
            models={models}
            value={singleModel}
            onChange={v => {
              setSingleModel(v)
              setModelL1(v)
              setModelDeep(v)
              onModelPreferenceChange(v)
            }}
          />
          <button type="button" className="zp-btn zp-btn-sm zp-btn-ghost" onClick={() => setShowAdvanced(s => !s)}>
            {showAdvanced ? <ChevronUpIcon style={{ width: 14, height: 14 }} /> : <ChevronDownIcon style={{ width: 14, height: 14 }} />}
            自定义范围 / 高级
          </button>
        </div>

        <div style={{ fontSize: 12.5, color: 'var(--zp-ink-2)', fontVariantNumeric: 'tabular-nums' }}>
          {estimating ? (
            '正在计算预估费用…'
          ) : estimate ? (
            <span>
              模型：{estimate.resolvedModelL1} · 第 {estimate.startNo}–{estimate.endNo} 章 · 约 {estimate.estimatedMinutes} 分钟 · 预估{' '}
              <strong style={{ color: estimate.enoughBalance ? 'var(--zp-zhu)' : '#EF4444' }}>
                {estimate.estimatedCredits} 点
              </strong>
              {!estimate.enoughBalance && '（低于整批估算，余额用完时会暂停）'}
            </span>
          ) : null}
        </div>
      </div>

      {showAdvanced && (
        <div className="zp-card" style={{ padding: '14px 18px', display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap', fontSize: 13 }}>
            <span style={{ color: 'var(--zp-ink-2)' }}>自定义章节范围：</span>
            <InputNumber min={1} max={book.chapterCount} value={startNo} onChange={v => { setPlan('custom'); setStartNo(Number(v) || 1) }} size="small" />
            <span>至</span>
            <InputNumber min={startNo} max={book.chapterCount} value={endNo} onChange={v => { setPlan('custom'); setEndNo(Number(v) || book.chapterCount) }} size="small" />
            <span style={{ color: 'var(--zp-ink-3)', fontSize: 12 }}>共 {book.chapterCount} 章</span>
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 16, flexWrap: 'wrap', fontSize: 12.5 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <span style={{ color: 'var(--zp-ink-2)' }}>批量抽卡模型</span>
              <ModelSelect size="small" models={models} value={modelL1} onChange={setModelL1} autoLabel="系统默认模型" />
            </div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <span style={{ color: 'var(--zp-ink-2)' }}>深度分析模型</span>
              <ModelSelect size="small" models={models} value={modelDeep} onChange={setModelDeep} autoLabel="系统默认模型" />
            </div>
            <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, color: 'var(--zp-ink-2)' }}>
              <Switch size="small" checked={plan === 'full' ? true : includeReports} disabled={plan === 'full'} onChange={setIncludeReports} />
              同时生成 4 份核心专题报告
            </label>
          </div>
        </div>
      )}

      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', paddingTop: 4 }}>
        <span style={{ fontSize: 12.5, color: 'var(--zp-ink-3)' }}>
          后台异步运行，关闭或切换页面也不会中断。
        </span>
        <div style={{ display: 'flex', gap: 10 }}>
          {onCancel && (
            <button type="button" className="zp-btn" onClick={onCancel}>
              {cancelText}
            </button>
          )}
          <button
            type="button"
            className="zp-btn zp-btn-primary zp-btn-lg"
            disabled={starting}
            onClick={() =>
              void onStart({
                plan,
                startNo: plan === 'custom' ? startNo : undefined,
                endNo: plan === 'custom' ? endNo : undefined,
                modelL1: effectiveL1,
                modelDeep: effectiveDeep,
                includeReports: plan === 'full' ? true : includeReports,
              })
            }
          >
            {starting ? '正在启动…' : '立即开始拆解'}
          </button>
        </div>
      </div>
    </div>
  )
}

// ================================================================
// 现代简洁空态
// ================================================================
export const EmptyEditorial: React.FC<{
  title: string
  description: string
  action?: React.ReactNode
}> = ({ title, description, action }) => (
  <div
    style={{
      padding: '60px 24px',
      textAlign: 'center',
      border: '1.5px dashed #E2E8F0',
      borderRadius: 16,
      background: '#FFFFFF',
      display: 'flex',
      flexDirection: 'column',
      alignItems: 'center',
      gap: 10,
    }}
  >
    <div
      style={{
        width: 52,
        height: 52,
        borderRadius: 14,
        background: '#EEF2FF',
        color: '#4F46E5',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        marginBottom: 4,
      }}
    >
      <BookOpenIcon style={{ width: 24, height: 24 }} />
    </div>
    <h3 style={{ margin: 0, fontSize: 18, fontWeight: 700, color: 'var(--zp-ink)' }}>
      {title}
    </h3>
    <p style={{ margin: 0, maxWidth: 460, fontSize: 13.5, color: 'var(--zp-ink-2)', lineHeight: 1.7 }}>
      {description}
    </p>
    {action && <div style={{ marginTop: 12 }}>{action}</div>}
  </div>
)

export const CloseIconBtn: React.FC<{ onClick: () => void }> = ({ onClick }) => (
  <button type="button" className="zp-btn zp-btn-sm zp-btn-ghost" onClick={onClick} aria-label="关闭">
    <XMarkIcon style={{ width: 15, height: 15 }} />
  </button>
)
