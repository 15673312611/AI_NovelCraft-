import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { Drawer, Input, InputNumber, Modal, Select, message } from 'antd'
import ReactMarkdown from 'react-markdown'
// @ts-ignore
import remarkGfm from 'remark-gfm'
import {
  ArrowDownTrayIcon,
  ArrowsPointingInIcon,
  ArrowsPointingOutIcon,
  BookmarkIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  MagnifyingGlassIcon,
  PencilSquareIcon,
  SparklesIcon,
  TagIcon,
  TrashIcon,
} from '@heroicons/react/24/outline'
import { bdApi, streamBDSSE } from '../api'
import { ModelSelect } from '../components/shared'
import { useDissectionModels } from '../hooks/useModels'
import type { ChapterCardPayload, ChapterDetail, ChapterListItem, MarginaliaItem, UserNoteItem } from '../types'
import { useWorkspace } from './WorkspaceLayout'

const FUNC_OPTIONS = [
  '入局', '设定落地', '规则展示', '低估主角', '压抑积累', '小试能力', '反派出招',
  '主角破局', '关系变化', '伏笔提醒', '伏笔回收', '小高潮', '大高潮', '余波处理',
  '新地图开启', '新危机钩子', '日常过渡',
]

const USER_MARK_KINDS = ['爽点', '伏笔', '钩子', '技法', '意图', '节奏', '金句', '毒点'] as const

