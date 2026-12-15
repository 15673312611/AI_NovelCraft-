import React, { useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Input, Modal, Select, message } from 'antd'
import {
  ArrowLeftIcon,
  CheckIcon,
  ClipboardDocumentIcon,
  ExclamationTriangleIcon,
  LinkIcon,
  MagnifyingGlassIcon,
  SparklesIcon,
  TrashIcon,
} from '@heroicons/react/24/outline'
import { novelService } from '@/services/novelService'
import { bdApi } from '../api'
import { EmptyEditorial, ModelSelect } from '../components/shared'
import { useDissectionModels } from '../hooks/useModels'
import { TEMPLATE_TYPE_META, type TemplateDTO, type TemplateType } from '../types'
import { CreateSubBar, useWorkspace } from './WorkspaceLayout'

function highlightResiduals(text: string, terms: string[]): React.ReactNode {
  if (!terms || terms.length === 0) return text
  const escaped = terms.map(t => t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).filter(Boolean)
  if (escaped.length === 0) return text
  const regex = new RegExp(`(${escaped.join('|')})`, 'g')
  const parts = text.split(regex)
  const set = new Set(terms)
  return parts.map((p, idx) =>
    set.has(p) ? (
      <mark key={idx} className="zp-residual-mark">{p}</mark>
    ) : (
      <React.Fragment key={idx}>{p}</React.Fragment>
    ),
  )
}

function renderKVContent(obj: Record<string, any>, residuals: string[] = []) {
  const entries = Object.entries(obj || {})
  if (entries.length === 0) return <span style={{ color: 'var(--zp-ink-3)' }}>暂无内容</span>
  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 8, fontSize: 13, lineHeight: 1.65 }}>
      {entries.map(([k, v]) => {
        const text = typeof v === 'string' ? v : JSON.stringify(v, null, 2)
        return (
          <div key={k}>
            <strong style={{ color: 'var(--zp-ink)' }}>{k}：</strong>
            <span style={{ color: 'var(--zp-ink-2)', whiteSpace: 'pre-wrap' }}>
              {highlightResiduals(text, residuals)}
            </span>
          </div>
        )
      })}
    </div>
  )
}

