import { useEffect, useState, useRef } from 'react'
import { Alert, message } from 'antd'
import creditService, { type AIModel } from '@/services/creditService'
import { getUserCustomTemplates, getWritingStyleTemplates, type PromptTemplate } from '@/services/promptTemplateService'

interface Props {
  category: string
  model: string
  templateId?: number
  onModelChange: (value: string) => void
  onTemplateChange: (value?: number) => void
  disabled?: boolean
  hideDescription?: boolean
  hideModel?: boolean
}

const FALLBACK_MODELS: AIModel[] = [
  { id: 11, displayName: 'deepseek-v4-pro', available: true, isDefault: false, maxTokens: 8192, inputPricePer1k: 0, outputPricePer1k: 0, costMultiplier: 1 },
  { id: 14, displayName: 'deepseek-v4-flash', available: true, isDefault: false, maxTokens: 8192, inputPricePer1k: 0, outputPricePer1k: 0, costMultiplier: 1 },
  { id: 9, displayName: 'claude-sonnet-4-6', available: true, isDefault: false, maxTokens: 8192, inputPricePer1k: 0, outputPricePer1k: 0, costMultiplier: 1 },
  { id: 10, displayName: 'grok-4.5', available: true, isDefault: false, maxTokens: 8192, inputPricePer1k: 0, outputPricePer1k: 0, costMultiplier: 1 },
  { id: 12, displayName: 'gpt-5.6-terra', available: true, isDefault: false, maxTokens: 8192, inputPricePer1k: 0, outputPricePer1k: 0, costMultiplier: 1 },
  { id: 16, displayName: 'gpt-5.6-luna', available: true, isDefault: false, maxTokens: 8192, inputPricePer1k: 0, outputPricePer1k: 0, costMultiplier: 1 },
  { id: 17, displayName: 'gpt-6.1-sol', available: true, isDefault: false, maxTokens: 8192, inputPricePer1k: 0, outputPricePer1k: 0, costMultiplier: 1 },
  { id: 13, displayName: 'k3', available: true, isDefault: false, maxTokens: 8192, inputPricePer1k: 0, outputPricePer1k: 0, costMultiplier: 1 },
  { id: 15, displayName: '基础模型', available: true, isDefault: false, maxTokens: 8192, inputPricePer1k: 0, outputPricePer1k: 0, costMultiplier: 1 },
  { id: 2, displayName: '专业模型', available: true, isDefault: false, maxTokens: 32000, inputPricePer1k: 0.004, outputPricePer1k: 0.016, costMultiplier: 2 },
  { id: 1, displayName: '专业模型(新版)', available: true, isDefault: true, maxTokens: 8192, inputPricePer1k: 0, outputPricePer1k: 0, costMultiplier: 2 },
]

interface TaskOption<T extends string | number> { value: T; label: string }

function TaskDropdown<T extends string | number>({
  value, options, disabled, loading, onChange,
}: {
  value: T
  options: TaskOption<T>[]
  disabled?: boolean
  loading?: boolean
  onChange: (value: T) => void
}) {
  const [open, setOpen] = useState(false)
  const containerRef = useRef<HTMLDivElement>(null)
  const selected = options.find(option => option.value === value)

  useEffect(() => {
    if (!open) return
    const closeOutside = (event: PointerEvent) => {
      if (!containerRef.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', closeOutside)
    return () => document.removeEventListener('pointerdown', closeOutside)
  }, [open])

  return (
    <div ref={containerRef} className={`task-dropdown${open ? ' is-open' : ''}`} onKeyDown={event => { if (event.key === 'Escape') setOpen(false) }}>
      <button
        type="button"
        className="task-dropdown-trigger"
        disabled={disabled}
        aria-haspopup="listbox"
        aria-expanded={open}
        onClick={() => setOpen(current => !current)}
      >
        <span>{loading ? '加载中…' : (selected?.label || '请选择')}</span>
        <span className="task-dropdown-arrow" aria-hidden="true" />
      </button>
      {open && !disabled && (
        <div className="task-dropdown-menu" role="listbox">
          {options.map(option => (
            <button
              type="button"
              role="option"
              aria-selected={option.value === value}
              className={`task-dropdown-option${option.value === value ? ' is-selected' : ''}`}
              key={String(option.value)}
              onClick={() => { onChange(option.value); setOpen(false) }}
            >
              {option.label}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}

export default function TaskAISettings({ category, model, templateId, onModelChange, onTemplateChange, disabled, hideDescription, hideModel }: Props) {
  const [models, setModels] = useState<AIModel[]>(FALLBACK_MODELS)
  const [templates, setTemplates] = useState<PromptTemplate[]>([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    let active = true
    setLoading(true)

    Promise.allSettled([
      creditService.getAvailableModels(),
      getWritingStyleTemplates(category),
      getUserCustomTemplates(category)
    ]).then(([modelsResult, templatesResult, customTemplatesResult]) => {
      if (!active) return

      if (modelsResult.status === 'fulfilled' && Array.isArray(modelsResult.value) && modelsResult.value.length > 0) {
        setModels(modelsResult.value.filter(item => item.available))
      }

      const toList = (result: PromiseSettledResult<any>): PromptTemplate[] => {
        if (result.status !== 'fulfilled') return []
        const raw = result.value
        if (Array.isArray(raw)) return raw
        if (Array.isArray(raw?.data)) return raw.data
        return []
      }

      const mergedMap = new Map<number, PromptTemplate>()
      for (const item of [...toList(templatesResult), ...toList(customTemplatesResult)]) {
        if (item?.id && !mergedMap.has(Number(item.id))) {
          mergedMap.set(Number(item.id), item)
        }
      }
      if (templatesResult.status === 'fulfilled' || customTemplatesResult.status === 'fulfilled') {
        setTemplates(Array.from(mergedMap.values()))
      }

      if (modelsResult.status === 'rejected' && templatesResult.status === 'rejected' && customTemplatesResult.status === 'rejected') {
        message.error('加载模型和提示词失败，请检查网络或重新打开')
      }
    }).finally(() => {
      if (active) setLoading(false)
    })

    return () => { active = false }
  }, [category])

  const current = templates.find(item => item.id === templateId)
  const defaultTemplate = templates.find(item => item.isDefault)

  const modelOptions = [
    { value: '', label: '沿用当前写作模型' },
    ...models.map(item => ({ value: String(item.id), label: item.displayName }))
  ]

  const templateOptions = [
    { value: 0, label: defaultTemplate?.name || '默认提示词' },
    ...templates
      .filter(item => item.id !== defaultTemplate?.id)
      .map(item => ({
        value: item.id,
        label: item.type === 'custom' ? `[个人] ${item.name}` : item.name
      }))
  ]

  return (
    <div className="task-ai-settings">
      <div className="task-ai-settings-grid">
        {!hideModel && (
          <div className="task-ai-setting-item">
            <span className="task-ai-setting-label">生成模型</span>
            <TaskDropdown
              value={model || ''}
              options={modelOptions}
              disabled={disabled}
              onChange={value => onModelChange(value)}
            />
          </div>
        )}
        <div className="task-ai-setting-item">
          <span className="task-ai-setting-label">提示词模板</span>
          <TaskDropdown
            value={templateId ?? 0}
            options={templateOptions}
            disabled={disabled}
            loading={loading}
            onChange={value => onTemplateChange(Number(value))}
          />
        </div>
      </div>
      {!hideDescription && (current || defaultTemplate)?.description && (
        <Alert type="info" showIcon message={(current || defaultTemplate)?.description} />
      )}
    </div>
  )
}
