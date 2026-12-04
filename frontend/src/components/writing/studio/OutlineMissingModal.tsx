import React from 'react'

import { Modal, Button } from 'antd'
import { FileTextOutlined, RocketOutlined } from '@ant-design/icons'

import type { Chapter } from '@/services/chapterServiceForStudio'

interface OutlineMissingModalProps {
  outlineMissingModalVisible: boolean
  setOutlineMissingModalVisible: React.Dispatch<React.SetStateAction<boolean>>
  outlineMissingSource: "generate" | "outline"
  selectedChapter: Chapter | null
  openVolumePlanningFromGeneratePrompt: () => Promise<void>
  openOutlineGenerateModal: () => Promise<void>
  nextOutlineBatchInfo: { isComplete: boolean; isFirstBatch: boolean; startCiv: number; endCiv: number; count: number; rangeLabel: string; buttonLabel: string; shortButtonLabel: string; fullDescription: string; actionPrefix?: undefined; } | { isComplete: boolean; isFirstBatch: boolean; startCiv: number; endCiv: number; count: number; rangeLabel: string; actionPrefix: string; buttonLabel: string; shortButtonLabel: string; fullDescription: string; }
  outlineBatchSize: number
  handleSendAIRequest: (skipPlanningCheck?: boolean | React.MouseEvent) => Promise<void>
}

