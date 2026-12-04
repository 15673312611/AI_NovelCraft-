import type { MessageInstance } from 'antd/es/message/interface'

import React from 'react'
import { Drawer } from 'antd'

interface TraceRemovalDrawerProps {
  aiTraceDrawerVisible: boolean
  setAiTraceDrawerVisible: React.Dispatch<React.SetStateAction<boolean>>
  isRemovingAITrace: boolean
  processedContent: string
  setCurrentContent: React.Dispatch<React.SetStateAction<string>>
  message: MessageInstance
  handleRemoveVolumeWritingAITrace: () => Promise<void>
}

export default function TraceRemovalDrawer({
  aiTraceDrawerVisible,
  setAiTraceDrawerVisible,
  isRemovingAITrace,
  processedContent,
  setCurrentContent,
  message,
  handleRemoveVolumeWritingAITrace
}: TraceRemovalDrawerProps) {
  return (
    <Drawer
        open={aiTraceDrawerVisible}
        onClose={() => setAiTraceDrawerVisible(false)}
        width={500}
        placement="right"
        closable={false}
        mask={false}
        headerStyle={{ display: 'none' }}
        bodyStyle={{ padding: 0, overflow: 'hidden' }}
        style={{ 
          boxShadow: '-5px 0 30px rgba(0,0,0,0.08)',
          borderLeft: '1px solid rgba(0,0,0,0.03)'
        }}
      >
        <div style={{
          display: 'flex',
          flexDirection: 'column',
          height: '100%',
          background: '#ffffff',
          position: 'relative'
        }}>
          {/* 极简 Header - 绿色系 */}
          <div style={{
            padding: '24px 28px',
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
            flexShrink: 0,
            background: 'rgba(255,255,255,0.8)',
            backdropFilter: 'blur(10px)',
            zIndex: 10
          }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
              <div style={{
                width: '36px',
                height: '36px',
                borderRadius: '10px',
                background: '#f0fdf4', // 极淡绿
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                fontSize: '18px'
              }}>
                🍃
              </div>
              <div>
                <div style={{ fontSize: '16px', fontWeight: 600, color: '#064e3b', letterSpacing: '-0.3px' }}>
                  AI 智能消痕
                </div>
                <div style={{ fontSize: '12px', color: '#10b981', marginTop: '2px' }}>
                  让文字更自然流畅
                </div>
              </div>
            </div>

            <button
              onClick={() => setAiTraceDrawerVisible(false)}
              style={{
                width: '32px',
                height: '32px',
                borderRadius: '50%',
                border: 'none',
                background: 'transparent',
                color: '#9ca3af',
                fontSize: '18px',
                cursor: 'pointer',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                transition: 'all 0.2s'
              }}
              onMouseEnter={(e) => {
                e.currentTarget.style.background = '#f3f4f6';
                e.currentTarget.style.color = '#111827';
              }}
              onMouseLeave={(e) => {
                e.currentTarget.style.background = 'transparent';
                e.currentTarget.style.color = '#9ca3af';
              }}
            >
              ×
            </button>
          </div>

          {/* 内容区域 */}
          <div style={{
            flex: 1,
            overflowY: 'auto',
            padding: '0 28px 28px 28px',
            position: 'relative'
          }}>
            {isRemovingAITrace ? (
              <div style={{
                height: '100%',
                display: 'flex',
                flexDirection: 'column',
                alignItems: 'center',
                justifyContent: 'center',
                gap: '24px',
                opacity: 0.8
              }}>
                <div style={{ position: 'relative', width: '60px', height: '60px' }}>
                  <div style={{
                    position: 'absolute',
                    inset: 0,
                    borderRadius: '50%',
                    border: '2px solid #e5e7eb',
                  }} />
                  <div style={{
                    position: 'absolute',
                    inset: 0,
                    borderRadius: '50%',
                    borderTop: '2px solid #10b981',
                    animation: 'spin 1s linear infinite'
                  }} />
                </div>
                
                <div style={{ textAlign: 'center' }}>
                  <div style={{ fontSize: '14px', fontWeight: 500, color: '#111827', marginBottom: '6px' }}>
                    正在润色...
                  </div>
                  <div style={{ color: '#9ca3af', fontSize: '12px' }}>
                    逐句优化，去除生硬感
                  </div>
                </div>
              </div>
            ) : processedContent ? (
              <div style={{ animation: 'fadeInUp 0.4s ease-out' }}>
                <div style={{ 
                  display: 'flex', 
                  justifyContent: 'space-between', 
                  alignItems: 'center',
                  marginBottom: '16px',
                  paddingBottom: '16px',
                  borderBottom: '1px dashed #e5e7eb'
                }}>
                  <div style={{ fontSize: '12px', color: '#6b7280', fontWeight: 500 }}>
                    处理结果预览
                  </div>
                  <div style={{ fontSize: '12px', color: '#10b981', background: '#ecfdf5', padding: '2px 8px', borderRadius: '10px' }}>
                    {processedContent.length} 字
                  </div>
                </div>

                <div style={{
                  fontSize: '15px',
                  lineHeight: '1.8',
                  color: '#374151',
                  whiteSpace: 'pre-wrap',
                  fontFamily: '"Chinese Quote", -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Helvetica Neue", Helvetica, Arial, sans-serif'
                }}>
                  {processedContent}
                </div>
                
                <div style={{ height: '80px' }} />
              </div>
            ) : (
              <div style={{
                height: '100%',
                display: 'flex',
                flexDirection: 'column',
                alignItems: 'center',
                justifyContent: 'center'
              }}>
                <div style={{ 
                  width: '80px', 
                  height: '80px', 
                  background: '#f9fafb',
                  borderRadius: '50%',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  marginBottom: '24px'
                }}>
                  <span style={{ fontSize: '32px', opacity: 0.3 }}>🧹</span>
                </div>
                <div style={{ fontSize: '15px', fontWeight: 500, color: '#374151', marginBottom: '8px' }}>
                  准备消痕
                </div>
                <div style={{ fontSize: '13px', color: '#9ca3af', textAlign: 'center', maxWidth: '260px', lineHeight: '1.5' }}>
                  点击下方按钮，AI 将为您去除文字的机器味，使其更自然。
                </div>
              </div>
            )}
          </div>

          {/* 底部悬浮操作栏 */}
          <div style={{
            position: 'absolute',
            bottom: 0,
            left: 0,
            right: 0,
            padding: '20px 28px',
            background: 'rgba(255,255,255,0.9)',
            backdropFilter: 'blur(10px)',
            borderTop: '1px solid rgba(0,0,0,0.03)',
            display: 'flex',
            justifyContent: 'flex-end',
            gap: '12px'
          }}>
            {!isRemovingAITrace && !processedContent && (
               <button
               onClick={handleRemoveVolumeWritingAITrace}
               style={{
                 height: '40px',
                 padding: '0 24px',
                 borderRadius: '20px',
                 border: 'none',
                 background: '#10b981', // 绿色主色调
                 color: '#ffffff',
                 fontSize: '13px',
                 fontWeight: 500,
                 cursor: 'pointer',
                 transition: 'all 0.2s',
                 boxShadow: '0 4px 12px rgba(16, 185, 129, 0.2)'
               }}
               onMouseEnter={(e) => {
                 e.currentTarget.style.transform = 'translateY(-1px)';
                 e.currentTarget.style.boxShadow = '0 6px 16px rgba(16, 185, 129, 0.3)';
               }}
               onMouseLeave={(e) => {
                 e.currentTarget.style.transform = 'translateY(0)';
                 e.currentTarget.style.boxShadow = '0 4px 12px rgba(16, 185, 129, 0.2)';
               }}
             >
               开始消痕
             </button>
            )}

            {processedContent && (
              <>
                <button
                  onClick={() => setAiTraceDrawerVisible(false)}
                  style={{
                    height: '40px',
                    padding: '0 20px',
                    borderRadius: '20px',
                    border: '1px solid #e5e7eb',
                    background: '#ffffff',
                    color: '#6b7280',
                    fontSize: '13px',
                    fontWeight: 500,
                    cursor: 'pointer',
                    transition: 'all 0.2s'
                  }}
                  onMouseEnter={(e) => {
                    e.currentTarget.style.background = '#f9fafb';
                    e.currentTarget.style.color = '#374151';
                  }}
                  onMouseLeave={(e) => {
                    e.currentTarget.style.background = '#ffffff';
                    e.currentTarget.style.color = '#6b7280';
                  }}
                >
                  取消
                </button>
                <button
                  onClick={() => {
                    setCurrentContent(processedContent);
                    setAiTraceDrawerVisible(false);
                    message.success('已替换到正文');
                  }}
                  style={{
                    height: '40px',
                    padding: '0 24px',
                    borderRadius: '20px',
                    border: 'none',
                    background: '#10b981',
                    color: '#ffffff',
                    fontSize: '13px',
                    fontWeight: 500,
                    cursor: 'pointer',
                    transition: 'all 0.2s',
                    boxShadow: '0 4px 12px rgba(16, 185, 129, 0.2)',
                    display: 'flex',
                    alignItems: 'center',
                    gap: '6px'
                  }}
                  onMouseEnter={(e) => {
                    e.currentTarget.style.transform = 'translateY(-1px)';
                    e.currentTarget.style.boxShadow = '0 6px 16px rgba(16, 185, 129, 0.3)';
                  }}
                  onMouseLeave={(e) => {
                    e.currentTarget.style.transform = 'translateY(0)';
                    e.currentTarget.style.boxShadow = '0 4px 12px rgba(16, 185, 129, 0.2)';
                  }}
                >
                  <span>✓</span> 应用
                </button>
              </>
            )}
          </div>
        </div>
      </Drawer>
  )
}
