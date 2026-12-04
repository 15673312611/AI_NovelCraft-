import { useEffect, useState } from 'react'
import { Alert, Button, Modal, Select, Space, Typography } from 'antd'
import creditService, { type AIModel } from '@/services/creditService'

interface Props {
  open: boolean
  loading: boolean
  error: string
  model: string
  onModelChange: (model: string) => void
  onStart: () => void
  onClose: () => void
}

export default function ImportedNovelSetupModal({ open, loading, error, model, onModelChange, onStart, onClose }: Props) {
  const [models, setModels] = useState<AIModel[]>([])
  useEffect(() => {
    if (!open) return
    let active = true
    void creditService.getAvailableModels().then(list => {
      if (active) setModels(list.filter(item => item.available))
    }).catch(() => undefined)
    return () => { active = false }
  }, [open])
  const options = [{ value: '', label: '使用系统默认模型' }, ...models.map(item => ({ value: String(item.id), label: item.displayName }))]
  if (model && !options.some(option => option.value === model)) options.push({ value: model, label: '当前写作模型' })

  return (
    <Modal
      title="初始化导入小说续写"
      open={open}
      centered
      width={560}
      closable={!loading}
      maskClosable={!loading}
      onCancel={onClose}
      footer={[
        <Button key="later" disabled={loading} onClick={onClose}>稍后处理</Button>,
        <Button key="start" type="primary" loading={loading} onClick={onStart}>{loading ? '正在生成导入大纲' : error ? '重试生成大纲' : '生成续写大纲'}</Button>,
      ]}
    >
      <Space direction="vertical" size="middle" style={{ width: '100%' }}>
        <Alert type={error ? 'error' : 'info'} showIcon message={error || '正文和分卷范围已保存。选择模型后才会开始 AI 分析，不会生成或改写章节正文。'} />
        <Space><Typography.Text>分析模型</Typography.Text><Select aria-label="导入大纲分析模型" value={model} options={options} onChange={onModelChange} disabled={loading} style={{ minWidth: 240 }} /></Space>
        <Typography.Paragraph style={{ marginBottom: 0 }}>
          正文超过约 20 万字符时，抽取开头、中间两段和结尾四段作为大纲上下文，并结合已有大纲、世界观、导入章数和全书卷章目标。生成的是可调整的续写规划；账本会在大纲完成后单独按批次整理，进度可恢复。
        </Typography.Paragraph>
      </Space>
    </Modal>
  )
}
