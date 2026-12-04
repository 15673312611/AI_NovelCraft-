import React from 'react'

import { Modal } from 'antd'

import { NovelVolume } from '@/services/novelVolumeService'

interface NextVolumeConfirmModalProps {
  nextVolumeConfirmVisible: boolean
  isGeneratingNextVolume: boolean
  isSavingNextVolumeBlueprint: boolean
  setNextVolumeConfirmVisible: React.Dispatch<React.SetStateAction<boolean>>
  setNextVolumePendingSourceVolumeId: React.Dispatch<React.SetStateAction<number | null>>
  handleConfirmNextVolumeGeneration: () => void
  VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX: number
  volumes: NovelVolume[]
  nextVolumePendingSourceVolumeId: number | null
  currentVolume: NovelVolume | null
}

export default function NextVolumeConfirmModal({
  nextVolumeConfirmVisible,
  isGeneratingNextVolume,
  isSavingNextVolumeBlueprint,
  setNextVolumeConfirmVisible,
  setNextVolumePendingSourceVolumeId,
  handleConfirmNextVolumeGeneration,
  VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX,
  volumes,
  nextVolumePendingSourceVolumeId,
  currentVolume
}: NextVolumeConfirmModalProps) {
  return (
    <Modal
        title="确认结束当前卷？"
        open={nextVolumeConfirmVisible}
        onCancel={() => {
          if (!isGeneratingNextVolume && !isSavingNextVolumeBlueprint) {
            setNextVolumeConfirmVisible(false)
            setNextVolumePendingSourceVolumeId(null)
          }
        }}
        onOk={handleConfirmNextVolumeGeneration}
        okText="确定并生成"
        cancelText="取消"
        centered
        maskClosable={!isGeneratingNextVolume && !isSavingNextVolumeBlueprint}
        closable={!isGeneratingNextVolume && !isSavingNextVolumeBlueprint}
        confirmLoading={isGeneratingNextVolume}
        zIndex={VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX + 40}
      >
        <div className="next-volume-confirm-copy">
          <div>
            确定要结束「{volumes.find((volume) => Number(volume.id) === Number(nextVolumePendingSourceVolumeId))?.title
              || currentVolume?.title
              || '当前卷'}」并开始规划下一卷吗？
          </div>
          <div>
            系统会以当前卷最后一章已写正文为依据生成下一卷蓝图。生成结果会先展示在蓝图弹窗中，仍可修改或重新生成，点击“保存并开启下一卷”后才会正式保存。
          </div>
        </div>
      </Modal>
  )
}
