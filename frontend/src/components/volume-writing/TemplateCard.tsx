import React from 'react';
import { CheckOutlined, EyeOutlined } from '@ant-design/icons';

interface VolumeWritingTemplate {
  id: number;
  name: string;
  description?: string;
  type?: string;
  usageCount?: number;
}

interface TemplateCardProps {
  template: VolumeWritingTemplate;
  selectedId: number | null;
  onSelect: (id: number) => void;
  icon?: React.ReactNode;
}

const TemplateCard: React.FC<TemplateCardProps> = ({ template, selectedId, onSelect, icon }) => {
  const isSelected = selectedId === template.id;
  
  return (
    <div
      onClick={() => onSelect(template.id)}
      style={{
        position: 'relative',
        borderRadius: '24px',
        background: isSelected ? 'white' : 'white',
        cursor: 'pointer',
        transition: 'all 0.4s cubic-bezier(0.19, 1, 0.22, 1)',
        border: 'none',
        // 高级阴影效果
        boxShadow: isSelected 
          ? '0 0 0 2px #7c3aed, 0 20px 40px -10px rgba(124, 58, 237, 0.3)' 
          : '0 0 0 1px #e2e8f0, 0 4px 6px -2px rgba(0,0,0,0.03)',
        transform: isSelected ? 'scale(1.02)' : 'scale(1)',
        height: '100%',
        display: 'flex',
        flexDirection: 'column',
        overflow: 'hidden'
      }}
      onMouseEnter={(e) => {
        if (!isSelected) {
          e.currentTarget.style.boxShadow = '0 0 0 1px #cbd5e1, 0 12px 24px -8px rgba(0,0,0,0.08)';
          e.currentTarget.style.transform = 'translateY(-4px)';
        }
      }}
      onMouseLeave={(e) => {
        if (!isSelected) {
          e.currentTarget.style.boxShadow = '0 0 0 1px #e2e8f0, 0 4px 6px -2px rgba(0,0,0,0.03)';
          e.currentTarget.style.transform = 'scale(1)';
        }
      }}
    >
      {/* 顶部装饰条 */}
      {isSelected && (
        <div style={{
          position: 'absolute',
          top: 0,
          left: 0,
          right: 0,
          height: '6px',
          background: 'linear-gradient(90deg, #8b5cf6, #ec4899)'
        }} />
      )}

      <div style={{ padding: '24px', display: 'flex', flexDirection: 'column', height: '100%' }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '20px' }}>
          <div style={{ 
            width: '64px', 
            height: '64px', 
            borderRadius: '20px', 
            background: isSelected ? 'linear-gradient(135deg, #f5f3ff 0%, #ede9fe 100%)' : '#f8fafc',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            fontSize: '32px',
            boxShadow: isSelected ? 'inset 0 0 0 1px rgba(139, 92, 246, 0.1)' : 'none',
            border: isSelected ? 'none' : '1px solid #f1f5f9',
            transition: 'all 0.3s ease'
          }}>
            {icon || (template.type === 'official' ? '🏆' : '✨')}
          </div>
          
          <div style={{
            width: '28px',
            height: '28px',
            borderRadius: '50%',
            background: isSelected ? '#7c3aed' : 'transparent',
            border: isSelected ? 'none' : '2px solid #e2e8f0',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            color: 'white',
            transition: 'all 0.3s ease',
            boxShadow: isSelected ? '0 4px 10px rgba(124, 58, 237, 0.4)' : 'none'
          }}>
            {isSelected && <CheckOutlined style={{ fontSize: '14px', fontWeight: 'bold' }} />}
          </div>
        </div>
        
        <div style={{ marginBottom: '12px' }}>
          <div style={{ 
            fontWeight: 800, 
            fontSize: '18px', 
            color: '#0f172a', 
            marginBottom: '8px',
            display: 'flex',
            alignItems: 'center',
            gap: '8px',
            letterSpacing: '-0.02em'
          }}>
            {template.name}
            {template.type === 'official' && (
              <span style={{ 
                fontSize: '10px', 
                color: '#fff', 
                background: 'linear-gradient(135deg, #f59e0b, #d97706)',
                padding: '2px 8px', 
                borderRadius: '12px',
                fontWeight: 700,
                letterSpacing: '0.05em',
                textTransform: 'uppercase',
                boxShadow: '0 2px 4px rgba(245, 158, 11, 0.3)'
              }}>
                Official
              </span>
            )}
          </div>
          <div style={{ 
            fontSize: '14px', 
            color: '#64748b', 
            lineHeight: '1.6',
            display: '-webkit-box',
            WebkitLineClamp: 3,
            WebkitBoxOrient: 'vertical',
            overflow: 'hidden',
            minHeight: '66px' // 保证高度一致
          }}>
            {template.description || '这个模板暂时没有详细描述，但它一定很棒！'}
          </div>
        </div>

        <div style={{ 
          marginTop: 'auto', 
          paddingTop: '16px', 
          borderTop: '1px solid #f1f5f9',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          color: '#94a3b8',
          fontSize: '13px',
          fontWeight: 500
        }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
            <div style={{ 
              padding: '4px 8px', 
              background: '#f8fafc', 
              borderRadius: '6px', 
              color: '#64748b',
              display: 'flex',
              alignItems: 'center',
              gap: '4px'
            }}>
              <EyeOutlined /> {template.usageCount || 0}
            </div>
          </div>
          {isSelected && (
            <span style={{ color: '#7c3aed', fontWeight: 600 }}>当前选择</span>
          )}
        </div>
      </div>
    </div>
  );
};

export default TemplateCard;
