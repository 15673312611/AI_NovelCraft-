import React, { useEffect, useState } from 'react'
import { Input, Modal, message } from 'antd'
import ReactMarkdown from 'react-markdown'
// @ts-ignore
import remarkGfm from 'remark-gfm'
import {
  ArrowDownTrayIcon,
  ClipboardDocumentIcon,
  PencilSquareIcon,
  SparklesIcon,
  TrashIcon,
} from '@heroicons/react/24/outline'
import { bdApi, streamBDSSE } from '../api'
import { AnchorText, ModelSelect } from '../components/shared'
import { useDissectionModels } from '../hooks/useModels'
import type { ReportDTO, ReportKindDef } from '../types'
import { ExploreSubBar, useWorkspace } from './WorkspaceLayout'

export const ReportsPage: React.FC = () => {
  const { book, dataVersion, jumpToChapter } = useWorkspace()
  const { models, preferredModel, setPreferredModel } = useDissectionModels()

  const [kinds, setKinds] = useState<ReportKindDef[]>([])
  const [reports, setReports] = useState<ReportDTO[]>([])
  const [selectedKind, setSelectedKind] = useState<string>('opening')
  const [generatingKind, setGeneratingKind] = useState<string | null>(null)
  const [streamingContent, setStreamingContent] = useState('')
  const [editing, setEditing] = useState(false)
  const [editDraft, setEditDraft] = useState('')

  const load = async () => {
    if (!book) return
    const res = await bdApi.listReports(book.id)
    setKinds(res.kinds || [])
    setReports(res.reports || [])
  }

  useEffect(() => {
    void load()
  }, [book?.id, dataVersion])

  if (!book) return null

  const currentReport = reports.find(r => r.kind === selectedKind) || null
  const currentKindDef = kinds.find(k => k.kind === selectedKind)
  const legacyReports = reports.filter(r => r.kind === 'legacy')

  const handleGenerate = async (kind: string) => {
    setSelectedKind(kind)
    setGeneratingKind(kind)
    setStreamingContent('')
    setEditing(false)
    let acc = ''
    try {
      await streamBDSSE(`/book-dissection/books/${book.id}/reports/generate-stream`, {
        method: 'POST',
        body: { kind, modelId: preferredModel },
        onEvent: (evt, payload) => {
          if (evt === 'chunk' && payload?.content) {
            acc += payload.content
            setStreamingContent(acc)
          } else if (evt === 'done') {
            void load()
            message.success('专题报告生成完成')
          } else if (evt === 'error') {
            message.error(payload?.message || '生成失败')
          }
        },
      })
    } catch (e: any) {
      message.error(e?.message || '生成失败')
    } finally {
      setGeneratingKind(null)
    }
  }

  const handleSaveEdit = async () => {
    if (!currentReport) return
    await bdApi.patchReport(book.id, currentReport.id, editDraft)
    setEditing(false)
    message.success('已保存人工修订')
    void load()
  }

  const handleDelete = (rep: ReportDTO) => {
    Modal.confirm({
      title: `删除报告「${rep.title}」？`,
      okText: '删除',
      okType: 'danger',
      cancelText: '取消',
      onOk: async () => {
        await bdApi.deleteReport(book.id, rep.id)
        message.success('已删除')
        void load()
      },
    })
  }

  const handleExportMD = (rep: ReportDTO) => {
    const md = `# ${book.title} · ${rep.title}\n\n${rep.summaryPoints?.length ? `## 核心结论\n${rep.summaryPoints.map(p => `- ${p}`).join('\n')}\n\n` : ''}${rep.contentMd}`
    const blob = new Blob([md], { type: 'text/markdown;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `${book.title}-${rep.title}.md`
    a.click()
    URL.revokeObjectURL(url)
  }

  // 把正文里的 [[第N章]] 在段落中渲染为可点击锚点
  const renderMarkdownWithAnchors = (md: string) => (
    <ReactMarkdown
      remarkPlugins={[remarkGfm]}
      components={{
        p: ({ children }) => (
          <p>
            {React.Children.map(children, ch =>
              typeof ch === 'string' ? <AnchorText text={ch} onJumpChapter={jumpToChapter} /> : ch,
            )}
          </p>
        ),
        li: ({ children }) => (
          <li>
            {React.Children.map(children, ch =>
              typeof ch === 'string' ? <AnchorText text={ch} onJumpChapter={jumpToChapter} /> : ch,
            )}
          </li>
        ),
      }}
    >
      {md}
    </ReactMarkdown>
  )

  return (
    <div className="zp-container">
      <ExploreSubBar
        active="reports"
        extra={<ModelSelect size="small" models={models} value={preferredModel} onChange={setPreferredModel} />}
      />
      <div style={{ display: 'grid', gridTemplateColumns: '264px minmax(0, 1fr)', gap: 20, alignItems: 'start' }}>
        {/* 左侧：10 类独立专题目录 */}
        <aside className="zp-card" style={{ padding: '14px 12px', display: 'flex', flexDirection: 'column', gap: 4 }}>
          <div style={{ padding: '0 8px 10px', borderBottom: '1px solid #F1F5F9', marginBottom: 4 }}>
            <div style={{ fontSize: 13, fontWeight: 600 }}>选择分析专题（10 类）</div>
          </div>

          {kinds.map(k => {
            const rep = reports.find(r => r.kind === k.kind)
            const active = selectedKind === k.kind
            return (
              <button
                key={k.kind}
                type="button"
                onClick={() => {
                  setSelectedKind(k.kind)
                  setEditing(false)
                }}
                style={{
                  width: '100%',
                  textAlign: 'left',
                  padding: '9px 10px',
                  borderRadius: 6,
                  border: 'none',
                  background: active ? 'var(--zp-zhu-soft)' : 'transparent',
                  cursor: 'pointer',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 2,
                }}
              >
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 6 }}>
                  <span style={{ fontSize: 13, fontWeight: active ? 600 : 500, color: active ? 'var(--zp-zhu)' : 'var(--zp-ink)' }}>
                    {k.title}
                  </span>
                  <span className={`zp-dot ${generatingKind === k.kind ? 'running' : rep?.status === 'DONE' ? 'ok' : ''}`} />
                </div>
                <span style={{ fontSize: 11.5, color: 'var(--zp-ink-3)', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                  {k.description}
                </span>
              </button>
            )
          })}

          {legacyReports.length > 0 && (
            <>
              <div style={{ height: 1, background: 'var(--zp-line)', margin: '8px 6px' }} />
              <div style={{ fontSize: 11, color: 'var(--zp-ink-3)', padding: '2px 10px' }}>迁移的历史报告</div>
              {legacyReports.map(lr => (
                <button
                  key={lr.id}
                  type="button"
                  onClick={() => setSelectedKind(`legacy-${lr.id}`)}
                  style={{
                    width: '100%',
                    textAlign: 'left',
                    padding: '7px 10px',
                    borderRadius: 6,
                    border: 'none',
                    background: selectedKind === `legacy-${lr.id}` ? 'var(--zp-zhu-soft)' : 'transparent',
                    fontSize: 12.5,
                    cursor: 'pointer',
                  }}
                >
                  {lr.title}
                </button>
              ))}
            </>
          )}
        </aside>

        {/* 右侧：专题阅读区 */}
        <article className="zp-card" style={{ padding: '26px 32px', minHeight: 540 }}>
          {(() => {
            const legacyMatch = selectedKind.startsWith('legacy-')
              ? legacyReports.find(r => `legacy-${r.id}` === selectedKind)
              : null
            const activeRep = legacyMatch || currentReport
            const isStreamingThis = generatingKind === selectedKind

            if (isStreamingThis) {
              return (
                <div>
                  <div style={{ fontSize: 13, color: 'var(--zp-zhu)', marginBottom: 14, fontWeight: 600 }}>
                    正在撰写「{currentKindDef?.title}」专题深度报告…
                  </div>
                  <div className="zp-prose-md">
                    {streamingContent ? renderMarkdownWithAnchors(streamingContent.replace(/^.*?---REPORT---/s, '')) : '正在汇总全书结构卡与关键章节…'}
                  </div>
                </div>
              )
            }

            if (!activeRep) {
              return (
                <div style={{ padding: '56px 24px', textAlign: 'center', display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 12 }}>
                  <h3 style={{ margin: 0, fontFamily: 'var(--zp-font-serif)', fontSize: 20 }}>{currentKindDef?.title}</h3>
                  <p style={{ margin: 0, maxWidth: 460, fontSize: 13.5, color: 'var(--zp-ink-2)' }}>{currentKindDef?.description}</p>
                  <button
                    type="button"
                    className="zp-btn zp-btn-primary zp-btn-lg"
                    style={{ marginTop: 8 }}
                    onClick={() => void handleGenerate(selectedKind)}
                  >
                    <SparklesIcon style={{ width: 16, height: 16 }} />
                    生成本专题报告
                  </button>
                </div>
              )
            }

            return (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 18 }}>
                <header style={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', flexWrap: 'wrap', gap: 12, paddingBottom: 16, borderBottom: '1px solid var(--zp-line)' }}>
                  <div>
                    <h2 style={{ margin: '0 0 4px', fontFamily: 'var(--zp-font-serif)', fontSize: 22 }}>{activeRep.title}</h2>
                    <div style={{ fontSize: 12, color: 'var(--zp-ink-3)' }}>
                      更新于 {new Date(activeRep.updatedAt).toLocaleString('zh-CN')}
                      {activeRep.userEdited ? ' · 已人工修订' : ''}
                    </div>
                  </div>
                  <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                    {!legacyMatch && (
                      <button type="button" className="zp-btn zp-btn-sm" onClick={() => void handleGenerate(activeRep.kind)}>
                        重新生成
                      </button>
                    )}
                    <button
                      type="button"
                      className="zp-btn zp-btn-sm"
                      onClick={() => {
                        setEditDraft(activeRep.contentMd)
                        setEditing(e => !e)
                      }}
                    >
                      <PencilSquareIcon style={{ width: 13, height: 13 }} /> {editing ? '取消编辑' : '修订'}
                    </button>
                    <button
                      type="button"
                      className="zp-btn zp-btn-sm"
                      onClick={() => {
                        void navigator.clipboard.writeText(activeRep.contentMd)
                        message.success('已复制 Markdown')
                      }}
                    >
                      <ClipboardDocumentIcon style={{ width: 13, height: 13 }} /> 复制
                    </button>
                    <button type="button" className="zp-btn zp-btn-sm" onClick={() => handleExportMD(activeRep)}>
                      <ArrowDownTrayIcon style={{ width: 13, height: 13 }} /> 导出
                    </button>
                    <button type="button" className="zp-btn zp-btn-sm zp-btn-danger-ghost" onClick={() => handleDelete(activeRep)}>
                      <TrashIcon style={{ width: 14, height: 14 }} />
                    </button>
                  </div>
                </header>

                {/* 三句话核心结论卡 */}
                {activeRep.summaryPoints?.length > 0 && (
                  <div style={{ padding: '14px 18px', borderLeft: '3px solid var(--zp-zhu)', background: 'var(--zp-paper)', borderRadius: '0 8px 8px 0' }}>
                    <div style={{ fontSize: 12, fontWeight: 600, color: 'var(--zp-zhu)', marginBottom: 6 }}>核心结论</div>
                    <ul style={{ margin: 0, paddingLeft: 18, fontSize: 13.5, color: 'var(--zp-ink)', lineHeight: 1.75 }}>
                      {activeRep.summaryPoints.map((pt, i) => (
                        <li key={i}><AnchorText text={pt} onJumpChapter={jumpToChapter} /></li>
                      ))}
                    </ul>
                  </div>
                )}

                {editing ? (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                    <Input.TextArea rows={18} value={editDraft} onChange={e => setEditDraft(e.target.value)} />
                    <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
                      <button type="button" className="zp-btn" onClick={() => setEditing(false)}>取消</button>
                      <button type="button" className="zp-btn zp-btn-primary" onClick={() => void handleSaveEdit()}>保存修订</button>
                    </div>
                  </div>
                ) : (
                  <div className="zp-prose-md">{renderMarkdownWithAnchors(activeRep.contentMd)}</div>
                )}
              </div>
            )
          })()}
        </article>
      </div>
    </div>
  )
}
