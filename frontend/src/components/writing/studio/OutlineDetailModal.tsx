import { formatKeyPlotPointsText } from '@/features/writing-studio/planningViewData'

import React from 'react'

import { Modal, Button } from 'antd'

import { type VolumeChapterOutline } from '@/services/volumeChapterOutlineService'

interface OutlineDetailModalProps {
  outlineDetailVisible: boolean
  setOutlineDetailVisible: React.Dispatch<React.SetStateAction<boolean>>
  setDetailOutlineEditing: React.Dispatch<React.SetStateAction<boolean>>
  setEditingDetailFields: React.Dispatch<React.SetStateAction<Partial<VolumeChapterOutline>>>
  VOLUME_PLANNING_DETAIL_MODAL_Z_INDEX: number
  detailOutline: VolumeChapterOutline | null
  detailOutlineEditing: boolean
  detailOutlineSaving: boolean
  handleSaveDetailOutline: () => Promise<void>
  editingDetailFields: Partial<VolumeChapterOutline>
}

export default function OutlineDetailModal({
  outlineDetailVisible,
  setOutlineDetailVisible,
  setDetailOutlineEditing,
  setEditingDetailFields,
  VOLUME_PLANNING_DETAIL_MODAL_Z_INDEX,
  detailOutline,
  detailOutlineEditing,
  detailOutlineSaving,
  handleSaveDetailOutline,
  editingDetailFields
}: OutlineDetailModalProps) {
  return (
    <Modal
        title={null}
        open={outlineDetailVisible}
        onCancel={() => {
          setOutlineDetailVisible(false)
          setDetailOutlineEditing(false)
          setEditingDetailFields({})
        }}
        footer={null}
        width={800}
        centered
        destroyOnClose
        className="volume-planning-modal vpm-detail-modal"
        zIndex={VOLUME_PLANNING_DETAIL_MODAL_Z_INDEX}
        styles={{
          content: { padding: 0, borderRadius: '20px', overflow: 'hidden' },
          body: { padding: 0, maxHeight: '85vh', overflow: 'auto' },
        }}
      >
        {detailOutline ? (
          <div className="vpm-detail">
            <div className="vpm-detail-header" style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                <div className="vpm-detail-title">
                  第 {detailOutline.chapterInVolume ?? detailOutline.globalChapterNumber ?? '-'} 章
                </div>
                {detailOutline.emotionalTone && (
                  <span className="vpm-outline-tag">{detailOutline.emotionalTone}</span>
                )}
                {detailOutline.status && (
                  <span className="vpm-outline-status">{detailOutline.status}</span>
                )}
              </div>
              <div style={{ display: 'flex', gap: 8 }}>
                {detailOutlineEditing ? (
                  <>
                    <Button size="small" onClick={() => { setDetailOutlineEditing(false); setEditingDetailFields({}) }}>取消</Button>
                    <Button size="small" type="primary" loading={detailOutlineSaving} onClick={handleSaveDetailOutline}>保存</Button>
                  </>
                ) : (
                  <Button size="small" onClick={() => {
                    setEditingDetailFields({
                      direction: detailOutline.direction || formatKeyPlotPointsText(detailOutline.keyPlotPoints) || '',
                    })
                    setDetailOutlineEditing(true)
                  }}>编辑</Button>
                )}
              </div>
            </div>
            <div className="vpm-detail-body">
              <div className="vpm-detail-block">
                <div className="vpm-detail-key">章节细纲</div>
                {detailOutlineEditing ? (
                  <textarea
                    className="vpm-edit-textarea"
                    value={editingDetailFields.direction ?? ''}
                    onChange={(e) => setEditingDetailFields((p) => ({ ...p, direction: e.target.value }))}
                    rows={12}
                    placeholder="输入章节细纲内容..."
                  />
                ) : (
                  <div className="vpm-detail-value prewrap">
                    {detailOutline.direction || formatKeyPlotPointsText(detailOutline.keyPlotPoints) || '暂无'}
                  </div>
                )}
              </div>
            </div>
          </div>
        ) : null}
      </Modal>
  )
}
