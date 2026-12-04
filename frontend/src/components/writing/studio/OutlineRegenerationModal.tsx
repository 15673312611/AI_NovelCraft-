import TaskAISettings from '@/components/writing/TaskAISettings'
import React from 'react'

import { Modal, Button, InputNumber } from 'antd'

import { type VolumeChapterOutline } from '@/services/volumeChapterOutlineService'

interface OutlineRegenerationModalProps {
  regenModalVisible: boolean
  setRegenModalVisible: React.Dispatch<React.SetStateAction<boolean>>
  VOLUME_PLANNING_REGEN_MODAL_Z_INDEX: number
  isRegenerating: boolean
  handleRegenerateChapterOutline: (fromChapter: number, toChapter: number) => Promise<void>
  regenFrom: number
  regenTo: number
  outlineCoverageText: string
  outlineReminderInfo: { volumeId?: number; lastOutlineChapterInVolume: number; currentChapterInVolume?: number; totalChapters?: number; } | null
  sortedOutlineList: VolumeChapterOutline[]
  setRegenFrom: React.Dispatch<React.SetStateAction<number>>
  setRegenTo: React.Dispatch<React.SetStateAction<number>>
  outlineTaskModel: string
  outlineTaskTemplate: number
  setOutlineTaskModel: React.Dispatch<React.SetStateAction<string>>
  setOutlineTaskTemplate: React.Dispatch<React.SetStateAction<number>>
  outlineGenerationRequirement: string
  setOutlineGenerationRequirement: React.Dispatch<React.SetStateAction<string>>
}

export default function OutlineRegenerationModal({
  regenModalVisible,
  setRegenModalVisible,
  VOLUME_PLANNING_REGEN_MODAL_Z_INDEX,
  isRegenerating,
  handleRegenerateChapterOutline,
  regenFrom,
  regenTo,
  outlineCoverageText,
  outlineReminderInfo,
  sortedOutlineList,
  setRegenFrom,
  setRegenTo,
  outlineTaskModel,
  outlineTaskTemplate,
  setOutlineTaskModel,
  setOutlineTaskTemplate,
  outlineGenerationRequirement,
  setOutlineGenerationRequirement
}: OutlineRegenerationModalProps) {
  return (
    <Modal
        title="重新生成细纲"
        open={regenModalVisible}
        width={560}
        className="vpm-generation-config-modal"
        onCancel={() => setRegenModalVisible(false)}
        centered
        zIndex={VOLUME_PLANNING_REGEN_MODAL_Z_INDEX}
        footer={[
          <Button key="cancel" onClick={() => setRegenModalVisible(false)}>取消</Button>,
          <Button key="ok" type="primary" loading={isRegenerating} onClick={() => handleRegenerateChapterOutline(regenFrom, regenTo)}>
            开始重新生成
          </Button>,
        ]}
      >
        <div style={{ padding: '8px 0 16px' }}>
          <div style={{ marginBottom: 16, padding: '10px 14px', background: '#f8fafc', borderRadius: 8, fontSize: 13, color: '#475569', lineHeight: 1.7 }}>
            <div>当前已生成：<strong style={{ color: '#1e293b' }}>{outlineCoverageText}</strong></div>
            {(outlineReminderInfo?.lastOutlineChapterInVolume ?? 0) > 0 && (
              <div style={{ marginTop: 4 }}>共 <strong style={{ color: '#1e293b' }}>{sortedOutlineList.length}</strong> 个细纲</div>
            )}
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 12, flexWrap: 'wrap' }}>
            <span style={{ fontSize: 13, color: '#334155', flexShrink: 0 }}>重新生成卷内第</span>
            <InputNumber
              min={1}
              max={regenTo}
              value={regenFrom}
              onChange={(v) => v && setRegenFrom(v)}
              size="small"
              style={{ width: 70 }}
            />
            <span style={{ fontSize: 13, color: '#334155' }}>章 到 第</span>
            <InputNumber
              min={regenFrom}
              max={outlineReminderInfo?.lastOutlineChapterInVolume || sortedOutlineList.length || 99}
              value={regenTo}
              onChange={(v) => v && setRegenTo(v)}
              size="small"
              style={{ width: 70 }}
            />
            <span style={{ fontSize: 13, color: '#334155' }}>章</span>
          </div>
          <div className="vpm-ai-settings-card" style={{ marginTop: 24 }}>
            <TaskAISettings category="chapter_outline" model={outlineTaskModel} templateId={outlineTaskTemplate} onModelChange={setOutlineTaskModel} onTemplateChange={value => setOutlineTaskTemplate(value || 0)} disabled={isRegenerating} hideDescription />
          </div>
          <div className="vpm-requirement-card" style={{ marginTop: 16, marginBottom: 0 }}>
            <div className="vpm-requirement-head">
              <div>
                <div className="vpm-requirement-title">生成要求 <span className="outline-config-optional">选填</span></div>
              </div>
              {outlineGenerationRequirement.trim() ? (
                <button
                  className="vpm-clear-link"
                  onClick={() => setOutlineGenerationRequirement('')}
                  type="button"
                  disabled={isRegenerating}
                >
                  清空
                </button>
              ) : null}
            </div>
            <textarea
              className="vpm-requirement-input"
              value={outlineGenerationRequirement}
              onChange={(e) => setOutlineGenerationRequirement(e.target.value)}
              rows={4}
              disabled={isRegenerating}
              placeholder="例如：减少解释，用冲突推动情节"
            />
          </div>
        </div>
      </Modal>
  )
}
