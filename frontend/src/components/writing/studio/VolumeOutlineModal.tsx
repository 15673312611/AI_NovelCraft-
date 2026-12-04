import React, { useEffect, useMemo, useState } from 'react'

import { Button, Empty, Input, Modal, Tag, Tooltip } from 'antd'
import { BookOutlined, EditOutlined, SaveOutlined } from '@ant-design/icons'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'

import { NovelVolume } from '@/services/novelVolumeService'
import './VolumeOutlineModal.css'

interface VolumeOutlineModalProps {
  currentVolume: NovelVolume | null
  volumes: NovelVolume[]
  volumeOutlineDrawerVisible: boolean
  setVolumeOutlineDrawerVisible: React.Dispatch<React.SetStateAction<boolean>>
  handleSaveVolumeOutline: (volume: NovelVolume, content: string) => Promise<void>
  outlineLoading: boolean
}

const statusLabel: Record<NovelVolume['status'], string> = {
  PLANNED: '规划中',
  IN_PROGRESS: '进行中',
  COMPLETED: '已完成',
  REVISED: '已修订'
}

export default function VolumeOutlineModal({
  currentVolume,
  volumes,
  volumeOutlineDrawerVisible,
  setVolumeOutlineDrawerVisible,
  handleSaveVolumeOutline,
  outlineLoading
}: VolumeOutlineModalProps) {
  const sortedVolumes = useMemo(
    () => [...volumes].sort((a, b) => Number(a.volumeNumber) - Number(b.volumeNumber)),
    [volumes]
  )
  const [selectedVolumeId, setSelectedVolumeId] = useState<string | null>(null)
  const [drafts, setDrafts] = useState<Record<string, string>>({})
  const [isEditing, setIsEditing] = useState(false)

  useEffect(() => {
    if (!volumeOutlineDrawerVisible) return
    setSelectedVolumeId(currentVolume?.id || sortedVolumes[0]?.id || null)
    setDrafts(Object.fromEntries(sortedVolumes.map((volume) => [volume.id, volume.contentOutline || ''])))
    setIsEditing(false)
  }, [volumeOutlineDrawerVisible, currentVolume?.id, sortedVolumes])

  const selectedVolume = sortedVolumes.find((volume) => volume.id === selectedVolumeId) || null
  const content = selectedVolume ? drafts[selectedVolume.id] ?? selectedVolume.contentOutline ?? '' : ''
  const isDirty = selectedVolume && content !== (selectedVolume.contentOutline || '')
  const chapterRange = selectedVolume?.chapterStart && selectedVolume?.chapterEnd
    ? `第 ${selectedVolume.chapterStart} - ${selectedVolume.chapterEnd} 章`
    : '章节范围待定'

  const selectVolume = (volume: NovelVolume) => {
    setSelectedVolumeId(volume.id)
    setIsEditing(false)
  }

  return (
    <Modal
      title={<span className="volume-outline-title"><BookOutlined /> 卷大纲</span>}
      open={volumeOutlineDrawerVisible}
      onCancel={() => setVolumeOutlineDrawerVisible(false)}
      footer={isEditing ? [
        <Button key="cancel" onClick={() => {
          if (selectedVolume) {
            setDrafts((previous) => ({ ...previous, [selectedVolume.id]: selectedVolume.contentOutline || '' }))
          }
          setIsEditing(false)
        }} disabled={outlineLoading}>取消编辑</Button>,
        <Button
          key="save"
          type="primary"
          icon={<SaveOutlined />}
          loading={outlineLoading}
          disabled={!selectedVolume || (!isDirty && !content.trim())}
          onClick={async () => {
            if (!selectedVolume) return
            await handleSaveVolumeOutline(selectedVolume, content)
            setIsEditing(false)
          }}
        >保存本卷</Button>
      ] : [
        <Button key="close" onClick={() => setVolumeOutlineDrawerVisible(false)}>关闭</Button>
      ]}
      width={1240}
      className="volume-outline-modal"
      destroyOnClose
    >
      <div className="volume-outline-layout">
        <aside className="volume-outline-sidebar">
          <div className="volume-outline-sidebar-heading">
            <span>卷目录</span>
            <span>{sortedVolumes.length} 卷</span>
          </div>
          <div className="volume-outline-volume-list">
            {sortedVolumes.map((volume) => {
              const active = volume.id === selectedVolume?.id
              const isCurrent = volume.id === currentVolume?.id
              return (
                <button
                  key={volume.id}
                  type="button"
                  className={`volume-outline-volume${active ? ' is-active' : ''}`}
                  onClick={() => selectVolume(volume)}
                  aria-pressed={active}
                >
                  <span className="volume-outline-volume-number">{String(volume.volumeNumber).padStart(2, '0')}</span>
                  <span className="volume-outline-volume-copy">
                    <span className="volume-outline-volume-name">{volume.title || `第${volume.volumeNumber}卷`}</span>
                    <span className="volume-outline-volume-meta">{volume.chapterStart || '?'}-{volume.chapterEnd || '?'} 章</span>
                  </span>
                  {isCurrent && <span className="volume-outline-current-dot" title="当前写作卷" />}
                </button>
              )
            })}
            {sortedVolumes.length === 0 && <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无卷信息" />}
          </div>
          <div className="volume-outline-sidebar-legend"><span /> 当前写作卷</div>
        </aside>

        <main className="volume-outline-main">
          {selectedVolume ? (
            <>
              <header className="volume-outline-header">
                <div className="volume-outline-heading-copy">
                  <div className="volume-outline-eyebrow">VOLUME {String(selectedVolume.volumeNumber).padStart(2, '0')}</div>
                  <h2>{selectedVolume.title || `第${selectedVolume.volumeNumber}卷`}</h2>
                  <div className="volume-outline-tags">
                    <Tag color={selectedVolume.status === 'COMPLETED' ? 'green' : selectedVolume.status === 'IN_PROGRESS' ? 'blue' : 'default'}>
                      {statusLabel[selectedVolume.status] || selectedVolume.status}
                    </Tag>
                    <span>{chapterRange}</span>
                    {selectedVolume.theme && <span className="volume-outline-theme">{selectedVolume.theme}</span>}
                  </div>
                </div>
                {!isEditing && (
                  <Tooltip title="编辑这卷大纲">
                    <Button icon={<EditOutlined />} onClick={() => setIsEditing(true)}>编辑</Button>
                  </Tooltip>
                )}
              </header>
              <div className={`volume-outline-content${isEditing ? ' is-editing' : ''}`}>
                {isEditing ? (
                  <Input.TextArea
                    value={content}
                    onChange={(event) => setDrafts((previous) => ({ ...previous, [selectedVolume.id]: event.target.value }))}
                    placeholder="输入本卷大纲，支持 Markdown 格式..."
                    autoSize={{ minRows: 24, maxRows: 36 }}
                    autoFocus
                    disabled={outlineLoading}
                  />
                ) : content.trim() ? (
                  <article className="volume-outline-markdown"><ReactMarkdown remarkPlugins={[remarkGfm]}>{content}</ReactMarkdown></article>
                ) : (
                  <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="这卷还没有大纲" />
                )}
              </div>
              {isDirty && !isEditing && <div className="volume-outline-unsaved">本卷有未保存的修改</div>}
            </>
          ) : (
            <Empty description="选择一卷查看大纲" />
          )}
        </main>
      </div>
    </Modal>
  )
}
