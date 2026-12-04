import React from 'react'
import { Card, Typography, Drawer, List } from 'antd'

const { Text } = Typography
const { Paragraph } = Typography

interface GuidanceHistoryDrawerProps {
  historyDrawerVisible: boolean
  setHistoryDrawerVisible: React.Dispatch<React.SetStateAction<boolean>>
  guidanceHistory: any[]
}

export default function GuidanceHistoryDrawer({
  historyDrawerVisible,
  setHistoryDrawerVisible,
  guidanceHistory
}: GuidanceHistoryDrawerProps) {
  return (
    <Drawer
        title="AI指导历史"
        open={historyDrawerVisible}
        onClose={() => setHistoryDrawerVisible(false)}
        width={600}
      >
        {guidanceHistory.length === 0 ? (
          <div style={{ textAlign: 'center', padding: '40px 0' }}>
            <Text type="secondary">暂无指导历史</Text>
          </div>
        ) : (
          <List
            dataSource={guidanceHistory}
            renderItem={(item: any) => (
              <List.Item>
                <Card size="small" style={{ width: '100%' }}>
                  <div style={{ marginBottom: 8 }}>
                    <Text type="secondary">{item.timestamp}</Text>
                  </div>
                  <div style={{ marginBottom: 8 }}>
                    <Text strong>问题：</Text>{item.userInput}
                  </div>
                  <div style={{ marginBottom: 8 }}>
                    <Text strong>AI建议：</Text>
                    {item.guidance.nextFocus && (
                      <Paragraph>{item.guidance.nextFocus}</Paragraph>
                    )}
                  </div>
                  <div>
                    <Text type="secondary" style={{ fontSize: '12px' }}>
                      内容快照：{item.contentSnapshot}...
                    </Text>
                  </div>
                </Card>
              </List.Item>
            )}
          />
        )}
      </Drawer>
  )
}
