import React, { useEffect, useRef, useState } from 'react'
import { Input, Modal, Select, message } from 'antd'
import {
  ArrowUpTrayIcon,
  DocumentTextIcon,
  ExclamationTriangleIcon,
  ScissorsIcon,
  TrashIcon,
} from '@heroicons/react/24/outline'
import { bdApi } from '../api'
import { PlanPicker, formatCompactWords } from '../components/shared'
import { useDissectionModels } from '../hooks/useModels'
import type { BookSummary, DissectionImportPreview, DissectionPreviewChapter, JobPlanInput } from '../types'

const GENRE_PRESETS = ['玄幻', '修仙', '都市', '末世', '悬疑', '科幻', '历史', '古言', '现言', '无限流', '系统脑洞', '轻小说']

interface ImportModalProps {
  open: boolean
  initialFiles?: File[]
  onClose: () => void
  onImported: (book: BookSummary, startedJob: boolean) => void
}

export const ImportModal: React.FC<ImportModalProps> = ({ open, initialFiles, onClose, onImported }) => {
  const { models, preferredModel, setPreferredModel } = useDissectionModels()
  const [step, setStep] = useState<1 | 2 | 3>(1)
  const [inputMode, setInputMode] = useState<'file' | 'paste'>('file')
  const [pastedText, setPastedText] = useState('')
  const [parsing, setParsing] = useState(false)
  const [preview, setPreview] = useState<DissectionImportPreview | null>(null)
  const [chapters, setChapters] = useState<DissectionPreviewChapter[]>([])
  const [title, setTitle] = useState('')
  const [author, setAuthor] = useState('')
  const [genreTags, setGenreTags] = useState<string[]>([])
  const [showSplitEditor, setShowSplitEditor] = useState(false)
  const [activeIdx, setActiveIdx] = useState(0)
  const [savingBook, setSavingBook] = useState(false)
  const [createdBook, setCreatedBook] = useState<BookSummary | null>(null)
  const [startingJob, setStartingJob] = useState(false)

  const fileInputRef = useRef<HTMLInputElement | null>(null)
  const textAreaRef = useRef<HTMLTextAreaElement | null>(null)

  const resetAll = () => {
    setStep(1)
    setInputMode('file')
    setPastedText('')
    setPreview(null)
    setChapters([])
    setTitle('')
    setAuthor('')
    setGenreTags([])
    setShowSplitEditor(false)
    setActiveIdx(0)
    setCreatedBook(null)
    setParsing(false)
    setSavingBook(false)
    setStartingJob(false)
  }

  useEffect(() => {
    if (!open) {
      resetAll()
      return
    }
    if (initialFiles && initialFiles.length > 0) {
      void handleParseFiles(initialFiles)
    }
  }, [open, initialFiles])

  const applyPreview = (res: DissectionImportPreview) => {
    setPreview(res)
    setChapters(res.chapters)
    setTitle(res.detectedTitle || '未命名参考作品')
    setShowSplitEditor(res.anomalyCount > 0 || res.autoSplit)
    setActiveIdx(0)
    setStep(2)
  }

  const handleParseFiles = async (files: File[]) => {
    if (files.length === 0) return
    setParsing(true)
    try {
      const res = await bdApi.previewImportFiles(files)
      applyPreview(res)
    } catch (e: any) {
      message.error(e?.message || '文件解析失败')
    } finally {
      setParsing(false)
      if (fileInputRef.current) fileInputRef.current.value = ''
    }
  }

  const handleParsePaste = async () => {
    if (!pastedText.trim()) {
      message.warning('请先粘贴小说正文')
      return
    }
    setParsing(true)
    try {
      const res = await bdApi.previewImportText(pastedText)
      applyPreview(res)
    } catch (e: any) {
      message.error(e?.message || '文本分章失败')
    } finally {
      setParsing(false)
    }
  }

  const renumber = (list: DissectionPreviewChapter[]) =>
    list.map((c, i) => ({ ...c, chapterNo: i + 1 }))

  const removeChapter = (idx: number) => {
    const next = renumber(chapters.filter((_, i) => i !== idx))
    setChapters(next)
    setActiveIdx(Math.max(0, Math.min(idx, next.length - 1)))
  }

  const mergeWithPrev = (idx: number) => {
    if (idx <= 0 || idx >= chapters.length) return
    const prev = chapters[idx - 1]
    const cur = chapters[idx]
    const mergedContent = `${prev.content}\n\n${cur.content}`.trim()
    const next = [...chapters]
    next[idx - 1] = {
      ...prev,
      content: mergedContent,
      wordCount: prev.wordCount + cur.wordCount,
      anomaly: mergedContent.length > 12000 ? 'oversized' : '',
    }
    next.splice(idx, 1)
    setChapters(renumber(next))
    setActiveIdx(idx - 1)
    message.success('已合并到上一章')
  }

  const splitAtCursor = () => {
    const ta = textAreaRef.current
    const cur = chapters[activeIdx]
    if (!ta || !cur) return
    const pos = ta.selectionStart
    if (!pos || pos <= 20 || pos >= cur.content.length - 20) {
      message.warning('请先在右侧正文中点击要切开的位置')
      return
    }
    const part1 = cur.content.slice(0, pos).trim()
    const part2 = cur.content.slice(pos).trim()
    const next = [...chapters]
    next.splice(
      activeIdx,
      1,
      { ...cur, content: part1, wordCount: part1.length, anomaly: '' },
      { chapterNo: cur.chapterNo + 1, title: `${cur.title}（下）`, content: part2, wordCount: part2.length, anomaly: '' },
    )
    setChapters(renumber(next))
    message.success('已切分为两章')
  }

  const removeAllAnnouncements = () => {
    const next = renumber(chapters.filter(c => c.anomaly !== 'announcement' && c.anomaly !== 'too_short'))
    if (next.length === 0) {
      message.warning('过滤后没有剩余章节')
      return
    }
    const removed = chapters.length - next.length
    setChapters(next)
    setActiveIdx(0)
    message.success(`已清理 ${removed} 篇疑似公告/杂项章节`)
  }

  const handleConfirmBook = async () => {
    if (!title.trim()) {
      message.warning('请填写作品名称')
      return
    }
    if (chapters.length === 0) {
      message.warning('至少保留 1 个章节')
      return
    }
    setSavingBook(true)
    try {
      const book = await bdApi.createBook({
        title: title.trim(),
        author: author.trim(),
        genreTags,
        chapters: chapters.map((c, idx) => ({
          chapterNo: idx + 1,
          title: c.title,
          content: c.content,
        })),
      })
      setCreatedBook(book)
      setStep(3)
    } catch (e: any) {
      message.error(e?.message || '导入失败')
    } finally {
      setSavingBook(false)
    }
  }

  const handleStartDissection = async (planInput: JobPlanInput) => {
    if (!createdBook) return
    setStartingJob(true)
    try {
      await bdApi.createJob(createdBook.id, planInput)
      message.success('已启动后台拆解任务')
      onImported(createdBook, true)
      onClose()
    } catch (e: any) {
      message.error(e?.message || '启动拆解失败')
    } finally {
      setStartingJob(false)
    }
  }

  const totalWords = chapters.reduce((s, c) => s + (c.wordCount || 0), 0)
  const anomalyChapters = chapters.filter(c => !!c.anomaly)
  const activeChapter = chapters[activeIdx]

  return (
    <Modal
      open={open}
      onCancel={onClose}
      footer={null}
      width={step === 2 && showSplitEditor ? 920 : 720}
      destroyOnClose
      title={
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', paddingRight: 28 }}>
          <span style={{ fontFamily: 'var(--zp-font-serif)', fontSize: 17, fontWeight: 600 }}>导入参考小说</span>
          <div style={{ display: 'flex', gap: 14, fontSize: 12, color: 'var(--zp-ink-3)' }}>
            <span style={{ color: step === 1 ? 'var(--zp-zhu)' : undefined, fontWeight: step === 1 ? 600 : 400 }}>① 导入文本</span>
            <span style={{ color: step === 2 ? 'var(--zp-zhu)' : undefined, fontWeight: step === 2 ? 600 : 400 }}>② 确认分章</span>
            <span style={{ color: step === 3 ? 'var(--zp-zhu)' : undefined, fontWeight: step === 3 ? 600 : 400 }}>③ 选择拆法</span>
          </div>
        </div>
      }
    >
      <div className="zp-root" style={{ paddingTop: 8 }}>
        {step === 1 && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
            <div className="zp-segmented" style={{ alignSelf: 'flex-start' }}>
              <button type="button" className={inputMode === 'file' ? 'active' : ''} onClick={() => setInputMode('file')}>
                上传文件（TXT / MD / DOCX）
              </button>
              <button type="button" className={inputMode === 'paste' ? 'active' : ''} onClick={() => setInputMode('paste')}>
                直接粘贴正文
              </button>
            </div>

            {inputMode === 'file' ? (
              <div
                onClick={() => fileInputRef.current?.click()}
                onDragOver={e => e.preventDefault()}
                onDrop={e => {
                  e.preventDefault()
                  const files = Array.from(e.dataTransfer.files || [])
                  if (files.length > 0) void handleParseFiles(files)
                }}
                style={{
                  border: '1.5px dashed var(--zp-line-strong)',
                  borderRadius: 10,
                  padding: '44px 24px',
                  textAlign: 'center',
                  cursor: 'pointer',
                  background: 'var(--zp-paper)',
                }}
              >
                <ArrowUpTrayIcon style={{ width: 28, height: 28, color: 'var(--zp-zhu)', marginBottom: 8 }} />
                <div style={{ fontSize: 15, fontWeight: 600, color: 'var(--zp-ink)' }}>
                  {parsing ? '正在智能解码与分章…' : '点击选择或将小说文件拖到此处'}
                </div>
                <div style={{ fontSize: 12.5, color: 'var(--zp-ink-2)', marginTop: 6 }}>
                  支持 TXT / Markdown / DOCX · 自动识别 UTF-8 / GB18030 编码 · 支持多文件合并 · 最大 30MB
                </div>
                <input
                  ref={fileInputRef}
                  type="file"
                  multiple
                  accept=".txt,.md,.docx,text/plain,text/markdown"
                  style={{ display: 'none' }}
                  onChange={e => void handleParseFiles(Array.from(e.target.files || []))}
                />
              </div>
            ) : (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                <Input.TextArea
                  rows={10}
                  value={pastedText}
                  onChange={e => setPastedText(e.target.value)}
                  placeholder="粘贴一章或多章小说正文（带章节标题将自动切分，无标题长文将按约 3000 字自动切分）..."
                />
                <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
                  <button type="button" className="zp-btn zp-btn-primary" disabled={parsing} onClick={() => void handleParsePaste()}>
                    <DocumentTextIcon style={{ width: 15, height: 15 }} />
                    {parsing ? '正在分章…' : '解析分章 →'}
                  </button>
                </div>
              </div>
            )}
          </div>
        )}

        {step === 2 && preview && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
            {/* 书名与题材 */}
            <div style={{ display: 'grid', gridTemplateColumns: '1.3fr 0.8fr 1.2fr', gap: 10 }}>
              <div>
                <div style={{ fontSize: 12, color: 'var(--zp-ink-2)', marginBottom: 4 }}>作品名称</div>
                <Input value={title} onChange={e => setTitle(e.target.value)} placeholder="书名" />
              </div>
              <div>
                <div style={{ fontSize: 12, color: 'var(--zp-ink-2)', marginBottom: 4 }}>作者（选填）</div>
                <Input value={author} onChange={e => setAuthor(e.target.value)} placeholder="作者" />
              </div>
              <div>
                <div style={{ fontSize: 12, color: 'var(--zp-ink-2)', marginBottom: 4 }}>题材标签（选填）</div>
                <Select
                  mode="tags"
                  value={genreTags}
                  onChange={setGenreTags}
                  placeholder="玄幻 / 都市…"
                  options={GENRE_PRESETS.map(g => ({ value: g, label: g }))}
                  style={{ width: '100%' }}
                />
              </div>
            </div>

            {/* 分章结果条 */}
            <div
              style={{
                padding: '10px 14px',
                borderRadius: 8,
                background: anomalyChapters.length > 0 ? 'rgba(184,129,45,0.09)' : 'var(--zp-paper)',
                border: `1px solid ${anomalyChapters.length > 0 ? 'rgba(184,129,45,0.35)' : 'var(--zp-line)'}`,
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                flexWrap: 'wrap',
                gap: 8,
                fontSize: 13,
              }}
            >
              <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                {anomalyChapters.length > 0 && <ExclamationTriangleIcon style={{ width: 16, height: 16, color: 'var(--zp-data-warn)' }} />}
                <span>
                  识别到 <strong>{chapters.length}</strong> 章 · <strong>{formatCompactWords(totalWords)}</strong>
                  {anomalyChapters.length > 0
                    ? `（发现 ${anomalyChapters.length} 处疑似异常，建议检查）`
                    : '（分章清晰，无明显异常）'}
                </span>
              </div>
              <div style={{ display: 'flex', gap: 8 }}>
                {anomalyChapters.some(c => c.anomaly === 'announcement' || c.anomaly === 'too_short') && (
                  <button type="button" className="zp-btn zp-btn-sm" onClick={removeAllAnnouncements}>
                    一键清理公告/杂项
                  </button>
                )}
                <button type="button" className="zp-btn zp-btn-sm" onClick={() => setShowSplitEditor(s => !s)}>
                  {showSplitEditor ? '收起分章检查器' : '检查 / 调整分章'}
                </button>
              </div>
            </div>

            {/* 抽样或完整分章编辑器 */}
            {!showSplitEditor ? (
              <div style={{ border: '1px solid var(--zp-line)', borderRadius: 8, padding: '10px 14px', background: 'var(--zp-surface)' }}>
                <div style={{ fontSize: 12, color: 'var(--zp-ink-3)', marginBottom: 6 }}>章节抽样预览</div>
                {chapters.slice(0, 5).map(c => (
                  <div key={c.chapterNo} style={{ display: 'flex', justifyContent: 'space-between', padding: '4px 0', fontSize: 13, borderBottom: '1px solid var(--zp-sunken)' }}>
                    <span>第{c.chapterNo}章 · {c.title}</span>
                    <span style={{ color: 'var(--zp-ink-3)', fontVariantNumeric: 'tabular-nums' }}>{c.wordCount} 字</span>
                  </div>
                ))}
                {chapters.length > 5 && (
                  <div style={{ fontSize: 12, color: 'var(--zp-ink-3)', paddingTop: 6 }}>
                    …… 共 {chapters.length} 章，末章：第{chapters[chapters.length - 1].chapterNo}章 {chapters[chapters.length - 1].title}
                  </div>
                )}
              </div>
            ) : (
              <div style={{ display: 'grid', gridTemplateColumns: '280px minmax(0, 1fr)', gap: 12, height: 340 }}>
                <div style={{ border: '1px solid var(--zp-line)', borderRadius: 8, overflowY: 'auto', padding: 6 }}>
                  {chapters.map((c, idx) => (
                    <button
                      key={idx}
                      type="button"
                      onClick={() => setActiveIdx(idx)}
                      style={{
                        width: '100%',
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'space-between',
                        gap: 6,
                        padding: '6px 8px',
                        border: 'none',
                        borderRadius: 6,
                        background: idx === activeIdx ? 'var(--zp-zhu-soft)' : 'transparent',
                        color: idx === activeIdx ? 'var(--zp-zhu)' : 'var(--zp-ink)',
                        fontSize: 12.5,
                        textAlign: 'left',
                        cursor: 'pointer',
                      }}
                    >
                      <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                        {c.anomaly ? '⚠ ' : ''}{c.chapterNo}. {c.title}
                      </span>
                      <span style={{ fontSize: 11, color: 'var(--zp-ink-3)', flexShrink: 0 }}>{c.wordCount}</span>
                    </button>
                  ))}
                </div>
                {activeChapter && (
                  <div style={{ border: '1px solid var(--zp-line)', borderRadius: 8, padding: 12, display: 'flex', flexDirection: 'column', gap: 8 }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                      <Input
                        size="small"
                        value={activeChapter.title}
                        onChange={e => {
                          const next = [...chapters]
                          next[activeIdx] = { ...activeChapter, title: e.target.value }
                          setChapters(next)
                        }}
                      />
                      <button type="button" className="zp-btn zp-btn-sm" onClick={splitAtCursor} title="将光标放入下方正文位置后点击切开">
                        <ScissorsIcon style={{ width: 13, height: 13 }} /> 光标处切开
                      </button>
                      <button type="button" className="zp-btn zp-btn-sm" disabled={activeIdx === 0} onClick={() => mergeWithPrev(activeIdx)}>
                        合并上一章
                      </button>
                      <button type="button" className="zp-btn zp-btn-sm zp-btn-danger-ghost" onClick={() => removeChapter(activeIdx)}>
                        <TrashIcon style={{ width: 13, height: 13 }} />
                      </button>
                    </div>
                    {activeChapter.note && (
                      <div style={{ fontSize: 12, color: 'var(--zp-data-warn)' }}>提示：{activeChapter.note}</div>
                    )}
                    <textarea
                      ref={textAreaRef}
                      value={activeChapter.content}
                      onChange={e => {
                        const val = e.target.value
                        const next = [...chapters]
                        next[activeIdx] = { ...activeChapter, content: val, wordCount: val.length }
                        setChapters(next)
                      }}
                      style={{
                        flex: 1,
                        width: '100%',
                        border: '1px solid var(--zp-line)',
                        borderRadius: 6,
                        padding: 10,
                        fontFamily: 'var(--zp-font-serif)',
                        fontSize: 14,
                        lineHeight: 1.75,
                        resize: 'none',
                        outline: 'none',
                      }}
                    />
                  </div>
                )}
              </div>
            )}

            <div style={{ display: 'flex', justifyContent: 'space-between', paddingTop: 4 }}>
              <button type="button" className="zp-btn" onClick={() => setStep(1)}>上一步</button>
              <button type="button" className="zp-btn zp-btn-primary" disabled={savingBook} onClick={() => void handleConfirmBook()}>
                {savingBook ? '正在导入书库…' : '确认导入，选择拆法 →'}
              </button>
            </div>
          </div>
        )}

        {step === 3 && createdBook && (
          <PlanPicker
            book={createdBook}
            models={models}
            defaultModel={preferredModel}
            onModelPreferenceChange={setPreferredModel}
            starting={startingJob}
            onStart={handleStartDissection}
            onCancel={() => {
              onImported(createdBook, false)
              onClose()
            }}
            cancelText="先不拆，进入书页"
          />
        )}
      </div>
    </Modal>
  )
}
