import React from 'react'

import { Modal, Button, InputNumber } from 'antd'
import { RocketOutlined, BookOutlined } from '@ant-design/icons'

interface ProfileGenerationModalProps {
  profileGenerateModalVisible: boolean
  isGeneratingProfiles: boolean
  setProfileGenerateModalVisible: React.Dispatch<React.SetStateAction<boolean>>
  VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX: number
  profileGenerateMode: "replace" | "append"
  profileReady: boolean
  volumeTitle: string
  volumeRangeText: string
  profileAppendCount: number
  setProfileAppendCount: React.Dispatch<React.SetStateAction<number>>
  profileGenerationRequirement: string
  setProfileGenerationRequirement: React.Dispatch<React.SetStateAction<string>>
  handleGenerateVolumeProfiles: () => Promise<void>
}

export default function ProfileGenerationModal({
  profileGenerateModalVisible,
  isGeneratingProfiles,
  setProfileGenerateModalVisible,
  VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX,
  profileGenerateMode,
  profileReady,
  volumeTitle,
  volumeRangeText,
  profileAppendCount,
  setProfileAppendCount,
  profileGenerationRequirement,
  setProfileGenerationRequirement,
  handleGenerateVolumeProfiles
}: ProfileGenerationModalProps) {
  return (
    <Modal
        title={null}
        open={profileGenerateModalVisible}
        onCancel={() => !isGeneratingProfiles && setProfileGenerateModalVisible(false)}
        closable={!isGeneratingProfiles}
        maskClosable={!isGeneratingProfiles}
        width={600}
        footer={null}
        centered
        className="profile-generate-modal"
        zIndex={VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX}
        styles={{
          content: { borderRadius: '18px', overflow: 'hidden' },
          body: { padding: 0 },
        }}
      >
        <div className="profile-generate-dialog">
          <div className="profile-generate-dialog__header">
            <div className="profile-generate-dialog__icon">
              <BookOutlined />
            </div>
            <div>
              <h3>
              {profileGenerateMode === 'append' ? 'AI新增人设' : (profileReady ? '重新生成人设' : '生成人设')}
              </h3>
              <p>
              {profileGenerateMode === 'append'
                ? '会参考当前已有人设，只补充不重复的新角色'
                : '可补充本次要求，不填也可以直接生成'}
              </p>
            </div>
          </div>

          <div className="profile-generate-dialog__volume">
            <div className="profile-generate-dialog__volume-title">
              {volumeTitle}
            </div>
            <div className="profile-generate-dialog__volume-range">{volumeRangeText}</div>
          </div>

          <div className="vpm-requirement-card profile-generate-dialog__requirement">
            {profileGenerateMode === 'append' ? (
              <div className="profile-generate-dialog__count">
                <div>
                  <div className="vpm-requirement-title">新增数量</div>
                  <div className="vpm-requirement-desc">本次最多生成 8 个，仅新增当前卷确实需要的角色。</div>
                </div>
                <InputNumber
                  min={1}
                  max={8}
                  value={profileAppendCount}
                  onChange={(value) => setProfileAppendCount(Math.min(8, Math.max(1, Number(value) || 3)))}
                  disabled={isGeneratingProfiles}
                  addonAfter="人"
                />
              </div>
            ) : null}
            <div className="vpm-requirement-head">
              <div>
                <div className="vpm-requirement-title">本次生成要求</div>
                <div className="vpm-requirement-desc">
                  {profileGenerateMode === 'append'
                    ? '说明需要补充的角色方向或剧情功能；AI会避开当前已有人设。'
                    : '可选，适合补充人物数量、人物气质、关系重点等要求。'}
                </div>
              </div>
              {profileGenerationRequirement.trim() ? (
                <button
                  className="vpm-clear-link"
                  onClick={() => setProfileGenerationRequirement('')}
                  type="button"
                  disabled={isGeneratingProfiles}
                >
                  清空
                </button>
              ) : null}
            </div>
            <textarea
              className="vpm-requirement-input"
              value={profileGenerationRequirement}
              onChange={(e) => setProfileGenerationRequirement(e.target.value)}
              rows={4}
              disabled={isGeneratingProfiles}
              placeholder={profileGenerateMode === 'append'
                ? '例如：补一个与主角立场摇摆的盟友、一个隐藏反派线索角色；不要重复已有主角和核心反派。'
                : '例如：主角要更强势一些；核心反派必须保留压迫感；配角控制在 6 人内；突出暧昧张力。'}
            />
          </div>

          <div className="profile-generate-dialog__actions">
            <Button
              size="large"
              onClick={() => setProfileGenerateModalVisible(false)}
              disabled={isGeneratingProfiles}
            >
              {isGeneratingProfiles ? '请等待...' : '取消'}
            </Button>
            <Button
              type="primary"
              size="large"
              icon={<RocketOutlined />}
              onClick={handleGenerateVolumeProfiles}
              loading={isGeneratingProfiles}
            >
              {profileGenerateMode === 'append'
                ? '开始AI新增'
                : (profileReady ? '开始重新生成' : '开始生成')}
            </Button>
          </div>
        </div>
      </Modal>
  )
}
