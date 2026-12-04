import React from 'react'
import { Button, Input, Space, Alert, Drawer } from 'antd'
import { RobotOutlined } from '@ant-design/icons'

import { NovelVolume } from '@/services/novelVolumeService'

const { TextArea } = Input

interface VolumeOutlineDrawerProps {
  currentVolume: NovelVolume | null
  volumeOutlineDrawerVisible: boolean
  setVolumeOutlineDrawerVisible: React.Dispatch<React.SetStateAction<boolean>>
  handleAIOptimizeVolumeOutline: () => Promise<void>
  outlineLoading: boolean
  handleSaveVolumeOutline: () => Promise<void>
  editingVolumeOutline: string
  setEditingVolumeOutline: React.Dispatch<React.SetStateAction<string>>
}

export default function VolumeOutlineDrawer({
  currentVolume,
  volumeOutlineDrawerVisible,
  setVolumeOutlineDrawerVisible,
  handleAIOptimizeVolumeOutline,
  outlineLoading,
  handleSaveVolumeOutline,
  editingVolumeOutline,
  setEditingVolumeOutline
}: VolumeOutlineDrawerProps) {
  return (
    <Drawer
        title={`第${currentVolume?.volumeNumber || ''}卷大纲`}
        placement="right"
        open={volumeOutlineDrawerVisible}
        onClose={() => setVolumeOutlineDrawerVisible(false)}
        width={700}
        extra={
          <Space>
                                      <Button 
              icon={<RobotOutlined />}
              onClick={handleAIOptimizeVolumeOutline}
              loading={outlineLoading}
            >
              AI优化
                                      </Button>
            <Button 
              type="primary"
              onClick={handleSaveVolumeOutline}
              loading={outlineLoading}
            >
              保存
            </Button>
                                        </Space>
                                      }
      >
        <div style={{ marginBottom: '16px' }}>
                              <Alert
            message="在这里查看和编辑当前卷的详细大纲"
                                type="info"
                                showIcon
            style={{ marginBottom: '16px' }}
          />
          <TextArea
            value={editingVolumeOutline}
            onChange={(e) => setEditingVolumeOutline(e.target.value)}
            placeholder="输入或粘贴卷大纲..."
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
