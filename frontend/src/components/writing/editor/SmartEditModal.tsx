import { Modal, Button, Input } from 'antd'

interface SmartEditModalProps {
  open: boolean
  loading: boolean
  onOpenChange: (value: boolean) => void
  onSubmit: () => void
  instructions: string
  onInstructionsChange: (value: string) => void
}

export default function SmartEditModal({
  open: smartEditModalVisible,
  loading: isSmartEditing,
  onOpenChange: setSmartEditModalVisible,
  onSubmit: handleSmartEdit,
  instructions: smartEditInstructions,
  onInstructionsChange: setSmartEditInstructions,
}: SmartEditModalProps) {
  return (
    <Modal
      title="AI智能修改"
      open={smartEditModalVisible}
      width={900}
      onCancel={() => {
        setSmartEditModalVisible(false)
      }}
      footer={[
        <Button
          key="cancel"
          onClick={() => {
            setSmartEditModalVisible(false)
          }}
          size="large"
          style={{ borderRadius: '8px' }}
        >
          {isSmartEditing ? '停止修改' : '取消'}
        </Button>,
        <Button
          key="smartEdit"
          type="primary"
          loading={isSmartEditing}
          onClick={handleSmartEdit}
          size="large"
          style={{
            borderRadius: '8px',
            background: 'linear-gradient(135deg, #6366f1 0%, #4f46e5 100%)',
            border: 'none',
            fontWeight: 600,
          }}
        >
          开始智能修改
        </Button>,
      ]}
      centered
      maskClosable={!isSmartEditing}
      styles={{
        body: { padding: '24px', maxHeight: '600px', overflowY: 'auto' },
      }}
    >
      <div>
        <div
          style={{
            marginBottom: 16,
            fontSize: 14,
            color: '#64748b',
            lineHeight: 1.7,
          }}
        >
          只会根据你填写的「修改要求」对相关片段做最小修改，其他内容一个字都不会动（包括标点和换行），不新增也不删减剧情。
        </div>
        <Input.TextArea
          rows={4}
          value={smartEditInstructions}
          onChange={(e) => setSmartEditInstructions(e.target.value)}
          placeholder="示例：\n- 把第一人称改成第三人称，但保留原有剧情和对白\n- 只调整错别字和明显语病，不要改动句子结构\n- 保持人物称呼、世界观设定完全不变，只加强情绪表达"
        />
      </div>
    </Modal>
  )
}
