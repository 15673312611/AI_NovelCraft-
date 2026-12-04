import React from 'react'
import { Button, Input, Space, Alert, Drawer } from 'antd'
import { RobotOutlined } from '@ant-design/icons'

const { TextArea } = Input

interface NovelOutlineDrawerProps {
  outlineDrawerVisible: boolean
  setOutlineDrawerVisible: React.Dispatch<React.SetStateAction<boolean>>
  handleAIOptimizeNovelOutline: () => Promise<void>
  outlineLoading: boolean
  handleSaveNovelOutline: () => Promise<void>
  editingOutline: string
  setEditingOutline: React.Dispatch<React.SetStateAction<string>>
}

export default function NovelOutlineDrawer({
  outlineDrawerVisible,
  setOutlineDrawerVisible,
  handleAIOptimizeNovelOutline,
  outlineLoading,
  handleSaveNovelOutline,
  editingOutline,
  setEditingOutline
}: NovelOutlineDrawerProps) {
  return (
    <Drawer
        title="小说大纲"
        placement="right"
        open={outlineDrawerVisible}
        onClose={() => setOutlineDrawerVisible(false)}
        width={700}
        extra={
                        <Space>
            <Button 
              icon={<RobotOutlined />}
              onClick={handleAIOptimizeNovelOutline}
              loading={outlineLoading}
            >
              AI优化
                          </Button>
            <Button 
              type="primary"
              onClick={handleSaveNovelOutline}
              loading={outlineLoading}
            >
              保存
                          </Button>
                        </Space>
        }
      >
        <div style={{ marginBottom: '16px' }}>
                              <Alert
            message="在这里查看和编辑小说的总体大纲"
                                type="info"
            showIcon
            style={{ marginBottom: '16px' }}
          />
          <TextArea
            value={editingOutline}
            onChange={(e) => setEditingOutline(e.target.value)}
            placeholder="输入或粘贴小说大纲..."
            rows={20}
            style={{
              fontSize: '14px',
              lineHeight: '1.8',
              fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei"'
            }}
                                  />
                                </div>
      </Drawer>
  )
}
