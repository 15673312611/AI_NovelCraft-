import React, { useEffect, useState } from 'react'
import { Checkbox, InputNumber, Modal, Radio, message } from 'antd'
import { ArrowDownTrayIcon } from '@heroicons/react/24/outline'
import { bdApi } from '../api'
import type { BookSummary, ExportDissectionInput } from '../types'

interface ExportModalProps {
  open: boolean
  book: BookSummary
  defaultChapterNo?: number
  onClose: () => void
}

export const ExportModal: React.FC<ExportModalProps> = ({ open, book, defaultChapterNo, onClose }) => {
  const [format, setFormat] = useState<'docx' | 'md'>('docx')
  const [chapterScope, setChapterScope] = useState<'all_marked' | 'single' | 'range'>(
    defaultChapterNo ? 'single' : 'all_marked',
  )
  const [chapterNo, setChapterNo] = useState<number>(defaultChapterNo || 1)
  const [startNo, setStartNo] = useState<number>(1)
  const [endNo, setEndNo] = useState<number>(Math.min(30, book.chapterCount || 30))

  const [includeUserMarks, setIncludeUserMarks] = useState(true)
  const [includeAIMarginalia, setIncludeAIMarginalia] = useState(true)
  const [includeAICards, setIncludeAICards] = useState(false)
  const [includeOverview, setIncludeOverview] = useState(!defaultChapterNo)
  const [includeStructure, setIncludeStructure] = useState(false)
  const [includeReports, setIncludeReports] = useState(false)
  const [proseMode, setProseMode] = useState<'excerpt' | 'full' | 'none'>('excerpt')
  const [exporting, setExporting] = useState(false)

  useEffect(() => {
    if (!open) return
    if (defaultChapterNo) {
      setChapterScope('single')
      setChapterNo(defaultChapterNo)
      setIncludeOverview(false)
    } else {
      setChapterScope('all_marked')
      setIncludeOverview(true)
    }
    setEndNo(Math.min(30, book.chapterCount || 30))
  }, [open, defaultChapterNo, book.chapterCount])

  const handleExport = async () => {
    if (!includeOverview && !includeStructure && !includeUserMarks && !includeAIMarginalia && !includeAICards && !includeReports) {
      message.warning('请至少勾选一项要导出的内容')
      return
    }
    setExporting(true)
    try {
      const payload: ExportDissectionInput = {
        format,
        chapterScope,
        chapterNo: chapterScope === 'single' ? chapterNo : undefined,
        startNo: chapterScope === 'range' ? startNo : undefined,
        endNo: chapterScope === 'range' ? endNo : undefined,
        includeOverview,
        includeStructure,
        includeUserMarks,
        includeAIMarginalia,
        includeAICards,
        includeReports,
        proseMode,
      }
      await bdApi.exportBook(book.id, payload, book.title)
      message.success(`已导出 ${format === 'docx' ? 'Word 文档 (.docx)' : 'Markdown (.md)'}`)
      onClose()
    } catch (e: any) {
      message.error(e?.message || '导出失败')
    } finally {
      setExporting(false)
    }
  }

  return (
    <Modal
      open={open}
      onCancel={onClose}
      footer={null}
      width={620}
      destroyOnClose
      title={<span style={{ fontSize: 16, fontWeight: 700 }}>导出拆书文档 · 《{book.title}》</span>}
    >
      <div className="zp-root" style={{ display: 'flex', flexDirection: 'column', gap: 18, paddingTop: 8 }}>
        {/* 1. 导出格式 */}
        <div>
          <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 8 }}>1. 选择文件格式</div>
          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
            {[
              { key: 'docx' as const, title: 'Word 文档（.docx）', desc: '自动排版，绿色区分我的标记、蓝色区分 AI 批注，Word / WPS 直接打开' },
              { key: 'md' as const, title: 'Markdown（.md）', desc: '纯文本标记，适合直接导入 Notion、Obsidian、飞书文档' },
            ].map(item => {
              const active = format === item.key
              return (
                <div
                  key={item.key}
                  onClick={() => setFormat(item.key)}
                  style={{
                    padding: '12px 14px',
                    borderRadius: 10,
                    border: active ? '1.5px solid var(--zp-zhu)' : '1px solid var(--zp-line)',
                    background: active ? '#F5F7FF' : '#FFFFFF',
                    cursor: 'pointer',
                  }}
                >
                  <div style={{ fontWeight: 600, fontSize: 13.5, color: active ? 'var(--zp-zhu)' : 'var(--zp-ink)' }}>{item.title}</div>
                  <div style={{ fontSize: 12, color: 'var(--zp-ink-3)', marginTop: 3, lineHeight: 1.5 }}>{item.desc}</div>
                </div>
              )
            })}
          </div>
        </div>

        {/* 2. 自由勾选导出内容 */}
        <div>
          <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 8 }}>2. 选择要导出的内容（可自由组合）</div>
          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10, padding: '14px 16px', borderRadius: 10, background: '#F8FAFC', border: '1px solid #EEF2F6' }}>
            <Checkbox checked={includeUserMarks} onChange={e => setIncludeUserMarks(e.target.checked)}>
              <span style={{ fontWeight: 600, color: '#047857' }}>我的手动拆书标记与笔记</span>
            </Checkbox>
            <Checkbox checked={includeAIMarginalia} onChange={e => setIncludeAIMarginalia(e.target.checked)}>
              <span style={{ fontWeight: 600, color: '#4338CA' }}>AI 段落精拆批注</span>
            </Checkbox>
            <Checkbox checked={includeAICards} onChange={e => setIncludeAICards(e.target.checked)}>
              AI 逐章结构卡与 6 组精析
            </Checkbox>
            <Checkbox checked={includeOverview} onChange={e => setIncludeOverview(e.target.checked)}>
              全书概览（DNA + 黄金三章 + 避坑）
            </Checkbox>
            <Checkbox checked={includeStructure} onChange={e => setIncludeStructure(e.target.checked)}>
              剧情弧、爽点链路与伏笔清单
            </Checkbox>
            <Checkbox checked={includeReports} onChange={e => setIncludeReports(e.target.checked)}>
              已生成的专题深度报告
            </Checkbox>
          </div>
        </div>

        {/* 3. 章节范围与原文方式 */}
        {(includeUserMarks || includeAIMarginalia || includeAICards) && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div>
              <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 8 }}>3. 章节范围</div>
              <Radio.Group value={chapterScope} onChange={e => setChapterScope(e.target.value)} style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                <Radio value="all_marked">仅导出有标记或已拆解的章节（自动跳过空白章）</Radio>
                <Radio value="single">
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                    仅导出单章：第
                    <InputNumber
                      size="small"
                      min={1}
                      max={book.chapterCount}
                      value={chapterNo}
                      onChange={v => { setChapterScope('single'); setChapterNo(Number(v) || 1) }}
                      style={{ width: 70 }}
                    />
                    章
                  </span>
                </Radio>
                <Radio value="range">
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                    指定范围：第
                    <InputNumber
                      size="small"
                      min={1}
                      max={book.chapterCount}
                      value={startNo}
                      onChange={v => { setChapterScope('range'); setStartNo(Number(v) || 1) }}
                      style={{ width: 70 }}
                    />
                    至
                    <InputNumber
                      size="small"
                      min={startNo}
                      max={book.chapterCount}
                      value={endNo}
                      onChange={v => { setChapterScope('range'); setEndNo(Number(v) || startNo) }}
                      style={{ width: 70 }}
                    />
                    章
                  </span>
                </Radio>
              </Radio.Group>
            </div>

            <div>
              <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 6 }}>原文附带方式</div>
              <div className="zp-segmented">
                <button type="button" className={proseMode === 'excerpt' ? 'active' : ''} onClick={() => setProseMode('excerpt')}>
                  仅附带批注对应的原文摘录（推荐）
                </button>
                <button type="button" className={proseMode === 'full' ? 'active' : ''} onClick={() => setProseMode('full')}>
                  附带完整正文
                </button>
                <button type="button" className={proseMode === 'none' ? 'active' : ''} onClick={() => setProseMode('none')}>
                  不附原文
                </button>
              </div>
            </div>
          </div>
        )}

        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10, paddingTop: 6, borderTop: '1px solid #F1F5F9' }}>
          <button type="button" className="zp-btn" onClick={onClose}>取消</button>
          <button type="button" className="zp-btn zp-btn-primary" disabled={exporting} onClick={() => void handleExport()}>
            <ArrowDownTrayIcon style={{ width: 15, height: 15 }} />
            {exporting ? '正在生成文档…' : `导出 .${format} 文档`}
          </button>
        </div>
      </div>
    </Modal>
  )
}