export default function OutlineMissingModal({
  outlineMissingModalVisible,
  setOutlineMissingModalVisible,
  outlineMissingSource,
  selectedChapter,
  openVolumePlanningFromGeneratePrompt,
  openOutlineGenerateModal,
  nextOutlineBatchInfo,
  outlineBatchSize,
  handleSendAIRequest
}: OutlineMissingModalProps) {
  return (
    <Modal
        title={null}
        open={outlineMissingModalVisible}
        onCancel={() => setOutlineMissingModalVisible(false)}
        width={520}
        footer={null}
        centered
        className="outline-missing-modal"
      >
        <div style={{ padding: '32px 24px' }}>
          {/* 图标和标题 */}
          <div style={{ textAlign: 'center', marginBottom: 28 }}>
            <div style={{
              width: 72,
              height: 72,
              borderRadius: '50%',
              background: 'linear-gradient(135deg, #fff7e6 0%, #ffe7ba 100%)',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              margin: '0 auto 18px',
              boxShadow: '0 6px 16px rgba(250, 173, 20, 0.25), 0 0 0 4px rgba(250, 173, 20, 0.08)',
              position: 'relative' as const,
              overflow: 'hidden'
            }}>
              <div style={{
                position: 'absolute',
                top: -2,
                right: -2,
                width: 24,
                height: 24,
                borderRadius: '50%',
                background: 'rgba(255, 255, 255, 0.3)',
                filter: 'blur(8px)'
              }} />
              <FileTextOutlined style={{ fontSize: 32, color: '#fa8c16' }} />
            </div>
            <h3 style={{ 
              fontSize: 20, 
              fontWeight: 600, 
              color: '#1f2937', 
              margin: '0 0 8px 0',
              letterSpacing: '0.3px'
            }}>
              {outlineMissingSource === 'generate' ? '请先生成后续章纲' : '细纲尚未生成'}
            </h3>
            <p style={{ 
              fontSize: 13, 
              color: '#94a3b8', 
              margin: 0,
              fontWeight: 400
            }}>
              {outlineMissingSource === 'generate' ? '已有章纲写完后，可以继续规划本卷后续章节' : '当前章节缺少写作指导'}
            </p>
          </div>
          
          {/* 说明内容 */}
          <div style={{
            background: 'linear-gradient(135deg, #fffbeb 0%, #fef3c7 100%)',
            borderRadius: 12,
            padding: '18px 20px',
            marginBottom: 28,
            border: '1px solid #fde68a',
            position: 'relative' as const,
            overflow: 'hidden'
          }}>
            <div style={{
              position: 'absolute',
              top: 0,
              left: 0,
              width: 4,
              height: '100%',
              background: 'linear-gradient(180deg, #f59e0b 0%, #d97706 100%)'
            }} />
            <p style={{ 
              marginBottom: 12, 
              fontSize: 14, 
              color: '#92400e',
              fontWeight: 500,
              paddingLeft: 8
            }}>
              {outlineMissingSource === 'generate' ? (
                <>
                  当前章节（<strong style={{ color: '#78350f' }}>第 {selectedChapter?.chapterNumber} 章</strong>）尚未生成章纲，这不代表当前卷已经结束。
                </>
              ) : (
                <>
                  当前章节（<strong style={{ color: '#78350f' }}>第 {selectedChapter?.chapterNumber} 章</strong>）尚未生成细纲。
                </>
              )}
            </p>
            <p style={{ 
              marginBottom: 0, 
              fontSize: 13, 
              color: '#a16207', 
              lineHeight: 1.7,
              paddingLeft: 8
            }}>
              {outlineMissingSource === 'generate'
                ? '请先生成本卷后续章纲，再继续生成正文。只有你确认结束本卷时，才需要开启下一卷。你也可以跳过章纲，直接生成正文。'
                : '细纲可以帮助 AI 更好地理解章节的方向、情节要点和情感基调，生成更符合预期的内容。'}
            </p>
          </div>
          
          {/* 操作按钮 */}
          <div style={{ display: 'flex', gap: 12, justifyContent: 'center' }}>
            <Button 
              size="large"
              onClick={() => setOutlineMissingModalVisible(false)}
              className="outline-cancel-btn"
              style={{ 
                minWidth: 100,
                height: 44,
                borderRadius: 11,
                fontWeight: 500,
                fontSize: 14,
                border: '1px solid #e5e7eb',
                background: 'linear-gradient(180deg, #ffffff 0%, #f9fafb 100%)',
                boxShadow: '0 1px 3px rgba(0, 0, 0, 0.06), inset 0 1px 0 rgba(255, 255, 255, 0.8)',
                transition: 'all 0.25s cubic-bezier(0.4, 0, 0.2, 1)',
                color: '#64748b'
              }}
              onMouseEnter={(e) => {
                e.currentTarget.style.borderColor = '#cbd5e1'
                e.currentTarget.style.background = 'linear-gradient(180deg, #f9fafb 0%, #f1f5f9 100%)'
                e.currentTarget.style.color = '#475569'
                e.currentTarget.style.transform = 'translateY(-1px)'
                e.currentTarget.style.boxShadow = '0 2px 6px rgba(0, 0, 0, 0.08), inset 0 1px 0 rgba(255, 255, 255, 0.8)'
              }}
              onMouseLeave={(e) => {
                e.currentTarget.style.borderColor = '#e5e7eb'
                e.currentTarget.style.background = 'linear-gradient(180deg, #ffffff 0%, #f9fafb 100%)'
                e.currentTarget.style.color = '#64748b'
                e.currentTarget.style.transform = 'translateY(0)'
                e.currentTarget.style.boxShadow = '0 1px 3px rgba(0, 0, 0, 0.06), inset 0 1px 0 rgba(255, 255, 255, 0.8)'
              }}
            >
              取消
            </Button>
            <Button 
              type={outlineMissingSource === 'outline' ? 'primary' : 'default'}
              size="large"
              icon={<FileTextOutlined />}
              onClick={() => {
                openOutlineGenerateModal()
              }}
              style={{ 
                minWidth: 130,
                height: 44,
                borderRadius: 11,
                fontWeight: outlineMissingSource === 'outline' ? 600 : 500,
                fontSize: outlineMissingSource === 'outline' ? 15 : 14,
                background: outlineMissingSource === 'outline'
                  ? 'linear-gradient(145deg, #667eea 0%, #5a67d8 50%, #764ba2 100%)'
                  : 'linear-gradient(180deg, #f0f5ff 0%, #e6edff 100%)',
                borderColor: outlineMissingSource === 'outline' ? 'transparent' : '#adc6ff',
                color: outlineMissingSource === 'outline' ? '#fff' : '#2f54eb',
                boxShadow: outlineMissingSource === 'outline'
                  ? '0 4px 16px rgba(102, 126, 234, 0.4), 0 2px 8px rgba(102, 126, 234, 0.25), inset 0 1px 2px rgba(255, 255, 255, 0.2)'
                  : '0 2px 8px rgba(47, 84, 235, 0.15), inset 0 1px 1px rgba(255, 255, 255, 0.8)',
                transition: 'all 0.25s cubic-bezier(0.4, 0, 0.2, 1)',
              }}
              onMouseEnter={(e) => {
                if (outlineMissingSource === 'outline') {
                  e.currentTarget.style.transform = 'translateY(-2px)'
                  e.currentTarget.style.boxShadow = '0 6px 20px rgba(102, 126, 234, 0.45), 0 3px 10px rgba(102, 126, 234, 0.3), inset 0 1px 2px rgba(255, 255, 255, 0.25)'
                } else {
                  e.currentTarget.style.background = 'linear-gradient(180deg, #e6edff 0%, #d6e4ff 100%)'
                  e.currentTarget.style.borderColor = '#91a7ff'
                  e.currentTarget.style.transform = 'translateY(-1px)'
                  e.currentTarget.style.boxShadow = '0 4px 12px rgba(47, 84, 235, 0.2), inset 0 1px 1px rgba(255, 255, 255, 0.8)'
                }
              }}
              onMouseLeave={(e) => {
                if (outlineMissingSource === 'outline') {
                  e.currentTarget.style.transform = 'translateY(0)'
                  e.currentTarget.style.boxShadow = '0 4px 16px rgba(102, 126, 234, 0.4), 0 2px 8px rgba(102, 126, 234, 0.25), inset 0 1px 2px rgba(255, 255, 255, 0.2)'
                } else {
                  e.currentTarget.style.background = 'linear-gradient(180deg, #f0f5ff 0%, #e6edff 100%)'
                  e.currentTarget.style.borderColor = '#adc6ff'
                  e.currentTarget.style.transform = 'translateY(0)'
                  e.currentTarget.style.boxShadow = '0 2px 8px rgba(47, 84, 235, 0.15), inset 0 1px 1px rgba(255, 255, 255, 0.8)'
                }
              }}
            >
              {outlineMissingSource === 'generate'
                ? '生成后续章纲'
                : (nextOutlineBatchInfo.rangeLabel ? `生成细纲 (${nextOutlineBatchInfo.rangeLabel})` : `生成细纲 (${outlineBatchSize}章)`)}
            </Button>
            {/* 仅当从“生成”按钮进入时显示“继续生成”按钮 */}
            {outlineMissingSource === 'generate' && (
              <Button 
                type="primary"
                size="large"
                icon={<RocketOutlined />}
                onClick={() => {
                  setOutlineMissingModalVisible(false)
                  handleSendAIRequest(true)
                }}
                style={{ 
                  minWidth: 130,
                  height: 44,
                  borderRadius: 11,
                  fontWeight: 600,
                  fontSize: 15,
                  letterSpacing: '0.4px',
                  background: 'linear-gradient(145deg, #667eea 0%, #5a67d8 50%, #764ba2 100%)',
                  border: 'none',
                  boxShadow: '0 4px 16px rgba(102, 126, 234, 0.4), 0 2px 8px rgba(102, 126, 234, 0.25), inset 0 1px 2px rgba(255, 255, 255, 0.2)',
                  transition: 'all 0.25s cubic-bezier(0.4, 0, 0.2, 1)',
                }}
                onMouseEnter={(e) => {
                  e.currentTarget.style.transform = 'translateY(-2px)'
                  e.currentTarget.style.boxShadow = '0 6px 20px rgba(102, 126, 234, 0.45), 0 3px 10px rgba(102, 126, 234, 0.3), inset 0 1px 2px rgba(255, 255, 255, 0.25)'
                }}
                onMouseLeave={(e) => {
                  e.currentTarget.style.transform = 'translateY(0)'
                  e.currentTarget.style.boxShadow = '0 4px 16px rgba(102, 126, 234, 0.4), 0 2px 8px rgba(102, 126, 234, 0.25), inset 0 1px 2px rgba(255, 255, 255, 0.2)'
                }}
              >
                继续生成
              </Button>
            )}
          </div>
        </div>
      </Modal>
  )
}
