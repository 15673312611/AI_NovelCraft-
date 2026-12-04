import TaskAISettings from '@/components/writing/TaskAISettings'
import React from 'react'

import { Spin, Modal, Button, Progress } from 'antd'

import { NovelVolume } from '@/services/novelVolumeService'

interface OutlineGenerationModalProps {
  outlineGenerateModalVisible: boolean
  isGeneratingOutline: boolean
  setOutlineGenerateModalVisible: React.Dispatch<React.SetStateAction<boolean>>
  VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX: number
  volumes: NovelVolume[]
  manualPlanningVolumeId: number | null
  chapterOutlineVolumeId: number | null
  nextOutlineBatchInfo: { isComplete: boolean; isFirstBatch: boolean; startCiv: number; endCiv: number; count: number; rangeLabel: string; buttonLabel: string; shortButtonLabel: string; fullDescription: string; actionPrefix?: undefined; } | { isComplete: boolean; isFirstBatch: boolean; startCiv: number; endCiv: number; count: number; rangeLabel: string; actionPrefix: string; buttonLabel: string; shortButtonLabel: string; fullDescription: string; }
  outlineBatchSize: number
  outlineGenerateProgress: string
  outlineGeneratePercent: number
  outlineTaskModel: string
  outlineTaskTemplate: number
  setOutlineTaskModel: React.Dispatch<React.SetStateAction<string>>
  setOutlineTaskTemplate: React.Dispatch<React.SetStateAction<number>>
  outlineGenerationRequirement: string
  setOutlineGenerationRequirement: React.Dispatch<React.SetStateAction<string>>
  handleGenerateChapterOutline: (countOverride?: number) => Promise<void>
}

export default function OutlineGenerationModal({
  outlineGenerateModalVisible,
  isGeneratingOutline,
  setOutlineGenerateModalVisible,
  VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX,
  volumes,
  manualPlanningVolumeId,
  chapterOutlineVolumeId,
  nextOutlineBatchInfo,
  outlineBatchSize,
  outlineGenerateProgress,
  outlineGeneratePercent,
  outlineTaskModel,
  outlineTaskTemplate,
  setOutlineTaskModel,
  setOutlineTaskTemplate,
  outlineGenerationRequirement,
  setOutlineGenerationRequirement,
  handleGenerateChapterOutline
}: OutlineGenerationModalProps) {
  return (
    <Modal
        title={null}
        open={outlineGenerateModalVisible}
        onCancel={() => !isGeneratingOutline && setOutlineGenerateModalVisible(false)}
        closable={!isGeneratingOutline}
        maskClosable={!isGeneratingOutline}
        width={560}
        footer={null}
        centered
        className="outline-generate-modal vpm-generation-config-modal"
        zIndex={VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX}
        styles={{ content: { padding: 0, borderRadius: 18, overflow: 'visible' }, body: { padding: 0 } }}
      >
        <div className="outline-config-header">
          <h3>{isGeneratingOutline ? '正在生成细纲' : '生成细纲'}</h3>
          <div className="outline-config-meta">
            <span>{(volumes.find(v => Number(v.id) === (manualPlanningVolumeId || chapterOutlineVolumeId)) || volumes[0])?.title || '当前卷'}</span>
            <span className="outline-config-range">{nextOutlineBatchInfo.rangeLabel || `第 1-${outlineBatchSize} 章`} · {nextOutlineBatchInfo.count || outlineBatchSize} 章</span>
          </div>
        </div>
        <div className="outline-config-body">
          {isGeneratingOutline ? (
            <div className="outline-config-progress">
              <div className="outline-config-thinking"><Spin /><strong>{outlineGenerateProgress || '正在思考章节走向…'}</strong></div>
              <Progress percent={outlineGeneratePercent} status="active" strokeColor="#6366f1" />
            </div>
          ) : (
            <>
              <div className="vpm-ai-settings-card">
                <TaskAISettings category="chapter_outline" model={outlineTaskModel} templateId={outlineTaskTemplate} onModelChange={setOutlineTaskModel} onTemplateChange={value => setOutlineTaskTemplate(value || 0)} hideDescription />
              </div>
              <div className="vpm-requirement-card">
                <div className="vpm-requirement-head">
                  <label className="vpm-requirement-title" htmlFor="outline-generation-requirement">生成要求 <span className="outline-config-optional">选填</span></label>
                  {outlineGenerationRequirement.trim() && <button className="vpm-clear-link" onClick={() => setOutlineGenerationRequirement('')} type="button">清空</button>}
                </div>
                <textarea id="outline-generation-requirement" className="vpm-requirement-input" value={outlineGenerationRequirement} onChange={e => setOutlineGenerationRequirement(e.target.value)} rows={4} placeholder="例如：加快节奏，强化冲突与章末悬念" />
              </div>
            </>
          )}
        </div>
        {!isGeneratingOutline && (
          <div className="outline-config-footer">
            <Button onClick={() => setOutlineGenerateModalVisible(false)}>取消</Button>
            <Button type="primary" onClick={() => handleGenerateChapterOutline()}>开始生成</Button>
          </div>
        )}
      </Modal>
  )
}