export const ReaderPage: React.FC = () => {
  const { book, dataVersion, openExportModal } = useWorkspace()
  const { chapterNo: rawNo } = useParams<{ chapterNo?: string }>()
  const navigate = useNavigate()
  const { models, preferredModel, setPreferredModel } = useDissectionModels()

  const [chapters, setChapters] = useState<ChapterListItem[]>([])
  const [search, setSearch] = useState('')
  const [activeNo, setActiveNo] = useState<number>(() => Number(rawNo || 1))
  const [detail, setDetail] = useState<ChapterDetail | null>(null)
  const [loadingDetail, setLoadingDetail] = useState(false)
  const [inspectorTab, setInspectorTab] = useState<'card' | 'analysis' | 'notes'>('card')
  const [focusMode, setFocusMode] = useState(false)

  // 批注筛选（全部 / 我的标记 / AI 批注）
  const [margFilter, setMargFilter] = useState<'all' | 'user' | 'ai'>('all')
  const [highlightParas, setHighlightParas] = useState<Set<number>>(new Set())
  const [activeMargId, setActiveMargId] = useState<string | null>(null)
  const [margTops, setMargTops] = useState<Record<string, number>>({})
  const proseRef = useRef<HTMLDivElement | null>(null)
  const paraRefs = useRef<Record<number, HTMLParagraphElement | null>>({})

  // L4 AI 精批状态
  const [annotating, setAnnotating] = useState(false)

  // 结构卡手动修正
  const [editingCard, setEditingCard] = useState(false)
  const [cardDraft, setCardDraft] = useState<ChapterCardPayload | null>(null)

  // 划词浮条
  const [selectionBar, setSelectionBar] = useState<{ text: string; paraIndex: number; x: number; y: number } | null>(null)

  // 手动划词标记拆书 Modal
  const [markModalOpen, setMarkModalOpen] = useState(false)
  const [editingMarkId, setEditingMarkId] = useState<string | null>(null)
  const [markParaIndex, setMarkParaIndex] = useState(1)
  const [markSelectedText, setMarkSelectedText] = useState('')
  const [markKind, setMarkKind] = useState<string>('爽点')
  const [markTitle, setMarkTitle] = useState('')
  const [markNote, setMarkNote] = useState('')
  const [savingMark, setSavingMark] = useState(false)

  // 划词问书抽屉
  const [askDrawerOpen, setAskDrawerOpen] = useState(false)
  const [askQuestion, setAskQuestion] = useState('')
  const [askAnswer, setAskAnswer] = useState('')
  const [asking, setAsking] = useState(false)
  const [askContext, setAskContext] = useState<{ text: string; paraIndex: number } | null>(null)

  // 右栏手动个人笔记
  const [newUserNote, setNewUserNote] = useState('')

  useEffect(() => {
    if (rawNo) {
      const n = Number(rawNo)
      if (n > 0) setActiveNo(n)
    }
  }, [rawNo])

  useEffect(() => {
    if (!book) return
    bdApi.listChapters(book.id).then(list => {
      setChapters(list)
      if (!rawNo && list.length > 0 && !activeNo) {
        setActiveNo(list[0].chapterNo)
      }
    }).catch(() => {})
  }, [book?.id, dataVersion])

  const loadChapter = useCallback(async (no: number) => {
    if (!book || no <= 0) return
    setLoadingDetail(true)
    setEditingCard(false)
    setHighlightParas(new Set())
    setActiveMargId(null)
    setSelectionBar(null)
    try {
      const res = await bdApi.getChapterDetail(book.id, no)
      setDetail(res)
      setCardDraft(res.card)
    } catch (e: any) {
      message.error(e?.message || '章节加载失败')
    } finally {
      setLoadingDetail(false)
    }
  }, [book?.id])

  useEffect(() => {
    if (book && activeNo > 0) {
      void loadChapter(activeNo)
    }
  }, [book?.id, activeNo, loadChapter])

  const goChapter = useCallback(
    (no: number) => {
      if (!book || no < 1 || no > book.chapterCount) return
      setActiveNo(no)
      navigate(`/book-dissection/${book.id}/read/${no}`, { replace: true })
    },
    [book, navigate],
  )

  const visibleMarginalia = useMemo(() => {
    const list = detail?.marginalia || []
    return list.filter(m => {
      if (margFilter === 'user') return m.source === 'user'
      if (margFilter === 'ai') return m.source !== 'user'
      return true
    })
  }, [detail?.marginalia, margFilter])

  const userMarkCount = useMemo(
    () => (detail?.marginalia || []).filter(m => m.source === 'user').length,
    [detail?.marginalia],
  )
  const aiMarkCount = useMemo(
    () => (detail?.marginalia || []).filter(m => m.source !== 'user').length,
    [detail?.marginalia],
  )

  // 计算页边批注纵向防碰撞坐标
  const recomputeMarginaliaTops = useCallback(() => {
    const proseEl = proseRef.current
    if (!proseEl || visibleMarginalia.length === 0) {
      setMargTops({})
      return
    }
    const sorted = [...visibleMarginalia].sort((a, b) => a.paraIndex - b.paraIndex)
    const next: Record<string, number> = {}
    let lastBottom = 0
    for (const m of sorted) {
      const pEl = paraRefs.current[m.paraIndex]
      const idealTop = pEl ? pEl.offsetTop : lastBottom
      const top = Math.max(idealTop, lastBottom + 10)
      next[m.id] = top
      lastBottom = top + (m.selectedText ? 116 : 96)
    }
    setMargTops(next)
  }, [visibleMarginalia, detail?.paragraphs])

  useLayoutEffect(() => {
    recomputeMarginaliaTops()
    const el = proseRef.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(() => recomputeMarginaliaTops())
    ro.observe(el)
    return () => ro.disconnect()
  }, [recomputeMarginaliaTops, focusMode])

  // 键盘快捷键：←/→ 翻章，J/K 跳批注，F 专注模式
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement)?.tagName
      if (tag === 'INPUT' || tag === 'TEXTAREA' || (e.target as HTMLElement)?.isContentEditable) return
      if (e.key === 'ArrowLeft') {
        goChapter(activeNo - 1)
      } else if (e.key === 'ArrowRight') {
        goChapter(activeNo + 1)
      } else if (e.key.toLowerCase() === 'f') {
        setFocusMode(v => !v)
      } else if ((e.key.toLowerCase() === 'j' || e.key.toLowerCase() === 'k') && visibleMarginalia.length) {
        const sorted = [...visibleMarginalia].sort((a, b) => a.paraIndex - b.paraIndex)
        const idx = sorted.findIndex(m => m.id === activeMargId)
        const nextIdx = e.key.toLowerCase() === 'j'
          ? (idx + 1) % sorted.length
          : (idx <= 0 ? sorted.length - 1 : idx - 1)
        const target = sorted[nextIdx]
        if (target) {
          setActiveMargId(target.id)
          setHighlightParas(new Set([target.paraIndex]))
          paraRefs.current[target.paraIndex]?.scrollIntoView({ behavior: 'smooth', block: 'center' })
        }
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [activeNo, goChapter, visibleMarginalia, activeMargId])

  // 鼠标划词检测
  const handleProseMouseUp = () => {
    const sel = window.getSelection()
    const text = sel?.toString().trim() || ''
    if (text.length < 2 || !sel || sel.rangeCount === 0) {
      setSelectionBar(null)
      return
    }
    const range = sel.getRangeAt(0)
    const rect = range.getBoundingClientRect()
    let node: Node | null = range.startContainer
    let paraIndex = 1
    while (node && node !== proseRef.current) {
      if (node instanceof HTMLElement && node.dataset.para) {
        paraIndex = Number(node.dataset.para) || 1
        break
      }
      node = node.parentNode
    }
    setSelectionBar({ text: text.slice(0, 800), paraIndex, x: rect.left + rect.width / 2, y: Math.max(70, rect.top - 48) })
  }

  // 打开「手动标记拆解」弹窗
  const openCreateMarkModal = (sel: { text: string; paraIndex: number }) => {
    setEditingMarkId(null)
    setMarkParaIndex(sel.paraIndex)
    setMarkSelectedText(sel.text)
    setMarkKind('爽点')
    setMarkTitle('')
    setMarkNote('')
    setSelectionBar(null)
    setMarkModalOpen(true)
  }

  const openEditMarkModal = (m: MarginaliaItem) => {
    setEditingMarkId(m.id)
    setMarkParaIndex(m.paraIndex)
    setMarkSelectedText(m.selectedText || '')
    setMarkKind(m.kind || '爽点')
    setMarkTitle(m.title || '')
    setMarkNote(m.note || '')
    setMarkModalOpen(true)
  }

  const handleSaveManualMark = async () => {
    if (!book || !detail) return
    if (!markNote.trim()) {
      message.warning('请写下你的拆解笔记或批注内容')
      return
    }
    setSavingMark(true)
    try {
      const existing = detail.marginalia || []
      const title = markTitle.trim() || markKind
      let nextList: MarginaliaItem[]
      if (editingMarkId) {
        nextList = existing.map(item =>
          item.id === editingMarkId
            ? { ...item, kind: markKind, title, note: markNote.trim(), selectedText: markSelectedText }
            : item,
        )
      } else {
        const newItem: MarginaliaItem = {
          id: `user-${Date.now()}`,
          paraIndex: markParaIndex,
          kind: markKind,
          title,
          note: markNote.trim(),
          selectedText: markSelectedText,
          source: 'user',
          createdAt: new Date().toISOString(),
        }
        nextList = [...existing, newItem]
      }
      await bdApi.saveChapterNotes(book.id, detail.chapterNo, nextList, undefined)
      setDetail({ ...detail, marginalia: nextList })
      setMarkModalOpen(false)
      setHighlightParas(new Set([markParaIndex]))
      message.success(editingMarkId ? '已更新你的拆解标记' : '已添加到页边拆书标记')
    } catch (e: any) {
      message.error(e?.message || '保存失败')
    } finally {
      setSavingMark(false)
    }
  }

  const handleDeleteManualMark = async (markId: string) => {
    if (!book || !detail) return
    const nextList = (detail.marginalia || []).filter(m => m.id !== markId)
    await bdApi.saveChapterNotes(book.id, detail.chapterNo, nextList, undefined)
    setDetail({ ...detail, marginalia: nextList })
    message.success('已删除该条标记')
  }

  // 执行 L4 AI 精拆本章
  const handleAnnotateChapter = async () => {
    if (!book || !detail) return
    setAnnotating(true)
    try {
      await streamBDSSE(`/book-dissection/books/${book.id}/chapters/${detail.chapterNo}/annotate-stream`, {
        method: 'POST',
        body: { modelId: preferredModel },
        onEvent: (evt, payload) => {
          if (evt === 'done') {
            setDetail(prev =>
              prev
                ? {
                    ...prev,
                    annotated: true,
                    analysis: payload.analysis || [],
                    marginalia: payload.marginalia || [],
                    annotModel: payload.modelId,
                  }
                : prev,
            )
            setInspectorTab('analysis')
            message.success('章节精拆完成，已生成段落批注（你的手动标记已保留）')
          } else if (evt === 'error') {
            message.error(payload?.message || '精批失败')
          }
        },
      })
      bdApi.listChapters(book.id).then(setChapters).catch(() => {})
    } catch (e: any) {
      message.error(e?.message || '精批失败')
    } finally {
      setAnnotating(false)
    }
  }

  // 划词问 AI
  const triggerAskPassage = async (question: string, ctxOverride?: { text: string; paraIndex: number }) => {
    if (!book || !detail) return
    const ctx = ctxOverride || askContext
    if (!ctx) return
    setAskContext(ctx)
    setAskQuestion(question)
    setAskAnswer('')
    setAskDrawerOpen(true)
    setSelectionBar(null)
    setAsking(true)
    let acc = ''
    try {
      await streamBDSSE(`/book-dissection/books/${book.id}/chapters/${detail.chapterNo}/ask-stream`, {
        method: 'POST',
        body: {
          selectedText: ctx.text,
          paraStart: ctx.paraIndex,
          paraEnd: ctx.paraIndex,
          question,
          modelId: preferredModel,
        },
        onEvent: (evt, payload) => {
          if (evt === 'chunk' && payload?.content) {
            acc += payload.content
            setAskAnswer(acc)
          } else if (evt === 'error') {
            message.error(payload?.message || '提问失败')
          }
        },
      })
    } catch (e: any) {
      message.error(e?.message || '提问失败')
    } finally {
      setAsking(false)
    }
  }

  const handleSaveAskAsUserMark = async () => {
    if (!book || !detail || !askContext || !askAnswer.trim()) return
    const newItem: MarginaliaItem = {
      id: `user-${Date.now()}`,
      paraIndex: askContext.paraIndex,
      kind: '技法',
      title: askQuestion.slice(0, 12) || '写法解析',
      note: askAnswer.trim().slice(0, 220),
      selectedText: askContext.text,
      source: 'user',
      createdAt: new Date().toISOString(),
    }
    const nextList = [...(detail.marginalia || []), newItem]
    await bdApi.saveChapterNotes(book.id, detail.chapterNo, nextList, undefined)
    setDetail({ ...detail, marginalia: nextList })
    message.success('已存为页边拆书标记')
  }

  const handleSaveAskAsNote = async () => {
    if (!book || !detail || !askContext || !askAnswer.trim()) return
    const nextNote: UserNoteItem = {
      id: `note-${Date.now()}`,
      paraIndex: askContext.paraIndex,
      selectedText: askContext.text.slice(0, 120),
      question: askQuestion,
      content: askAnswer.trim(),
      createdAt: new Date().toISOString(),
    }
    const nextNotes = [nextNote, ...(detail.userNotes || [])]
    await bdApi.saveChapterNotes(book.id, detail.chapterNo, undefined, nextNotes)
    setDetail({ ...detail, userNotes: nextNotes })
    message.success('已收藏到本章笔记')
  }

  const handleSaveAskAsCraftTemplate = async () => {
    if (!book || !detail || !askContext || !askAnswer.trim()) return
    try {
      await bdApi.extractTemplate(book.id, {
        type: 'scene_craft',
        name: `第${detail.chapterNo}章·场景技法模板`,
        stageTags: ['通用'],
        sourceData: {
          chapterNo: detail.chapterNo,
          question: askQuestion,
          excerpt: askContext.text.slice(0, 200),
          analysis: askAnswer.trim(),
        },
        modelId: preferredModel,
      })
      message.success('已提炼为去原作化场景技法模板')
    } catch (e: any) {
      message.error(e?.message || '提炼失败')
    }
  }

  const handleSaveCardDraft = async () => {
    if (!book || !detail || !cardDraft) return
    try {
      const saved = await bdApi.updateChapterCard(book.id, detail.chapterNo, cardDraft)
      setDetail({ ...detail, card: saved, cardEdited: true, cardStatus: 'DONE' })
      setEditingCard(false)
      message.success('已保存结构卡修正，节奏曲线已同步更新')
    } catch (e: any) {
      message.error(e?.message || '保存失败')
    }
  }

  const handleAddManualNote = async () => {
    if (!book || !detail || !newUserNote.trim()) return
    const nextNote: UserNoteItem = {
      id: `note-${Date.now()}`,
      paraIndex: 1,
      content: newUserNote.trim(),
      createdAt: new Date().toISOString(),
    }
    const nextNotes = [nextNote, ...(detail.userNotes || [])]
    await bdApi.saveChapterNotes(book.id, detail.chapterNo, undefined, nextNotes)
    setDetail({ ...detail, userNotes: nextNotes })
    setNewUserNote('')
    message.success('已记入本章笔记')
  }

  const groupedChapters = useMemo(() => {
    const q = search.trim().toLowerCase()
    const filtered = chapters.filter(
      c => !q || String(c.chapterNo).includes(q) || c.title.toLowerCase().includes(q) || (c.arcName || '').toLowerCase().includes(q),
    )
    const groups: { name: string; items: ChapterListItem[] }[] = []
    for (const ch of filtered) {
      const gName = ch.arcName || '正文目录'
      const last = groups[groups.length - 1]
      if (!last || last.name !== gName) {
        groups.push({ name: gName, items: [ch] })
      } else {
        last.items.push(ch)
      }
    }
    return groups
  }, [chapters, search])

  const beatParaSet = useMemo(() => {
    const s = new Set<number>()
    ;(detail?.card?.beats || []).forEach(b => {
      if (b.paraRange?.length >= 2) {
        for (let p = b.paraRange[0]; p <= b.paraRange[1]; p++) s.add(p)
      }
    })
    return s
  }, [detail?.card?.beats])

  if (!book) return null
  const hasVisibleMarginalia = visibleMarginalia.length > 0

  return (
    <div className="zp-reader">
      {/* 左栏：按剧情弧分组目录 */}
      {!focusMode && (
        <aside className="zp-reader-nav">
          <div style={{ padding: '12px 10px 8px', borderBottom: '1px solid #F1F5F9' }}>
            <Input
              size="small"
              allowClear
              prefix={<MagnifyingGlassIcon style={{ width: 13, height: 13, color: 'var(--zp-ink-3)' }} />}
              placeholder="搜章名 / 章号…"
              value={search}
              onChange={e => setSearch(e.target.value)}
            />
          </div>
          <div className="zp-reader-nav-list">
            {groupedChapters.map(g => (
              <div key={g.name} style={{ marginBottom: 10 }}>
                <div style={{ fontSize: 11, fontWeight: 600, color: 'var(--zp-ink-3)', padding: '4px 8px' }}>{g.name}</div>
                {g.items.map(ch => (
                  <button
                    key={ch.id}
                    type="button"
                    className={`zp-reader-ch-item ${ch.chapterNo === activeNo ? 'active' : ''}`}
                    onClick={() => goChapter(ch.chapterNo)}
                  >
                    <span
                      style={{
                        width: 6,
                        height: 6,
                        borderRadius: '50%',
                        flexShrink: 0,
                        background: ch.annotated ? 'var(--zp-zhu)' : ch.cardStatus === 'DONE' ? '#10B981' : '#CBD5E1',
                      }}
                      title={ch.annotated ? '已生成段落批注' : ch.cardStatus === 'DONE' ? '已提取结构卡' : '未拆'}
                    />
                    <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                      {ch.chapterNo}. {ch.title}
                    </span>
                  </button>
                ))}
              </div>
            ))}
          </div>
          <div style={{ padding: '8px 12px', borderTop: '1px solid #F1F5F9', fontSize: 11, color: 'var(--zp-ink-3)', display: 'flex', gap: 10 }}>
            <span>● 已精拆批注</span>
            <span>● 已提取结构</span>
            <span>○ 未拆</span>
          </div>
        </aside>
      )}

      {/* 中栏：纯净白纸正文 + 我的标记 & AI 批注页边栏 */}
      <section className="zp-reader-stage">
        {loadingDetail ? (
          <div style={{ textAlign: 'center', padding: 60, color: 'var(--zp-ink-3)' }}>正在加载章节…</div>
        ) : detail ? (
          <div className={`zp-reader-sheet ${hasVisibleMarginalia ? 'has-marginalia' : ''}`}>
            <header className="zp-reader-header">
              <div>
                <h1 className="zp-reader-h1">第 {detail.chapterNo} 章 · {detail.title}</h1>
                <div style={{ fontSize: 12.5, color: 'var(--zp-ink-3)' }}>
                  {detail.wordCount.toLocaleString()} 字
                  {detail.card?.function?.primary ? ` · ${detail.card.function.primary}` : ''}
                  {' · 鼠标划选任意文字即可「自己标记拆解」或「问 AI」'}
                </div>
              </div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                {(userMarkCount > 0 || aiMarkCount > 0) && (
                  <div className="zp-segmented">
                    <button type="button" className={margFilter === 'all' ? 'active' : ''} onClick={() => setMargFilter('all')}>
                      全部 ({userMarkCount + aiMarkCount})
                    </button>
                    <button type="button" className={margFilter === 'user' ? 'active' : ''} onClick={() => setMargFilter('user')}>
                      我的 ({userMarkCount})
                    </button>
                    <button type="button" className={margFilter === 'ai' ? 'active' : ''} onClick={() => setMargFilter('ai')}>
                      AI ({aiMarkCount})
                    </button>
                  </div>
                )}
                <button
                  type="button"
                  className="zp-btn zp-btn-sm"
                  onClick={() => openExportModal(detail.chapterNo)}
                  title="导出本章的拆书标记与笔记为 Word / Markdown"
                >
                  <ArrowDownTrayIcon style={{ width: 14, height: 14 }} />
                  导出本章
                </button>
                <button
                  type="button"
                  className="zp-btn zp-btn-sm"
                  onClick={() => setFocusMode(v => !v)}
                  title="快捷键 F 切换专注阅读"
                >
                  {focusMode ? <ArrowsPointingInIcon style={{ width: 14, height: 14 }} /> : <ArrowsPointingOutIcon style={{ width: 14, height: 14 }} />}
                  {focusMode ? '退出专注' : '专注'}
                </button>
              </div>
            </header>

            <div ref={proseRef} className="zp-reader-prose" onMouseUp={handleProseMouseUp}>
              {detail.hasRawText ? (
                detail.paragraphs.map((p, idx) => {
                  const pNo = idx + 1
                  const hl = highlightParas.has(pNo)
                  return (
                    <p
                      key={pNo}
                      ref={el => { paraRefs.current[pNo] = el }}
                      data-para={pNo}
                      className={`zp-para ${beatParaSet.has(pNo) ? 'has-beat' : ''} ${hl ? 'is-highlighted' : ''}`}
                    >
                      {p}
                    </p>
                  )
                })
              ) : (
                <div style={{ padding: '24px 0', color: 'var(--zp-ink-2)', fontSize: 14 }}>
                  本章原文已清理，当前处于结构卡与批注浏览模式。
                </div>
              )}

              <div style={{ display: 'flex', justifyContent: 'space-between', paddingTop: 28, marginTop: 28, borderTop: '1px solid #F1F5F9' }}>
                <button type="button" className="zp-btn" disabled={activeNo <= 1} onClick={() => goChapter(activeNo - 1)}>
                  <ChevronLeftIcon style={{ width: 15, height: 15 }} /> 上一章
                </button>
                <button type="button" className="zp-btn" disabled={activeNo >= book.chapterCount} onClick={() => goChapter(activeNo + 1)}>
                  下一章 <ChevronRightIcon style={{ width: 15, height: 15 }} />
                </button>
              </div>
            </div>

            {/* 页边批注栏（绿色=我的手动标记，靛蓝=AI 批注） */}
            {hasVisibleMarginalia && (
              <div className="zp-marginalia-col">
                {visibleMarginalia.map((m: MarginaliaItem) => {
                  const isUser = m.source === 'user'
                  return (
                    <div
                      key={m.id}
                      className={`zp-marginalia-card ${isUser ? 'is-user' : ''} ${activeMargId === m.id ? 'active' : ''}`}
                      style={{ top: margTops[m.id] ?? 0 }}
                      onClick={() => {
                        setActiveMargId(m.id)
                        setHighlightParas(new Set([m.paraIndex]))
                        paraRefs.current[m.paraIndex]?.scrollIntoView({ behavior: 'smooth', block: 'center' })
                      }}
                    >
                      <div className="zp-marginalia-head" style={{ justifyContent: 'space-between' }}>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 5, minWidth: 0 }}>
                          <span style={{ fontSize: 10.5, padding: '1px 5px', borderRadius: 4, background: isUser ? '#D1FAE5' : '#E0E7FF', color: isUser ? '#047857' : '#4338CA' }}>
                            {isUser ? '我的' : 'AI'}
                          </span>
                          <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                            [{m.kind}] {m.title}
                          </span>
                        </div>
                        {isUser && (
                          <div style={{ display: 'flex', gap: 2, flexShrink: 0 }} onClick={e => e.stopPropagation()}>
                            <button
                              type="button"
                              title="编辑标记"
                              onClick={() => openEditMarkModal(m)}
                              style={{ border: 'none', background: 'transparent', cursor: 'pointer', color: '#047857', padding: 2 }}
                            >
                              <PencilSquareIcon style={{ width: 12, height: 12 }} />
                            </button>
                            <button
                              type="button"
                              title="删除标记"
                              onClick={() => void handleDeleteManualMark(m.id)}
                              style={{ border: 'none', background: 'transparent', cursor: 'pointer', color: '#94A3B8', padding: 2 }}
                            >
                              <TrashIcon style={{ width: 12, height: 12 }} />
                            </button>
                          </div>
                        )}
                      </div>
                      {m.selectedText && (
                        <div style={{ fontSize: 11, color: '#64748B', marginBottom: 3, whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                          “{m.selectedText}”
                        </div>
                      )}
                      <div className="zp-marginalia-note">{m.note}</div>
                    </div>
                  )
                })}
              </div>
            )}
          </div>
        ) : null}

        {/* 划词浮条：支持「自己标记拆解」+「问 AI」 */}
        {selectionBar && (
          <div
            style={{
              position: 'fixed',
              left: Math.max(220, Math.min(window.innerWidth - 240, selectionBar.x)),
              top: selectionBar.y,
              transform: 'translateX(-50%)',
              zIndex: 70,
              background: '#FFFFFF',
              border: '1px solid #E2E8F0',
              borderRadius: 10,
              boxShadow: 'var(--zp-shadow-float)',
              padding: '5px 7px',
              display: 'flex',
              alignItems: 'center',
              gap: 5,
            }}
          >
            <button
              type="button"
              className="zp-btn zp-btn-sm zp-btn-primary"
              onClick={() => openCreateMarkModal(selectionBar)}
            >
              <TagIcon style={{ width: 13, height: 13 }} /> 标记拆解
            </button>
            <button
              type="button"
              className="zp-btn zp-btn-sm"
              onClick={() => void triggerAskPassage('这段作者为什么这样写？用了什么写法技巧？', selectionBar)}
            >
              <SparklesIcon style={{ width: 13, height: 13 }} /> 问 AI 写法
            </button>
            <button
              type="button"
              className="zp-btn zp-btn-sm zp-btn-ghost"
              onClick={() => {
                setAskContext(selectionBar)
                setAskQuestion('')
                setAskAnswer('')
                setAskDrawerOpen(true)
                setSelectionBar(null)
              }}
            >
              自由问 AI
            </button>
          </div>
        )}
      </section>

      {/* 右栏：本章结构卡 / 6 组精拆 / 笔记 */}
      {!focusMode && (
        <aside className="zp-reader-inspector">
          <div style={{ padding: '10px 12px', borderBottom: '1px solid #F1F5F9', display: 'flex', justifyContent: 'center' }}>
            <div className="zp-segmented" style={{ width: '100%', display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)' }}>
              <button type="button" className={inspectorTab === 'card' ? 'active' : ''} onClick={() => setInspectorTab('card')}>本章卡片</button>
              <button type="button" className={inspectorTab === 'analysis' ? 'active' : ''} onClick={() => setInspectorTab('analysis')}>6 组精拆</button>
              <button type="button" className={inspectorTab === 'notes' ? 'active' : ''} onClick={() => setInspectorTab('notes')}>
                笔记{detail?.userNotes?.length ? ` (${detail.userNotes.length})` : ''}
              </button>
            </div>
          </div>

          <div className="zp-inspector-body">
            {inspectorTab === 'card' && (
              detail?.card ? (
                editingCard && cardDraft ? (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                    <div>
                      <div style={{ fontSize: 12, color: 'var(--zp-ink-3)', marginBottom: 4 }}>章节主功能</div>
                      <Select
                        size="small"
                        value={cardDraft.function?.primary}
                        onChange={v => setCardDraft({ ...cardDraft, function: { ...cardDraft.function, primary: v } })}
                        options={FUNC_OPTIONS.map(f => ({ value: f, label: f }))}
                        style={{ width: '100%' }}
                      />
                    </div>
                    <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 8 }}>
                      <div>
                        <div style={{ fontSize: 12, color: 'var(--zp-ink-3)', marginBottom: 4 }}>紧张度 (0~10)</div>
                        <InputNumber size="small" min={0} max={10} value={cardDraft.tension} onChange={v => setCardDraft({ ...cardDraft, tension: Number(v) || 0 })} style={{ width: '100%' }} />
                      </div>
                      <div>
                        <div style={{ fontSize: 12, color: 'var(--zp-ink-3)', marginBottom: 4 }}>情绪 (-5~+5)</div>
                        <InputNumber size="small" min={-5} max={5} value={cardDraft.mood} onChange={v => setCardDraft({ ...cardDraft, mood: Number(v) || 0 })} style={{ width: '100%' }} />
                      </div>
                    </div>
                    <div>
                      <div style={{ fontSize: 12, color: 'var(--zp-ink-3)', marginBottom: 4 }}>章节摘要</div>
                      <Input.TextArea rows={3} value={cardDraft.summary} onChange={e => setCardDraft({ ...cardDraft, summary: e.target.value })} />
                    </div>
                    <div>
                      <div style={{ fontSize: 12, color: 'var(--zp-ink-3)', marginBottom: 4 }}>作者意图</div>
                      <Input.TextArea rows={2} value={cardDraft.authorIntent} onChange={e => setCardDraft({ ...cardDraft, authorIntent: e.target.value })} />
                    </div>
                    <div style={{ display: 'flex', gap: 8, justifyContent: 'flex-end' }}>
                      <button type="button" className="zp-btn zp-btn-sm" onClick={() => setEditingCard(false)}>取消</button>
                      <button type="button" className="zp-btn zp-btn-sm zp-btn-primary" onClick={() => void handleSaveCardDraft()}>保存修正</button>
                    </div>
                  </div>
                ) : (
                  <>
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                      <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                        <span className="zp-tag zp-tag-zhu">{detail.card.function?.primary || '常规'}</span>
                        <span className="zp-tag">张力 {detail.card.tension}/10</span>
                        <span className="zp-tag">情绪 {detail.card.mood >= 0 ? `+${detail.card.mood}` : detail.card.mood}</span>
                      </div>
                      <button type="button" className="zp-btn zp-btn-sm zp-btn-ghost" onClick={() => { setCardDraft(detail.card); setEditingCard(true) }} title="手动修正结构卡">
                        <PencilSquareIcon style={{ width: 14, height: 14 }} />
                      </button>
                    </div>

                    <div style={{ fontSize: 13, color: 'var(--zp-ink)', lineHeight: 1.65 }}>{detail.card.summary}</div>

                    {detail.card.authorIntent && (
                      <div style={{ padding: '8px 10px', borderRadius: 8, background: '#F8FAFC', border: '1px solid #EEF2F6', fontSize: 12.5 }}>
                        <strong style={{ color: 'var(--zp-zhu)' }}>作者意图：</strong>
                        {detail.card.authorIntent}
                      </div>
                    )}

                    {detail.card.beats?.length > 0 && (
                      <div>
                        <div style={{ fontSize: 12, fontWeight: 600, color: 'var(--zp-ink-3)', marginBottom: 6 }}>情节节拍（点击定位段落）</div>
                        <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                          {detail.card.beats.map((b, i) => (
                            <button
                              key={i}
                              type="button"
                              onClick={() => {
                                const s = new Set<number>()
                                if (b.paraRange?.length >= 2) {
                                  for (let p = b.paraRange[0]; p <= b.paraRange[1]; p++) s.add(p)
                                  paraRefs.current[b.paraRange[0]]?.scrollIntoView({ behavior: 'smooth', block: 'center' })
                                }
                                setHighlightParas(s)
                              }}
                              style={{
                                textAlign: 'left',
                                padding: '7px 10px',
                                borderRadius: 7,
                                border: '1px solid #E2E8F0',
                                background: '#FFFFFF',
                                fontSize: 12.5,
                                cursor: 'pointer',
                              }}
                            >
                              <strong style={{ color: b.type === '爽点' ? '#D97706' : b.type === '钩子' ? '#4F46E5' : 'var(--zp-ink)' }}>
                                [{b.type}]
                              </strong>{' '}
                              {b.text}
                            </button>
                          ))}
                        </div>
                      </div>
                    )}

                    {detail.card.payoff && (
                      <div style={{ padding: '8px 10px', borderRadius: 8, border: '1px solid #FDE68A', background: '#FFFBEB', fontSize: 12.5 }}>
                        <strong style={{ color: '#B45309' }}>爽点 · {detail.card.payoff.type}</strong>（强度 {detail.card.payoff.intensity}/5 · {detail.card.payoff.witness}）
                        <div style={{ color: 'var(--zp-ink-2)', marginTop: 2 }}>{detail.card.payoff.summary}</div>
                      </div>
                    )}

                    {detail.card.hook && (
                      <div style={{ padding: '8px 10px', borderRadius: 8, border: '1px solid #E2E8F0', fontSize: 12.5 }}>
                        <strong>章末钩子 · {detail.card.hook.type}</strong>
                        <div style={{ color: 'var(--zp-ink-2)', marginTop: 2 }}>{detail.card.hook.text}</div>
                      </div>
                    )}

                    {detail.card.foreshadows?.length > 0 && (
                      <div>
                        <div style={{ fontSize: 12, fontWeight: 600, color: 'var(--zp-ink-3)', marginBottom: 6 }}>本章伏笔操作</div>
                        {detail.card.foreshadows.map((f, i) => (
                          <div key={i} style={{ fontSize: 12.5, marginBottom: 4 }}>
                            <span className="zp-tag" style={{ marginRight: 6 }}>
                              {f.op === 'plant' ? '+ 埋设' : f.op === 'payoff' ? '✓ 回收' : '◦ 提醒'}
                            </span>
                            <strong>{f.key}</strong>：{f.text}
                          </div>
                        ))}
                      </div>
                    )}
                  </>
                )
              ) : (
                <div style={{ fontSize: 13, color: 'var(--zp-ink-3)', padding: '20px 0', textAlign: 'center', lineHeight: 1.7 }}>
                  本章尚未提取结构卡。你可以直接划选正文做自己的拆书标记，或点击下方让 AI 精拆本章。
                </div>
              )
            )}

            {inspectorTab === 'analysis' && (
              detail?.analysis?.length ? (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
                  {detail.analysis.map(g => (
                    <div key={g.key} style={{ borderBottom: '1px solid #F1F5F9', paddingBottom: 12 }}>
                      <div style={{ fontSize: 13, fontWeight: 600, color: 'var(--zp-ink)', marginBottom: 6 }}>{g.title}</div>
                      <ul style={{ margin: 0, paddingLeft: 16, fontSize: 12.5, color: 'var(--zp-ink-2)', lineHeight: 1.7 }}>
                        {(g.points || []).map((pt, i) => <li key={i}>{pt}</li>)}
                      </ul>
                    </div>
                  ))}
                </div>
              ) : (
                <div style={{ fontSize: 13, color: 'var(--zp-ink-3)', padding: '24px 8px', textAlign: 'center', lineHeight: 1.7 }}>
                  点击下方「AI 精拆本章」，系统会在正文旁逐段生成批注，并整理 6 组章级深拆要点。
                </div>
              )
            )}

            {inspectorTab === 'notes' && (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                  <Input.TextArea
                    rows={3}
                    value={newUserNote}
                    onChange={e => setNewUserNote(e.target.value)}
                    placeholder="写下整章心得、可借鉴的桥段或灵感…"
                  />
                  <button type="button" className="zp-btn zp-btn-sm" style={{ alignSelf: 'flex-end' }} onClick={() => void handleAddManualNote()}>
                    <BookmarkIcon style={{ width: 13, height: 13 }} /> 保存笔记
                  </button>
                </div>
                {(detail?.userNotes || []).map(n => (
                  <div key={n.id} style={{ padding: '10px 12px', borderRadius: 8, background: '#F8FAFC', border: '1px solid #EEF2F6', fontSize: 12.5 }}>
                    {n.question && <div style={{ fontWeight: 600, color: 'var(--zp-zhu)', marginBottom: 4 }}>问：{n.question}</div>}
                    <div style={{ color: 'var(--zp-ink)', whiteSpace: 'pre-wrap', lineHeight: 1.65 }}>{n.content}</div>
                  </div>
                ))}
              </div>
            )}
          </div>

          <div style={{ padding: '12px 14px', borderTop: '1px solid #F1F5F9', background: '#F8FAFC', display: 'flex', flexDirection: 'column', gap: 8 }}>
            <ModelSelect size="small" models={models} value={preferredModel} onChange={setPreferredModel} style={{ width: '100%' }} />
            <button
              type="button"
              className="zp-btn zp-btn-primary"
              style={{ width: '100%' }}
              disabled={annotating || !detail?.hasRawText}
              onClick={() => void handleAnnotateChapter()}
            >
              <SparklesIcon style={{ width: 15, height: 15 }} />
              {annotating ? '正在生成段落批注…' : detail?.annotated ? '重新 AI 精拆本章' : 'AI 精拆本章（生成段落批注）'}
            </button>
          </div>
        </aside>
      )}

      {/* 手动划词标记拆书 Modal */}
      <Modal
        open={markModalOpen}
        onCancel={() => setMarkModalOpen(false)}
        footer={null}
        width={520}
        destroyOnClose
        title={<span style={{ fontSize: 15.5, fontWeight: 700 }}>{editingMarkId ? '编辑我的拆书标记' : '手动标记拆解（我的笔记）'}</span>}
      >
        <div className="zp-root" style={{ display: 'flex', flexDirection: 'column', gap: 14, paddingTop: 6 }}>
          {markSelectedText && (
            <blockquote style={{ margin: 0, padding: '10px 14px', borderLeft: '3px solid #10B981', borderRadius: '0 8px 8px 0', background: '#F0FDF4', fontSize: 13.5, color: '#334155', maxHeight: 120, overflowY: 'auto' }}>
              “{markSelectedText}”
            </blockquote>
          )}

          <div>
            <div style={{ fontSize: 12.5, fontWeight: 600, marginBottom: 6 }}>选择标记类型</div>
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
              {USER_MARK_KINDS.map(k => (
                <button
                  key={k}
                  type="button"
                  className={`zp-btn zp-btn-sm ${markKind === k ? 'zp-btn-primary' : ''}`}
                  onClick={() => setMarkKind(k)}
                >
                  {k}
                </button>
              ))}
            </div>
          </div>

          <div>
            <div style={{ fontSize: 12.5, fontWeight: 600, marginBottom: 6 }}>简短标题（选填）</div>
            <Input
              value={markTitle}
              onChange={e => setMarkTitle(e.target.value)}
              placeholder={`例如：先抑后扬制造落差（不填默认使用「${markKind}」）`}
            />
          </div>

          <div>
            <div style={{ fontSize: 12.5, fontWeight: 600, marginBottom: 6 }}>我的拆解批注</div>
            <Input.TextArea
              rows={4}
              value={markNote}
              onChange={e => setMarkNote(e.target.value)}
              placeholder="写下你的分析：作者这里为什么这样写？情绪怎么调动的？我自己写书时怎么借用？"
              autoFocus
            />
          </div>

          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, paddingTop: 4 }}>
            <button type="button" className="zp-btn" onClick={() => setMarkModalOpen(false)}>取消</button>
            <button type="button" className="zp-btn zp-btn-primary" disabled={savingMark} onClick={() => void handleSaveManualMark()}>
              {savingMark ? '保存中…' : '保存标记到页边'}
            </button>
          </div>
        </div>
      </Modal>

      {/* 划词问 AI 抽屉 */}
      <Drawer
        open={askDrawerOpen}
        onClose={() => setAskDrawerOpen(false)}
        width={520}
        title="划词问 AI · 写法解析"
      >
        <div className="zp-root" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          {askContext && (
            <blockquote style={{ margin: 0, padding: '10px 14px', borderLeft: '3px solid var(--zp-zhu)', borderRadius: '0 8px 8px 0', background: '#F8FAFC', fontSize: 14, color: 'var(--zp-ink-2)' }}>
              {askContext.text}
            </blockquote>
          )}
          <div style={{ display: 'flex', gap: 8 }}>
            <Input
              value={askQuestion}
              onChange={e => setAskQuestion(e.target.value)}
              placeholder="输入你想问的问题，例如：这段对话怎么制造压迫感的？"
              onPressEnter={() => void triggerAskPassage(askQuestion)}
            />
            <button type="button" className="zp-btn zp-btn-primary" disabled={asking} onClick={() => void triggerAskPassage(askQuestion)}>
              {asking ? '解答中…' : '提问'}
            </button>
          </div>
          {askAnswer && (
            <div className="zp-card zp-prose-md" style={{ fontSize: 14.5 }}>
              <ReactMarkdown remarkPlugins={[remarkGfm]}>{askAnswer}</ReactMarkdown>
            </div>
          )}
          {askAnswer && !asking && (
            <div style={{ display: 'flex', gap: 8, justifyContent: 'flex-end', flexWrap: 'wrap' }}>
              <button type="button" className="zp-btn zp-btn-sm" onClick={() => void handleSaveAskAsUserMark()}>存为页边标记</button>
              <button type="button" className="zp-btn zp-btn-sm" onClick={() => void handleSaveAskAsNote()}>收藏为本章笔记</button>
              <button type="button" className="zp-btn zp-btn-sm zp-btn-primary" onClick={() => void handleSaveAskAsCraftTemplate()}>
                提炼为场景技法模板
              </button>
            </div>
          )}
        </div>
      </Drawer>
    </div>
  )
}
