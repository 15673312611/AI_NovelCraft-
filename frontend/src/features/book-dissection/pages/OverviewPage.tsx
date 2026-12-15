import React, { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { message } from 'antd'
import { bdApi } from '../api'
import { TensionChart } from '../components/charts'
import { AnchorText, PlanPicker, formatCompactWords } from '../components/shared'
import { useDissectionModels } from '../hooks/useModels'
import type { JobPlanInput, OverviewDTO } from '../types'
import { useWorkspace } from './WorkspaceLayout'

export const OverviewPage: React.FC = () => {
  const { book, activeJob, dataVersion, reloadBook, jumpToChapter } = useWorkspace()
  const navigate = useNavigate()
  const { models, preferredModel, setPreferredModel } = useDissectionModels()
  const [data, setData] = useState<OverviewDTO | null>(null)
  const [loading, setLoading] = useState(true)
  const [starting, setStarting] = useState(false)
  const [extracting, setExtracting] = useState(false)

  useEffect(() => {
    if (!book) return
    let cancelled = false
    setLoading(true)
    bdApi
      .getOverview(book.id)
      .then(res => {
        if (!cancelled) setData(res)
      })
      .catch(() => {})
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [book?.id, dataVersion])

  if (!book) return null

  const handleStart = async (input: JobPlanInput) => {
    setStarting(true)
    try {
      await bdApi.createJob(book.id, input)
      message.success('已开始后台拆解')
      await reloadBook()
    } catch (e: any) {
      message.error(e?.message || '启动失败')
    } finally {
      setStarting(false)
    }
  }

  const handleExtractRange = async (startNo: number, endNo: number) => {
    setExtracting(true)
    try {
      await bdApi.extractTemplate(book.id, {
        type: 'pacing',
        name: `第${startNo}-${endNo}章·剧情节奏模板`,
        startNo,
        endNo,
        modelId: preferredModel,
      })
      message.success('已提取去原作化节奏模板，前往「借鉴」确认入库')
      navigate(`/book-dissection/${book.id}/take`)
    } catch (e: any) {
      message.error(e?.message || '提取失败')
    } finally {
      setExtracting(false)
    }
  }

  const handleExtractOpening = async () => {
    if (!data?.goldenThree) return
    setExtracting(true)
    try {
      await bdApi.extractTemplate(book.id, {
        type: 'opening',
        name: '黄金三章开局模板',
        stageTags: ['开局'],
        sourceData: data.goldenThree as any,
        modelId: preferredModel,
      })
      message.success('已生成开局模板，前往「借鉴」确认入库')
      navigate(`/book-dissection/${book.id}/take`)
    } catch (e: any) {
      message.error(e?.message || '提取失败')
    } finally {
      setExtracting(false)
    }
  }

  // 尚未拆解且无运行任务：直接展示清晰优雅的开拆方案选择
  if (!loading && book.dissectedChapterCount === 0 && !activeJob) {
    return (
      <div className="zp-container" style={{ maxWidth: 880 }}>
        <div className="zp-card" style={{ padding: '28px 32px' }}>
          <div style={{ marginBottom: 18 }}>
            <h2 style={{ margin: '0 0 6px', fontFamily: 'var(--zp-font-serif)', fontSize: 22, fontWeight: 600 }}>
              开始研究《{book.title}》
            </h2>
            <p style={{ margin: 0, fontSize: 13.5, color: 'var(--zp-ink-2)' }}>
              全书共 {book.chapterCount} 章 · {formatCompactWords(book.wordCount)}。选一个方案一键开拆，系统会先为每章建立结构卡，再自动生成节奏心电图、剧情弧、伏笔链、人物谱与去原作化模板。
            </p>
          </div>
          <PlanPicker
            book={book}
            models={models}
            defaultModel={preferredModel}
            onModelPreferenceChange={setPreferredModel}
            starting={starting}
            onStart={handleStart}
          />
        </div>
      </div>
    )
  }

  const dna = data?.dna
  const metrics = data?.metrics
  const series = data?.tensionSeries || []
  const arcs = data?.arcs || []

  return (
    <div className="zp-container">
      {/* 1. 作品卖点卡 + 核心指标 */}
      <section className="zp-card" style={{ padding: '26px 28px' }}>
        <div className="zp-section-title">
          <div>
            <span>作品核心卖点（DNA）</span>
            <div className="zp-section-desc">5 秒看懂这本书凭什么吸引读者，以及它的核心爽点与节奏规律</div>
          </div>
          {activeJob && (activeJob.status === 'RUNNING' || activeJob.status === 'PENDING') && (
            <span className="zp-tag zp-tag-zhu">正在实时更新…</span>
          )}
        </div>
        <div className="zp-dna-hook">
          {dna?.oneLineHook
            ? `「${dna.oneLineHook}」`
            : '正在提炼全书卖点与核心叙事公式，逐章结构卡完成后会自动呈现……'}
        </div>

        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, marginBottom: 4 }}>
          {(dna?.genreTags || book.genreTags || []).map(t => (
            <span key={t} className="zp-tag zp-tag-zhu">{t}</span>
          ))}
          {(dna?.paceTags || []).map(t => (
            <span key={t} className="zp-tag">{t}</span>
          ))}
          {dna?.readerTarget && <span className="zp-tag">目标读者：{dna.readerTarget}</span>}
        </div>

        <div className="zp-metric-grid">
          <div className="zp-metric-tile">
            <div className="zp-metric-label">已拆解进度</div>
            <div className="zp-metric-val">
              {metrics?.dissectedChapters ?? book.dissectedChapterCount}
              <span style={{ fontSize: 13, fontWeight: 500, color: 'var(--zp-ink-3)' }}> / {book.chapterCount} 章</span>
            </div>
            <div className="zp-metric-sub">{formatCompactWords(book.wordCount)}</div>
          </div>
          <div className="zp-metric-tile">
            <div className="zp-metric-label">平均爽点间隔</div>
            <div className="zp-metric-val">
              {metrics?.avgPayoffInterval ? `每 ${metrics.avgPayoffInterval} 章` : '—'}
            </div>
            <div className="zp-metric-sub">累计识别 {metrics?.payoffCount ?? 0} 个爽点</div>
          </div>
          <div className="zp-metric-tile">
            <div className="zp-metric-label">最长连续压抑</div>
            <div className="zp-metric-val">
              {metrics?.maxSuppressionRun ? `${metrics.maxSuppressionRun} 章` : '—'}
            </div>
            <div className="zp-metric-sub">读者憋屈耐心上限参考</div>
          </div>
          <div className="zp-metric-tile">
            <div className="zp-metric-label">疑似水章占比</div>
            <div className="zp-metric-val">
              {metrics && metrics.dissectedChapters > 0 ? `${metrics.fillerRatio}%` : '—'}
            </div>
            <div className="zp-metric-sub">
              伏笔回收率 {metrics?.foreshadowPaidOffRate ? `${metrics.foreshadowPaidOffRate}%` : '—'}
            </div>
          </div>
        </div>
      </section>

      {/* 2. 节奏心电图 */}
      <section className="zp-card">
        <div className="zp-section-title">
          <span>全书节奏心电图</span>
          {extracting && <span style={{ fontSize: 12, color: 'var(--zp-zhu)' }}>正在提炼去原作化模板…</span>}
        </div>
        {series.length > 0 ? (
          <TensionChart
            series={series}
            arcs={arcs}
            onJumpChapter={jumpToChapter}
            onExtractRange={handleExtractRange}
          />
        ) : (
          <div style={{ padding: '28px 0', textAlign: 'center', fontSize: 13, color: 'var(--zp-ink-3)' }}>
            首批结构卡生成后，节奏心电图会在这里实时绘制。
          </div>
        )}
      </section>

      {/* 3. 核心公式 + 主角与金手指 */}
      {dna && (
        <div className="zp-two-col">
          <section className="zp-card">
            <div className="zp-section-title"><span>核心叙事循环公式</span></div>
            <div className="zp-formula-chain" style={{ marginBottom: 16 }}>
              {(dna.coreFormula || []).map((step, i) => (
                <React.Fragment key={i}>
                  <span className="zp-formula-node">{step}</span>
                  {i < dna.coreFormula.length - 1 && <span className="zp-formula-arrow">→</span>}
                </React.Fragment>
              ))}
            </div>
            {dna.topPayoffs?.length > 0 && (
              <div style={{ fontSize: 13, color: 'var(--zp-ink-2)', marginBottom: 6 }}>
                <strong style={{ color: 'var(--zp-ink)' }}>核心爽点：</strong>
                {dna.topPayoffs.join(' · ')}
              </div>
            )}
            {dna.mainConflicts?.length > 0 && (
              <div style={{ fontSize: 13, color: 'var(--zp-ink-2)' }}>
                <strong style={{ color: 'var(--zp-ink)' }}>主要矛盾：</strong>
                {dna.mainConflicts.join(' · ')}
              </div>
            )}
          </section>

          <section className="zp-card">
            <div className="zp-section-title"><span>主角与金手指设计</span></div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 10, fontSize: 13.5 }}>
              <div>
                <strong>{dna.protagonist?.name || '主角'}</strong>
                {dna.protagonist?.archetype && <span className="zp-tag" style={{ marginLeft: 8 }}>{dna.protagonist.archetype}</span>}
                <div style={{ color: 'var(--zp-ink-2)', marginTop: 4 }}>
                  欲望：{dna.protagonist?.desire} · 准则：{dna.protagonist?.behaviorLaw}
                </div>
              </div>
              <div style={{ paddingTop: 10, borderTop: '1px solid var(--zp-line)' }}>
                <strong>金手指 · {dna.goldenFinger?.name || '核心外挂'}</strong>
                <div style={{ color: 'var(--zp-ink-2)', marginTop: 4 }}>
                  机制：{dna.goldenFinger?.mechanism}
                </div>
                {dna.goldenFinger?.limitation && (
                  <div style={{ color: 'var(--zp-ink-2)', marginTop: 2 }}>
                    代价/限制：{dna.goldenFinger.limitation} · 暴露节奏：{dna.goldenFinger.revealRhythm}
                  </div>
                )}
              </div>
            </div>
          </section>
        </div>
      )}

      {/* 4. 值得学 vs 不建议照搬 */}
      {((data?.learn?.length ?? 0) > 0 || (data?.avoid?.length ?? 0) > 0) && (
        <div className="zp-two-col">
          <section className="zp-card">
            <div className="zp-section-title">
              <span style={{ color: 'var(--zp-data-ok)' }}>值得学的核心设计</span>
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              {(data?.learn || []).map((item, idx) => (
                <div key={idx} style={{ fontSize: 13.5 }}>
                  <div style={{ fontWeight: 600, color: 'var(--zp-ink)', marginBottom: 2 }}>
                    <span style={{ color: 'var(--zp-data-ok)', marginRight: 6 }}>{idx + 1}.</span>
                    {item.title}
                    {item.chapterRef ? (
                      <button type="button" className="zp-anchor" style={{ marginLeft: 8, fontSize: 12 }} onClick={() => jumpToChapter(item.chapterRef!)}>
                        第{item.chapterRef}章
                      </button>
                    ) : null}
                  </div>
                  <div style={{ color: 'var(--zp-ink-2)', paddingLeft: 18 }}>
                    <AnchorText text={item.detail} onJumpChapter={jumpToChapter} />
                  </div>
                </div>
              ))}
            </div>
          </section>

          <section className="zp-card">
            <div className="zp-section-title">
              <span style={{ color: 'var(--zp-zhu)' }}>不建议照搬 · 毒点与如果流改法</span>
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              {(data?.avoid || []).map((item, idx) => (
                <div key={idx} style={{ fontSize: 13.5 }}>
                  <div style={{ fontWeight: 600, color: 'var(--zp-ink)', marginBottom: 2 }}>
                    <span style={{ color: 'var(--zp-zhu)', marginRight: 6 }}>{idx + 1}.</span>
                    {item.title}
                    {item.chapterRef ? (
                      <button type="button" className="zp-anchor" style={{ marginLeft: 8, fontSize: 12 }} onClick={() => jumpToChapter(item.chapterRef!)}>
                        第{item.chapterRef}章
                      </button>
                    ) : null}
                  </div>
                  <div style={{ color: 'var(--zp-ink-2)', paddingLeft: 18 }}>
                    <AnchorText text={item.detail} onJumpChapter={jumpToChapter} />
                  </div>
                  {item.ifFlowTip && (
                    <div style={{ marginTop: 4, marginLeft: 18, padding: '5px 10px', borderRadius: 6, background: 'var(--zp-paper)', fontSize: 12.5, color: 'var(--zp-ink)' }}>
                      如果流改法：{item.ifFlowTip}
                    </div>
                  )}
                </div>
              ))}
            </div>
          </section>
        </div>
      )}

      {/* 5. 黄金三章三联卡 */}
      {data?.goldenThree && (
        <section className="zp-card">
          <div className="zp-section-title">
            <span>黄金三章精析 · 首钩：{data.goldenThree.firstHookAt || '—'} · 首爽点：{data.goldenThree.firstPayoffAt || '—'}</span>
            <div style={{ display: 'flex', gap: 8 }}>
              <button type="button" className="zp-btn zp-btn-sm" onClick={() => jumpToChapter(1)}>进阅读台精读</button>
              <button type="button" className="zp-btn zp-btn-sm" disabled={extracting} onClick={() => void handleExtractOpening()}>
                提取为开局模板
              </button>
            </div>
          </div>
          {data.goldenThree.summary && (
            <p style={{ margin: '0 0 14px', fontSize: 13.5, color: 'var(--zp-ink-2)' }}>{data.goldenThree.summary}</p>
          )}
          <div className="zp-three-col">
            {(data.goldenThree.chapters || []).map(ch => (
              <div
                key={ch.chapterNo}
                onClick={() => jumpToChapter(ch.chapterNo)}
                style={{
                  padding: '14px 16px',
                  borderRadius: 8,
                  border: '1px solid var(--zp-line)',
                  background: 'var(--zp-paper)',
                  cursor: 'pointer',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 6,
                  fontSize: 12.5,
                }}
              >
                <strong style={{ fontSize: 14, color: 'var(--zp-ink)' }}>第{ch.chapterNo}章 · {ch.title}</strong>
                <div><span style={{ color: 'var(--zp-ink-3)' }}>任务：</span>{ch.coreTask}</div>
                <div><span style={{ color: 'var(--zp-ink-3)' }}>卖点：</span>{ch.sellingPoint}</div>
                <div><span style={{ color: 'var(--zp-ink-3)' }}>压力：</span>{ch.pressureDesign}</div>
                <div><span style={{ color: 'var(--zp-ink-3)' }}>钩子：</span>{ch.hookDesign}</div>
              </div>
            ))}
          </div>
        </section>
      )}
    </div>
  )
}
