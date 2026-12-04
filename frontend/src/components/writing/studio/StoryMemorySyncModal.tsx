import { useEffect, useState } from 'react'
import { Alert, Button, Modal, Progress, Select, Space, Typography } from 'antd'
import type { StoryMemoryStatus } from '@/services/storyMemoryService'
import type { StoryMemorySyncProgress } from '@/features/writing-studio/useStoryMemoryGate'
import creditService, { type AIModel } from '@/services/creditService'

interface Props {
  open: boolean
  status: StoryMemoryStatus | null
  syncing: boolean
  error: string
  saving: boolean
  syncProgress: StoryMemorySyncProgress | null
  onClose: () => void
  onSync: () => void
  onRecheck: () => void
  model: string
  onModelChange: (model: string) => void
}

export default function StoryMemorySyncModal({ open, status, syncing, error, saving, syncProgress, onClose, onSync, onRecheck, model, onModelChange }: Props) {
  const firstPending = status?.chapters.find(chapter => chapter.state !== 'ready')
  const running = status?.chapters.some(chapter => chapter.state === 'running')
  const preparingImport = !!status?.importPreparation?.pendingCount
  const [models, setModels] = useState<AIModel[]>([])
  useEffect(() => {
    if (!open) return
    let active = true
    void creditService.getAvailableModels().then(list => {
      if (active) setModels(list.filter(item => item.available))
    }).catch(() => { /* Keep the selected model and allow retrying. */ })
    return () => { active = false }
  }, [open])
  const modelOptions = [{ value: '', label: '使用系统默认模型' }, ...models.map(item => ({ value: String(item.id), label: item.displayName }))]
  if (model && !modelOptions.some(option => option.value === model)) modelOptions.push({ value: model, label: '当前写作模型' })
  return (
    <Modal
      title={preparingImport ? '整理导入小说的故事账本' : '同步故事账本后继续写作'}
      open={open}
      className="story-memory-sync-modal"
      centered
      width={560}
      zIndex={1500}
      closable={!syncing}
      maskClosable={!syncing}
      onCancel={onClose}
      footer={[
        <Button key="close" disabled={syncing} onClick={onClose}>稍后处理</Button>,
        <Button key="check" disabled={syncing || saving} onClick={onRecheck}>重新检查</Button>,
        <Button key="sync" type="primary" loading={syncing} disabled={saving || running} onClick={onSync}>
          {preparingImport ? (syncing ? '正在整理账本' : error ? '继续整理' : '整理故事账本') : (syncing ? '正在同步账本' : error ? '重试同步' : '同步账本')}
        </Button>,
      ]}
    >
      <Space direction="vertical" size="middle" style={{ width: '100%' }}>
        <Alert type={error ? 'error' : preparingImport ? 'info' : 'warning'} showIcon message={error || (preparingImport ? '先整理已导入的剧情与人物现状，让后续正文接得更稳。' : '已有正文的账本尚未同步完整，后续生成已暂停。')} />
        {status && <Typography.Text>{preparingImport
          ? `已整理至第 ${status.validThrough} 章，剩余 ${status.importPreparation!.pendingCount} 章导入正文待整理。`
          : `已同步至第 ${status.validThrough} 章；从第 ${status.pendingFrom} 章起，还需同步 ${status.pendingCount} 章。`}</Typography.Text>}
        {preparingImport && syncProgress?.kind === 'import' && syncProgress.totalChars > 0 && <div style={{ width: '100%' }}>
          <Progress percent={Math.min(100, Math.floor(syncProgress.completedChars * 100 / syncProgress.totalChars))} status={error ? 'exception' : 'active'} />
          <Typography.Text type="secondary">
            {syncProgress.phase}。已完成约 {syncProgress.completedChars.toLocaleString()} / {syncProgress.totalChars.toLocaleString()} 字符；预计约 {Math.max(1, Math.ceil(syncProgress.totalChars / 200000))} 批，模型上下文限制较小时会自动缩小批次。
          </Typography.Text>
        </div>}
        {firstPending?.lastError && <Typography.Text type="secondary">第 {firstPending.chapterNumber} 章：{firstPending.lastError}</Typography.Text>}
        <Space><Typography.Text>失败后备用模型</Typography.Text><Select aria-label="账本失败后备用模型" value={model} options={modelOptions} onChange={onModelChange} disabled={syncing} style={{ minWidth: 220 }} /></Space>
        <Typography.Paragraph style={{ marginBottom: 0 }}>
          {preparingImport
            ? '默认最多按约 20 万字符一批读取完整章节，每批调用一次 AI，并结合已有账本累计更新剧情、人物现状、伏笔和结尾衔接。模型上下文不够时会自动缩小批次；已完成的进度会保留，失败后可切换模型继续。'
            : '正文会保留，只补充尚未完成的故事账本。同步会调用 AI，每次最多处理5章；历史章节较多时可分批继续。前文账本就绪后再生成后续正文。'}
        </Typography.Paragraph>
        <Typography.Text type="secondary">账本优先使用写作设置中的提取模型，默认跟随后台配置。手动重试时可使用这里选中的备用模型。</Typography.Text>
        {saving && <Typography.Text type="secondary">正在保存正文，请保存完成后再同步。</Typography.Text>}
      </Space>
    </Modal>
  )
}
