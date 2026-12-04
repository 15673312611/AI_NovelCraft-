import { Modal, Button, Input, Spin } from 'antd'
import { HighlightOutlined } from '@ant-design/icons'

interface PolishModalProps {
  open: boolean
  onClose: () => void
  loading: boolean
  onGenerate: () => void
  result: string | null
  onApply: () => void
  instructions: string
  onInstructionsChange: (value: string) => void
  selection: { start: number; end: number; text: string } | null
}

export default function PolishModal({
  open: polishModalVisible,
  onClose: closePolishModal,
  loading: isPolishing,
  onGenerate: handlePolishSubmit,
  result: polishResult,
  onApply: handleApplyPolish,
  instructions: polishInstructions,
  onInstructionsChange: setPolishInstructions,
  selection: selectionInfo,
}: PolishModalProps) {
  return (
    <Modal
      open={polishModalVisible}
      title={
        <div style={{ fontSize: '18px', fontWeight: 700, color: '#1e293b', display: 'flex', alignItems: 'center', gap: '10px' }}>
          <HighlightOutlined style={{ fontSize: 20, color: '#7c3aed' }} />
          <span>AI重写助手</span>
        </div>
      }
      width={880}
      onCancel={closePolishModal}
      footer={[
        <Button key="cancel" onClick={closePolishModal} size="large" style={{ borderRadius: '8px' }}>
          取消
        </Button>,
        <Button
          key="polish"
          type="primary"
          loading={isPolishing}
          onClick={handlePolishSubmit}
          size="large"
          style={{
            borderRadius: '8px',
            background: 'linear-gradient(135deg, #10b981 0%, #059669 100%)',
            border: 'none',
            fontWeight: 600
          }}
        >
          生成润色
        </Button>,
        <Button
          key="apply"
          type="primary"
          disabled={!polishResult || isPolishing}
          onClick={handleApplyPolish}
          size="large"
          style={{
            borderRadius: '8px',
            background: polishResult && !isPolishing ? 'linear-gradient(135deg, #3b82f6 0%, #2563eb 100%)' : undefined,
            border: 'none',
            fontWeight: 600
          }}
        >
          应用到正文
        </Button>,
      ]}
      destroyOnClose
      centered
      maskClosable={false}
      styles={{
        body: { paddingTop: '24px', paddingBottom: '24px' },
        header: { paddingBottom: '20px', borderBottom: '2px solid #e2e8f0' }
      }}
    >
      <div className="polish-modal-body">
        <div className="polish-instruction">
          <div className="polish-section-title">修改要求</div>
          <Input.TextArea
            autoSize={{ minRows: 3, maxRows: 6 }}
            placeholder="希望怎么改？（AI将强制尝试换一种完全不同的写法，如有特殊要求请在此补充）"
            value={polishInstructions}
            onChange={(e) => setPolishInstructions(e.target.value)}
            style={{
              borderRadius: '10px',
              fontSize: '14px',
              padding: '12px 14px',
              border: '2px solid #e2e8f0',
              transition: 'all 0.25s ease'
            }}
          />
        </div>
        <div className="polish-result-columns">
          <div className="polish-column">
            <div className="polish-column-title">原文片段</div>
            <div className="polish-text-preview">{selectionInfo?.text || '（当前未选中文本）'}</div>
          </div>
          <div className="polish-column">
            <div className="polish-column-title">AI润色结果</div>
            <div className="polish-text-preview polish-result">
              {isPolishing ? (
                <div className="polish-loading">
                  <Spin />
                  <span>AI正在润色...</span>
                </div>
              ) : polishResult ? (
                polishResult
              ) : (
                '点击“生成润色”后展示结果'
              )}
            </div>
          </div>
        </div>
      </div>
    </Modal>
  )
}
