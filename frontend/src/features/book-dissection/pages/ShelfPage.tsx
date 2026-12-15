import React, { useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useSelector } from 'react-redux'
import type { RootState } from '@/store'
import { Dropdown, Input, Modal, message } from 'antd'
import {
  ArrowUpTrayIcon,
  EllipsisHorizontalIcon,
  FolderOpenIcon,
  MagnifyingGlassIcon,
  PlusIcon,
} from '@heroicons/react/24/outline'
import { bdApi } from '../api'
import { BookCard, EmptyEditorial } from '../components/shared'
import type { BookSummary } from '../types'
import { ImportModal } from './ImportModal'

function detectLegacyLocalData() {
  try {
    const sources = JSON.parse(localStorage.getItem('bd_sources_v2') || '[]')
    if (!Array.isArray(sources)) return null
    const chapters = JSON.parse(localStorage.getItem('bd_chapters_v2') || '[]')
    const docs = JSON.parse(localStorage.getItem('bd_documents_v1') || '[]')
    const units = JSON.parse(localStorage.getItem('bd_units_v2') || '[]')
    if (![chapters, docs, units].every(Array.isArray)) return null
    if (sources.length === 0 && units.length === 0) return null
    return { sources, chapters, docs, units }
  } catch {
    return null
  }
}

