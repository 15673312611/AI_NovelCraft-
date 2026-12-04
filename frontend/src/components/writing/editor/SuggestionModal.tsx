import { Modal, Button, Spin } from 'antd'
import { BulbOutlined } from '@ant-design/icons'
import type { SmartSuggestion } from '@/services/smartSuggestionService'

interface SuggestionModalProps {
  open: boolean
  onClose: () => void
  loading: boolean
  onAnalyze: () => void
  suggestions: Array<SmartSuggestion & { applied?: boolean }>
  onApplyAll: () => void
  onApplySingle: (index: number) => void
}

export default function SuggestionModal({
  open: suggestionModalVisible,
  onClose: closeSuggestionModal,
  loading: isAnalyzingSuggestions,
  onAnalyze: handleAnalyzeSuggestions,
  suggestions,
  onApplyAll: handleApplyAllSuggestions,
  onApplySingle: handleApplySingleSuggestion,
}: SuggestionModalProps) {
  return (
    <Modal
      title={
        <div style={{
          fontSize: '18px',
          fontWeight: 600,
          color: '#0f172a',
          display: 'flex',
          alignItems: 'center',
          gap: '8px'
        }}>
          <BulbOutlined style={{ color: '#0f172a' }} />
          <span>AI智能建议</span>
        </div>
      }
      open={suggestionModalVisible}
      width={1000}
      onCancel={closeSuggestionModal}
      footer={[
        <Button
          key="close"
          onClick={closeSuggestionModal}
          size="large"
          style={{ borderRadius: '8px' }}
        >
          关闭
        </Button>,
        <Button
          key="analyze"
          type="primary"
          loading={isAnalyzingSuggestions}
          onClick={handleAnalyzeSuggestions}
          size="large"
          disabled={isAnalyzingSuggestions}
          style={{
            borderRadius: '8px',
            background: 'linear-gradient(135deg, #3b82f6 0%, #2563eb 100%)',
            border: 'none',
            boxShadow: '0 4px 12px rgba(59, 130, 246, 0.3)'
          }}
        >
          {isAnalyzingSuggestions ? '分析中...' : suggestions.length > 0 ? '重新分析' : '开始分析'}
        </Button>,
        <Button
          key="applyAll"
          type="primary"
          disabled={isAnalyzingSuggestions || suggestions.length === 0 || suggestions.every(s => s.applied)}
          onClick={handleApplyAllSuggestions}
          size="large"
          style={{
            borderRadius: '8px',
            background: suggestions.length > 0 && !suggestions.every(s => s.applied)
              ? 'linear-gradient(135deg, #10b981 0%, #059669 100%)'
              : undefined,
            border: 'none',
            boxShadow: suggestions.length > 0 && !suggestions.every(s => s.applied)
              ? '0 4px 12px rgba(16, 185, 129, 0.3)'
              : undefined
          }}
        >
          一键应用全部
        </Button>
      ]}
      styles={{
        body: { maxHeight: '600px', overflowY: 'auto', padding: '24px' }
      }}
    >
      <div>
        {isAnalyzingSuggestions && (
          <div style={{
            textAlign: 'center',
            padding: '60px 20px'
          }}>
            <Spin size="large" />
            <div style={{ marginTop: '20px', color: '#64748b', fontSize: '14px' }}>
              AI正在分析内容，寻找改进建议...
            </div>
          </div>
        )}

        {!isAnalyzingSuggestions && suggestions.length > 0 && (
          <div>
            <div style={{
              fontSize: '14px',
              fontWeight: 600,
              color: '#1e293b',
              marginBottom: '16px',
              padding: '12px 16px',
              background: 'linear-gradient(135deg, #f0f9ff 0%, #e0f2fe 100%)',
              borderRadius: '8px',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between'
            }}>
              <span>发现 {suggestions.filter(s => !s.applied).length} 条建议</span>
              <span style={{ fontSize: '12px', color: '#64748b', fontWeight: 400 }}>
                已应用 {suggestions.filter(s => s.applied).length} 条
              </span>
            </div>

            <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
              {suggestions.map((suggestion, index) => {
                const typeColors: Record<string, { bg: string; text: string; label: string }> = {
                  grammar: { bg: '#fef3c7', text: '#92400e', label: '语法' },
                  logic: { bg: '#fecaca', text: '#991b1b', label: '逻辑' },
                  redundant: { bg: '#ddd6fe', text: '#5b21b6', label: '冗余' },
                  improvement: { bg: '#bfdbfe', text: '#1e40af', label: '改进' },
                  inconsistency: { bg: '#fecdd3', text: '#9f1239', label: '矛盾' },
                  style: { bg: '#d1fae5', text: '#065f46', label: '文风' }
                }

                const actionLabels: Record<string, string> = {
                  replace: '替换',
                  delete: '删除',
                  insert: '插入'
                }

                const severityColors: Record<string, { bg: string; text: string }> = {
                  high: { bg: '#fee2e2', text: '#dc2626' },
                  medium: { bg: '#fed7aa', text: '#ea580c' },
                  low: { bg: '#fef9c3', text: '#ca8a04' }
                }

                const typeInfo = typeColors[suggestion.type] || { bg: '#e2e8f0', text: '#475569', label: '其他' }
                const severityInfo = severityColors[suggestion.severity] || { bg: '#e2e8f0', text: '#475569' }

                return (
                  <div
                    key={index}
                    style={{
                      padding: '16px',
                      background: suggestion.applied ? '#f8fafc' : '#ffffff',
                      border: suggestion.applied ? '1px solid #e2e8f0' : '1px solid #cbd5e1',
                      borderRadius: '8px',
                      opacity: suggestion.applied ? 0.6 : 1,
                      transition: 'all 0.3s ease'
                    }}
                  >
                    <div style={{ display: 'flex', alignItems: 'flex-start', gap: '12px' }}>
                      <div style={{ flex: 1 }}>
                        <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '8px' }}>
                          <span style={{
                            padding: '2px 8px',
                            borderRadius: '4px',
                            fontSize: '12px',
                            fontWeight: 500,
                            background: typeInfo.bg,
                            color: typeInfo.text
                          }}>
                            {typeInfo.label}
                          </span>
                          <span style={{
                            padding: '2px 8px',
                            borderRadius: '4px',
                            fontSize: '12px',
                            background: severityInfo.bg,
                            color: severityInfo.text
                          }}>
                            {suggestion.severity === 'high' ? '严重' : suggestion.severity === 'medium' ? '中等' : '轻微'}
                          </span>
                          <span style={{
                            padding: '2px 8px',
                            borderRadius: '4px',
                            fontSize: '12px',
                            background: '#f1f5f9',
                            color: '#475569'
                          }}>
                            {actionLabels[suggestion.action]}
                          </span>
                        </div>

                        <div style={{ fontSize: '13px', color: '#64748b', marginBottom: '8px' }}>
                          {suggestion.context}
                        </div>

                        <div style={{ display: 'flex', gap: '12px', marginBottom: '8px' }}>
                          {suggestion.action !== 'insert' && (
                            <div style={{ flex: 1 }}>
                              <div style={{ fontSize: '12px', color: '#94a3b8', marginBottom: '4px' }}>原文：</div>
                              <div style={{
                                padding: '8px 12px',
                                background: '#fef2f2',
                                border: '1px solid #fecaca',
                                borderRadius: '6px',
                                fontSize: '13px',
                                color: '#dc2626',
                                textDecoration: suggestion.action === 'delete' ? 'line-through' : 'none'
                              }}>
                                {suggestion.original}
                              </div>
                            </div>
                          )}
                          {suggestion.suggested && (
                            <div style={{ flex: 1 }}>
                              <div style={{ fontSize: '12px', color: '#94a3b8', marginBottom: '4px' }}>
                                {suggestion.action === 'insert' ? '插入内容：' : '建议：'}
                              </div>
                              <div style={{
                                padding: '8px 12px',
                                background: '#f0fdf4',
                                border: '1px solid #bbf7d0',
                                borderRadius: '6px',
                                fontSize: '13px',
                                color: '#16a34a'
                              }}>
                                {suggestion.suggested}
                              </div>
                            </div>
                          )}
                        </div>

                        <div style={{
                          fontSize: '13px',
                          color: '#475569',
                          padding: '8px 12px',
                          background: '#f8fafc',
                          borderRadius: '6px',
                          borderLeft: '3px solid #3b82f6'
                        }}>
                          💡 {suggestion.reason}
                        </div>
                      </div>

                      <Button
                        type="primary"
                        size="small"
                        disabled={suggestion.applied}
                        onClick={() => handleApplySingleSuggestion(index)}
                        style={{
                          borderRadius: '6px',
                          background: suggestion.applied ? undefined : 'linear-gradient(135deg, #10b981 0%, #059669 100%)',
                          border: 'none',
                          minWidth: '80px'
                        }}
                      >
                        {suggestion.applied ? '已应用' : '应用'}
                      </Button>
                    </div>
                  </div>
                )
              })}
            </div>
          </div>
        )}

        {!isAnalyzingSuggestions && suggestions.length === 0 && (
          <div style={{
            textAlign: 'center',
            padding: '60px 20px',
            color: '#94a3b8'
          }}>
            <div style={{ fontSize: '48px', marginBottom: '16px' }}><BulbOutlined /></div>
            <div style={{ fontSize: '15px', marginBottom: '8px' }}>点击"开始分析"按钮</div>
            <div style={{ fontSize: '13px', color: '#cbd5e1' }}>
              AI将分析内容并提供改进建议
            </div>
          </div>
        )}
      </div>
    </Modal>
  )
}
