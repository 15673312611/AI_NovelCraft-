import { Modal, Button, Spin, message } from 'antd'
import { FileTextOutlined, BarChartOutlined, BulbOutlined } from '@ant-design/icons'

interface ChapterNameModalProps {
  open: boolean
  onClose: () => void
  loading: boolean
  onGenerate: () => void
  contentLength: number
  names: string[]
}

export default function ChapterNameModal({
  open: nameModalVisible,
  onClose: closeNameModal,
  loading: isGeneratingName,
  onGenerate: handleGenerateNames,
  contentLength,
  names: generatedNames,
}: ChapterNameModalProps) {
  return (
    <Modal
      open={nameModalVisible}
      title={
        <div style={{ fontSize: '18px', fontWeight: 700, color: '#1e293b', display: 'flex', alignItems: 'center', gap: '10px' }}>
          <FileTextOutlined style={{ fontSize: 20, color: '#2563eb' }} />
          <span>AI章节取名</span>
        </div>
      }
      width={680}
      onCancel={closeNameModal}
      footer={[
        <Button key="cancel" onClick={closeNameModal} size="large" style={{ borderRadius: '8px' }}>
          取消
        </Button>,
        <Button
          key="generate"
          type="primary"
          loading={isGeneratingName}
          onClick={handleGenerateNames}
          size="large"
          style={{
            borderRadius: '8px',
            background: 'linear-gradient(135deg, #10b981 0%, #059669 100%)',
            border: 'none',
            fontWeight: 600
          }}
        >
          生成标题
        </Button>,
      ]}
      destroyOnClose
      centered
      maskClosable={false}
    >
      <div style={{ padding: '16px 0' }}>
        <div style={{ marginBottom: '24px' }}>
          <div style={{
            fontSize: '14px',
            color: '#64748b',
            marginBottom: '12px',
            lineHeight: '1.6'
          }}>
            AI 将根据章节内容，为您生成 5 个简洁有力的标题建议。<br/>
            标题将突出核心情节，符合网文风格。
          </div>
          <div style={{
            padding: '12px 16px',
            background: '#f8fafc',
            borderRadius: '8px',
            border: '1px solid #e2e8f0',
            fontSize: '13px',
            color: '#475569'
          }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
              <BarChartOutlined style={{ color: '#2563eb' }} />
              <span>章节字数：<strong>{contentLength}</strong> 字</span>
            </div>
          </div>
        </div>

        {isGeneratingName && (
          <div style={{
            textAlign: 'center',
            padding: '40px 20px',
            color: '#64748b'
          }}>
            <Spin size="large" />
            <div style={{ marginTop: '16px', fontSize: '14px' }}>AI 正在分析章节内容...</div>
          </div>
        )}

        {!isGeneratingName && generatedNames.length > 0 && (
          <div>
            <div style={{
              fontSize: '14px',
              fontWeight: 600,
              color: '#1e293b',
              marginBottom: '12px',
              display: 'flex',
              alignItems: 'center',
              gap: '8px'
            }}>
              <BulbOutlined style={{ color: '#f97316' }} />
              <span>生成的标题建议</span>
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
              {generatedNames.map((name, index) => (
                <div
                  key={index}
                  style={{
                    padding: '14px 16px',
                    background: 'linear-gradient(135deg, #f0f9ff 0%, #e0f2fe 100%)',
                    border: '2px solid #bae6fd',
                    borderRadius: '10px',
                    cursor: 'pointer',
                    transition: 'all 0.2s ease',
                    fontSize: '15px',
                    fontWeight: 500,
                    color: '#0c4a6e',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between'
                  }}
                  onMouseEnter={(e) => {
                    e.currentTarget.style.transform = 'translateX(4px)'
                    e.currentTarget.style.borderColor = '#0ea5e9'
                    e.currentTarget.style.background = 'linear-gradient(135deg, #e0f2fe 0%, #bae6fd 100%)'
                  }}
                  onMouseLeave={(e) => {
                    e.currentTarget.style.transform = 'translateX(0)'
                    e.currentTarget.style.borderColor = '#bae6fd'
                    e.currentTarget.style.background = 'linear-gradient(135deg, #f0f9ff 0%, #e0f2fe 100%)'
                  }}
                  onClick={() => {
                    navigator.clipboard.writeText(name)
                    message.success(`已复制标题：${name}`)
                  }}
                >
                  <span>{name}</span>
                  <span style={{ fontSize: '12px', color: '#0891b2' }}>点击复制</span>
                </div>
              ))}
            </div>
            <div style={{
              marginTop: '16px',
              fontSize: '13px',
              color: '#64748b',
              textAlign: 'center'
            }}>
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', justifyContent: 'center' }}>
                <BulbOutlined />
                <span>点击任意标题即可复制</span>
              </span>
            </div>
          </div>
        )}

        {!isGeneratingName && generatedNames.length === 0 && (
          <div style={{
            textAlign: 'center',
            padding: '40px 20px',
            color: '#94a3b8'
          }}>
            <div style={{ fontSize: '48px', marginBottom: '16px' }}><FileTextOutlined /></div>
            <div style={{ fontSize: '14px' }}>点击"生成标题"按钮开始</div>
          </div>
        )}
      </div>
    </Modal>
  )
}
