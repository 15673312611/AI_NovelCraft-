import React from 'react'

import { Spin, Modal, Button, Tag, Input } from 'antd'
import { RocketOutlined, SaveOutlined, ReloadOutlined, EditOutlined } from '@ant-design/icons'

import ReactMarkdown from 'react-markdown'
import rehypeRaw from 'rehype-raw'
import remarkBreaks from 'remark-breaks'
import remarkGfm from 'remark-gfm'

import { NovelVolume } from '@/services/novelVolumeService'

import { normalizeOutlineMarkdown } from '@/utils/writingStreamChunks'

interface NextVolumeBlueprintModalProps {
  nextVolumeBlueprintModalVisible: boolean
  handleCloseNextVolumeBlueprintModal: () => void
  isSavingNextVolumeBlueprint: boolean
  VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX: number
  nextVolumeSourceVolume: NovelVolume | null
  isGeneratingNextVolume: boolean
  nextVolumeBlueprint: string
  nextVolumeBlueprintEditing: boolean
  setNextVolumeBlueprintEditing: React.Dispatch<React.SetStateAction<boolean>>
  setNextVolumeBlueprint: React.Dispatch<React.SetStateAction<string>>
  nextVolumeGenerationStatus: string
  nextVolumeIdea: string
  setNextVolumeIdea: React.Dispatch<React.SetStateAction<string>>
  handleRegenerateNextVolumeBlueprint: () => void
  handleSaveNextVolumeBlueprint: () => Promise<void>
}

