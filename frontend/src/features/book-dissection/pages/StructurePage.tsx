import React, { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Drawer, InputNumber, Modal, message } from 'antd'
import ReactMarkdown from 'react-markdown'
// @ts-ignore
import remarkGfm from 'remark-gfm'
import { bdApi, streamBDSSE } from '../api'
import { StructureTimeline } from '../components/charts'
import { EmptyEditorial, ModelSelect } from '../components/shared'
import { useDissectionModels } from '../hooks/useModels'
import type { ArcDTO, PayoffChainDTO, StructureDTO } from '../types'
import { ExploreSubBar, useWorkspace } from './WorkspaceLayout'

export const StructurePage: React.FC = () => {
  const { book, dataVersion, jumpToChapter, openPlanModal } = useWorkspace()
  const navigate = useNavigate()
  const { models, preferredModel, setPreferredModel } = useDissectionModels()

  const [data, setData] = useState<StructureDTO | null>(null)
  const [loading, setLoading] = useState(true)
  const [selectedArcId, setSelectedArcId] = useState<number | null>(null)
  const [reviewOpen, setReviewOpen] = useState(false)
  const [reviewText, setReviewText] = useState('')
  const [reviewing, setReviewing] = useState(false)
  const [extracting, setExtracting] = useState(false)

  const load = async () => {
    if (!book) return
    setLoading(true)
    try {
      const res = await bdApi.getStructure(book.id)
      setData(res)
      if (res.arcs.length > 0 && !selectedArcId) {
        setSelectedArcId(res.arcs[0].id)
      }
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load()
  }, [book?.id, dataVersion])

  if (!book) return null
  if (!loading && (!data || data.chapters.length === 0)) {
    return (
      <div className="zp-container">
        <ExploreSubBar active="structure" />
        <EmptyEditorial
          title="剧情弧与爽点链路尚未生成"
          description="点击开始拆解后，系统会在这里画出每章的功能色带、大剧情弧分段，以及每次爽点爆发前压抑了多少章。"
          action={<button type="button" className="zp-btn zp-btn-primary" onClick={openPlanModal}>开始拆解</button>}
        />
      </div>
    )
  }

  const arcs = data?.arcs || []
  const selectedArc = arcs.find(a => a.id === selectedArcId) || arcs[0] || null
  const chains = data?.payoffChains || []

  const handleEditBoundary = (arc: ArcDTO) => {
    let s = arc.startNo
    let e = arc.endNo
    Modal.confirm({
      title: `微调「${arc.name}」章节边界`,
      content: (
        <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginTop: 12 }}>
          <span>第</span>
          <InputNumber min={1} max={book.chapterCount} defaultValue={s} onChange={v => { s = Number(v) || 1 }} />
          <span>章 至 第</span>
          <InputNumber min={1} max={book.chapterCount} defaultValue={e} onChange={v => { e = Number(v) || s }} />
          <span>章</span>
        </div>
      ),
      onOk: async () => {
        await bdApi.updateArc(book.id, arc.id, { startNo: s, endNo: e })
        message.success('已更新剧情弧边界')
        void load()
      },
    })
  }

  const handleReviewArc = async (arc: ArcDTO) => {
    setReviewOpen(true)
    setReviewText(arc.deepReviewMd || '')
    setReviewing(true)
    let acc = ''
    try {
      await streamBDSSE(`/book-dissection/books/${book.id}/arcs/${arc.id}/review-stream`, {
        method: 'POST',
        body: { modelId: preferredModel },
        onEvent: (evt, payload) => {
          if (evt === 'chunk' && payload?.content) {
            acc += payload.content
            setReviewText(acc)
          } else if (evt === 'error') {
            message.error(payload?.message || '精批失败')
          }
        },
      })
      void load()
    } catch (e: any) {
      message.error(e?.message || '精批失败')
    } finally {
      setReviewing(false)
    }
  }

  const handleExtractTemplate = async (type: string, name: string, sourceData: Record<string, any>, stageTags: string[]) => {
    setExtracting(true)
    try {
      await bdApi.extractTemplate(book.id, { type, name, sourceData, stageTags, modelId: preferredModel })
      message.success('已提炼为去原作化模板')
      navigate(`/book-dissection/${book.id}/take`)
    } catch (e: any) {
      message.error(e?.message || '提炼失败')
    } finally {
      setExtracting(false)
    }
  }

  const arcChapters = selectedArc
    ? (data?.chapters || []).filter(c => c.chapterNo >= selectedArc.startNo && c.chapterNo <= selectedArc.endNo)
    : []

  return (
    <div className="zp-container">
      <ExploreSubBar
        active="structure"
        extra={<ModelSelect size="small" models={models} value={preferredModel} onChange={setPreferredModel} />}
      />
      {/* 三轨时间轴 */}
      <section className="zp-card">
        <div className="zp-section-title">
          <span>全书三轨结构时间轴</span>
        </div>
        <StructureTimeline
          chapters={data?.chapters || []}
          arcs={arcs}
          chains={chains}
          selectedArcId={selectedArc?.id ?? null}
          onSelectArc={setSelectedArcId}
          onJumpChapter={jumpToChapter}
        />
      </section>

      {/* 选中剧情弧详情 */}
      {selectedArc && (
        <div className="zp-two-col">
          <section className="zp-card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
              <div>
                <h3 style={{ margin: 0, fontFamily: 'var(--zp-font-serif)', fontSize: 18 }}>
                  {selectedArc.name}
                </h3>
                <div style={{ fontSize: 12.5, color: 'var(--zp-ink-3)', marginTop: 2 }}>
                  第 {selectedArc.startNo}–{selectedArc.endNo} 章（共 {selectedArc.endNo - selectedArc.startNo + 1} 章）
                  {selectedArc.stage ? ` · ${selectedArc.stage}` : ''}
                </div>
              </div>
              <button type="button" className="zp-btn zp-btn-sm" onClick={() => handleEditBoundary(selectedArc)}>
                微调边界
              </button>
            </div>

            <div style={{ display: 'flex', flexDirection: 'column', gap: 6, fontSize: 13.5 }}>
              <div><strong style={{ color: 'var(--zp-ink-2)' }}>核心目标：</strong>{selectedArc.goal}</div>
              <div><strong style={{ color: 'var(--zp-ink-2)' }}>主要阻碍：</strong>{selectedArc.obstacle}</div>
              <div>
                <strong style={{ color: 'var(--zp-ink-2)' }}>高潮节点：</strong>
                {selectedArc.climaxNo > 0 ? (
                  <button type="button" className="zp-anchor" onClick={() => jumpToChapter(selectedArc.climaxNo)}>
                    第{selectedArc.climaxNo}章
                  </button>
                ) : '—'}
              </div>
              <div><strong style={{ color: 'var(--zp-ink-2)' }}>结果与新危机：</strong>{selectedArc.outcome}</div>
            </div>

            {selectedArc.formula && (
              <div style={{ padding: '10px 12px', borderRadius: 8, background: 'var(--zp-paper)', fontSize: 13 }}>
                <div style={{ fontSize: 11.5, color: 'var(--zp-ink-3)', marginBottom: 4 }}>抽象弧公式</div>
                {selectedArc.formula}
              </div>
            )}

            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, paddingTop: 6 }}>
              <button
                type="button"
                className="zp-btn zp-btn-sm zp-btn-primary"
                title="让 AI 深度拆解这一大段从起势、压抑、反转到收尾的完整设计思路"
                onClick={() => void handleReviewArc(selectedArc)}
              >
                {selectedArc.deepReviewMd ? '查看 / 重跑 AI 深度复盘' : 'AI 深度复盘本段剧情'}
              </button>
              <button
                type="button"
                className="zp-btn zp-btn-sm"
                disabled={extracting}
                title="把这一段的事件骨架和每章节奏分配合并提炼为去原作化模板，可直接套用到新书"
                onClick={() =>
                  void handleExtractTemplate(
                    'pacing',
                    `${selectedArc.name}·剧情节奏模板`,
                    { ...selectedArc, chapterRhythm: arcChapters.map(c => ({ chapterNo: c.chapterNo, func: c.function, tension: c.tension, mood: c.mood })) },
                    [selectedArc.stage || '卷中'],
                  )
                }
              >
                {extracting ? '正在提炼模板…' : '提取为剧情节奏模板'}
              </button>
            </div>
          </section>

          <section className="zp-card">
            <div className="zp-section-title"><span>弧内逐章功能（点击直跳阅读台）</span></div>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(136px, 1fr))', gap: 6, maxHeight: 300, overflowY: 'auto' }}>
              {arcChapters.map(ch => (
                <button
                  key={ch.chapterNo}
                  type="button"
                  onClick={() => jumpToChapter(ch.chapterNo)}
                  style={{
                    padding: '6px 8px',
                    borderRadius: 6,
                    border: '1px solid var(--zp-line)',
                    background: ch.payoffType ? 'var(--zp-zhu-soft)' : 'var(--zp-paper)',
                    textAlign: 'left',
                    cursor: 'pointer',
                    fontSize: 12,
                  }}
                >
                  <div style={{ fontWeight: 600, color: ch.payoffType ? 'var(--zp-zhu)' : 'var(--zp-ink)' }}>
                    第{ch.chapterNo}章 · 张力{ch.tension}
                  </div>
                  <div style={{ color: 'var(--zp-ink-2)', whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                    {ch.function || '常规'}
                  </div>
                </button>
              ))}
            </div>
          </section>
        </div>
      )}

      {/* 爽点链路列表 */}
      {chains.length > 0 && (
        <section className="zp-card">
          <div className="zp-section-title"><span>跨章爽点链路（压抑 → 蓄力 → 释放）</span></div>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(320px, 1fr))', gap: 14 }}>
            {chains.map((c: PayoffChainDTO) => (
              <div
                key={c.id}
                style={{
                  padding: '14px 16px',
                  borderRadius: 8,
                  border: '1px solid var(--zp-line)',
                  background: 'var(--zp-paper)',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 8,
                }}
              >
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8 }}>
                  <strong style={{ fontSize: 14 }}>{c.name}</strong>
                  <span className="zp-tag">{c.payoffType}</span>
                </div>
                <div style={{ fontSize: 12, color: 'var(--zp-ink-2)' }}>
                  第 {c.startNo}–{c.endNo} 章 · 压抑 <strong>{c.suppressionChapters}</strong> 章 · {c.releaseType}释放 · {c.witnessScale}
                </div>
                <div style={{ display: 'flex', flexDirection: 'column', gap: 4, fontSize: 12.5, color: 'var(--zp-ink-2)' }}>
                  {(c.steps || []).slice(0, 6).map((st, idx) => (
                    <div key={idx}>
                      <strong style={{ color: 'var(--zp-ink)' }}>{st.phase}</strong>（{st.chapterRange}）：{st.action}
                    </div>
                  ))}
                </div>
                {c.winCost && (
                  <div style={{ fontSize: 12, color: 'var(--zp-ink-3)' }}>赢后代价/新麻烦：{c.winCost}</div>
                )}
                <div style={{ display: 'flex', justifyContent: 'space-between', marginTop: 'auto', paddingTop: 6 }}>
                  <button type="button" className="zp-anchor" style={{ fontSize: 12 }} onClick={() => jumpToChapter(c.releaseNo || c.startNo)}>
                    跳至爆发章（第{c.releaseNo || c.startNo}章）
                  </button>
                  <button
                    type="button"
                    className="zp-btn zp-btn-sm"
                    disabled={extracting}
                    onClick={() => void handleExtractTemplate('payoff_chain', c.name, c as any, ['高潮'])}
                  >
                    提取爽点模板
                  </button>
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      <Drawer
        open={reviewOpen}
        onClose={() => setReviewOpen(false)}
        width={680}
        title={selectedArc ? `剧情弧精批 · ${selectedArc.name}` : '剧情弧精批'}
      >
        <div className="zp-root zp-prose-md">
          {reviewText ? (
            <ReactMarkdown remarkPlugins={[remarkGfm]}>{reviewText}</ReactMarkdown>
          ) : reviewing ? (
            <div style={{ color: 'var(--zp-ink-3)' }}>正在深度复盘该剧情弧结构…</div>
          ) : null}
        </div>
      </Drawer>
    </div>
  )
}
