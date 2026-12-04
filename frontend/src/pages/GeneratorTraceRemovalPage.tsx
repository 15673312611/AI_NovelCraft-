import { useEffect, useMemo, useRef, useState } from 'react'
import { App, Button, Input, Spin, Switch } from 'antd'
import {
  ArrowLeftOutlined,
  CheckOutlined,
  CloseOutlined,
  CopyOutlined,
  DownloadOutlined,
  EditOutlined,
  FileTextOutlined,
  ReloadOutlined,
  SwapOutlined,
  ThunderboltOutlined,
  UploadOutlined,
} from '@ant-design/icons'
import { Document, Paragraph, Packer, TextRun } from 'docx'
import { useNavigate } from 'react-router-dom'
import TaskAISettings from '@/components/writing/TaskAISettings'
import { diffTraceParagraph, readTraceRemovalStream, traceCharacterCount } from '@/utils/traceRemoval'
import { splitSourceParagraphs } from '@/utils/novelTextFormat'
import './GeneratorTraceRemovalPage.css'

const DRAFT_KEY = 'novel-generator-trace-removal-draft'

export default function GeneratorTraceRemovalPage() {
  const navigate = useNavigate()
  const { message } = App.useApp()
  const [input, setInput] = useState('')
  const [result, setResult] = useState('')
  const [complete, setComplete] = useState(false)
  const [loading, setLoading] = useState(false)
  const [model, setModel] = useState('')
  const [templateId, setTemplateId] = useState(0)
  const [highlight, setHighlight] = useState(true)
  const [syncScroll, setSyncScroll] = useState(true)
  const [largeText, setLargeText] = useState(false)
  const [editingInput, setEditingInput] = useState(false)
  const [exportingWord, setExportingWord] = useState(false)
  const originalRef = useRef<HTMLDivElement>(null)
  const revisedRef = useRef<HTMLDivElement>(null)
  const uploadRef = useRef<HTMLInputElement>(null)
  const abortRef = useRef<AbortController | null>(null)
  const scrollFrame = useRef(false)

  useEffect(() => {
    try {
      const draft = JSON.parse(localStorage.getItem(DRAFT_KEY) || '{}')
      if (typeof draft.input === 'string') setInput(draft.input)
      if (typeof draft.result === 'string') setResult(draft.result)
      if (typeof draft.complete === 'boolean') setComplete(draft.complete)
      if (typeof draft.model === 'string') setModel(draft.model)
      if (Number.isInteger(draft.templateId)) setTemplateId(draft.templateId)
    } catch { /* 忽略旧版本缓存 */ }
  }, [])

  useEffect(() => {
    const timer = window.setTimeout(() => {
      localStorage.setItem(DRAFT_KEY, JSON.stringify({ input, result, complete, model, templateId }))
    }, 300)
    return () => window.clearTimeout(timer)
  }, [input, result, complete, model, templateId])

  const source = useMemo(() => splitSourceParagraphs(input), [input])
  const revised = useMemo(() => splitSourceParagraphs(result), [result])
  const diffs = useMemo(() => Array.from({ length: Math.max(source.length, revised.length) }, (_, index) =>
    revised[index] === undefined && !complete ? null : diffTraceParagraph(source[index] || '', revised[index] || '')), [source, revised, complete])
  const originalCount = traceCharacterCount(input)
  const resultCount = traceCharacterCount(result)
  const lengthChange = originalCount ? Math.round((resultCount / originalCount - 1) * 100) : 0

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
    link.download = `小说AI消痕-强力.${extension}`
    link.click()
    window.setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  const exportWord = async () => {
    setExportingWord(true)
    try {
      const doc = new Document({ sections: [{ children: revised.map(text => new Paragraph({ children: [new TextRun({ text: `    ${text}`, size: 24 })], spacing: { after: 200, line: 360 } })) }] })
      download(await Packer.toBlob(doc), 'docx')
    } catch { message.error('Word 导出失败，请重试') } finally { setExportingWord(false) }
  }

  const start = async () => {
    if (loading || !input.trim()) {
      if (!input.trim()) message.warning('请先粘贴需要消痕的正文')
      return
    }
    const controller = new AbortController()
    abortRef.current = controller
    setLoading(true)
    setComplete(false)
    setEditingInput(false)
    try {
      const token = localStorage.getItem('token')
      const response = await fetch('/api/ai/remove-trace-stream', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
        body: JSON.stringify({ content: input, model, taskPromptTemplateId: templateId, traceMode: 'strong', outputFormat: 'jsonl' }),
        signal: controller.signal,
      })
      if (!response.ok) throw new Error(`请求失败（${response.status}）`)
      await readTraceRemovalStream(response, 'strong', input, update => {
        if (!controller.signal.aborted) setResult(update.content)
      })
      if (!controller.signal.aborted) { setComplete(true); message.success('强力消痕完成') }
    } catch (error: unknown) {
      const err = error as { name?: string; message?: string } | null
      if (err?.name !== 'AbortError') message.error(err?.message || '消痕失败，请稍后重试')
    } finally {
      if (abortRef.current === controller) { abortRef.current = null; setLoading(false) }
    }
  }

  const stop = () => { abortRef.current?.abort(); setLoading(false) }
  const canExport = !!result.trim() && !loading

  return (
    <div className="generator-trace-page">
      <header className="generator-trace-header">
        <div className="generator-trace-heading">
          <button type="button" className="generator-trace-back" onClick={() => navigate('/ai-generators')}>
            <ArrowLeftOutlined />
            <span>返回工具工坊</span>
          </button>
          <div className="generator-trace-title-row">
            <span className="generator-trace-mark" aria-hidden="true">
              <ThunderboltOutlined />
            </span>
            <div className="generator-trace-title-copy">
              <div className="generator-trace-title-line">
                <h1>小说 AI 消痕</h1>
                <span className="generator-trace-badge">强力精修</span>
              </div>
              <p>深度重构句式与叙事节奏，淡化 AI 表达痕迹，忠实保留人物、设定与情节脉络。</p>
            </div>
          </div>
        </div>

        <aside className="generator-trace-mode" aria-label="引擎特性">
          <span className="generator-trace-mode-icon" aria-hidden="true">
            <SwapOutlined />
          </span>
          <div className="generator-trace-mode-copy">
            <strong>双栏逐段对照 · 全文校对</strong>
            <span>保留原意 · 句式打散 · 段落对齐 · 一键导出</span>
          </div>
        </aside>
      </header>

      <main className="generator-trace-main">
        <div className="generator-trace-topbar">
          <section className="generator-trace-settings">
            <TaskAISettings
              category="remove_strong"
              model={model}
              templateId={templateId}
              onModelChange={setModel}
              onTemplateChange={value => setTemplateId(value || 0)}
              disabled={loading}
              hideModel
              hideDescription
            />
          </section>

          <div className="generator-trace-toolbar">
            <div className={`generator-trace-legend${highlight ? '' : ' is-muted'}`} aria-label="改动颜色说明">
              <span className="generator-trace-legend-item is-del"><i />删改</span>
              <span className="generator-trace-legend-item is-add"><i />新增</span>
            </div>

            <div className="generator-trace-toggles">
              <div className="generator-trace-size-switch" role="group" aria-label="正文字号">
                <button
                  type="button"
                  className={!largeText ? 'is-active' : ''}
                  onClick={() => setLargeText(false)}
                >
                  标准
                </button>
                <button
                  type="button"
                  className={largeText ? 'is-active' : ''}
                  onClick={() => setLargeText(true)}
                >
                  舒适大字
                </button>
              </div>
              <label className="generator-trace-switch-pill">
                <Switch size="small" checked={highlight} onChange={setHighlight} />
                <span>高亮改动</span>
              </label>
              <label className="generator-trace-switch-pill">
                <Switch size="small" checked={syncScroll} onChange={setSyncScroll} />
                <span>同步滚动</span>
              </label>
            </div>
          </div>
        </div>

        <div className={`generator-trace-comparison${largeText ? ' is-large-text' : ''}`}>
          <section className="generator-trace-column generator-trace-original">
            <div className="generator-trace-column-head">
              <div className="generator-trace-column-title">
                <i className="generator-trace-dot" aria-hidden="true" />
                <strong>原文输入</strong>
                <span className="generator-trace-count">{originalCount.toLocaleString()} 字</span>
              </div>
              <div className="generator-trace-tools">
                <Button size="small" type="text" icon={<UploadOutlined />} disabled={loading} onClick={() => uploadRef.current?.click()}>
                  导入 TXT
                </Button>
                <Button size="small" type="text" disabled={loading || !input} onClick={() => { setInput(''); setResult(''); setComplete(false) }}>
                  清空
                </Button>
                {result && (
                  <Button
                    size="small"
                    type="text"
                    className={editingInput ? 'is-active-tool' : ''}
                    icon={editingInput ? <SwapOutlined /> : <EditOutlined />}
                    disabled={loading}
                    onClick={() => setEditingInput(value => !value)}
                  >
                    {editingInput ? '查看对照' : '编辑原文'}
                  </Button>
                )}
              </div>
            </div>

            <input
              ref={uploadRef}
              type="file"
              accept=".txt,text/plain"
              hidden
              onChange={async event => {
                const file = event.target.files?.[0]
                event.target.value = ''
                if (!file) return
                try {
                  setInput((await file.text()).replace(/^\uFEFF/, ''))
                  setResult('')
                  setComplete(false)
                } catch {
                  message.error('读取文件失败，请重试')
                }
              }}
            />

            {result && !editingInput ? (
              <div
                ref={originalRef}
                className="generator-trace-scroll"
                onScroll={event => synchronize(event.currentTarget, revisedRef.current)}
              >
                {source.map((text, index) => {
                  const diff = diffs[index]
                  return (
                    <div className="generator-trace-paragraph" key={index}>
                      <span>{index + 1}</span>
                      <p>
                        {diff && highlight
                          ? diff.original.map((part, i) => (
                            <em className={part.changed ? 'deleted' : ''} key={i}>{part.text}</em>
                          ))
                          : text}
                      </p>
                    </div>
                  )
                })}
              </div>
            ) : (
              <Input.TextArea
                className="generator-trace-input"
                value={input}
                onChange={event => {
                  setInput(event.target.value)
                  if (result) {
                    setResult('')
                    setComplete(false)
                  }
                }}
                placeholder={'在这里粘贴需要消痕的小说正文，或点击右上角「导入 TXT」上传文件。\n\n系统将保留原文段落结构与人物设定，改写后可在两侧逐段对照审阅。'}
                spellCheck={false}
              />
            )}

            <footer>
              <span>共 {source.length} 个自然段</span>
              <span>原文始终安全保留</span>
            </footer>
          </section>

          <section className="generator-trace-column generator-trace-revised">
            <div className="generator-trace-column-head">
              <div className="generator-trace-column-title">
                <i className={`generator-trace-dot${loading ? ' is-pulsing' : ''}`} aria-hidden="true" />
                <strong>消痕后内容</strong>
                {result && <span className="generator-trace-count is-revised">{resultCount.toLocaleString()} 字</span>}
                {complete && originalCount > 0 && (
                  <span className={`generator-trace-delta${lengthChange > 0 ? ' is-up' : lengthChange < 0 ? ' is-down' : ''}`}>
                    {lengthChange > 0 ? `+${lengthChange}%` : `${lengthChange}%`}
                  </span>
                )}
              </div>
              <span className={`generator-trace-status${loading ? ' is-loading' : complete ? ' is-complete' : result ? ' is-partial' : ''}`}>
                {loading
                  ? <><Spin size="small" /> {revised.length > 0 ? `改写中 (${revised.length}/${Math.max(source.length, revised.length)})` : '正在重塑'}</>
                  : complete
                    ? <><CheckOutlined /> 已完成</>
                    : result
                      ? '部分结果已保留'
                      : '等待开始'}
              </span>
            </div>

            {result ? (
              <div
                ref={revisedRef}
                className="generator-trace-scroll"
                onScroll={event => synchronize(event.currentTarget, originalRef.current)}
              >
                {revised.map((text, index) => {
                  const diff = diffs[index]
                  return (
                    <div className="generator-trace-paragraph" key={index}>
                      <span>{index + 1}</span>
                      <p>
                        {diff && highlight
                          ? diff.revised.map((part, i) => (
                            <em className={part.changed ? 'added' : ''} key={i}>{part.text}</em>
                          ))
                          : text}
                      </p>
                    </div>
                  )
                })}
                {loading && (
                  <div className="generator-trace-streaming-tip">
                    <Spin size="small" />
                    <span>正在继续润色后续段落…</span>
                  </div>
                )}
              </div>
            ) : loading ? (
              <div className="generator-trace-loading-state" role="status">
                <div className="generator-trace-loading-orb" aria-hidden="true">
                  <ThunderboltOutlined />
                </div>
                <strong>正在深度重塑正文表达…</strong>
                <p>AI 正在逐段剥离模板化措辞与机械句式，首段完成后将实时呈现在此处。</p>
                <div className="generator-trace-skeleton" aria-hidden="true">
                  <span />
                  <span />
                  <span />
                </div>
              </div>
            ) : (
              <div className="generator-trace-empty">
                <div className="generator-trace-empty-paper" aria-hidden="true">
                  <FileTextOutlined />
                  <span />
                  <span />
                  <span />
                </div>
                <strong>让故事读起来更自然</strong>
                <p>在左侧放入正文并点击「开始消痕」，改写结果将在此逐段呈现，支持差异对照与一键导出。</p>
                <div className="generator-trace-empty-legend">
                  <span><i className="is-del" />原文删改</span>
                  <span><i className="is-add" />润色新增</span>
                </div>
              </div>
            )}

            <footer>
              <span>精修结果预览</span>
              <span>
                {loading
                  ? `已返回 ${revised.length} / ${source.length} 段`
                  : complete
                    ? `字数变化 ${lengthChange > 0 ? '+' : ''}${lengthChange}%`
                    : '结果不会自动覆盖原文'}
              </span>
            </footer>
          </section>
        </div>

        <div className="generator-trace-actions">
          <div className="generator-trace-start">
            {loading ? (
              <Button
                danger
                size="large"
                className="generator-trace-stop-btn"
                icon={<CloseOutlined />}
                onClick={stop}
              >
                停止生成
              </Button>
            ) : (
              <Button
                type="primary"
                size="large"
                className="generator-trace-primary-btn"
                icon={result ? <ReloadOutlined /> : <ThunderboltOutlined />}
                disabled={!input.trim()}
                onClick={start}
              >
                {result ? '重新消痕' : '开始消痕'}
              </Button>
            )}
            <div className={`generator-trace-meta${loading ? ' is-loading' : complete ? ' is-complete' : ''}`}>
              <i aria-hidden="true" />
              <span>
                {loading
                  ? `强力消痕进行中 · 已完成 ${revised.length}/${source.length} 段`
                  : complete
                    ? `精修完成 · 共 ${resultCount.toLocaleString()} 字（${revised.length} 段）`
                    : `强力消痕 · ${originalCount.toLocaleString()} 字 · ${source.length} 段`}
              </span>
            </div>
          </div>

          <div className="generator-trace-exports">
            <Button
              icon={<CopyOutlined />}
              disabled={!canExport}
              onClick={() => navigator.clipboard.writeText(result).then(() => message.success('已复制正文')).catch(() => message.error('复制失败'))}
            >
              复制正文
            </Button>
            <Button
              icon={<DownloadOutlined />}
              disabled={!canExport}
              onClick={() => download(new Blob(['\uFEFF', result], { type: 'text/plain;charset=utf-8' }), 'txt')}
            >
              导出 TXT
            </Button>
            <Button
              icon={<DownloadOutlined />}
              disabled={!canExport}
              loading={exportingWord}
              onClick={exportWord}
            >
              导出 Word
            </Button>
          </div>
        </div>
      </main>
    </div>
  )
}
