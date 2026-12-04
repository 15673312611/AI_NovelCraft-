import React from 'react'
import { Button, Modal, Tag } from 'antd'
import { BookOutlined, EditOutlined } from '@ant-design/icons'

import novelVolumeService, { NovelVolume } from '@/services/novelVolumeService'

interface OutlineDetailModalProps {
  detailModalVisible: boolean
  setDetailModalVisible: React.Dispatch<React.SetStateAction<boolean>>
  selectedVolume: NovelVolume | null
  openVolumeEditModal: (volume: NovelVolume) => void
}

export default function OutlineDetailModal({
  detailModalVisible,
  setDetailModalVisible,
  selectedVolume,
  openVolumeEditModal
}: OutlineDetailModalProps) {
  return (
    <Modal
        open={detailModalVisible}
        onCancel={() => {
          setDetailModalVisible(false);
        }}
        footer={null}
        width={900}
        centered
        styles={{
          body: { padding: 0, maxHeight: '80vh', overflowY: 'auto' }
        }}
        closeIcon={<span style={{ color: '#64748b', fontSize: '18px' }}>✕</span>}
      >
        {selectedVolume && (
          <div>
            {/* 头部区域 - 精简现代 */}
            <div style={{
              background: 'var(--gradient-primary)',
              padding: '32px',
              borderRadius: '16px 16px 0 0'
            }}>
              <div style={{
                display: 'flex',
                alignItems: 'flex-start',
                justifyContent: 'space-between',
                marginBottom: '20px'
              }}>
                <div>
                  <div style={{
                    fontSize: '12px',
                    color: 'rgba(255, 255, 255, 0.8)',
                    marginBottom: '6px',
                    fontWeight: 500,
                    letterSpacing: '0.5px'
                  }}>
                    VOL.{selectedVolume.volumeNumber}
                  </div>
                  <div style={{
                    fontSize: '26px',
                    fontWeight: 700,
                    color: '#ffffff',
                    marginBottom: '8px',
                    lineHeight: 1.3
                  }}>
                    {selectedVolume.title}
                  </div>
                  <div style={{
                    fontSize: '14px',
                    color: 'rgba(255, 255, 255, 0.9)',
                    fontWeight: 400
                  }}>
                    {selectedVolume.theme}
                  </div>
                </div>
                <Tag
                  color={novelVolumeService.getStatusColor(selectedVolume.status)}
                  style={{
                    margin: 0,
                    padding: '6px 14px',
                    fontSize: '12px',
                    fontWeight: 600,
                    borderRadius: '20px',
                    border: 'none'
                  }}
                >
                  {novelVolumeService.getStatusText(selectedVolume.status)}
                </Tag>
              </div>
              
              {/* 元信息 */}
              <div style={{ display: 'flex', gap: '16px', flexWrap: 'wrap' }}>
                <div style={{
                  background: 'rgba(255, 255, 255, 0.15)',
                  backdropFilter: 'blur(10px)',
                  padding: '8px 16px',
                  borderRadius: '10px',
                  fontSize: '13px',
                  color: 'white',
                  fontWeight: 500,
                  display: 'flex',
                  alignItems: 'center',
                  gap: '6px'
                }}>
                  <BookOutlined style={{ opacity: 0.9 }} />
                  <span>第{selectedVolume.chapterStart}-{selectedVolume.chapterEnd}章</span>
                </div>
                <div style={{
                  background: 'rgba(255, 255, 255, 0.15)',
                  backdropFilter: 'blur(10px)',
                  padding: '8px 16px',
                  borderRadius: '10px',
                  fontSize: '13px',
                  color: 'white',
                  fontWeight: 500,
                  display: 'flex',
                  alignItems: 'center',
                  gap: '6px'
                }}>
                  <EditOutlined style={{ opacity: 0.9 }} />
                  <span>约{selectedVolume.estimatedWordCount}字</span>
                </div>
              </div>
            </div>

            {/* 内容区域 */}
            <div style={{ padding: '24px', background: '#f8fafc' }}>
              {/* 卷描述 */}
              <div style={{
                background: '#ffffff',
                borderRadius: '12px',
                padding: '20px',
                marginBottom: '16px',
                border: '1px solid #e2e8f0',
                boxShadow: '0 1px 3px rgba(0, 0, 0, 0.05)'
              }}>
                <div style={{
                  fontSize: '14px',
                  fontWeight: 600,
                  color: '#475569',
                  marginBottom: '12px',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between'
                }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                    <BookOutlined style={{ fontSize: 16, color: '#475569' }} />
                    卷信息
                  </div>
                  <Button
                    type="link"
                    size="small"
                    icon={<EditOutlined />}
                    onClick={() => openVolumeEditModal(selectedVolume)}
                  >
                    编辑
                  </Button>
                </div>

                <div style={{ marginBottom: 16 }}>
                  <div style={{ fontSize: '13px', color: '#6b7280', marginBottom: 4, fontWeight: 500 }}>
                    卷标题
                  </div>
                  <div style={{ fontSize: '14px', color: '#374151', lineHeight: 1.6 }}>
                    {selectedVolume.title}
                  </div>
                </div>

                <div style={{ marginBottom: 16 }}>
                  <div style={{ fontSize: '13px', color: '#6b7280', marginBottom: 4, fontWeight: 500 }}>
                    主题
                  </div>
                  <div style={{ fontSize: '14px', color: '#374151', lineHeight: 1.6 }}>
                    {selectedVolume.theme}
                  </div>
                </div>

                <div>
                  <div style={{ fontSize: '13px', color: '#6b7280', marginBottom: 4, fontWeight: 500 }}>
                    大纲
                  </div>
                  <div style={{
                    fontSize: '14px',
                    lineHeight: 1.8,
                    color: '#334155',
                    whiteSpace: 'pre-wrap',
                    wordWrap: 'break-word',
                    wordBreak: 'break-word',
                    maxHeight: '400px',
                    overflowY: 'auto',
                    padding: '12px',
                    background: '#f8fafc',
                    borderRadius: '8px',
                    border: '1px solid #e2e8f0'
                  }}>
                    {selectedVolume.contentOutline || '暂无大纲'}
                  </div>
                </div>
              </div>
            </div>
          </div>
        )}
      </Modal>
  )
}
