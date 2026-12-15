import React, { useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Input, Select, message } from 'antd'
import { MagnifyingGlassIcon } from '@heroicons/react/24/outline'
import { bdApi } from '../api'
import { CastHeatmap, ThreadGantt } from '../components/charts'
import { EmptyEditorial } from '../components/shared'
import { useDissectionModels } from '../hooks/useModels'
import type { CastDTO, CharacterDTO, ThreadDTO } from '../types'
import { ExploreSubBar, useWorkspace } from './WorkspaceLayout'

// ================================================================
// 人物与设定页（/book-dissection/:bookId/cast）
// ================================================================
export const CastPage: React.FC = () => {
  const { book, dataVersion, jumpToChapter, openPlanModal } = useWorkspace()
  const navigate = useNavigate()
  const { preferredModel } = useDissectionModels()

  const [tab, setTab] = useState<'characters' | 'settings'>('characters')
  const [data, setData] = useState<CastDTO | null>(null)
  const [search, setSearch] = useState('')
  const [selectedChar, setSelectedChar] = useState<CharacterDTO | null>(null)
  const [extracting, setExtracting] = useState(false)

  useEffect(() => {
    if (!book) return
    bdApi.getCast(book.id).then(res => {
      setData(res)
      if (res.characters.length > 0 && !selectedChar) {
        setSelectedChar(res.characters[0])
      }
    }).catch(() => {})
  }, [book?.id, dataVersion])

  if (!book) return null
  const characters = useMemo(() => {
    const q = search.trim().toLowerCase()
    return (data?.characters || []).filter(c => !q || c.name.toLowerCase().includes(q) || c.role.toLowerCase().includes(q))
  }, [data?.characters, search])

  const settings = useMemo(() => {
    const q = search.trim().toLowerCase()
    return (data?.settings || []).filter(s => !q || s.name.toLowerCase().includes(q) || s.category.toLowerCase().includes(q) || s.description.toLowerCase().includes(q))
  }, [data?.settings, search])

  if (data && data.characters.length === 0 && data.settings.length === 0) {
    return (
      <div className="zp-container">
        <ExploreSubBar active="cast" />
        <EmptyEditorial
          title="人物谱与世界设定尚未生成"
          description="拆书任务完成后，这里将呈现人物出场热力图、关系演变时间线与世界观规则集。"
          action={<button type="button" className="zp-btn zp-btn-primary" onClick={openPlanModal}>开始拆解</button>}
        />
      </div>
    )
  }

  const handleExtract = async (type: 'character' | 'golden_finger', name: string, sourceData: Record<string, any>) => {
    setExtracting(true)
    try {
      await bdApi.extractTemplate(book.id, { type, name, sourceData, modelId: preferredModel })
      message.success('已提炼去原作化模板')
      navigate(`/book-dissection/${book.id}/take`)
    } catch (e: any) {
      message.error(e?.message || '提炼失败')
    } finally {
      setExtracting(false)
    }
  }

  const curChar = selectedChar || characters[0] || null

  return (
    <div className="zp-container">
      <ExploreSubBar active="cast" />
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 12 }}>
        <div className="zp-segmented">
          <button type="button" className={tab === 'characters' ? 'active' : ''} onClick={() => setTab('characters')}>
            人物谱 ({data?.characters.length ?? 0})
          </button>
          <button type="button" className={tab === 'settings' ? 'active' : ''} onClick={() => setTab('settings')}>
            世界设定 ({data?.settings.length ?? 0})
          </button>
        </div>
        <Input
          allowClear
          prefix={<MagnifyingGlassIcon style={{ width: 14, height: 14, color: 'var(--zp-ink-3)' }} />}
          placeholder={tab === 'characters' ? '搜索人物姓名或角色定位…' : '搜索设定名称或类别…'}
          value={search}
          onChange={e => setSearch(e.target.value)}
          style={{ width: 240 }}
        />
      </div>

      {tab === 'characters' ? (
        <>
          <section className="zp-card">
            <div className="zp-section-title">
              <span>全书出场热力矩阵（第 1 – {data?.totalChapters || book.chapterCount} 章）</span>
              <span style={{ fontSize: 12, color: 'var(--zp-ink-3)' }}>点击人物查看档案与关系演变</span>
            </div>
            <CastHeatmap
              characters={characters}
              totalChapters={data?.totalChapters || book.chapterCount}
              selectedId={curChar?.id ?? null}
              onSelect={setSelectedChar}
            />
          </section>

          {curChar && (
            <div className="zp-two-col">
              <section className="zp-card" style={{ display: 'flex', flexDirection: 'column', gap: 10, fontSize: 13.5 }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                  <div>
                    <strong style={{ fontSize: 17, fontFamily: 'var(--zp-font-serif)' }}>{curChar.name}</strong>
                    <span className="zp-tag zp-tag-zhu" style={{ marginLeft: 8 }}>{curChar.role}</span>
                    {curChar.aliases?.length > 0 && (
                      <span style={{ marginLeft: 8, fontSize: 12, color: 'var(--zp-ink-3)' }}>别名：{curChar.aliases.join(' / ')}</span>
                    )}
                  </div>
                  <button
                    type="button"
                    className="zp-btn zp-btn-sm"
                    disabled={extracting}
                    onClick={() => void handleExtract('character', `${curChar.role}人设模板`, curChar as any)}
                  >
                    提取为人设模板
                  </button>
                </div>
                <div><strong style={{ color: 'var(--zp-ink-2)' }}>想要什么：</strong>{curChar.profile?.desire || '—'}</div>
                <div><strong style={{ color: 'var(--zp-ink-2)' }}>害怕失去：</strong>{curChar.profile?.fear || '—'}</div>
                <div><strong style={{ color: 'var(--zp-ink-2)' }}>核心误判：</strong>{curChar.profile?.misjudgment || '—'}</div>
                <div><strong style={{ color: 'var(--zp-ink-2)' }}>成长弧光：</strong>{curChar.profile?.arc || '—'}</div>
                <div><strong style={{ color: 'var(--zp-ink-2)' }}>叙事功能：</strong>{curChar.profile?.function || '—'}</div>
              </section>

              <section className="zp-card">
                <div className="zp-section-title"><span>关系演变时间线</span></div>
                {curChar.relations?.length > 0 ? (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                    {curChar.relations.map((r, i) => (
                      <div key={i} style={{ display: 'flex', gap: 10, fontSize: 13 }}>
                        <button type="button" className="zp-anchor" style={{ flexShrink: 0 }} onClick={() => jumpToChapter(r.chapterNo)}>
                          第{r.chapterNo}章
                        </button>
                        <div>
                          <strong>对 {r.target}：</strong>
                          <span style={{ color: 'var(--zp-ink-2)' }}>{r.change}</span>
                        </div>
                      </div>
                    ))}
                  </div>
                ) : (
                  <div style={{ fontSize: 13, color: 'var(--zp-ink-3)' }}>暂无记录的关系演变节点</div>
                )}
              </section>
            </div>
          )}
        </>
      ) : (
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(320px, 1fr))', gap: 16 }}>
          {settings.map(st => (
            <div key={st.id} className="zp-card" style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <strong style={{ fontSize: 14.5 }}>{st.name}</strong>
                <span className="zp-tag">{st.category}</span>
              </div>
              <div style={{ fontSize: 13, color: 'var(--zp-ink-2)', lineHeight: 1.65 }}>{st.description}</div>
              {st.constraintNote && (
                <div style={{ fontSize: 12.5, padding: '6px 10px', borderRadius: 6, background: 'var(--zp-paper)', color: 'var(--zp-ink)' }}>
                  剧情作用：{st.constraintNote}
                </div>
              )}
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginTop: 'auto', paddingTop: 6 }}>
                <button type="button" className="zp-anchor" style={{ fontSize: 12 }} onClick={() => jumpToChapter(st.firstChapterNo)}>
                  首次出现：第{st.firstChapterNo}章
                </button>
                {st.category.includes('金手指') && (
                  <button
                    type="button"
                    className="zp-btn zp-btn-sm"
                    disabled={extracting}
                    onClick={() => void handleExtract('golden_finger', `${st.name}·金手指模板`, st as any)}
                  >
                    提取金手指模板
                  </button>
                )}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

// ================================================================
// 伏笔甘特图页（/book-dissection/:bookId/threads）
// ================================================================
export const ThreadsPage: React.FC = () => {
  const { book, dataVersion, jumpToChapter, openPlanModal } = useWorkspace()
  const [threads, setThreads] = useState<ThreadDTO[]>([])
  const [statusFilter, setStatusFilter] = useState<'ALL' | 'PAID_OFF' | 'OPEN' | 'ABANDONED'>('ALL')
  const [sortBy, setSortBy] = useState<'plant' | 'span' | 'reminds'>('plant')
  const [selected, setSelected] = useState<ThreadDTO | null>(null)

  useEffect(() => {
    if (!book) return
    bdApi.getThreads(book.id).then(list => {
      setThreads(list)
      if (list.length > 0 && !selected) setSelected(list[0])
    }).catch(() => {})
  }, [book?.id, dataVersion])

  const filtered = useMemo(() => {
    const list = threads.filter(t => statusFilter === 'ALL' || t.status === statusFilter)
    return [...list].sort((a, b) => {
      if (sortBy === 'span') return b.span - a.span
      if (sortBy === 'reminds') return (b.reminds?.length || 0) - (a.reminds?.length || 0)
      return a.plantNo - b.plantNo
    })
  }, [threads, statusFilter, sortBy])

  if (!book) return null
  if (threads.length === 0) {
    return (
      <div className="zp-container">
        <ExploreSubBar active="threads" />
        <EmptyEditorial
          title="尚未识别到跨章伏笔链"
          description="拆解完成后，系统会自动归并各章的伏笔埋设、提醒与回收记录，并标记疑似弃坑的伏笔。"
          action={<button type="button" className="zp-btn zp-btn-primary" onClick={openPlanModal}>开始拆解</button>}
        />
      </div>
    )
  }

  const counts = {
    all: threads.length,
    paid: threads.filter(t => t.status === 'PAID_OFF').length,
    open: threads.filter(t => t.status === 'OPEN').length,
    abandoned: threads.filter(t => t.status === 'ABANDONED').length,
  }
  const cur = selected || filtered[0] || null

  return (
    <div className="zp-container">
      <ExploreSubBar active="threads" />
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 12 }}>
        <div className="zp-segmented">
          <button type="button" className={statusFilter === 'ALL' ? 'active' : ''} onClick={() => setStatusFilter('ALL')}>全部 ({counts.all})</button>
          <button type="button" className={statusFilter === 'PAID_OFF' ? 'active' : ''} onClick={() => setStatusFilter('PAID_OFF')}>已回收 ({counts.paid})</button>
          <button type="button" className={statusFilter === 'OPEN' ? 'active' : ''} onClick={() => setStatusFilter('OPEN')}>进行中 ({counts.open})</button>
          <button type="button" className={statusFilter === 'ABANDONED' ? 'active' : ''} onClick={() => setStatusFilter('ABANDONED')}>疑似弃坑 ({counts.abandoned})</button>
        </div>

        <Select
          size="small"
          value={sortBy}
          onChange={setSortBy}
          options={[
            { value: 'plant', label: '按埋设章排序' },
            { value: 'span', label: '按跨度从长到短' },
            { value: 'reminds', label: '按提醒次数排序' },
          ]}
          style={{ width: 150 }}
        />
      </div>

      <section className="zp-card">
        <div className="zp-section-title">
          <span>伏笔跨度甘特图</span>
          <span style={{ fontSize: 12, color: 'var(--zp-ink-3)' }}>● 埋设 · ◦ 提醒 · 绿点回收 · 朱砂 ? 疑似弃坑</span>
        </div>
        <ThreadGantt
          threads={filtered}
          totalChapters={book.chapterCount}
          selectedId={cur?.id ?? null}
          onSelect={setSelected}
        />
      </section>

      {cur && (
        <section className="zp-card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
            <strong style={{ fontSize: 16, fontFamily: 'var(--zp-font-serif)' }}>{cur.threadKey}</strong>
            <span className="zp-tag">{cur.category}</span>
            <span className={`zp-tag ${cur.status === 'PAID_OFF' ? 'zp-tag-ok' : cur.status === 'ABANDONED' ? 'zp-tag-zhu' : ''}`}>
              {cur.status === 'PAID_OFF' ? '已回收' : cur.status === 'ABANDONED' ? '疑似弃坑' : '进行中'}
            </span>
            <span style={{ fontSize: 12.5, color: 'var(--zp-ink-3)' }}>
              跨度 {cur.span} 章 · 中途提醒 {cur.reminds?.length || 0} 次
            </span>
          </div>

          <div style={{ display: 'flex', flexDirection: 'column', gap: 8, fontSize: 13.5 }}>
            <div>
              <strong>埋设</strong>{' '}
              <button type="button" className="zp-anchor" onClick={() => jumpToChapter(cur.plantNo)}>第{cur.plantNo}章</button>
              <span style={{ marginLeft: 8, color: 'var(--zp-ink-2)' }}>{cur.plantDesc}</span>
            </div>
            {(cur.reminds || []).map((r, i) => (
              <div key={i} style={{ paddingLeft: 14 }}>
                <span style={{ color: 'var(--zp-ink-3)' }}>◦ 提醒</span>{' '}
                <button type="button" className="zp-anchor" onClick={() => jumpToChapter(r.chapterNo)}>第{r.chapterNo}章</button>
                <span style={{ marginLeft: 8, color: 'var(--zp-ink-2)' }}>{r.desc}</span>
              </div>
            ))}
            {cur.payoffNo ? (
              <div>
                <strong style={{ color: 'var(--zp-data-ok)' }}>回收</strong>{' '}
                <button type="button" className="zp-anchor" onClick={() => jumpToChapter(cur.payoffNo!)}>第{cur.payoffNo}章</button>
                <span style={{ marginLeft: 8, color: 'var(--zp-ink-2)' }}>{cur.payoffDesc}</span>
              </div>
            ) : null}
          </div>

          {cur.techniqueNote && (
            <div style={{ padding: '8px 12px', borderRadius: 6, background: 'var(--zp-paper)', fontSize: 13, color: 'var(--zp-ink)' }}>
              <strong style={{ color: 'var(--zp-zhu)' }}>埋收手法点评：</strong>
              {cur.techniqueNote}
            </div>
          )}
        </section>
      )}
    </div>
  )
}
