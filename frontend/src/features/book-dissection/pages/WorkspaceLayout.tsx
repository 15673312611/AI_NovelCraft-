import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react'
import { Outlet, useLocation, useNavigate, useParams } from 'react-router-dom'
import { Modal, message } from 'antd'
import {
  ArrowDownTrayIcon,
  ArrowLeftIcon,
  BookOpenIcon,
  ChartBarSquareIcon,
  RocketLaunchIcon,
  Squares2X2Icon,
} from '@heroicons/react/24/outline'
import { bdApi, streamBDSSE } from '../api'
import { ExportModal } from '../components/ExportModal'
import { PlanPicker, TaskPill, formatCompactWords } from '../components/shared'
import { useDissectionModels } from '../hooks/useModels'
import type { BDJobSnapshot, BookSummary, JobPlanInput } from '../types'

interface WorkspaceContextValue {
  book: BookSummary | null
  activeJob: BDJobSnapshot | null
  dataVersion: number
  reloadBook: () => Promise<void>
  openPlanModal: () => void
  openExportModal: (defaultChapterNo?: number) => void
  jumpToChapter: (chapterNo: number) => void
}

const WorkspaceContext = createContext<WorkspaceContextValue | null>(null)

export function useWorkspace() {
  const ctx = useContext(WorkspaceContext)
  if (!ctx) throw new Error('useWorkspace must be used inside WorkspaceLayout')
  return ctx
}

// 4 个一眼看懂的顶级创作阶段（覆盖全量功能，零删减）
const PRIMARY_TABS = [
  {
    key: 'overview',
    label: '全书概览',
    to: 'overview',
    match: ['overview'],
    icon: Squares2X2Icon,
  },
  {
    key: 'read',
    label: '精读原文',
    to: 'read',
    match: ['read'],
    icon: BookOpenIcon,
  },
  {
    key: 'explore',
    label: '结构与报告',
    to: 'structure',
    match: ['structure', 'cast', 'threads', 'reports'],
    icon: ChartBarSquareIcon,
  },
  {
    key: 'create',
    label: '模板与开书',
    to: 'take',
    match: ['take', 'fork'],
    icon: RocketLaunchIcon,
  },
] as const

export const ExploreSubBar: React.FC<{ active: 'structure' | 'cast' | 'threads' | 'reports'; extra?: React.ReactNode }> = ({
  active,
  extra,
}) => {
  const { book } = useWorkspace()
  const navigate = useNavigate()
  if (!book) return null
  const tabs = [
    { key: 'structure', label: '剧情弧与爽点', desc: '看清全书剧情段落、压抑时长与爽点爆发位置' },
    { key: 'cast', label: '人物与设定', desc: '查看核心角色出场分布、关系变化与世界规则' },
    { key: 'threads', label: '伏笔追踪', desc: '追踪每条伏笔的埋设、提醒、回收与疑似弃坑' },
    { key: 'reports', label: '专题深度报告', desc: '按需生成 10 类独立维度分析，每条结论可跳回原文' },
  ] as const
  const cur = tabs.find(t => t.key === active)
  return (
    <div className="zp-subbar">
      <div style={{ display: 'flex', alignItems: 'center', gap: 14, flexWrap: 'wrap' }}>
        <div className="zp-segmented">
          {tabs.map(t => (
            <button
              key={t.key}
              type="button"
              className={active === t.key ? 'active' : ''}
              onClick={() => navigate(`/book-dissection/${book.id}/${t.key}`)}
            >
              {t.label}
            </button>
          ))}
        </div>
        {cur && <span style={{ fontSize: 12.5, color: 'var(--zp-ink-3)' }}>{cur.desc}</span>}
      </div>
      {extra}
    </div>
  )
}

