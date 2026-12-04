import { useMemo, useRef, useState } from 'react'
import { Drawer, Button, Input, Switch, Spin } from 'antd'
import { CheckOutlined, CloseOutlined, CopyOutlined, DownloadOutlined, EditOutlined, FileTextOutlined, ReloadOutlined, SwapOutlined, ThunderboltOutlined, UploadOutlined } from '@ant-design/icons'
import type { MessageInstance } from 'antd/es/message/interface'
import { Document, Paragraph, TextRun, Packer } from 'docx'
import TaskAISettings from '../TaskAISettings'
import { splitSourceParagraphs } from '@/utils/novelTextFormat'
import { diffTraceParagraph, traceCharacterCount, type TraceRemovalMode } from '@/utils/traceRemoval'

interface TraceRemovalDrawerProps {
  open: boolean
  onOpenChange: (value: boolean) => void
  loading: boolean
  result: string
  resultComplete: boolean
  mode: TraceRemovalMode
  onModeChange: (value: TraceRemovalMode) => void
  model: string
  defaultModel: string
  templateId: number
  onModelChange: (value: string) => void
  onTemplateChange: (value: number) => void
  input: string
  onInputChange: (value: string) => void
  onStart: () => void
  onStop: () => void
  message: Pick<MessageInstance, 'success' | 'error'>
  onApply: () => void
}