// ================================================================
// 作品内「借鉴与模板提取」页（/book-dissection/:bookId/take）
// ================================================================
export const TakePage: React.FC = () => {
  const { book, dataVersion, openPlanModal } = useWorkspace()
  const navigate = useNavigate()
  const { models, preferredModel, setPreferredModel } = useDissectionModels()

  const [templates, setTemplates] = useState<TemplateDTO[]>([])
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [typeFilter, setTypeFilter] = useState<string>('all')
  const [novels, setNovels] = useState<{ id: number; title: string }[]>([])
  const [targetNovelId, setTargetNovelId] = useState<number | undefined>(undefined)
  const [busy, setBusy] = useState(false)
  const [editingJson, setEditingJson] = useState(false)
  const [jsonDraft, setJsonDraft] = useState('')

  const load = async () => {
    if (!book) return
    const list = await bdApi.listTemplates({ bookId: book.id })
    setTemplates(list)
    if (list.length > 0 && (!selectedId || !list.some(t => t.id === selectedId))) {
      setSelectedId(list[0].id)
    }
  }

  useEffect(() => {
    void load()
    novelService.getNovels(1, 50).then((res: any) => {
      const items = res?.records || res?.data?.records || res?.content || res || []
      if (Array.isArray(items)) {
        setNovels(items.map((n: any) => ({ id: Number(n.id), title: n.title })))
      }
    }).catch(() => {})
  }, [book?.id, dataVersion])

  if (!book) return null
  const filtered = templates.filter(t => typeFilter === 'all' || t.type === typeFilter)
  const current = filtered.find(t => t.id === selectedId) || filtered[0] || null

  const handleConfirm = async (tpl: TemplateDTO) => {
    setBusy(true)
    try {
      await bdApi.patchTemplate(tpl.id, { status: 'CONFIRMED' })
      message.success('已确认入库，可在「我的模板库」与写作流程中直接引用')
      void load()
    } finally {
      setBusy(false)
    }
  }

  const handleReDeorig = async (tpl: TemplateDTO) => {
    setBusy(true)
    try {
      await bdApi.reDeorigTemplate(tpl.id, preferredModel)
      message.success('已完成二次 AI 脱壳与专名扫描')
      void load()
    } catch (e: any) {
      message.error(e?.message || '脱壳失败')
    } finally {
      setBusy(false)
    }
  }

  const handleSaveDeorigEdit = async () => {
    if (!current) return
    try {
      const parsed = JSON.parse(jsonDraft)
      await bdApi.patchTemplate(current.id, { deorig: parsed })
      setEditingJson(false)
      message.success('已保存修改并重新扫描专名')
      void load()
    } catch {
      message.error('JSON 格式有误，请检查括号与引号')
    }
  }

  const handleAttachNovel = async () => {
    if (!current || !targetNovelId) {
      message.warning('请先选择目标小说')
      return
    }
    setBusy(true)
    try {
      await bdApi.attachTemplatesToNovel(targetNovelId, [current.id])
      message.success('已挂载到小说参考资料，写作与章纲生成时自动生效')
      void load()
    } catch (e: any) {
      message.error(e?.message || '挂载失败')
    } finally {
      setBusy(false)
    }
  }

  if (templates.length === 0) {
    return (
      <div className="zp-container">
        <CreateSubBar active="take" />
        <EmptyEditorial
          title="还没有从本书提炼出结构模板"
          description="点击「开始拆解」会自动提炼开局、金手指、节奏与爽点链路模板；你也可以在全书概览拖选节奏曲线、或在精读原文划词提问时随时提炼。"
          action={<button type="button" className="zp-btn zp-btn-primary" onClick={openPlanModal}>开始拆解</button>}
        />
      </div>
    )
  }

  return (
    <div className="zp-container">
      <CreateSubBar
        active="take"
        extra={<ModelSelect size="small" models={models} value={preferredModel} onChange={setPreferredModel} />}
      />
      {/* 顶部七类模板筛选项 */}
      <section className="zp-card">
        <div className="zp-section-title">
          <span>已提取的结构模板（{templates.length}）</span>
        </div>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, marginBottom: 14 }}>
          <button type="button" className={`zp-btn zp-btn-sm ${typeFilter === 'all' ? 'zp-btn-primary' : ''}`} onClick={() => setTypeFilter('all')}>
            全部 ({templates.length})
          </button>
          {(Object.keys(TEMPLATE_TYPE_META) as TemplateType[]).map(k => {
            const cnt = templates.filter(t => t.type === k).length
            if (cnt === 0) return null
            return (
              <button
                key={k}
                type="button"
                className={`zp-btn zp-btn-sm ${typeFilter === k ? 'zp-btn-primary' : ''}`}
                onClick={() => setTypeFilter(k)}
              >
                {TEMPLATE_TYPE_META[k].label} ({cnt})
              </button>
            )
          })}
        </div>

        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(220px, 1fr))', gap: 10 }}>
          {filtered.map(t => {
            const active = current?.id === t.id
            return (
              <button
                key={t.id}
                type="button"
                onClick={() => {
                  setSelectedId(t.id)
                  setEditingJson(false)
                }}
                style={{
                  textAlign: 'left',
                  padding: '12px 14px',
                  borderRadius: 8,
                  border: active ? '1.5px solid var(--zp-zhu)' : '1px solid var(--zp-line)',
                  background: active ? 'var(--zp-zhu-soft)' : 'var(--zp-paper)',
                  cursor: 'pointer',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 6,
                }}
              >
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 6 }}>
                  <span className="zp-tag">{TEMPLATE_TYPE_META[t.type]?.label || t.type}</span>
                  <span style={{ fontSize: 11.5, color: t.status === 'CONFIRMED' ? 'var(--zp-data-ok)' : 'var(--zp-ink-3)' }}>
                    {t.status === 'CONFIRMED' ? '✓ 已入库' : '○ 待确认'}
                  </span>
                </div>
                <strong style={{ fontSize: 13.5, color: 'var(--zp-ink)' }}>{t.name}</strong>
                {t.residualTerms.length > 0 && (
                  <span style={{ fontSize: 11.5, color: 'var(--zp-data-warn)' }}>
                    ⚠ 检出 {t.residualTerms.length} 个疑似残留专名
                  </span>
                )}
              </button>
            )
          })}
        </div>
      </section>

      {/* 原作版 ⇄ 去原作版双栏对照 */}
      {current && (
        <section className="zp-card" style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 10 }}>
            <div>
              <strong style={{ fontSize: 16, fontFamily: 'var(--zp-font-serif)' }}>{current.name}</strong>
              <span className="zp-tag" style={{ marginLeft: 8 }}>{TEMPLATE_TYPE_META[current.type]?.label}</span>
            </div>
            <div style={{ display: 'flex', gap: 8 }}>
              <button type="button" className="zp-btn zp-btn-sm" disabled={busy} onClick={() => void handleReDeorig(current)}>
                <SparklesIcon style={{ width: 13, height: 13 }} /> AI 二次脱壳
              </button>
              <button
                type="button"
                className="zp-btn zp-btn-sm"
                onClick={() => {
                  setJsonDraft(JSON.stringify(current.deorig, null, 2))
                  setEditingJson(e => !e)
                }}
              >
                {editingJson ? '取消编辑' : '手动编辑'}
              </button>
              <button
                type="button"
                className="zp-btn zp-btn-sm zp-btn-danger-ghost"
                onClick={() =>
                  Modal.confirm({
                    title: '删除该模板？',
                    onOk: async () => {
                      await bdApi.deleteTemplate(current.id)
                      void load()
                    },
                  })
                }
              >
                <TrashIcon style={{ width: 14, height: 14 }} />
              </button>
              {current.status !== 'CONFIRMED' && (
                <button type="button" className="zp-btn zp-btn-sm zp-btn-primary" disabled={busy} onClick={() => void handleConfirm(current)}>
                  <CheckIcon style={{ width: 14, height: 14 }} /> 确认入模板库
                </button>
              )}
            </div>
          </div>

          {current.residualTerms.length > 0 && (
            <div style={{ padding: '8px 12px', borderRadius: 6, background: 'rgba(184,129,45,0.1)', border: '1px solid rgba(184,129,45,0.35)', fontSize: 12.5, color: '#7C4D08', display: 'flex', alignItems: 'center', gap: 8 }}>
              <ExclamationTriangleIcon style={{ width: 16, height: 16, flexShrink: 0 }} />
              <span>检测到疑似残留原作专名：{current.residualTerms.join('、')}（已在右侧标黄，建议点击「AI 二次脱壳」或手动替换）</span>
            </div>
          )}

          <div className="zp-two-col">
            <div style={{ padding: '14px 16px', borderRadius: 8, background: 'var(--zp-paper)', border: '1px solid var(--zp-line)' }}>
              <div style={{ fontSize: 12, fontWeight: 600, color: 'var(--zp-ink-3)', marginBottom: 10 }}>原作版结构</div>
              {renderKVContent(current.original)}
            </div>
            <div style={{ padding: '14px 16px', borderRadius: 8, background: 'var(--zp-surface)', border: '1px solid var(--zp-line-strong)' }}>
              <div style={{ fontSize: 12, fontWeight: 600, color: 'var(--zp-zhu)', marginBottom: 10 }}>去原作化版（可直接复用）</div>
              {editingJson ? (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                  <Input.TextArea rows={12} value={jsonDraft} onChange={e => setJsonDraft(e.target.value)} style={{ fontFamily: 'var(--zp-font-mono)', fontSize: 12 }} />
                  <button type="button" className="zp-btn zp-btn-sm zp-btn-primary" style={{ alignSelf: 'flex-end' }} onClick={() => void handleSaveDeorigEdit()}>
                    保存并重新扫描
                  </button>
                </div>
              ) : (
                renderKVContent(current.deorig, current.residualTerms)
              )}
            </div>
          </div>

          {/* 创作者直通出口 */}
          <div style={{ paddingTop: 14, borderTop: '1px solid var(--zp-line)', display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 12 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
              <span style={{ fontSize: 13, color: 'var(--zp-ink-2)' }}>挂载到我的小说：</span>
              <Select
                size="small"
                placeholder="选择小说"
                value={targetNovelId}
                onChange={setTargetNovelId}
                options={novels.map(n => ({ value: n.id, label: n.title }))}
                style={{ width: 200 }}
              />
              <button type="button" className="zp-btn zp-btn-sm" disabled={busy || !targetNovelId} onClick={() => void handleAttachNovel()}>
                <LinkIcon style={{ width: 13, height: 13 }} /> 写入参考资料
              </button>
            </div>
            <div style={{ display: 'flex', gap: 8 }}>
              <button
                type="button"
                className="zp-btn zp-btn-sm"
                onClick={() =>
                  navigate('/novels/new', {
                    state: {
                      fromDissectionTitle: book.title,
                      attachedTemplateIds: [current.id],
                      prefillDescription: `【参考拆书模板：${current.name}】\n${JSON.stringify(current.deorig, null, 2)}`,
                    },
                  })
                }
              >
                带入「新建小说」向导
              </button>
              <button type="button" className="zp-btn zp-btn-sm zp-btn-primary" onClick={() => navigate(`/book-dissection/${book.id}/fork`)}>
                用这套骨架改写开书 →
              </button>
            </div>
          </div>
        </section>
      )}
    </div>
  )
}

