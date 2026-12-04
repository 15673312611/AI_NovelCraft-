import type { FormInstance } from 'antd'

import React from 'react'
import { Button, Form, Input, Typography, Divider, Alert, Drawer } from 'antd'

const { TextArea } = Input
const { Title } = Typography
const { Text } = Typography

interface GuidanceRequestDrawerProps {
  guidanceDrawerVisible: boolean
  setGuidanceDrawerVisible: React.Dispatch<React.SetStateAction<boolean>>
  guidanceLoading: boolean
  guidanceForm: FormInstance<any>
  handleRequestGuidance: (values: any) => Promise<void>
  wordCount: number
  currentContent: string
}

export default function GuidanceRequestDrawer({
  guidanceDrawerVisible,
  setGuidanceDrawerVisible,
  guidanceLoading,
  guidanceForm,
  handleRequestGuidance,
  wordCount,
  currentContent
}: GuidanceRequestDrawerProps) {
  return (
    <Drawer
        title="请求AI写作指导"
        open={guidanceDrawerVisible}
        onClose={() => setGuidanceDrawerVisible(false)}
        width={500}
        extra={
          <Button 
            type="primary" 
            loading={guidanceLoading}
            onClick={() => guidanceForm.submit()}
          >
            获取指导
          </Button>
        }
      >
        <Alert
          message="AI将分析您当前的写作内容，并提供个性化的指导建议"
          type="info"
          style={{ marginBottom: 16 }}
          showIcon
        />
        
        <Form
          form={guidanceForm}
          layout="vertical"
          onFinish={handleRequestGuidance}
        >
          <Form.Item
            name="userInput"
            label="您的问题或需求"
            rules={[{ required: true, message: '请描述您的需求' }]}
          >
            <TextArea
              rows={4}
              placeholder="例如：我觉得这段对话有些平淡，如何让它更有张力？"
              showCount
              maxLength={500}
            />
          </Form.Item>
        </Form>

        <Divider />

        <div>
          <Title level={5}>当前写作状态</Title>
          <Text type="secondary">已写字数：{wordCount}</Text>
          <br />
          <Text type="secondary">
            最新内容预览：{currentContent.substring(Math.max(0, currentContent.length - 100))}...
          </Text>
        </div>
      </Drawer>
  )
}
