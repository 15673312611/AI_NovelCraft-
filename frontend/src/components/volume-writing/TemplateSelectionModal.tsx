import type { NavigateFunction } from 'react-router-dom'
import type { MessageInstance } from 'antd/es/message/interface'

import React from 'react'
import { Button, Modal, Tabs, Empty } from 'antd'
import { FileTextOutlined, GlobalOutlined, HeartOutlined } from '@ant-design/icons'

import TemplateCard from '@/components/volume-writing/TemplateCard'

interface TemplateSelectionModalProps {
  templateModalVisible: boolean
  setTemplateModalVisible: React.Dispatch<React.SetStateAction<boolean>>
  setSelectedTemplateId: React.Dispatch<React.SetStateAction<number | null>>
  message: MessageInstance
  templateModalTab: string
  setTemplateModalTab: React.Dispatch<React.SetStateAction<string>>
  publicTemplates: any[]
  selectedTemplateId: number | null
  favoriteTemplates: any[]
  customTemplates: any[]
  navigate: NavigateFunction
}

export default function TemplateSelectionModal({
  templateModalVisible,
  setTemplateModalVisible,
  setSelectedTemplateId,
  message,
  templateModalTab,
  setTemplateModalTab,
  publicTemplates,
  selectedTemplateId,
  favoriteTemplates,
  customTemplates,
  navigate
}: TemplateSelectionModalProps) {
  return (
    <Modal
        title={null}
        open={templateModalVisible}
        onCancel={() => setTemplateModalVisible(false)}
        width={1080}
        centered
        closeIcon={
          <div style={{
            background: 'white',
            borderRadius: '50%',
            width: '32px',
            height: '32px',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            boxShadow: '0 2px 8px rgba(0,0,0,0.1)',
            cursor: 'pointer',
            marginTop: '12px',
            marginRight: '12px'
          }}>
            <svg width="12" height="12" viewBox="0 0 12 12" fill="none" xmlns="http://www.w3.org/2000/svg">
              <path d="M1 1L11 11M1 11L11 1" stroke="#64748b" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/>
            </svg>
          </div>
        }
        bodyStyle={{ 
          maxHeight: '85vh', 
          height: '80vh',
          overflowY: 'hidden',
          padding: '0',
          borderRadius: '24px',
          background: '#f8fafc',
          display: 'flex',
          flexDirection: 'column'
        }}
        footer={null}
        style={{ top: '20px' }}
      >
        {/* Modal Header */}
        <div style={{
          padding: '32px 40px 24px 40px',
          background: 'white',
          borderBottom: '1px solid #f1f5f9',
          flexShrink: 0
        }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <div>
              <h2 style={{ 
                margin: 0, 
                fontSize: '28px', 
                fontWeight: 800, 
                background: 'linear-gradient(135deg, #1e293b 0%, #334155 100%)',
                WebkitBackgroundClip: 'text',
                WebkitTextFillColor: 'transparent'
              }}>
                选择提示词模板
              </h2>
              <p style={{ margin: '8px 0 0', color: '#64748b', fontSize: '15px' }}>
                选择一个预设模板来优化您的 AI 写作体验，或者创建您自己的专属模板。
              </p>
            </div>
            
            <div style={{ display: 'flex', gap: '12px' }}>
              <Button 
                onClick={() => {
                  setSelectedTemplateId(null);
                  setTemplateModalVisible(false);
                  message.success('已切换到默认提示词');
                }}
                style={{ height: '44px', borderRadius: '12px', padding: '0 20px', border: '1px solid #e2e8f0' }}
              >
                使用默认
              </Button>
              <Button 
                type="primary" 
                onClick={() => setTemplateModalVisible(false)}
                style={{ 
                  height: '44px', 
                  borderRadius: '12px', 
                  padding: '0 32px',
                  background: 'linear-gradient(135deg, #7c3aed 0%, #6d28d9 100%)',
                  border: 'none',
                  boxShadow: '0 4px 12px rgba(124, 58, 237, 0.3)',
                  fontWeight: 600
                }}
              >
                确认选择
              </Button>
            </div>
          </div>

          <div style={{ marginTop: '24px' }}>
            <Tabs 
              activeKey={templateModalTab} 
              onChange={setTemplateModalTab}
              type="card"
              tabBarStyle={{ margin: 0, border: 'none' }}
              items={[
                {
                  key: 'public',
                  label: (
                    <span style={{ fontSize: '15px', padding: '4px 8px', display: 'flex', alignItems: 'center', gap: '8px' }}>
                      <GlobalOutlined /> 公开模板
                    </span>
                  ),
                },
                {
                  key: 'favorites',
                  label: (
                    <span style={{ fontSize: '15px', padding: '4px 8px', display: 'flex', alignItems: 'center', gap: '8px' }}>
                      <HeartOutlined /> 我的收藏
                    </span>
                  ),
                },
                {
                  key: 'custom',
                  label: (
                    <span style={{ fontSize: '15px', padding: '4px 8px', display: 'flex', alignItems: 'center', gap: '8px' }}>
                      <FileTextOutlined /> 自定义模板
                    </span>
                  ),
                }
              ]}
            />
          </div>
        </div>

        {/* Modal Content - Scrollable Area */}
        <div style={{ 
          flex: 1, 
          overflowY: 'auto', 
          padding: '32px 40px',
          background: 'linear-gradient(to bottom, #f8fafc, #fff)'
        }}>
          {templateModalTab === 'public' && (
            publicTemplates.length === 0 ? (
              <Empty description="暂无公开模板" image={Empty.PRESENTED_IMAGE_SIMPLE} />
            ) : (
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(320px, 1fr))', gap: '24px' }}>
                {publicTemplates.map((template: any) => (
                  <TemplateCard
                    key={template.id}
                    template={template}
                    selectedId={selectedTemplateId}
                    onSelect={(id) => {
                      setSelectedTemplateId(id);
                      message.success(`已选择: ${template.name}`);
                    }}
                  />
                ))}
              </div>
            )
          )}
          
          {templateModalTab === 'favorites' && (
             favoriteTemplates.length === 0 ? (
              <Empty description="还没有收藏任何模板" image={Empty.PRESENTED_IMAGE_SIMPLE} />
            ) : (
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(320px, 1fr))', gap: '24px' }}>
                {favoriteTemplates.map((template: any) => (
                  <TemplateCard
                    key={template.id}
                    template={template}
                    selectedId={selectedTemplateId}
                    onSelect={(id) => {
                      setSelectedTemplateId(id);
                      message.success(`已选择: ${template.name}`);
                    }}
                  />
                ))}
              </div>
            )
          )}
          
          {templateModalTab === 'custom' && (
             customTemplates.length === 0 ? (
              <Empty description="还没有创建自定义模板" image={Empty.PRESENTED_IMAGE_SIMPLE}>
                <Button type="primary" onClick={() => {
                  navigate('/prompt-library');
                }} style={{ borderRadius: '8px', background: '#7c3aed', height: '40px', padding: '0 24px' }}>
                  立即创建
                </Button>
              </Empty>
            ) : (
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(320px, 1fr))', gap: '24px' }}>
                {customTemplates.map((template: any) => (
                  <TemplateCard
                    key={template.id}
                    template={template}
                    selectedId={selectedTemplateId}
                    onSelect={(id) => {
                      setSelectedTemplateId(id);
                      message.success(`已选择: ${template.name}`);
                    }}
                    icon={<FileTextOutlined style={{ color: '#7c3aed' }} />}
                  />
                ))}
              </div>
            )
          )}
        </div>
      </Modal>
  )
}
