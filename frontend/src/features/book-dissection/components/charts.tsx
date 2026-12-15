import React, { useMemo, useRef, useState } from 'react'
import type { ArcDTO, CharacterDTO, PayoffChainDTO, TensionPoint, ThreadDTO } from '../types'

// ================================================================
// 1. 全书节奏曲线图（现代靛蓝 + 琥珀爽点 + 玫瑰高潮）
// ================================================================
export const TensionChart: React.FC<{
  series: TensionPoint[]
  arcs: ArcDTO[]
  onJumpChapter: (chapterNo: number) => void
  onExtractRange?: (startNo: number, endNo: number) => void
}> = ({ series, arcs, onJumpChapter, onExtractRange }) => {
  const [mode, setMode] = useState<'tension' | 'mood'>('tension')
  const [hoverIdx, setHoverIdx] = useState<number | null>(null)
  const [dragStartIdx, setDragStartIdx] = useState<number | null>(null)
  const [dragEndIdx, setDragEndIdx] = useState<number | null>(null)
  const svgRef = useRef<SVGSVGElement | null>(null)

  const W = 960
  const H = 216
  const padL = 34
  const padR = 16
  const padT = 18
  const padB = 48
  const plotW = W - padL - padR
  const plotH = H - padT - padB

  const xAt = (idx: number) => {
    if (series.length <= 1) return padL + plotW / 2
    return padL + (idx / (series.length - 1)) * plotW
  }
  const yAt = (pt: TensionPoint) => {
    if (mode === 'tension') {
      return padT + plotH - (Math.max(0, Math.min(10, pt.tension)) / 10) * plotH
    }
    return padT + plotH - ((Math.max(-5, Math.min(5, pt.mood)) + 5) / 10) * plotH
  }

  const linePath = useMemo(() => {
    if (series.length === 0) return ''
    return series
      .map((pt, i) => `${i === 0 ? 'M' : 'L'}${xAt(i).toFixed(1)},${yAt(pt).toFixed(1)}`)
      .join(' ')
  }, [series, mode])

  const areaPath = useMemo(() => {
    if (series.length < 2) return ''
    const baseY = mode === 'tension' ? padT + plotH : padT + plotH / 2
    return `${linePath} L${xAt(series.length - 1).toFixed(1)},${baseY} L${xAt(0).toFixed(1)},${baseY} Z`
  }, [linePath, series.length, mode])

  const clientXToIdx = (clientX: number) => {
    const svg = svgRef.current
    if (!svg || series.length === 0) return 0
    const rect = svg.getBoundingClientRect()
    const relX = ((clientX - rect.left) / rect.width) * W
    const ratio = Math.max(0, Math.min(1, (relX - padL) / plotW))
    return Math.round(ratio * (series.length - 1))
  }

  const selMin = dragStartIdx !== null && dragEndIdx !== null ? Math.min(dragStartIdx, dragEndIdx) : null
  const selMax = dragStartIdx !== null && dragEndIdx !== null ? Math.max(dragStartIdx, dragEndIdx) : null
  const hasSelection = selMin !== null && selMax !== null && selMax - selMin >= 2
  const hovered = hoverIdx !== null ? series[hoverIdx] : null

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 8 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 14, fontSize: 12, color: 'var(--zp-ink-3)' }}>
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 5 }}>
            <span style={{ width: 8, height: 8, borderRadius: '50%', background: '#F59E0B', display: 'inline-block' }} /> 爽点释放
          </span>
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 5 }}>
            <span style={{ width: 8, height: 8, transform: 'rotate(45deg)', background: '#EF4444', display: 'inline-block' }} /> 高潮节点
          </span>
          <span>点击章节直跳精读 · 横向拖选区间可一键提取节奏模板</span>
        </div>

        <div className="zp-segmented">
          <button type="button" className={mode === 'tension' ? 'active' : ''} onClick={() => setMode('tension')}>
            剧情紧张度
          </button>
          <button type="button" className={mode === 'mood' ? 'active' : ''} onClick={() => setMode('mood')}>
            压抑 / 爽感
          </button>
        </div>
      </div>

      <div style={{ position: 'relative' }}>
        <svg
          ref={svgRef}
          viewBox={`0 0 ${W} ${H}`}
          style={{ width: '100%', height: 224, display: 'block', userSelect: 'none', cursor: 'crosshair' }}
          onMouseDown={e => {
            const idx = clientXToIdx(e.clientX)
            setDragStartIdx(idx)
            setDragEndIdx(idx)
          }}
          onMouseMove={e => {
            const idx = clientXToIdx(e.clientX)
            setHoverIdx(idx)
            if (dragStartIdx !== null && e.buttons === 1) setDragEndIdx(idx)
          }}
          onMouseUp={() => {
            if (dragStartIdx !== null && dragEndIdx !== null && Math.abs(dragEndIdx - dragStartIdx) < 2) {
              const target = series[dragStartIdx]
              setDragStartIdx(null)
              setDragEndIdx(null)
              if (target) onJumpChapter(target.chapterNo)
            }
          }}
          onMouseLeave={() => setHoverIdx(null)}
        >
          {[0, 0.5, 1].map(r => {
            const y = padT + plotH * r
            return <line key={r} x1={padL} y1={y} x2={W - padR} y2={y} stroke="#E2E8F0" strokeDasharray={r === 0.5 ? '3 3' : undefined} />
          })}
          <text x={padL - 8} y={padT + 4} textAnchor="end" fontSize="10" fill="#94A3B8">{mode === 'tension' ? '10' : '+5'}</text>
          <text x={padL - 8} y={padT + plotH / 2 + 3} textAnchor="end" fontSize="10" fill="#94A3B8">{mode === 'tension' ? '5' : '0'}</text>
          <text x={padL - 8} y={padT + plotH + 3} textAnchor="end" fontSize="10" fill="#94A3B8">{mode === 'tension' ? '0' : '-5'}</text>

          {hasSelection && selMin !== null && selMax !== null && (
            <rect
              x={xAt(selMin)}
              y={padT}
              width={Math.max(4, xAt(selMax) - xAt(selMin))}
              height={plotH}
              fill="rgba(79, 70, 229, 0.1)"
              stroke="#4F46E5"
              strokeDasharray="3 2"
            />
          )}

          {areaPath && <path d={areaPath} fill={mode === 'tension' ? 'rgba(79, 70, 229, 0.08)' : 'rgba(245, 158, 11, 0.09)'} />}
          {linePath && <path d={linePath} fill="none" stroke="#4F46E5" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" />}

          {series.map((pt, i) => {
            if (!pt.payoffType && pt.tension < 8) return null
            const cx = xAt(i)
            const cy = yAt(pt)
            const isClimax = (pt.payoffPower ?? 0) >= 4 || pt.tension >= 9
            return isClimax ? (
              <polygon
                key={pt.chapterNo}
                points={`${cx},${cy - 5} ${cx + 5},${cy} ${cx},${cy + 5} ${cx - 5},${cy}`}
                fill="#EF4444"
                stroke="#FFFFFF"
                strokeWidth="1.4"
              />
            ) : (
              <circle key={pt.chapterNo} cx={cx} cy={cy} r="3.8" fill="#F59E0B" stroke="#FFFFFF" strokeWidth="1.4" />
            )
          })}

          {hoverIdx !== null && series[hoverIdx] && (
            <>
              <line x1={xAt(hoverIdx)} y1={padT} x2={xAt(hoverIdx)} y2={padT + plotH} stroke="#4F46E5" strokeWidth="1" strokeDasharray="2 2" />
              <circle cx={xAt(hoverIdx)} cy={yAt(series[hoverIdx])} r="4.8" fill="#4F46E5" stroke="#fff" strokeWidth="1.5" />
            </>
          )}

          {arcs.map((arc, idx) => {
            const sIdx = series.findIndex(p => p.chapterNo >= arc.startNo)
            let eIdx = -1
            for (let j = series.length - 1; j >= 0; j--) {
              if (series[j].chapterNo <= arc.endNo) {
                eIdx = j
                break
              }
            }
            if (sIdx < 0 || eIdx < sIdx) return null
            const x1 = xAt(sIdx)
            const x2 = xAt(eIdx)
            const w = Math.max(18, x2 - x1)
            return (
              <g key={arc.id}>
                <rect x={x1} y={padT + plotH + 10} width={w - 2} height={20} rx={5} fill={idx % 2 === 0 ? '#EEF2FF' : '#F1F5F9'} />
                {w > 46 && (
                  <text x={x1 + w / 2} y={padT + plotH + 24} textAnchor="middle" fontSize="11" fill="#475569">
                    {arc.name.slice(0, Math.max(3, Math.floor(w / 14)))}
                  </text>
                )}
              </g>
            )
          })}
        </svg>

        {hovered && (
          <div
            style={{
              marginTop: 8,
              padding: '10px 14px',
              borderRadius: 8,
              background: '#F8FAFC',
              border: '1px solid #EEF2F6',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: 12,
              fontSize: 12.5,
            }}
          >
            <div style={{ minWidth: 0 }}>
              <strong style={{ color: 'var(--zp-ink)' }}>第{hovered.chapterNo}章 {hovered.title}</strong>
              <span style={{ marginLeft: 8, color: 'var(--zp-ink-2)' }}>{hovered.summary}</span>
            </div>
            <div style={{ display: 'flex', gap: 6, flexShrink: 0 }}>
              {hovered.function && <span className="zp-tag">{hovered.function}</span>}
              {hovered.payoffType && <span className="zp-tag zp-tag-warn">{hovered.payoffType}</span>}
              <span className="zp-tag zp-tag-zhu">张力 {hovered.tension}</span>
            </div>
          </div>
        )}

        {hasSelection && selMin !== null && selMax !== null && onExtractRange && (
          <div
            style={{
              marginTop: 8,
              padding: '10px 14px',
              borderRadius: 10,
              background: '#EEF2FF',
              border: '1px solid #C7D2FE',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: 12,
              fontSize: 13,
            }}
          >
            <span style={{ color: '#4338CA', fontWeight: 600 }}>
              已框选 第{series[selMin].chapterNo}–{series[selMax].chapterNo} 章（共 {selMax - selMin + 1} 章）
            </span>
            <div style={{ display: 'flex', gap: 8 }}>
              <button type="button" className="zp-btn zp-btn-sm" onClick={() => { setDragStartIdx(null); setDragEndIdx(null) }}>
                取消
              </button>
              <button
                type="button"
                className="zp-btn zp-btn-sm zp-btn-primary"
                onClick={() => {
                  onExtractRange(series[selMin].chapterNo, series[selMax].chapterNo)
                  setDragStartIdx(null)
                  setDragEndIdx(null)
                }}
              >
                提取为节奏模板 →
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  )
}

// ================================================================
// 2. 三轨结构时间轴
// ================================================================
const SUPPRESSION_FUNCS = new Set(['压抑积累', '低估主角', '反派出招'])
const RELEASE_FUNCS = new Set(['主角破局', '小高潮', '大高潮', '伏笔回收'])

export const StructureTimeline: React.FC<{
  chapters: TensionPoint[]
  arcs: ArcDTO[]
  chains: PayoffChainDTO[]
  selectedArcId: number | null
  onSelectArc: (arcId: number) => void
  onJumpChapter: (chapterNo: number) => void
}> = ({ chapters, arcs, chains, selectedArcId, onSelectArc, onJumpChapter }) => {
  const [colorBy, setColorBy] = useState<'function' | 'tension' | 'mood' | 'filler'>('function')

  const getCellColor = (ch: TensionPoint) => {
    if (colorBy === 'tension') {
      if (ch.tension >= 8) return '#EF4444'
      if (ch.tension >= 5) return '#6366F1'
      return '#E2E8F0'
    }
    if (colorBy === 'mood') {
      if (ch.mood >= 2) return '#F59E0B'
      if (ch.mood <= -2) return '#6366F1'
      return '#E2E8F0'
    }
    if (colorBy === 'filler') {
      if (ch.deletability === '疑似水章') return '#EF4444'
      if (ch.deletability === '过渡') return '#CBD5E1'
      return '#10B981'
    }
    if (ch.payoffType || RELEASE_FUNCS.has(ch.function)) return '#F59E0B'
    if (SUPPRESSION_FUNCS.has(ch.function)) return '#6366F1'
    if (ch.function === '新危机钩子' || ch.function === '新地图开启') return '#EF4444'
    return '#E2E8F0'
  }

  const maxNo = chapters.length > 0 ? chapters[chapters.length - 1].chapterNo : 1
  const pct = (no: number) => `${Math.max(0, Math.min(100, ((no - 1) / Math.max(1, maxNo)) * 100))}%`
  const widthPct = (s: number, e: number) => `${Math.max(2, ((e - s + 1) / Math.max(1, maxNo)) * 100)}%`

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10 }}>
        <div className="zp-segmented">
          {[
            { k: 'function', l: '按章节功能' },
            { k: 'tension', l: '按紧张度' },
            { k: 'mood', l: '按压抑/爽感' },
            { k: 'filler', l: '水章体检' },
          ].map(tab => (
            <button key={tab.k} type="button" className={colorBy === tab.k ? 'active' : ''} onClick={() => setColorBy(tab.k as any)}>
              {tab.l}
            </button>
          ))}
        </div>
        <div style={{ display: 'flex', gap: 14, fontSize: 12, color: 'var(--zp-ink-3)' }}>
          <span><i style={{ display: 'inline-block', width: 9, height: 9, borderRadius: 2, background: '#6366F1', marginRight: 5 }} />压抑/高张力</span>
          <span><i style={{ display: 'inline-block', width: 9, height: 9, borderRadius: 2, background: '#F59E0B', marginRight: 5 }} />爽点/释放</span>
          <span><i style={{ display: 'inline-block', width: 9, height: 9, borderRadius: 2, background: '#EF4444', marginRight: 5 }} />高潮/钩子/水章</span>
          <span><i style={{ display: 'inline-block', width: 9, height: 9, borderRadius: 2, background: '#E2E8F0', marginRight: 5 }} />常规铺垫</span>
        </div>
      </div>

      <div>
        <div style={{ fontSize: 12, color: 'var(--zp-ink-3)', marginBottom: 6 }}>每章色带（点击任意格跳至精读原文）</div>
        <div style={{ display: 'flex', gap: 2, overflowX: 'auto', paddingBottom: 4 }}>
          {chapters.map(ch => (
            <button
              key={ch.chapterNo}
              type="button"
              title={`第${ch.chapterNo}章 ${ch.title}｜${ch.function || '常规'}｜张力${ch.tension}`}
              onClick={() => onJumpChapter(ch.chapterNo)}
              style={{
                flex: chapters.length <= 120 ? '1 0 6px' : '0 0 7px',
                height: 28,
                border: 'none',
                borderRadius: 3,
                background: getCellColor(ch),
                cursor: 'pointer',
                padding: 0,
              }}
            />
          ))}
        </div>
      </div>

      {arcs.length > 0 && (
        <div>
          <div style={{ fontSize: 12, color: 'var(--zp-ink-3)', marginBottom: 6 }}>剧情弧分段（点击切换下方详情）</div>
          <div style={{ position: 'relative', height: 36, background: '#F8FAFC', borderRadius: 8, border: '1px solid #F1F5F9' }}>
            {arcs.map(arc => {
              const active = arc.id === selectedArcId
              return (
                <button
                  key={arc.id}
                  type="button"
                  onClick={() => onSelectArc(arc.id)}
                  style={{
                    position: 'absolute',
                    left: pct(arc.startNo),
                    width: widthPct(arc.startNo, arc.endNo),
                    top: 3,
                    bottom: 3,
                    padding: '0 8px',
                    borderRadius: 6,
                    border: active ? '1.5px solid #4F46E5' : '1px solid #CBD5E1',
                    background: active ? '#EEF2FF' : '#FFFFFF',
                    color: active ? '#4F46E5' : '#334155',
                    fontSize: 12,
                    fontWeight: active ? 600 : 500,
                    overflow: 'hidden',
                    textOverflow: 'ellipsis',
                    whiteSpace: 'nowrap',
                    cursor: 'pointer',
                  }}
                  title={`${arc.name}（第${arc.startNo}-${arc.endNo}章）`}
                >
                  {arc.name}
                </button>
              )
            })}
          </div>
        </div>
      )}

      {chains.length > 0 && (
        <div>
          <div style={{ fontSize: 12, color: 'var(--zp-ink-3)', marginBottom: 8 }}>
            爽点释放节奏（一眼看清每次大爽点前“憋了几章”、在哪章爆发、点击直跳爆发章）
          </div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            {chains.map(c => {
              const sup = Math.max(1, c.suppressionChapters || Math.max(1, (c.releaseNo || c.startNo) - c.startNo))
              const after = Math.max(0, c.endNo - (c.releaseNo || c.startNo))
              const total = sup + 1 + after
              return (
                <div
                  key={c.id}
                  onClick={() => onJumpChapter(c.releaseNo || c.startNo)}
                  style={{
                    display: 'grid',
                    gridTemplateColumns: '210px 1fr',
                    alignItems: 'center',
                    gap: 12,
                    padding: '8px 12px',
                    borderRadius: 9,
                    background: '#F8FAFC',
                    border: '1px solid #EEF2F6',
                    cursor: 'pointer',
                  }}
                >
                  <div style={{ minWidth: 0 }}>
                    <div style={{ fontSize: 13, fontWeight: 600, color: 'var(--zp-ink)', whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                      {c.name}
                    </div>
                    <div style={{ fontSize: 11.5, color: 'var(--zp-ink-3)' }}>
                      第 {c.startNo}–{c.endNo} 章 · {c.payoffType}
                    </div>
                  </div>
                  <div style={{ display: 'flex', alignItems: 'center', gap: 4 }}>
                    <div
                      style={{
                        flex: sup / total,
                        minWidth: 92,
                        height: 26,
                        borderRadius: 6,
                        background: '#EEF2FF',
                        border: '1px solid #C7D2FE',
                        color: '#4338CA',
                        fontSize: 11.5,
                        fontWeight: 500,
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'center',
                        padding: '0 8px',
                        whiteSpace: 'nowrap',
                      }}
                    >
                      压抑蓄力 {sup} 章
                    </div>
                    <span style={{ color: '#94A3B8', fontSize: 12 }}>→</span>
                    <div
                      style={{
                        height: 26,
                        borderRadius: 6,
                        background: '#FEF3C7',
                        border: '1px solid #FDE68A',
                        color: '#B45309',
                        fontSize: 11.5,
                        fontWeight: 700,
                        display: 'inline-flex',
                        alignItems: 'center',
                        justifyContent: 'center',
                        padding: '0 10px',
                        whiteSpace: 'nowrap',
                      }}
                    >
                      ★ 第{c.releaseNo || c.endNo}章 爆发释放
                    </div>
                    {after > 0 && (
                      <>
                        <span style={{ color: '#94A3B8', fontSize: 12 }}>→</span>
                        <div
                          style={{
                            flex: Math.min(0.6, after / total),
                            minWidth: 72,
                            height: 26,
                            borderRadius: 6,
                            background: '#F1F5F9',
                            color: '#475569',
                            fontSize: 11.5,
                            display: 'flex',
                            alignItems: 'center',
                            justifyContent: 'center',
                            padding: '0 8px',
                            whiteSpace: 'nowrap',
                          }}
                        >
                          余波 {after} 章
                        </div>
                      </>
                    )}
                  </div>
                </div>
              )
            })}
          </div>
        </div>
      )}
    </div>
  )
}