// ================================================================
// 跨作品「我的模板库」（/book-dissection/templates）
// ================================================================
export const TemplateLibraryPage: React.FC = () => {
  const navigate = useNavigate()
  const [templates, setTemplates] = useState<TemplateDTO[]>([])
  const [typeFilter, setTypeFilter] = useState('')
  const [query, setQuery] = useState('')
  const [novels, setNovels] = useState<{ id: number; title: string }[]>([])

  const load = async () => {
    const list = await bdApi.listTemplates({ type: typeFilter || undefined, q: query || undefined })
    setTemplates(list)
  }

  useEffect(() => {
    void load()
  }, [typeFilter])

  useEffect(() => {
    novelService.getNovels(1, 50).then((res: any) => {
      const items = res?.records || res?.data?.records || res?.content || res || []
      if (Array.isArray(items)) setNovels(items.map((n: any) => ({ id: Number(n.id), title: n.title })))
    }).catch(() => {})
  }, [])

  const handleAttachModal = (tpl: TemplateDTO) => {
    let pickedNovel: number | undefined
    Modal.confirm({
      title: `将「${tpl.name}」挂载到小说`,
      content: (
        <Select
          placeholder="选择目标小说"
          options={novels.map(n => ({ value: n.id, label: n.title }))}
          onChange={v => { pickedNovel = v }}
          style={{ width: '100%', marginTop: 12 }}
        />
      ),
      onOk: async () => {
        if (!pickedNovel) return
        await bdApi.attachTemplatesToNovel(pickedNovel, [tpl.id])
        message.success('已挂载到该小说参考资料')
        void load()
      },
    })
  }

  return (
    <div className="zp-shelf-page">
      <div className="zp-shelf-inner">
        <header className="zp-shelf-head">
          <div>
            <button type="button" className="zp-btn zp-btn-sm zp-btn-ghost" onClick={() => navigate('/book-dissection')} style={{ marginBottom: 6 }}>
              <ArrowLeftIcon style={{ width: 14, height: 14 }} /> 返回拆书书架
            </button>
            <h1 className="zp-shelf-title">我的拆书模板库</h1>
            <div className="zp-shelf-meta">跨作品沉淀的去原作化结构资产 · 共 {templates.length} 个</div>
          </div>
          <div style={{ display: 'flex', gap: 10 }}>
            <Input
              allowClear
              prefix={<MagnifyingGlassIcon style={{ width: 14, height: 14, color: 'var(--zp-ink-3)' }} />}
              placeholder="搜索模板名、来源书或内容…"
              value={query}
              onChange={e => setQuery(e.target.value)}
              onPressEnter={() => void load()}
              style={{ width: 240 }}
            />
          </div>
        </header>

        <div className="zp-shelf-bar">
          <div className="zp-segmented">
            <button type="button" className={typeFilter === '' ? 'active' : ''} onClick={() => setTypeFilter('')}>全部</button>
            {(Object.keys(TEMPLATE_TYPE_META) as TemplateType[]).map(k => (
              <button key={k} type="button" className={typeFilter === k ? 'active' : ''} onClick={() => setTypeFilter(k)}>
                {TEMPLATE_TYPE_META[k].label}
              </button>
            ))}
          </div>
        </div>

        {templates.length === 0 ? (
          <EmptyEditorial
            title="模板库还是空的"
            description="在任意拆书作品的「借鉴」页确认去原作化模板后，它们会集中沉淀在这里，供所有新书与章纲随时调用。"
            action={<button type="button" className="zp-btn zp-btn-primary" onClick={() => navigate('/book-dissection')}>回到拆书书架</button>}
          />
        ) : (
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(360px, 1fr))', gap: 16 }}>
            {templates.map(tpl => (
              <div key={tpl.id} className="zp-card" style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8 }}>
                  <div style={{ display: 'flex', gap: 6 }}>
                    <span className="zp-tag">{TEMPLATE_TYPE_META[tpl.type]?.label || tpl.type}</span>
                    <span className={`zp-tag ${tpl.status === 'CONFIRMED' ? 'zp-tag-ok' : ''}`}>
                      {tpl.status === 'CONFIRMED' ? '已确认' : '草稿'}
                    </span>
                  </div>
                  <span style={{ fontSize: 12, color: 'var(--zp-ink-3)' }}>引用 {tpl.useCount} 次</span>
                </div>
                <strong style={{ fontSize: 15, fontFamily: 'var(--zp-font-serif)' }}>{tpl.name}</strong>
                <div style={{ fontSize: 12, color: 'var(--zp-ink-3)' }}>来源：《{tpl.bookTitle || '未知'}》</div>
                <div style={{ maxHeight: 150, overflow: 'hidden', fontSize: 12.5 }}>
                  {renderKVContent(tpl.deorig)}
                </div>
                <div style={{ display: 'flex', justifyContent: 'space-between', paddingTop: 8, marginTop: 'auto', borderTop: '1px solid var(--zp-line)' }}>
                  <button
                    type="button"
                    className="zp-btn zp-btn-sm"
                    onClick={() => {
                      void navigator.clipboard.writeText(JSON.stringify(tpl.deorig, null, 2))
                      message.success('已复制模板结构')
                    }}
                  >
                    <ClipboardDocumentIcon style={{ width: 13, height: 13 }} /> 复制
                  </button>
                  <div style={{ display: 'flex', gap: 6 }}>
                    <button type="button" className="zp-btn zp-btn-sm" onClick={() => handleAttachModal(tpl)}>
                      <LinkIcon style={{ width: 13, height: 13 }} /> 挂载到小说
                    </button>
                    <button
                      type="button"
                      className="zp-btn zp-btn-sm zp-btn-danger-ghost"
                      onClick={async () => {
                        await bdApi.deleteTemplate(tpl.id)
                        void load()
                      }}
                    >
                      <TrashIcon style={{ width: 14, height: 14 }} />
                    </button>
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
