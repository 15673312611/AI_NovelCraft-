import React from 'react'
import { Button, Input, Typography, Alert, Drawer } from 'antd'
import { RobotOutlined } from '@ant-design/icons'

const { Text } = Typography
const { TextArea } = Input

interface AIWritingDrawerProps {
  aiDrawerVisible: boolean
  setAiDrawerVisible: React.Dispatch<React.SetStateAction<boolean>>
  chapterPlotInput: string
  setChapterPlotInput: React.Dispatch<React.SetStateAction<string>>
  selectedModel: string
  setSelectedModel: React.Dispatch<React.SetStateAction<string>>
  setTemplateModalVisible: React.Dispatch<React.SetStateAction<boolean>>
  selectedTemplateId: number | null
  publicTemplates: any[]
  favoriteTemplates: any[]
  customTemplates: any[]
  templateIdFromUrl: string | null
  loading: boolean
  chapterNumber: number | null
}

export default function AIWritingDrawer({
  aiDrawerVisible,
  setAiDrawerVisible,
  chapterPlotInput,
  setChapterPlotInput,
  selectedModel,
  setSelectedModel,
  setTemplateModalVisible,
  selectedTemplateId,
  publicTemplates,
  favoriteTemplates,
  customTemplates,
  templateIdFromUrl,
  loading,
  chapterNumber
}: AIWritingDrawerProps) {
  return (
    <Drawer
        title={<span style={{ fontSize: '16px', fontWeight: 600 }}>✨ AI智能写作</span>}
        placement="right"
        width={480}
        open={aiDrawerVisible}
        onClose={() => setAiDrawerVisible(false)}
        styles={{
          body: { padding: '24px' }
        }}
      >
        <div style={{ marginBottom: '20px' }}>
          <Text style={{ fontSize: '13px', color: '#64748b', display: 'block', marginBottom: '8px' }}>
            本章剧情（可选）
          </Text>
          <TextArea
            placeholder="描述本章的核心剧情、冲突点、情感基调等...&#10;&#10;例如：&#10;- 主角发现宝藏线索&#10;- 与反派首次正面交锋&#10;- 揭示重要世界观设定"
            value={chapterPlotInput}
            onChange={(e) => setChapterPlotInput(e.target.value)}
            rows={12}
            style={{
              fontSize: '14px',
              lineHeight: '1.8',
              borderRadius: '8px'
            }}
          />
            </div>

        {/* 模型选择 */}
        <div style={{ marginBottom: '20px' }}>
          <Text style={{ fontSize: '13px', color: '#64748b', display: 'block', marginBottom: '8px' }}>
            AI模型（可选，留空使用默认）
          </Text>
          <Input
            placeholder="例如: 需要当前选择厂商的模型"
            value={selectedModel}
            onChange={(e) => setSelectedModel(e.target.value)}
            allowClear
            size="large"
            style={{
              fontSize: '14px',
              borderRadius: '8px'
            }}
          />
        </div>

        {/* 提示词模板选择 */}
        <div style={{ marginBottom: '20px' }}>
          <Text style={{ fontSize: '13px', color: '#64748b', display: 'block', marginBottom: '8px' }}>
            提示词模板（可选，留空使用默认）
          </Text>
          <Button 
            size="large"
            block
            onClick={() => setTemplateModalVisible(true)}
            style={{
              textAlign: 'left',
              height: '52px',
              fontSize: '14px',
              borderRadius: '12px',
              display: 'flex',
              justifyContent: 'space-between',
              alignItems: 'center',
              border: '1px solid #e2e8f0',
              background: 'white',
              padding: '0 16px',
              boxShadow: '0 2px 4px rgba(0,0,0,0.02)',
              transition: 'all 0.3s ease'
            }}
            onMouseEnter={(e) => {
              e.currentTarget.style.borderColor = '#8b5cf6';
              e.currentTarget.style.boxShadow = '0 4px 12px rgba(139, 92, 246, 0.1)';
            }}
            onMouseLeave={(e) => {
              e.currentTarget.style.borderColor = '#e2e8f0';
              e.currentTarget.style.boxShadow = '0 2px 4px rgba(0,0,0,0.02)';
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
              <div style={{ 
                width: '32px', 
                height: '32px', 
                borderRadius: '8px', 
                background: '#f3e8ff', 
                display: 'flex', 
                alignItems: 'center', 
                justifyContent: 'center',
                color: '#7c3aed'
              }}>
                <RobotOutlined />
              </div>
              <span style={{ color: selectedTemplateId ? '#1e293b' : '#64748b', fontWeight: 500 }}>
                {selectedTemplateId ? (
                  <>
                    {(() => {
                      const allTemplates = [...publicTemplates, ...favoriteTemplates, ...customTemplates];
                      const selected = allTemplates.find((t: any) => t.id === selectedTemplateId);
                      return selected ? selected.name : '已选择模板';
                    })()}
                  </>
                ) : '选择提示词模板...'}
              </span>
            </div>
            <div style={{ 
              color: '#8b5cf6', 
              fontSize: '12px', 
              background: '#f5f3ff', 
              padding: '4px 10px', 
              borderRadius: '20px', 
              fontWeight: 600 
            }}>
              更换
            </div>
          </Button>
          
          {templateIdFromUrl && (
            <Alert
              type="info"
              message="已从提示词库绑定模板"
              description="您从提示词库选择的模板已自动应用于当前创作"
              showIcon
              style={{ marginTop: '12px', fontSize: '13px' }}
            />
          )}
        </div>

                    <Button 
          type="primary" 
          icon={<RobotOutlined />} 
          size="large"
          block
          loading={loading}
          disabled={!chapterNumber}
                      onClick={() => {
            setAiDrawerVisible(false);
            // 触发主AI写作按钮的点击
            const aiBtn = document.querySelector('[data-ai-write-trigger]') as HTMLButtonElement;
            aiBtn?.click();
          }}
          style={{
            borderRadius: '10px',
            height: '48px',
            background: 'linear-gradient(135deg, #667eea 0%, #764ba2 100%)',
            border: 'none',
            boxShadow: '0 4px 15px rgba(102, 126, 234, 0.4)',
            fontWeight: 600,
            fontSize: '15px'
          }}
        >
          开始生成
                    </Button>
      </Drawer>
  )
}