export default function NextVolumeBlueprintModal({
  nextVolumeBlueprintModalVisible,
  handleCloseNextVolumeBlueprintModal,
  isSavingNextVolumeBlueprint,
  VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX,
  nextVolumeSourceVolume,
  isGeneratingNextVolume,
  nextVolumeBlueprint,
  nextVolumeBlueprintEditing,
  setNextVolumeBlueprintEditing,
  setNextVolumeBlueprint,
  nextVolumeGenerationStatus,
  nextVolumeIdea,
  setNextVolumeIdea,
  handleRegenerateNextVolumeBlueprint,
  handleSaveNextVolumeBlueprint
}: NextVolumeBlueprintModalProps) {
  return (
    <Modal
        title={null}
        open={nextVolumeBlueprintModalVisible}
        onCancel={handleCloseNextVolumeBlueprintModal}
        closable={!isSavingNextVolumeBlueprint}
        maskClosable={false}
        keyboard={!isSavingNextVolumeBlueprint}
        footer={null}
        centered
        width={1380}
        className="next-volume-blueprint-modal"
        zIndex={VOLUME_PLANNING_GENERATE_MODAL_Z_INDEX}
        destroyOnClose={false}
        styles={{
          content: { padding: 0, borderRadius: 20, overflow: 'hidden' },
          body: { padding: 0, maxHeight: '90vh' },
        }}
      >
        <div className="next-volume-blueprint-dialog">
          <div className="next-volume-blueprint-dialog__header">
            <div>
              <div className="next-volume-blueprint-dialog__eyebrow">
                <RocketOutlined /> 下一卷规划
              </div>
              <h3>结束「{nextVolumeSourceVolume?.title || '当前卷'}」，开启下一卷</h3>
              <p>蓝图会以当前卷已写正文为卷尾，生成过程中内容会实时显示在下方。</p>
            </div>
            <Tag color={isGeneratingNextVolume ? 'processing' : nextVolumeBlueprint.trim() ? 'success' : 'default'}>
              {isGeneratingNextVolume ? '正在流式生成' : nextVolumeBlueprint.trim() ? '可编辑' : '准备中'}
            </Tag>
          </div>

          <div className="next-volume-blueprint-dialog__body">
            <section className="next-volume-blueprint-editor">
              <div className="next-volume-blueprint-section-title">
                <span>下一卷蓝图</span>
                <div className="next-volume-blueprint-section-actions">
                  <span className="next-volume-blueprint-section-hint">
                    {isGeneratingNextVolume ? '内容正在生成…' : nextVolumeBlueprintEditing ? '修改后可切换预览' : 'Markdown 预览'}
                  </span>
                  {!isGeneratingNextVolume && nextVolumeBlueprint.trim() && (
                    <Button
                      type="text"
                      size="small"
                      icon={<EditOutlined />}
                      onClick={() => setNextVolumeBlueprintEditing((editing) => !editing)}
                      disabled={isSavingNextVolumeBlueprint}
                    >
                      {nextVolumeBlueprintEditing ? '预览' : '编辑'}
                    </Button>
                  )}
                </div>
              </div>
              <div className={`next-volume-blueprint-textarea-wrap ${nextVolumeBlueprint.trim() ? 'has-content' : 'is-empty'}`}>
                {nextVolumeBlueprintEditing ? (
                  <Input.TextArea
                    className="next-volume-blueprint-textarea"
                    value={nextVolumeBlueprint}
                    onChange={(event) => setNextVolumeBlueprint(event.target.value)}
                    disabled={isSavingNextVolumeBlueprint}
                    placeholder="AI生成的下一卷蓝图会显示在这里..."
                    rows={28}
                  />
                ) : nextVolumeBlueprint.trim() ? (
                  <div className="next-volume-blueprint-markdown" aria-live="polite">
                    <ReactMarkdown remarkPlugins={[remarkGfm, remarkBreaks]} rehypePlugins={[rehypeRaw]}>
                      {normalizeOutlineMarkdown(nextVolumeBlueprint)}
                    </ReactMarkdown>
                  </div>
                ) : null}
                {!nextVolumeBlueprint.trim() && (
                  <div className="next-volume-blueprint-empty-state">
                    {isGeneratingNextVolume ? <Spin size="small" /> : null}
                    <span>
                      {isGeneratingNextVolume
                        ? '正在等待 AI 输出下一卷蓝图…'
                        : nextVolumeGenerationStatus || '下一卷蓝图内容会显示在这里'}
                    </span>
                  </div>
                )}
              </div>
            </section>

            <aside className="next-volume-blueprint-dialog__aside">
              <div className="next-volume-blueprint-status" role="status" aria-live="polite">
                <span className={`next-volume-blueprint-status__dot ${isGeneratingNextVolume ? 'is-running' : ''}`} />
                <span>{nextVolumeGenerationStatus || '准备生成下一卷蓝图'}</span>
              </div>

              <div className="next-volume-blueprint-context">
                <div className="next-volume-blueprint-context__label">生成参考（不会写入下方输出框）</div>
                <div className="next-volume-blueprint-context__value">{nextVolumeSourceVolume?.title || '未命名卷'}</div>
                <div className="next-volume-blueprint-context__range">
                  第 {nextVolumeSourceVolume?.chapterStart || '-'} - {nextVolumeSourceVolume?.chapterEnd || '-'} 章
                </div>
              </div>

              <div className="next-volume-blueprint-requirement">
                <div className="next-volume-blueprint-section-title">
                  <span>调整方向</span>
                  <span className="next-volume-blueprint-section-hint">重新生成时生效</span>
                </div>
                <Input.TextArea
                  value={nextVolumeIdea}
                  onChange={(event) => setNextVolumeIdea(event.target.value)}
                  disabled={isSavingNextVolumeBlueprint}
                  rows={7}
                  placeholder="例如：推进主角与反派的正面冲突，加入新地图和一个反转..."
                />
              </div>

              <div className="next-volume-blueprint-tips">
                <div>可以先编辑蓝图，再保存开启下一卷。</div>
                <div>不满意时填写调整方向，点击“重新生成”即可替换当前内容。</div>
                <div>未写完的当前卷章纲不会被带入下一卷。</div>
              </div>
            </aside>
          </div>

          <div className="next-volume-blueprint-dialog__footer">
            <Button onClick={handleCloseNextVolumeBlueprintModal} disabled={isSavingNextVolumeBlueprint}>
              稍后处理
            </Button>
            <div className="next-volume-blueprint-dialog__footer-actions">
              <Button
                icon={<ReloadOutlined />}
                onClick={handleRegenerateNextVolumeBlueprint}
                loading={isGeneratingNextVolume}
                disabled={isSavingNextVolumeBlueprint}
              >
                重新生成
              </Button>
              <Button
                type="primary"
                icon={<SaveOutlined />}
                onClick={handleSaveNextVolumeBlueprint}
                loading={isSavingNextVolumeBlueprint}
                disabled={isGeneratingNextVolume || !nextVolumeBlueprint.trim()}
              >
                保存并开启下一卷
              </Button>
            </div>
          </div>
        </div>
      </Modal>
  )
}
