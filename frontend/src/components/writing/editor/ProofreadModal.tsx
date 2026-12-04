import { Modal, Button, Spin } from 'antd'
import { SearchOutlined, BulbOutlined } from '@ant-design/icons'

export interface ProofreadError {
  type: string
  original: string
  corrected: string
  position: number
  context: string
  reason: string
  applied?: boolean
}

interface ProofreadModalProps {
  open: boolean
  onClose: () => void
  loading: boolean
  onCheck: () => void
  errors: ProofreadError[]
  onApplyAll: () => void
  onApplySingle: (index: number) => void
}

export default function ProofreadModal({
  open: proofreadModalVisible,
  onClose: closeProofreadModal,
  loading: isProofreading,
  onCheck: handleProofread,
  errors: proofreadErrors,
  onApplyAll: handleApplyAllErrors,
  onApplySingle: handleApplySingleError,
}: ProofreadModalProps) {
  return (
    <Modal
      title={
        <div style={{
          fontSize: '18px',
          fontWeight: 600,
          color: '#1e293b',
          display: 'flex',
          alignItems: 'center',
          gap: '8px'
        }}>
          <SearchOutlined style={{ color: '#0f172a' }} />
          <span>AI智能纠错</span>
        </div>
      }
      open={proofreadModalVisible}
      width={900}
      onCancel={closeProofreadModal}
      footer={[
        <Button key="cancel" onClick={closeProofreadModal} size="large" style={{ borderRadius: '8px' }}>
          关闭
        </Button>,
        <Button
          key="check"
          type="primary"
          loading={isProofreading}
          onClick={handleProofread}
          size="large"
          disabled={isProofreading}
          style={{
            borderRadius: '8px',
            background: 'linear-gradient(135deg, #3b82f6 0%, #2563eb 100%)',
            border: 'none',
            fontWeight: 600
          }}
        >
          {proofreadErrors.length > 0 ? '重新检查' : '开始检查'}
        </Button>,
        <Button
          key="applyAll"
          type="primary"
          disabled={isProofreading || proofreadErrors.length === 0 || proofreadErrors.every(e => e.applied)}
          onClick={handleApplyAllErrors}
          size="large"
          style={{
            borderRadius: '8px',
            background: proofreadErrors.length > 0 && !proofreadErrors.every(e => e.applied)
              ? 'linear-gradient(135deg, #10b981 0%, #059669 100%)'
              : undefined,
            border: 'none',
            fontWeight: 600
          }}
        >
          ✅ 应用全部
        </Button>,
      ]}
      centered
      maskClosable={false}
      styles={{
        body: { padding: '24px', maxHeight: '600px', overflowY: 'auto' }
      }}
    >
      <div>
        {isProofreading && (
          <div style={{
            textAlign: 'center',
            padding: '60px 20px',
            color: '#64748b'
          }}>
            <Spin size="large" />
            <div style={{ marginTop: '20px', fontSize: '15px' }}>
              AI正在检查文本，请稍候...
            </div>
          </div>
        )}

        {!isProofreading && proofreadErrors.length > 0 && (
          <div>
            <div style={{
              fontSize: '14px',
              fontWeight: 600,
              color: '#1e293b',
              marginBottom: '16px',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between'
            }}>
              <span>发现 {proofreadErrors.filter(e => !e.applied).length} 个可能的错误</span>
              <span style={{ fontSize: '12px', color: '#64748b', fontWeight: 400 }}>
                已修复 {proofreadErrors.filter(e => e.applied).length} 个
              </span>
            </div>

            <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
              {proofreadErrors.map((error, index) => (
                <div
                  key={index}
                  style={{
                    padding: '16px',
                    background: error.applied ? '#f0fdf4' : '#fef2f2',
                    border: `2px solid ${error.applied ? '#86efac' : '#fecaca'}`,
                    borderRadius: '10px',
                    opacity: error.applied ? 0.6 : 1,
                    transition: 'all 0.3s ease'
                  }}
                >
                  <div style={{
                    display: 'flex',
                    alignItems: 'flex-start',
                    justifyContent: 'space-between',
                    marginBottom: '12px'
                  }}>
                    <div style={{ flex: 1 }}>
                      <div style={{
                        fontSize: '12px',
                        color: '#64748b',
                        marginBottom: '8px',
                        display: 'flex',
                        alignItems: 'center',
                        gap: '8px'
                      }}>
                        <span style={{
                          padding: '2px 8px',
                          background: error.type === 'typo' ? '#dbeafe' :
                                     error.type === 'name' ? '#fce7f3' :
                                     error.type === 'garbled' ? '#fee2e2' :
                                     error.type === 'punctuation' ? '#fef3c7' : '#e0e7ff',
                          borderRadius: '4px',
                          fontSize: '11px',
                          fontWeight: 600
                        }}>
                          {error.type === 'typo' ? '错别字' :
                           error.type === 'name' ? '名称错误' :
                           error.type === 'garbled' ? '乱码' :
                           error.type === 'punctuation' ? '标点' : '其他'}
                        </span>
                        {error.applied && (
                          <span style={{ color: '#10b981', fontSize: '12px' }}>✓ 已修复</span>
                        )}
                      </div>

                      <div style={{ marginBottom: '8px' }}>
                        <div style={{ fontSize: '13px', color: '#64748b', marginBottom: '4px' }}>
                          原文：
                        </div>
                        <div style={{
                          padding: '8px 12px',
                          background: '#fff',
                          borderRadius: '6px',
                          fontSize: '14px',
                          color: '#dc2626',
                          textDecoration: 'line-through'
                        }}>
                          {error.original}
                        </div>
                      </div>

                      <div style={{ marginBottom: '8px' }}>
                        <div style={{ fontSize: '13px', color: '#64748b', marginBottom: '4px' }}>
                          建议修改为：
                        </div>
                        <div style={{
                          padding: '8px 12px',
                          background: '#fff',
                          borderRadius: '6px',
                          fontSize: '14px',
                          color: '#059669',
                          fontWeight: 500
                        }}>
                          {error.corrected}
                        </div>
                      </div>

                      <div style={{ marginBottom: '8px' }}>
                        <div style={{ fontSize: '13px', color: '#64748b', marginBottom: '4px' }}>
                          上下文：
                        </div>
                        <div style={{
                          padding: '8px 12px',
                          background: '#f8fafc',
                          borderRadius: '6px',
                          fontSize: '13px',
                          color: '#475569',
                          lineHeight: '1.6'
                        }}>
                          {error.context}
                        </div>
                      </div>

                      {error.reason && (
                        <div style={{ fontSize: '12px', color: '#64748b', fontStyle: 'italic' }}>
                          <BulbOutlined /> {error.reason}
                        </div>
                      )}
                    </div>

                    <Button
                      type="primary"
                      size="small"
                      disabled={error.applied}
                      onClick={() => handleApplySingleError(index)}
                      style={{
                        marginLeft: '12px',
                        borderRadius: '6px',
                        background: error.applied ? undefined : 'linear-gradient(135deg, #10b981 0%, #059669 100%)',
                        border: 'none'
                      }}
                    >
                      {error.applied ? '已应用' : '应用'}
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}

        {!isProofreading && proofreadErrors.length === 0 && (
          <div style={{
            textAlign: 'center',
            padding: '60px 20px',
            color: '#94a3b8'
          }}>
            <div style={{ fontSize: '48px', marginBottom: '16px' }}><SearchOutlined /></div>
            <div style={{ fontSize: '15px', marginBottom: '8px' }}>点击"开始检查"按钮</div>
            <div style={{ fontSize: '13px', color: '#cbd5e1' }}>
              AI将检查错别字、名称错误、乱码等问题
            </div>
          </div>
        )}
      </div>
    </Modal>
  )
}
