import { Drawer, Button, Input, Spin } from 'antd'
import type { MessageInstance } from 'antd/es/message/interface'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import TaskAISettings from '../TaskAISettings'

interface ManuscriptReviewDrawerProps {
  open: boolean
  onOpenChange: (value: boolean) => void
  loading: boolean
  result: string
  model: string
  defaultModel: string
  templateId: number
  onModelChange: (value: string) => void
  onTemplateChange: (value: number) => void
  input: string
  onInputChange: (value: string) => void
  onStart: () => void
  onStop: () => void
  onResultChange: (value: string) => void
  message: Pick<MessageInstance, 'success' | 'error'>
}

export default function ManuscriptReviewDrawer({
  open: reviewDrawerVisible,
  onOpenChange: setReviewDrawerVisible,
  loading: isReviewing,
  result: reviewResult,
  model: reviewTaskModel,
  defaultModel: selectedModel,
  templateId: reviewTaskTemplate,
  onModelChange: setReviewTaskModel,
  onTemplateChange: setReviewTaskTemplate,
  input: reviewInput,
  onInputChange: setReviewInput,
  onStart: executeReviewManuscript,
  onStop: handleStopReviewManuscript,
  onResultChange: setReviewResult,
  message,
}: ManuscriptReviewDrawerProps) {
  return (
    <Drawer
      title={
        <div className="studio-task-drawer-title">
          <span className="studio-task-title-badge review">审</span>
          <span className="studio-task-title-text">AI 审稿</span>
        </div>
      }
      open={reviewDrawerVisible}
      onClose={() => setReviewDrawerVisible(false)}
      width="min(740px, 94vw)"
      className="studio-task-drawer"
      bodyStyle={{ padding: 0, overflow: 'hidden' }}
    >
      {!isReviewing && !reviewResult ? (
        <div className="studio-task-shell">
          <div className="studio-task-header-bar">
            <TaskAISettings
              category="review"
              model={reviewTaskModel || selectedModel}
              templateId={reviewTaskTemplate}
              onModelChange={setReviewTaskModel}
              onTemplateChange={value => setReviewTaskTemplate(value || 0)}
              disabled={isReviewing}
              hideDescription
            />
          </div>
          <div className="studio-task-input-card">
            <div className="studio-task-input-meta">
              <span className="studio-task-input-heading">待审稿文本</span>
              <div className="studio-task-meta-tools">
                <span className="studio-task-wordcount">
                  {reviewInput ? `${reviewInput.length} 字` : '0 字'}
                </span>
                {reviewInput && (
                  <Button
                    type="link"
                    size="small"
                    className="studio-task-clear-btn"
                    onClick={() => setReviewInput('')}
                    disabled={isReviewing}
                  >
                    清空
                  </Button>
                )}
              </div>
            </div>
            <div className="studio-task-textarea-wrap">
              <Input.TextArea
                className="studio-task-textarea"
                value={reviewInput}
                onChange={event => setReviewInput(event.target.value)}
                placeholder="粘贴需要审稿的正文内容…"
              />
            </div>
          </div>
          <div className="studio-task-footer-bar">
            <Button
              type="primary"
              size="large"
              className="studio-task-primary-btn"
              onClick={executeReviewManuscript}
              disabled={!reviewInput.trim() || isReviewing}
              loading={isReviewing}
            >
              开始审稿
            </Button>
          </div>
        </div>
      ) : (
        <div className="studio-task-output-shell">
          <div className="studio-task-output-bar">
            <div className="studio-task-status-info">
              <span className="studio-task-output-badge">审稿意见</span>
              {isReviewing ? (
                <span className="studio-task-live-tag">
                  <i /> 实时审稿生成中...
                </span>
              ) : (
                reviewResult && (
                  <span className="studio-task-count-tag">
                    {reviewResult.length} 字
                  </span>
                )
              )}
            </div>
            <div className="studio-task-output-actions">
              {isReviewing && (
                <Button
                  danger
                  size="middle"
                  onClick={handleStopReviewManuscript}
                >
                  停止生成
                </Button>
              )}
              {!isReviewing && (
                <Button
                  type="default"
                  size="middle"
                  onClick={() => setReviewResult('')}
                >
                  重新审稿
                </Button>
              )}
              {reviewResult && (
                <Button
                  type="primary"
                  size="middle"
                  onClick={() =>
                    navigator.clipboard
                      .writeText(reviewResult)
                      .then(() => message.success('已复制审稿结果'))
                      .catch(() => message.error('复制失败'))
                  }
                >
                  复制结果
                </Button>
              )}
            </div>
          </div>
          <div className="studio-task-output-body">
            {reviewResult ? (
              <div className="studio-task-markdown">
                <ReactMarkdown remarkPlugins={[remarkGfm]}>{reviewResult}</ReactMarkdown>
                {isReviewing && <span className="studio-task-cursor" />}
              </div>
            ) : (
              <div className="studio-task-loading-state">
                <div className="studio-task-thinking-icon"><Spin /></div>
                <strong>正在思考，准备审稿意见</strong>
                <p>模型正在阅读正文，分析剧情、人物和表达。首段结果返回后会实时展示。</p>
                <div className="studio-task-skeleton" aria-hidden="true"><i /><i /><i /></div>
              </div>
            )}
          </div>
        </div>
      )}
    </Drawer>
  )
}
