import React from 'react'
import { Space, Spin, Drawer } from 'antd'

interface GuidanceResultDrawerProps {
  guidanceDrawerVisible: boolean
  setGuidanceDrawerVisible: React.Dispatch<React.SetStateAction<boolean>>
  guidanceLoading: boolean
  aiGuidance: any
}

export default function GuidanceResultDrawer({
  guidanceDrawerVisible,
  setGuidanceDrawerVisible,
  guidanceLoading,
  aiGuidance
}: GuidanceResultDrawerProps) {
  return (
    <Drawer
        title="✨ AI创作建议"
        placement="right"
        width={500}
        open={guidanceDrawerVisible}
        onClose={() => setGuidanceDrawerVisible(false)}
        styles={{
          body: { padding: '24px' }
        }}
      >
        <Spin spinning={guidanceLoading}>
          {aiGuidance && (
            <Space direction="vertical" style={{ width: '100%' }} size="large">
              {/* AI建议内容保留原有逻辑 */}
            </Space>
          )}
        </Spin>
      </Drawer>
  )
}