export const ShelfPage: React.FC = () => {
  const navigate = useNavigate()
  const userId = useSelector((state: RootState) => state.auth.user?.id)
  const [books, setBooks] = useState<BookSummary[]>([])
  const [loading, setLoading] = useState(true)
  const [filter, setFilter] = useState<'all' | 'running' | 'done' | 'idle'>('all')
  const [keyword, setKeyword] = useState('')
  const [importOpen, setImportOpen] = useState(false)
  const [droppedFiles, setDroppedFiles] = useState<File[] | undefined>(undefined)
  const [dragging, setDragging] = useState(false)
  const [legacyData, setLegacyData] = useState<ReturnType<typeof detectLegacyLocalData>>(() => detectLegacyLocalData())
  const [migrating, setMigrating] = useState(false)
  const legacyReceiptKey = userId ? 'bd_legacy_migration_receipt_' + userId : ''
  const legacyReceipt = legacyData ? JSON.stringify([
    legacyData.sources.map((item: any) => item.id),
    legacyData.chapters.map((item: any) => item.id),
    legacyData.docs.map((item: any) => item.id),
    legacyData.units.map((item: any) => item.id),
  ]) : ''
  let showLegacyMigration = Boolean(legacyData)
  try {
    if (legacyReceiptKey && localStorage.getItem(legacyReceiptKey) === legacyReceipt) showLegacyMigration = false
  } catch {
    // The server still makes retries safe when browser storage is unavailable.
  }

  const loadBooks = async () => {
    setLoading(true)
    try {
      const list = await bdApi.listBooks()
      setBooks(list)
    } catch (e: any) {
      message.error(e?.message || '加载书架失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void loadBooks()
  }, [])

  const stats = useMemo(() => {
    let chapters = 0
    let templates = 0
    let running = 0
    let done = 0
    let idle = 0
    for (const b of books) {
      chapters += b.chapterCount
      templates += b.templateCount
      if (b.status === 'RUNNING') running++
      else if (b.status === 'DONE' || b.status === 'PARTIAL') done++
      else idle++
    }
    return { total: books.length, chapters, templates, running, done, idle }
  }, [books])

  const filteredBooks = useMemo(() => {
    const q = keyword.trim().toLowerCase()
    return books.filter(b => {
      if (filter === 'running' && b.status !== 'RUNNING') return false
      if (filter === 'done' && b.status !== 'DONE' && b.status !== 'PARTIAL') return false
      if (filter === 'idle' && b.status !== 'IDLE') return false
      if (!q) return true
      return b.title.toLowerCase().includes(q) || (b.author || '').toLowerCase().includes(q)
    })
  }, [books, filter, keyword])

  const handleDeleteBook = (book: BookSummary) => {
    Modal.confirm({
      title: `删除《${book.title}》？`,
      content: '将删除该书正文、结构卡与报告；已确认入库的模板会保留在「模板库」中。',
      okText: '确认删除',
      okType: 'danger',
      cancelText: '取消',
      onOk: async () => {
        await bdApi.deleteBook(book.id)
        message.success('已删除')
        void loadBooks()
      },
    })
  }

  const handleRenameBook = (book: BookSummary) => {
    let nextTitle = book.title
    Modal.confirm({
      title: '重命名作品',
      content: <Input defaultValue={book.title} onChange={e => { nextTitle = e.target.value }} style={{ marginTop: 8 }} />,
      okText: '保存',
      cancelText: '取消',
      onOk: async () => {
        if (!nextTitle.trim()) return
        await bdApi.patchBook(book.id, { title: nextTitle.trim() })
        message.success('已更新书名')
        void loadBooks()
      },
    })
  }

  const handleMigrateLegacy = async () => {
    if (!legacyData) return
    setMigrating(true)
    try {
      const payload = {
        sources: legacyData.sources.map((s: any) => ({
          id: s.id,
          title: s.title,
          author: s.author || '',
          genre: s.genre || [],
          chapters: (legacyData.chapters || []).filter((c: any) => c.sourceId === s.id),
          documents: (legacyData.docs || []).filter((d: any) => d.sourceId === s.id),
        })),
        units: legacyData.units || [],
      }
      const res = await bdApi.migrateLocal(payload)
      if (legacyReceiptKey) {
        try {
          localStorage.setItem(legacyReceiptKey, legacyReceipt)
        } catch {
          // Keep the original local records available even if the receipt cannot be stored.
        }
      }
      setLegacyData(null)
      message.success(`已迁移 ${res.books} 本作品、${res.reports} 份报告、${res.templates} 个模板到云端。本地记录已保留。`)
      void loadBooks()
    } catch (e: any) {
      message.error(e?.message || '迁移失败')
    } finally {
      setMigrating(false)
    }
  }

  return (
    <div
      className="zp-shelf-page"
      onDragOver={e => {
        e.preventDefault()
        setDragging(true)
      }}
      onDragLeave={e => {
        if (!e.currentTarget.contains(e.relatedTarget as Node)) setDragging(false)
      }}
      onDrop={e => {
        e.preventDefault()
        setDragging(false)
        const files = Array.from(e.dataTransfer.files || []).filter(f => /\.(txt|md|docx)$/i.test(f.name) || f.type.startsWith('text/'))
        if (files.length === 0) {
          message.warning('请拖入 TXT / Markdown / DOCX 格式的小说文件')
          return
        }
        setDroppedFiles(files)
        setImportOpen(true)
      }}
    >
      {dragging && (
        <div
          style={{
            position: 'fixed',
            inset: 0,
            zIndex: 80,
            background: 'rgba(255, 255, 255, 0.92)',
            backdropFilter: 'blur(6px)',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            pointerEvents: 'none',
          }}
        >
          <div className="zp-card" style={{ padding: '36px 52px', textAlign: 'center', borderStyle: 'dashed', borderColor: 'var(--zp-zhu)' }}>
            <ArrowUpTrayIcon style={{ width: 30, height: 30, color: 'var(--zp-zhu)', marginBottom: 10 }} />
            <div style={{ fontSize: 18, fontWeight: 700 }}>松开即可导入并自动分章</div>
            <div style={{ fontSize: 13, color: 'var(--zp-ink-2)', marginTop: 4 }}>支持 TXT / MD / DOCX</div>
          </div>
        </div>
      )}

      <div className="zp-shelf-inner">
        {legacyData && showLegacyMigration && (
          <div
            style={{
              marginBottom: 18,
              padding: '12px 16px',
              borderRadius: 10,
              background: '#EEF2FF',
              border: '1px solid #C7D2FE',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: 12,
            }}
          >
            <span style={{ fontSize: 13, color: '#3730A3' }}>
              可迁移本地旧版作品、报告和模板。原有浏览器记录会保留。
            </span>
            <div style={{ display: 'flex', gap: 8 }}>
              <button type="button" className="zp-btn zp-btn-sm" onClick={() => setLegacyData(null)}>暂不</button>
              <button type="button" className="zp-btn zp-btn-sm zp-btn-primary" disabled={migrating} onClick={() => void handleMigrateLegacy()}>
                {migrating ? '迁移中…' : '一键迁移到云端'}
              </button>
            </div>
          </div>
        )}

        <header className="zp-shelf-head">
          <div>
            <h1 className="zp-shelf-title">拆书工坊</h1>
            <div className="zp-shelf-meta">
              导入优秀小说 → 拆解卖点、节奏与逐段写法 → 提取去原作化模板一键开新书（已存 {stats.total} 本 · {stats.templates} 个模板）
            </div>
          </div>
          <div style={{ display: 'flex', gap: 10 }}>
            <button type="button" className="zp-btn" onClick={() => navigate('/book-dissection/templates')}>
              <FolderOpenIcon style={{ width: 16, height: 16 }} />
              模板库
            </button>
            <button
              type="button"
              className="zp-btn zp-btn-primary"
              onClick={() => {
                setDroppedFiles(undefined)
                setImportOpen(true)
              }}
            >
              <PlusIcon style={{ width: 16, height: 16 }} />
              导入小说
            </button>
          </div>
        </header>

        <div className="zp-shelf-bar">
          <div className="zp-segmented">
            {[
              { k: 'all', l: `全部 (${stats.total})` },
              { k: 'running', l: `拆解中 (${stats.running})` },
              { k: 'done', l: `已拆解 (${stats.done})` },
              { k: 'idle', l: `待拆解 (${stats.idle})` },
            ].map(t => (
              <button key={t.k} type="button" className={filter === t.k ? 'active' : ''} onClick={() => setFilter(t.k as any)}>
                {t.l}
              </button>
            ))}
          </div>

          <Input
            allowClear
            prefix={<MagnifyingGlassIcon style={{ width: 15, height: 15, color: 'var(--zp-ink-3)' }} />}
            placeholder="搜索书名或作者…"
            value={keyword}
            onChange={e => setKeyword(e.target.value)}
            style={{ width: 250 }}
          />
        </div>

        {loading ? (
          <div className="zp-book-grid">
            {[1, 2, 3].map(i => (
              <div key={i} className="zp-book-card" style={{ minHeight: 204, opacity: 0.45 }} />
            ))}
          </div>
        ) : books.length === 0 ? (
          <EmptyEditorial
            title="导入第一本小说，看看爆款是怎么写成的"
            description="把 TXT / MD / DOCX 拖到这里，或直接粘贴正文。系统会自动分章，帮你画出全书节奏曲线、标注段落写法，并提炼出可以直接用于你新书的去原作化骨架。"
            action={
              <button type="button" className="zp-btn zp-btn-primary zp-btn-lg" onClick={() => setImportOpen(true)}>
                <PlusIcon style={{ width: 16, height: 16 }} />
                导入小说开始拆书
              </button>
            }
          />
        ) : (
          <div className="zp-book-grid">
            {filteredBooks.map(book => (
              <BookCard
                key={book.id}
                book={book}
                onOpen={() => navigate(`/book-dissection/${book.id}/overview`)}
                onOpenLinkedNovel={novelId => navigate(`/novels/${novelId}/volumes`)}
                menuNode={
                  <Dropdown
                    trigger={['click']}
                    menu={{
                      items: [
                        { key: 'rename', label: '重命名', onClick: () => handleRenameBook(book) },
                        {
                          key: 'clear',
                          label: '清理原文（仅留结构与模板）',
                          disabled: !book.hasRawText || book.status === 'RUNNING',
                          onClick: () =>
                            Modal.confirm({
                              title: '确认清理原文？',
                              content: book.dissectedChapterCount < book.chapterCount
                                ? '已生成的结构卡、图表与模板会保留。其余 ' + (book.chapterCount - book.dissectedChapterCount) + ' 章清理后无法继续拆解。'
                                : '清理后将释放正文存储，保留全部结构卡、图表与模板。',
                              onOk: async () => {
                                await bdApi.patchBook(book.id, { clearRawText: true })
                                message.success('已清理原文')
                                void loadBooks()
                              },
                            }),
                        },
                        { type: 'divider' },
                        { key: 'del', label: '删除作品', danger: true, onClick: () => handleDeleteBook(book) },
                      ],
                    }}
                  >
                    <button type="button" className="zp-btn zp-btn-sm zp-btn-ghost" style={{ height: 28, padding: '0 6px' }}>
                      <EllipsisHorizontalIcon style={{ width: 17, height: 17 }} />
                    </button>
                  </Dropdown>
                }
              />
            ))}

            <button
              type="button"
              className="zp-drop-card"
              onClick={() => {
                setDroppedFiles(undefined)
                setImportOpen(true)
              }}
            >
              <PlusIcon style={{ width: 24, height: 24 }} />
              <span style={{ fontSize: 14, fontWeight: 600 }}>拖入或导入新书</span>
              <span style={{ fontSize: 12, color: 'var(--zp-ink-3)' }}>支持 TXT / MD / DOCX 或直接粘贴</span>
            </button>
          </div>
        )}
      </div>

      <ImportModal
        open={importOpen}
        initialFiles={droppedFiles}
        onClose={() => setImportOpen(false)}
        onImported={book => {
          navigate(`/book-dissection/${book.id}/overview`)
        }}
      />
    </div>
  )
}