export const CreateSubBar: React.FC<{ active: 'take' | 'fork'; extra?: React.ReactNode }> = ({ active, extra }) => {
  const { book } = useWorkspace()
  const navigate = useNavigate()
  if (!book) return null
  const tabs = [
    { key: 'take', label: '去原作化模板', desc: '去掉原书人名地名，提炼出能直接套用的结构骨架' },
    { key: 'fork', label: '一键改写开书', desc: '用拆出的骨架跨界换皮，生成新书脑洞与书名直接开书' },
  ] as const
  const cur = tabs.find(t => t.key === active)
  return (
    <div className="zp-subbar">
      <div style={{ display: 'flex', alignItems: 'center', gap: 14, flexWrap: 'wrap' }}>
        <div className="zp-segmented">
          {tabs.map(t => (
            <button
              key={t.key}
              type="button"
              className={active === t.key ? 'active' : ''}
              onClick={() => navigate(`/book-dissection/${book.id}/${t.key}`)}
            >
              {t.label}
            </button>
          ))}
        </div>
        {cur && <span style={{ fontSize: 12.5, color: 'var(--zp-ink-3)' }}>{cur.desc}</span>}
      </div>
      {extra}
    </div>
  )
}

export const WorkspaceLayout: React.FC = () => {
  const { bookId: rawBookId } = useParams<{ bookId: string }>()
  const bookId = Number(rawBookId || 0)
  const navigate = useNavigate()
  const location = useLocation()
  const { models, preferredModel, setPreferredModel } = useDissectionModels()

  const [book, setBook] = useState<BookSummary | null>(null)
  const [activeJob, setActiveJob] = useState<BDJobSnapshot | null>(null)
  const [dataVersion, setDataVersion] = useState(0)
  const [planOpen, setPlanOpen] = useState(false)
  const [exportOpen, setExportOpen] = useState(false)
  const [exportDefaultChapter, setExportDefaultChapter] = useState<number | undefined>(undefined)
  const [startingJob, setStartingJob] = useState(false)
  const sseAbortRef = useRef<AbortController | null>(null)

  const reloadBook = useCallback(async () => {
    if (!bookId) return
    try {
      const b = await bdApi.getBook(bookId)
      setBook(b)
      if (b.activeJobId) {
        const snap = await bdApi.getJob(b.activeJobId)
        setActiveJob(snap)
      } else {
        setActiveJob(null)
      }
      setDataVersion(v => v + 1)
    } catch (e: any) {
      message.error(e?.message || '作品加载失败')
    }
  }, [bookId])

  useEffect(() => {
    void reloadBook()
  }, [reloadBook])

  useEffect(() => {
    const jobId = activeJob?.id
    const isLive = activeJob && (activeJob.status === 'RUNNING' || activeJob.status === 'PENDING')
    if (!jobId || !isLive) return

    const ctrl = new AbortController()
    sseAbortRef.current = ctrl

    let terminalEvent = false
    void streamBDSSE(`/book-dissection/jobs/${jobId}/events`, {
      method: 'GET',
      signal: ctrl.signal,
      onEvent: (evt, data) => {
        if (evt === 'snapshot') {
          setActiveJob(data as BDJobSnapshot)
        } else if (evt === 'progress') {
          setActiveJob(prev =>
            prev
              ? {
                  ...prev,
                  currentStage: data.stage || prev.currentStage,
                  totalItems: data.totalItems ?? prev.totalItems,
                  doneItems: data.doneItems ?? prev.doneItems,
                  failedItems: data.failedItems ?? prev.failedItems,
                  creditsUsed: data.creditsUsed ?? prev.creditsUsed,
                }
              : prev,
          )
        } else if (evt === 'card_ready') {
          setDataVersion(v => v + 1)
        } else if (evt === 'job_paused') {
          terminalEvent = true
          if (data?.message) message.warning(data.message)
          void reloadBook()
        } else if (evt === 'job_done') {
          terminalEvent = true
          if (data?.status === 'DONE') message.success('拆书任务已完成')
          else if (data?.status === 'PARTIAL' || data?.status === 'FAILED') message.warning('部分拆解步骤未完成，可在进度面板重试')
          void reloadBook()
        }
      },
    }).catch(() => {})
    const refresh = window.setInterval(() => {
      if (!ctrl.signal.aborted && !terminalEvent) {
        void bdApi.getJob(jobId).then(snapshot => {
          if (!ctrl.signal.aborted) {
            setActiveJob(snapshot)
            setDataVersion(v => v + 1)
            if (snapshot.status !== 'RUNNING' && snapshot.status !== 'PENDING') void reloadBook()
          }
        }).catch(() => {})
      }
    }, 15000)

    return () => {
      window.clearInterval(refresh)
      ctrl.abort()
    }
  }, [activeJob?.id, activeJob?.status, reloadBook])

  const jumpToChapter = useCallback(
    (chapterNo: number) => {
      if (!bookId) return
      navigate(`/book-dissection/${bookId}/read/${chapterNo}`)
    },
    [bookId, navigate],
  )

  const handleStartJob = async (input: JobPlanInput) => {
    if (!book) return
    setStartingJob(true)
    try {
      const snap = await bdApi.createJob(book.id, input)
      setActiveJob(snap)
      setPlanOpen(false)
      message.success('已开始后台拆解，可以随时浏览其他页面')
      void reloadBook()
    } catch (e: any) {
      message.error(e?.message || '启动失败')
    } finally {
      setStartingJob(false)
    }
  }

  const segment = location.pathname.split('/')[3] || 'overview'
  const isReader = segment === 'read'

  return (
    <WorkspaceContext.Provider
      value={{
        book,
        activeJob,
        dataVersion,
        reloadBook,
        openPlanModal: () => setPlanOpen(true),
        openExportModal: (chNo?: number) => {
          setExportDefaultChapter(chNo)
          setExportOpen(true)
        },
        jumpToChapter,
      }}
    >
      <div className="zp-workspace">
        <header className="zp-topbar">
          <div className="zp-topbar-left">
            <button type="button" className="zp-btn zp-btn-sm zp-btn-ghost" onClick={() => navigate('/book-dissection')}>
              <ArrowLeftIcon style={{ width: 15, height: 15 }} />
              返回书架
            </button>
            <span style={{ color: '#E2E8F0' }}>|</span>
            <span className="zp-topbar-book" title={book?.title}>{book?.title || '加载中…'}</span>
            {book && (
              <span className="zp-topbar-meta">
                {book.chapterCount} 章 · {formatCompactWords(book.wordCount)}
              </span>
            )}
          </div>

          <nav className="zp-topbar-nav" aria-label="拆书阶段导航">
            {PRIMARY_TABS.map(tab => {
              const Icon = tab.icon
              const active = (tab.match as readonly string[]).includes(segment)
              return (
                <button
                  key={tab.key}
                  type="button"
                  className={`zp-top-tab ${active ? 'active' : ''}`}
                  onClick={() => navigate(`/book-dissection/${bookId}/${tab.to}`)}
                >
                  <Icon style={{ width: 15, height: 15 }} />
                  <span>{tab.label}</span>
                </button>
              )
            })}
          </nav>

          <div className="zp-topbar-right">
            {book && (
              <>
                <button
                  type="button"
                  className="zp-btn zp-btn-sm"
                  onClick={() => {
                    setExportDefaultChapter(undefined)
                    setExportOpen(true)
                  }}
                >
                  <ArrowDownTrayIcon style={{ width: 14, height: 14 }} />
                  导出
                </button>
                <TaskPill
                  job={activeJob}
                  book={book}
                  onOpenPlanModal={() => setPlanOpen(true)}
                  onJobUpdated={() => void reloadBook()}
                />
              </>
            )}
          </div>
        </header>

        <main className={`zp-ws-main ${isReader ? 'no-pad' : ''}`}>
          <Outlet />
        </main>

        <Modal
          open={planOpen}
          onCancel={() => setPlanOpen(false)}
          footer={null}
          width={740}
          destroyOnClose
          title={<span style={{ fontSize: 16, fontWeight: 700 }}>选择拆解方案 · {book?.title}</span>}
        >
          {book && (
            <div className="zp-root" style={{ paddingTop: 8 }}>
              <PlanPicker
                book={book}
                models={models}
                defaultModel={preferredModel}
                onModelPreferenceChange={setPreferredModel}
                starting={startingJob}
                onStart={handleStartJob}
                onCancel={() => setPlanOpen(false)}
                cancelText="取消"
              />
            </div>
          )}
        </Modal>

        {book && (
          <ExportModal
            open={exportOpen}
            book={book}
            defaultChapterNo={exportDefaultChapter}
            onClose={() => setExportOpen(false)}
          />
        )}
      </div>
    </WorkspaceContext.Provider>
  )
}