// ================================================================
// 3. 人物出场热力矩阵
// ================================================================
export const CastHeatmap: React.FC<{
  characters: CharacterDTO[]
  totalChapters: number
  selectedId: number | null
  onSelect: (c: CharacterDTO) => void
}> = ({ characters, totalChapters, selectedId, onSelect }) => {
  const buckets = Math.min(60, Math.max(12, totalChapters))
  const step = Math.max(1, totalChapters / buckets)

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
      {characters.map(c => {
        const active = c.id === selectedId
        const set = new Set(c.appearances)
        return (
          <div
            key={c.id}
            onClick={() => onSelect(c)}
            style={{
              display: 'grid',
              gridTemplateColumns: '110px 72px 1fr 52px',
              alignItems: 'center',
              gap: 10,
              padding: '7px 10px',
              borderRadius: 8,
              background: active ? '#EEF2FF' : 'transparent',
              cursor: 'pointer',
            }}
          >
            <strong style={{ fontSize: 13.5, color: active ? '#4F46E5' : 'var(--zp-ink)', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
              {c.name}
            </strong>
            <span className="zp-tag" style={{ justifyContent: 'center' }}>{c.role}</span>
            <div style={{ display: 'grid', gridTemplateColumns: `repeat(${buckets}, 1fr)`, gap: 2, height: 14 }}>
              {Array.from({ length: buckets }).map((_, bi) => {
                const s = Math.floor(bi * step) + 1
                const e = Math.ceil((bi + 1) * step)
                let hits = 0
                for (let ch = s; ch <= e; ch++) {
                  if (set.has(ch)) hits++
                }
                const alpha = hits === 0 ? 0 : Math.min(1, 0.35 + (hits / Math.max(1, e - s + 1)) * 0.65)
                return (
                  <div
                    key={bi}
                    style={{
                      borderRadius: 2,
                      background: hits > 0 ? `rgba(79, 70, 229, ${alpha})` : '#F1F5F9',
                    }}
                  />
                )
              })}
            </div>
            <span style={{ fontSize: 12, color: 'var(--zp-ink-3)', textAlign: 'right', fontVariantNumeric: 'tabular-nums' }}>
              {c.appearanceCount}章
            </span>
          </div>
        )
      })}
    </div>
  )
}

// ================================================================
// 4. 伏笔跨度甘特图
// ================================================================
export const ThreadGantt: React.FC<{
  threads: ThreadDTO[]
  totalChapters: number
  selectedId: number | null
  onSelect: (t: ThreadDTO) => void
}> = ({ threads, totalChapters, selectedId, onSelect }) => {
  const maxCh = Math.max(1, totalChapters)
  const pos = (ch: number) => `${Math.max(1, Math.min(98, ((ch - 1) / maxCh) * 100))}%`

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
      {threads.map(t => {
        const active = t.id === selectedId
        const endNo = t.payoffNo && t.payoffNo > 0 ? t.payoffNo : maxCh
        const leftPct = Math.max(0, ((t.plantNo - 1) / maxCh) * 100)
        const rightPct = Math.min(99, ((endNo - 1) / maxCh) * 100)
        const lineColor = t.status === 'PAID_OFF' ? '#10B981' : t.status === 'ABANDONED' ? '#EF4444' : '#6366F1'

        return (
          <div
            key={t.id}
            onClick={() => onSelect(t)}
            style={{
              display: 'grid',
              gridTemplateColumns: '170px 1fr 64px',
              alignItems: 'center',
              gap: 12,
              padding: '8px 10px',
              borderRadius: 8,
              background: active ? '#EEF2FF' : 'transparent',
              cursor: 'pointer',
            }}
          >
            <div style={{ fontSize: 13.5, fontWeight: active ? 600 : 500, color: active ? '#4F46E5' : 'var(--zp-ink)', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
              {t.threadKey}
            </div>
            <div style={{ position: 'relative', height: 18 }}>
              <div style={{ position: 'absolute', left: 0, right: 0, top: 8, height: 1, background: '#E2E8F0' }} />
              <div
                style={{
                  position: 'absolute',
                  left: `${leftPct}%`,
                  width: `${Math.max(1.5, rightPct - leftPct)}%`,
                  top: 7.5,
                  height: 2,
                  background: lineColor,
                }}
              />
              <span
                title={`第${t.plantNo}章埋设`}
                style={{ position: 'absolute', left: pos(t.plantNo), top: 4, width: 8, height: 8, borderRadius: '50%', background: '#0F172A', transform: 'translateX(-50%)' }}
              />
              {(t.reminds || []).map((r, i) => (
                <span
                  key={i}
                  title={`第${r.chapterNo}章提醒：${r.desc}`}
                  style={{ position: 'absolute', left: pos(r.chapterNo), top: 5, width: 6, height: 6, borderRadius: '50%', background: '#fff', border: `1.5px solid ${lineColor}`, transform: 'translateX(-50%)' }}
                />
              ))}
              {t.status === 'PAID_OFF' && t.payoffNo ? (
                <span
                  title={`第${t.payoffNo}章回收`}
                  style={{ position: 'absolute', left: pos(t.payoffNo), top: 4, width: 9, height: 9, borderRadius: '50%', background: '#10B981', border: '1.5px solid #fff', transform: 'translateX(-50%)' }}
                />
              ) : t.status === 'ABANDONED' ? (
                <span
                  title="疑似弃坑"
                  style={{ position: 'absolute', left: `${rightPct}%`, top: -1, fontSize: 12, fontWeight: 700, color: '#EF4444', transform: 'translateX(-50%)' }}
                >
                  ?
                </span>
              ) : null}
            </div>
            <span style={{ fontSize: 12, color: 'var(--zp-ink-3)', textAlign: 'right', fontVariantNumeric: 'tabular-nums' }}>
              {t.span}章
            </span>
          </div>
        )
      })}
    </div>
  )
}
