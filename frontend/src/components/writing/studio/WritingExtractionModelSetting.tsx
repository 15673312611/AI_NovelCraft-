import { useEffect, useState } from 'react'
import { Button, message, Select } from 'antd'
import { SlidersOutlined } from '@ant-design/icons'
import type { AIModel } from '@/services/creditService'
import { writingExtractionSettingsService } from '@/services/writingExtractionSettingsService'

interface Props {
  novelId: number
  models: AIModel[]
}

export default function WritingExtractionModelSetting({ novelId, models }: Props) {
  const [modelId, setModelId] = useState<number>()
  const [loadFailed, setLoadFailed] = useState(false)
  const [loadAttempt, setLoadAttempt] = useState(0)
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    const controller = new AbortController()
    void writingExtractionSettingsService.get(novelId, controller.signal).then(settings => {
      if (!controller.signal.aborted) setModelId(settings.modelId)
    }).catch(() => {
      if (!controller.signal.aborted) setLoadFailed(true)
    })
    return () => controller.abort()
  }, [novelId, loadAttempt])

  const saveModel = async (nextModelId: number) => {
    setSaving(true)
    try {
      const settings = await writingExtractionSettingsService.save(novelId, nextModelId)
      setModelId(settings.modelId)
      void message.success('提取模型设置已保存')
    } catch (error) {
      void message.error(error instanceof Error ? error.message : '保存提取模型失败')
    } finally {
      setSaving(false)
    }
  }

  const options = [
    { value: 0, label: '跟随后台配置' },
    ...models.filter(model => model.available).map(model => ({ value: Number(model.id), label: model.displayName })),
  ]
  if (modelId && !options.some(option => option.value === modelId)) {
    options.push({ value: modelId, label: '已选模型不可用，当前跟随后台配置' })
  }

  return (
    <div className="tp-settings-item is-stacked">
      <div className="tp-settings-item-head">
        <div className="tp-settings-item-icon">
          <SlidersOutlined />
        </div>
        <div className="tp-settings-copy">
          <div className="tp-settings-title" id="writing-extraction-model-label">
            灵感与账本提取模型
          </div>
          <div className="tp-settings-desc">
            用于本书的灵感、账本提取和整合，选择后自动保存。
          </div>
        </div>
      </div>

      <div className="tp-settings-item-control">
        {loadFailed ? (
          <div className="tp-settings-error-row" role="alert">
            <span>读取提取模型设置失败</span>
            <Button
              type="link"
              size="small"
              onClick={() => {
                setLoadFailed(false)
                setLoadAttempt(attempt => attempt + 1)
              }}
            >
              重试
            </Button>
          </div>
        ) : (
          <Select
            aria-labelledby="writing-extraction-model-label"
            value={modelId}
            options={options}
            placeholder="正在读取设置…"
            loading={modelId === undefined || saving}
            disabled={modelId === undefined || saving}
            onChange={nextModelId => void saveModel(nextModelId)}
            className="tp-settings-select"
            popupClassName="tp-settings-select-dropdown"
          />
        )}
      </div>
    </div>
  )
}