export default function TraceRemovalDrawer({ open, onOpenChange, loading, result, resultComplete, mode, onModeChange, model, defaultModel, templateId, onModelChange, onTemplateChange, input, onInputChange, onStart, onStop, message, onApply }: TraceRemovalDrawerProps) {
  const [highlight, setHighlight] = useState(true)
  const [syncScroll, setSyncScroll] = useState(true)
  const [exportingWord, setExportingWord] = useState(false)
  const [editingInput, setEditingInput] = useState(false)
  const originalRef = useRef<HTMLDivElement>(null)
  const revisedRef = useRef<HTMLDivElement>(null)
  const uploadRef = useRef<HTMLInputElement>(null)
  const scrollFrame = useRef(false)
  const source = useMemo(() => splitSourceParagraphs(input), [input])
  const revised = useMemo(() => splitSourceParagraphs(result), [result])
  const diffs = useMemo(() => Array.from({ length: Math.max(source.length, revised.length) }, (_, index) =>
    revised[index] === undefined && !resultComplete ? null : diffTraceParagraph(source[index] || '', revised[index] || '')), [source, revised, resultComplete])
  const originalCount = traceCharacterCount(input)
  const resultCount = traceCharacterCount(result)
  const lengthChange = originalCount ? Math.round((resultCount / originalCount - 1) * 100) : 0
  const comparing = loading || (!!result && !editingInput)
  const canUseResult = resultComplete && !loading && !!result.trim()
  const canExportResult = !loading && !!result.trim()

  const synchronize = (from: HTMLDivElement, to: HTMLDivElement | null) => {
    if (!syncScroll || !to || scrollFrame.current) return
    scrollFrame.current = true
    const range = from.scrollHeight - from.clientHeight
    to.scrollTop = range > 0 ? (from.scrollTop / range) * (to.scrollHeight - to.clientHeight) : 0
    requestAnimationFrame(() => { scrollFrame.current = false })
  }
  const download = (blob: Blob, extension: string) => {
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `消痕正文-${mode === 'strong' ? '强力' : '普通'}.${extension}`
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
  const exportWord = async () => {
    setExportingWord(true)
    try {
      const doc = new Document({ sections: [{ children: revised.map(text => new Paragraph({ children: [new TextRun({ text: `    ${text}`, size: 24 })], spacing: { after: 200, line: 360 } })) }] })
      download(await Packer.toBlob(doc), 'docx')
    } catch { message.error('Word 导出失败，请重试') } finally { setExportingWord(false) }
  }

  return (
    <Drawer
      title={null}
      closable={false}
      aria-label="AI 消痕"
      open={open}
      onClose={() => onOpenChange(false)}
      width="min(1320px, 100vw)"
      rootClassName="trace-workbench-root"
      className="studio-task-drawer trace-workbench-drawer"
      bodyStyle={{ padding: 0, overflow: 'hidden' }}
    >
      <div className="trace-workbench">
        <div className="trace-configuration">
          <div className="trace-mode-row">
            <div className="trace-mode-switch" role="group" aria-label="消痕模式">
              <button type="button" disabled={loading} aria-pressed={mode === 'normal'} className={mode === 'normal' ? 'is-active' : ''} onClick={() => mode !== 'normal' && onModeChange('normal')}><EditOutlined />普通消痕<span>自然润色</span></button>
              <button type="button" disabled={loading} aria-pressed={mode === 'strong'} className={mode === 'strong' ? 'is-active' : ''} onClick={() => mode !== 'strong' && onModeChange('strong')}><ThunderboltOutlined />强力消痕<span>深度润色</span></button>
            </div>
            <Button type="text" className="trace-close-button" icon={<CloseOutlined />} aria-label="关闭消痕" title="关闭" onClick={() => onOpenChange(false)} />
          </div>
          <TaskAISettings
            key={mode}
            category={mode === 'strong' ? 'remove_strong' : 'remove'}
            model={model || defaultModel}
            templateId={templateId}
            onModelChange={onModelChange}
            onTemplateChange={value => onTemplateChange(value || 0)}
            disabled={loading}
            hideModel={mode === 'strong'}
            hideDescription
          />
        </div>

        <div className="trace-comparison-toolbar">
          <span className="trace-comparison-label"><SwapOutlined /> 原文与改写对照</span>
          <div className="trace-view-options">
            <label><Switch size="small" checked={highlight} onChange={setHighlight} aria-label="高亮改动" />高亮改动</label>
            <label><Switch size="small" checked={syncScroll} onChange={setSyncScroll} aria-label="同步滚动" />同步滚动</label>
          </div>
        </div>

        <div className="trace-comparison">
          <section className="trace-column trace-original">
            <div className="trace-column-heading">
              <div><span className="trace-column-dot" /><strong>原文输入</strong><span className="trace-column-count">{originalCount.toLocaleString()} 字</span></div>
              <div className="trace-column-tools">
                {!!result && <Button size="small" type="text" icon={<EditOutlined />} disabled={loading} onClick={() => setEditingInput(value => !value)}>{editingInput ? '对照' : '编辑'}</Button>}
                <Button size="small" type="text" icon={<UploadOutlined />} disabled={loading} onClick={() => uploadRef.current?.click()}>导入 TXT</Button>
                <Button size="small" type="text" disabled={loading || !input} onClick={() => onInputChange('')}>清空</Button>
              </div>
            </div>
            <input ref={uploadRef} type="file" accept=".txt,text/plain" hidden onChange={async event => {
              const file = event.target.files?.[0]
              event.target.value = ''
              if (!file) return
              try { onInputChange((await file.text()).replace(/^\uFEFF/, '')) } catch { message.error('读取文件失败，请重试') }
            }} />
            {comparing ? (
              <div ref={originalRef} className="trace-prose-scroll" tabIndex={0} aria-label="原文对照" onScroll={event => synchronize(event.currentTarget, revisedRef.current)}>
                {source.map((text, index) => <div className="trace-paragraph" key={index}><span className="trace-line-number">{index + 1}</span><p>{diffs[index] && highlight ? diffs[index]!.original.map((part, i) => <span key={i} className={part.changed ? 'trace-deleted' : undefined}>{part.text}</span>) : text}</p></div>)}
              </div>
            ) : (
              <Input.TextArea aria-label="待消痕正文" className="trace-source-input" value={input} onChange={event => onInputChange(event.target.value)} placeholder={'在这里粘贴小说正文，或导入 TXT 文件。\n\n改写完成后，可以在两侧查看文字的变化。'} spellCheck={false} />
            )}
            <div className="trace-column-footnote">{source.length} 个自然段<span>原文始终保留，确认后再替换</span></div>
          </section>

          <section className="trace-column trace-revised">
            <div className="trace-column-heading">
              <div><span className="trace-column-dot" /><strong>消痕后内容</strong>{result && <span className="trace-column-count">{resultCount.toLocaleString()} 字</span>}</div>
              <span className={`trace-result-state${loading ? ' is-loading' : ''}`}>{loading ? <><Spin size="small" /> 改写中</> : resultComplete ? <><CheckOutlined /> 已完成</> : result ? '未完成 · 内容已保留' : '等待开始'}</span>
            </div>
            {result ? (
              <div ref={revisedRef} className="trace-prose-scroll" tabIndex={0} aria-label="改写正文对照" onScroll={event => synchronize(event.currentTarget, originalRef.current)}>
                {revised.map((text, index) => <div className="trace-paragraph" key={index}><span className="trace-line-number">{index + 1}</span><p>{diffs[index] && highlight ? diffs[index]!.revised.map((part, i) => <span key={i} className={part.changed ? 'trace-added' : undefined}>{part.text}</span>) : text}</p></div>)}
                {loading && <div className="trace-next-paragraph"><Spin size="small" /> 正在优化正文表达…</div>}
              </div>
            ) : (
              <div className="trace-empty-state" role="status">
                {loading ? <Spin /> : <div className="trace-empty-paper" aria-hidden="true"><FileTextOutlined /><span /><span /><span /></div>}
                <strong>{loading ? '正在重新组织文字' : '让故事，读起来更自然'}</strong>
                <p>{loading ? '正在打磨正文表达，改写内容会实时显示在这里。' : '左侧放入原文，右侧实时查看改写。'}<br />{!loading && '每一处变化，都能对照着看。'}</p>
                {!loading && <div className="trace-diff-legend"><span><i />原文改动</span><span><i />改写内容</span></div>}
              </div>
            )}
            <div className="trace-column-footnote">改写结果预览<span>{resultComplete ? `字数变化 ${lengthChange > 0 ? '+' : ''}${lengthChange}%` : '结果不会自动覆盖正文'}</span></div>
          </section>
        </div>

        {(loading || result) && (
          <div className="trace-progress-row" aria-live="polite">
            <div className="trace-progress-copy">
              {loading ? <span className="trace-live-dot" /> : <CheckOutlined />}
              <span>{loading ? '正在改写与润色…' : resultComplete ? `改写完成 · ${resultCount.toLocaleString()} 字` : '结果未完整生成，已有内容可复制或导出'}</span>
            </div>
            <span className="trace-progress-hint">保留人物、事实与事件顺序</span>
          </div>
        )}

        <div className="trace-actions">
          <div className="trace-primary-actions">
            {loading ? <Button danger size="large" onClick={onStop}>停止生成</Button> : <Button type="primary" size="large" icon={result ? <ReloadOutlined /> : <ThunderboltOutlined />} onClick={() => { setEditingInput(false); onStart() }} disabled={!input.trim()}>{result ? '重新消痕' : '开始消痕'}</Button>}
            <span className="trace-action-caption">{mode === 'strong' ? '强力消痕' : '普通消痕'}<small>{originalCount.toLocaleString()} 字</small></span>
          </div>
          <div className="trace-export-actions">
            <Button icon={<CopyOutlined />} disabled={!canExportResult} onClick={() => navigator.clipboard.writeText(result).then(() => message.success('已复制正文')).catch(() => message.error('复制失败'))}>复制</Button>
            <Button icon={<DownloadOutlined />} disabled={!canExportResult} onClick={() => download(new Blob(['\uFEFF', result], { type: 'text/plain;charset=utf-8' }), 'txt')}>TXT</Button>
            <Button icon={<DownloadOutlined />} disabled={!canExportResult} loading={exportingWord} onClick={exportWord}>Word</Button>
            <Button className="trace-apply-button" icon={<SwapOutlined />} disabled={!canUseResult} onClick={onApply}>替换正文</Button>
          </div>
        </div>
      </div>
    </Drawer>
  )
}
