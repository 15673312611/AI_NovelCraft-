import { Button, Modal } from 'antd'
import { RobotOutlined } from '@ant-design/icons'

interface BatchProgressModalProps {
  batchModalVisible: boolean
  cancelBatchWriting: () => void
  batchProgress: { current: number; total: number; }
}

export default function BatchProgressModal({
  batchModalVisible,
  cancelBatchWriting,
  batchProgress
}: BatchProgressModalProps) {
  return (
    <Modal
        title="批量生成进度"
        open={batchModalVisible}
        footer={[
          <Button key="cancel" danger onClick={cancelBatchWriting}>
            取消生成
          </Button>
        ]}
        closable={false}
        maskClosable={false}
        width={500}
      >
        <div style={{ textAlign: 'center', padding: '20px 0' }}>
          <div style={{ marginBottom: '20px' }}>
            <RobotOutlined style={{ fontSize: '48px', color: '#10b981' }} />
          </div>
          <div style={{ marginBottom: '16px', fontSize: '16px', fontWeight: 600 }}>
            正在生成第 {batchProgress.current} / {batchProgress.total} 章
          </div>
          <div style={{ marginBottom: '20px' }}>
            <div style={{
              width: '100%',
              height: '8px',
              backgroundColor: '#f0f0f0',
              borderRadius: '4px',
              overflow: 'hidden'
            }}>
              <div style={{
                width: `${(batchProgress.current / batchProgress.total) * 100}%`,
                height: '100%',
                backgroundColor: '#10b981',
                transition: 'width 0.3s ease'
              }} />
            </div>
          </div>
          <div style={{ fontSize: '14px', color: '#666' }}>
            {batchProgress.current === 0 ? '准备开始...' : 
             batchProgress.current === batchProgress.total ? '即将完成...' :
             `正在生成第${batchProgress.current}章内容...`}
          </div>
          <div style={{ marginTop: '16px', fontSize: '12px', color: '#999' }}>
            💡 此过程可能需要几分钟时间，请耐心等待
          </div>
        </div>
      </Modal>
  )
}
