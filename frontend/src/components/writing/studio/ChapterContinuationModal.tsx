import React from 'react'

import { Spin, Modal, Button, Input } from 'antd'
import { EditOutlined } from '@ant-design/icons'

interface ChapterContinuationModalProps {
  continuationModalVisible: boolean
  continuationGenerating: boolean
  handleCloseChapterContinuation: () => void
  handleStopChapterContinuation: () => void
  handleStartChapterContinuation: () => Promise<void>
  continuationOutput: string
  handleApplyChapterContinuation: () => void
  continuationSource: { chapterId: number; position: number; prefix: string; suffix: string; originalContent: string; } | null
  continuationRequirement: string
  setContinuationRequirement: React.Dispatch<React.SetStateAction<string>>
  continuationPhase: string
}

export default function ChapterContinuationModal({
  continuationModalVisible,
  continuationGenerating,
  handleCloseChapterContinuation,
  handleStopChapterContinuation,
  handleStartChapterContinuation,
  continuationOutput,
  handleApplyChapterContinuation,
  continuationSource,
  continuationRequirement,
  setContinuationRequirement,
  continuationPhase
}: ChapterContinuationModalProps) {
  return (
    <Modal
        title={
          <div className="chapter-continuation-title">
            <span className="chapter-continuation-title-icon"><EditOutlined /></span>
            <span>从这里续写</span>
          </div>
        }
        open={continuationModalVisible}
        width={900}
        centered
        maskClosable={!continuationGenerating}
        closable={!continuationGenerating}
        onCancel={handleCloseChapterContinuation}
        className="chapter-continuation-modal"
        footer={[
          <Button
            key="cancel"
            onClick={continuationGenerating ? handleStopChapterContinuation : handleCloseChapterContinuation}
          >
            {continuationGenerating ? '停止生成' : '取消'}
          </Button>,
          <Button
            key="generate"
            type="primary"
            loading={continuationGenerating}
            onClick={() => void handleStartChapterContinuation()}
          >
            {continuationGenerating ? '续写中...' : continuationOutput ? '重新续写' : '开始续写'}
          </Button>,
          <Button
            key="apply"
            type="primary"
            disabled={!continuationOutput.trim() || continuationGenerating}
            onClick={handleApplyChapterContinuation}
            className="chapter-continuation-apply-btn"
          >
            替换下方正文
          </Button>,
        ]}
      >
        <div className="chapter-continuation-dialog">
          <div className="chapter-continuation-meta">
            <div>
              <span className="chapter-continuation-meta-label">续写起点</span>
              <strong>
                {continuationSource
                  ? `光标前 ${continuationSource.prefix.replace(/\s/g, '').length} 字`
                  : '未选择位置'}
              </strong>
            </div>
            <span className="chapter-continuation-meta-tail">
              {continuationSource
                ? `下方 ${continuationSource.suffix.replace(/\s/g, '').length} 字将在确认后替换`
                : ''}
            </span>
          </div>

          <div className="chapter-continuation-field">
            <div className="chapter-continuation-field-head">
              <label htmlFor="chapter-continuation-requirement">本次续写要求</label>
              <span>可选</span>
            </div>
            <Input.TextArea
              id="chapter-continuation-requirement"
              value={continuationRequirement}
              onChange={(event) => setContinuationRequirement(event.target.value)}
              autoSize={{ minRows: 3, maxRows: 6 }}
              disabled={continuationGenerating}
              placeholder="例如：让主角先试探对方，不要立即揭示真相；保持当前叙述视角，结尾留下一个新的悬念。"
            />
          </div>

          <div className="chapter-continuation-preview">
            <div className="chapter-continuation-preview-head">
              <div>
                <span className="chapter-continuation-preview-label">新增续写预览</span>
                <span className="chapter-continuation-preview-hint">仅展示将接在光标后的新内容</span>
              </div>
              <span className="chapter-continuation-word-count">
                {continuationOutput.replace(/\s/g, '').length} 字
              </span>
            </div>
            <div className="chapter-continuation-preview-body">
              {continuationOutput ? (
                continuationOutput
              ) : (
                <span className="chapter-continuation-empty">
                  {continuationGenerating ? 'AI正在输出续写内容...' : '点击“开始续写”后，结果会流式显示在这里'}
                </span>
              )}
            </div>
          </div>

          {continuationPhase && (
            <div className={`chapter-continuation-status${continuationGenerating ? ' is-running' : ''}`}>
              {continuationGenerating && <Spin size="small" />}
              <span>{continuationPhase}</span>
            </div>
          )}

          <div className="chapter-continuation-notice">
            确认替换后会保留续写起点上方正文，并删除原起点下方内容；操作会进入正文自动保存流程。
          </div>
        </div>
      </Modal>
  )
}
