import type { MessageInstance } from 'antd/es/message/interface'
import type { FormInstance } from 'antd'
import React from 'react'
import { Form, Input, InputNumber, Modal, Alert, Row, Col, Tooltip } from 'antd'
import { BarChartOutlined, SettingOutlined, InfoCircleOutlined } from '@ant-design/icons'

import { NovelVolume } from '@/services/novelVolumeService'

import { type AIModel } from '@/services/creditService'

import { OutlineTemplateSelect, AIModelSelect } from '@/components/volume-management/VolumePlanningSelects'

interface WorkflowSettingsModalProps {
  quickStartVisible: boolean
  setQuickStartVisible: React.Dispatch<React.SetStateAction<boolean>>
  settingsOnly: boolean
  isGeneratingOutline: boolean
  setIsGeneratingOutline: React.Dispatch<React.SetStateAction<boolean>>
  setLoading: React.Dispatch<React.SetStateAction<boolean>>
  setIsGenerating: React.Dispatch<React.SetStateAction<boolean>>
  message: MessageInstance
  setSettingsOnly: React.Dispatch<React.SetStateAction<boolean>>
  saveWorkflowSettings: () => void
  outlineForm: FormInstance<any>
  handleGenerateVolumes: (values: any) => Promise<void>
  setTotalWords: React.Dispatch<React.SetStateAction<number>>
  selectedVolumeId: number
  volumeSelectionOptions: { id: number; name: string; description: string; }[]
  loading: boolean
  volumes: NovelVolume[]
  setSelectedVolumeId: React.Dispatch<React.SetStateAction<number>>
  setSelectedVolumeNumber: React.Dispatch<React.SetStateAction<number>>
  saveGenerationParams: (patch: Record<string, any>) => void
  setConfirmedBlueprintVolumeId: React.Dispatch<React.SetStateAction<number | null>>
  setCurrentVolumePreview: React.Dispatch<React.SetStateAction<string>>
  totalWords: number
  selectedVolumeTemplateId: number | undefined
  volumeTemplates: any[]
  loadingVolumeTemplates: boolean
  setSelectedVolumeTemplateId: React.Dispatch<React.SetStateAction<number | undefined>>
  selectedVolumeTemplate: any
  selectedTemplateId: number | undefined
  outlineTemplates: any[]
  loadingTemplates: boolean
  setSelectedTemplateId: React.Dispatch<React.SetStateAction<number | undefined>>
  selectedOutlineModel: string
  availableModels: AIModel[]
  loadingModels: boolean
  setSelectedOutlineModel: React.Dispatch<React.SetStateAction<string>>
  selectedOutlineModelInfo: AIModel | undefined
}

export default function WorkflowSettingsModal({
  quickStartVisible,
  setQuickStartVisible,
  settingsOnly,
  isGeneratingOutline,
  setIsGeneratingOutline,
  setLoading,
  setIsGenerating,
  message,
  setSettingsOnly,
  saveWorkflowSettings,
  outlineForm,
  handleGenerateVolumes,
  setTotalWords,
  selectedVolumeId,
  volumeSelectionOptions,
  loading,
  volumes,
  setSelectedVolumeId,
  setSelectedVolumeNumber,
  saveGenerationParams,
  setConfirmedBlueprintVolumeId,
  setCurrentVolumePreview,
  totalWords,
  selectedVolumeTemplateId,
  volumeTemplates,
  loadingVolumeTemplates,
  setSelectedVolumeTemplateId,
  selectedVolumeTemplate,
  selectedTemplateId,
  outlineTemplates,
  loadingTemplates,
  setSelectedTemplateId,
  selectedOutlineModel,
  availableModels,
  loadingModels,
  setSelectedOutlineModel,
  selectedOutlineModelInfo
}: WorkflowSettingsModalProps) {
  return (
    <Modal
        title={null}
        open={quickStartVisible}
        onCancel={() => {
          setQuickStartVisible(false);
          if (!settingsOnly && isGeneratingOutline) {
            setIsGeneratingOutline(false);
            setLoading(false);
            setIsGenerating(false);
            message.info('已取消大纲生成');
          }
          setSettingsOnly(false);
        }}
        onOk={() => settingsOnly ? saveWorkflowSettings() : outlineForm.submit()}
        confirmLoading={settingsOnly ? false : isGeneratingOutline}
        okText={settingsOnly ? '保存设置' : isGeneratingOutline ? '生成中...' : '开始生成'}
        cancelText="取消"
        width={580}
        centered
        okButtonProps={{
          size: 'large',
          style: {
            background: 'var(--primary-600)',
            border: 'none',
            height: '42px',
            fontSize: '15px',
            fontWeight: 500
          }
        }}
        cancelButtonProps={{
          size: 'large',
          style: { height: '42px' }
        }}
      >
        <div style={{ padding: '0' }}>
          {/* 头部 - 简约风格 */}
          <div style={{ textAlign: 'center', marginBottom: 24 }}>
            <div style={{
              width: 48,
              height: 48,
              borderRadius: 14,
              background: '#f8fafc',
              border: '1px solid #e2e8f0',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              margin: '0 auto 16px'
            }}>
              <SettingOutlined style={{ fontSize: 22, color: '#334155' }} />
            </div>
            <h2 style={{
              fontSize: 20,
              fontWeight: 600,
              color: '#0f172a',
              margin: '0 0 8px',
              letterSpacing: '-0.01em'
            }}>
              创作参数设置
            </h2>
            <p style={{
              fontSize: 13,
              color: '#64748b',
              margin: 0,
              lineHeight: 1.6
            }}>
              用于生成故事大纲与当前卷蓝图，后续流程仍可继续调整。
            </p>
          </div>

          <Form
            form={outlineForm}
            layout="vertical"
            onFinish={(values) => {
              if (settingsOnly) {
                saveWorkflowSettings();
                return;
              }
              handleGenerateVolumes(values);
              setQuickStartVisible(false);
            }}
          >
            <Row gutter={20}>
              <Col span={12}>
                <Form.Item
                  name="targetChapters"
                  label={
                    <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '4px' }}>
                      <span style={{ fontSize: '14px', fontWeight: 600, color: '#334155' }}>预期总章数</span>
                      <Tooltip title="整本小说预计包含的章节数量">
                        <InfoCircleOutlined style={{ color: '#94a3b8', fontSize: '13px' }} />
                      </Tooltip>
                    </div>
                  }
                  initialValue={300}
                >
                  <InputNumber
                    min={50}
                    max={1000}
                    style={{ width: '100%', borderRadius: '8px' }}
                    addonAfter={<span style={{ color: '#64748b' }}>章</span>}
                    size="large"
                    onChange={(value) => {
                      const wordsPerChapter = outlineForm.getFieldValue('wordsPerChapter') || 2000;
                      const total = (value || 300) * wordsPerChapter;
                      setTotalWords(total);
                      outlineForm.setFieldValue('targetWords', total);
                    }}
                  />
                </Form.Item>
              </Col>
              <Col span={12}>
                <Form.Item
                  name="wordsPerChapter"
                  label={
                    <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '4px' }}>
                      <span style={{ fontSize: '14px', fontWeight: 600, color: '#334155' }}>单章平均字数</span>
                      <Tooltip title="每一章节的预估字数">
                        <InfoCircleOutlined style={{ color: '#94a3b8', fontSize: '13px' }} />
                      </Tooltip>
                    </div>
                  }
                  initialValue={2000}
                >
                  <InputNumber
                    min={2000}
                    max={10000}
                    style={{ width: '100%', borderRadius: '8px' }}
                    addonAfter={<span style={{ color: '#64748b' }}>字/章</span>}
                    size="large"
                    onChange={(value) => {
                      const chapters = outlineForm.getFieldValue('targetChapters') || 300;
                      const total = (value || 2000) * chapters;
                      setTotalWords(total);
                      outlineForm.setFieldValue('targetWords', total);
                    }}
                  />
                </Form.Item>
              </Col>
            </Row>

            <Form.Item
              name="currentVolumeId"
              label={
                <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '4px' }}>
                  <span style={{ fontSize: '14px', fontWeight: 600, color: '#334155' }}>选择卷</span>
                   <Tooltip title="选择本次要生成或调整蓝图的卷；已写正文的卷不支持重新生成蓝图">
                    <InfoCircleOutlined style={{ color: '#94a3b8', fontSize: '13px' }} />
                  </Tooltip>
                </div>
              }
            >
              <OutlineTemplateSelect
                value={selectedVolumeId}
                options={volumeSelectionOptions}
                loading={loading}
                showDefaultOption={false}
                placeholder="请选择要生成的卷"
                onChange={(value) => {
                  const nextId = Number(value || 0);
                  const target = volumes.find((volume) => Number(volume.id) === nextId);
                  const nextNumber = Number(target?.volumeNumber || 1);
                  setSelectedVolumeId(nextId);
                  setSelectedVolumeNumber(nextNumber);
                  outlineForm.setFieldsValue({
                    currentVolumeId: nextId,
                    currentVolumeNumber: nextNumber,
                  });
                  saveGenerationParams({
                    currentVolumeId: nextId,
                    currentVolumeNumber: nextNumber,
                  });
                  if (target?.id) {
                    setConfirmedBlueprintVolumeId(Number(target.id));
                    setCurrentVolumePreview(target.contentOutline || '');
                  } else {
                    setConfirmedBlueprintVolumeId(null);
                    setCurrentVolumePreview('');
                  }
                }}
              />
              <div className="vm-template-hint">
                 {volumes.length > 0 ? '已生成的卷可直接选择继续创作；只有尚未写正文的卷支持重新生成蓝图。' : '当前尚未生成卷蓝图，将从第1卷开始。'}
              </div>
            </Form.Item>

            {/* 统计显示 - 苹果风格优化 */}
            <div style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              padding: '16px 20px',
              background: 'linear-gradient(135deg, #f8fafc 0%, #f1f5f9 100%)',
              borderRadius: '12px',
              border: '1px solid #e2e8f0',
              marginBottom: '24px'
            }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
                <div style={{ 
                  width: '36px', 
                  height: '36px', 
                  borderRadius: '10px', 
                  background: '#e0e7ff', 
                  color: '#4f46e5',
                  display: 'flex', 
                  alignItems: 'center', 
                  justifyContent: 'center',
                  fontSize: '18px'
                }}>
                  <BarChartOutlined style={{ fontSize: 18 }} />
                </div>
                <div>
                  <div style={{ fontSize: '12px', color: '#64748b', fontWeight: 500 }}>预计全书规模</div>
                  <div style={{ fontSize: '13px', color: '#475569' }}>根据章数与字数自动计算</div>
                </div>
              </div>
              <div style={{ textAlign: 'right' }}>
                <div style={{ fontSize: '20px', fontWeight: 700, color: '#0f172a', lineHeight: 1 }}>
                  {(totalWords / 10000).toFixed(1)} <span style={{ fontSize: '14px', fontWeight: 500, color: '#64748b' }}>万字</span>
                </div>
                <div style={{ fontSize: '12px', color: '#94a3b8', marginTop: '4px' }}>
                  ≈ {totalWords.toLocaleString()} 字
                </div>
              </div>
            </div>

            <Form.Item name="targetWords" hidden initialValue={1000000}>
              <InputNumber />
            </Form.Item>

            <Form.Item name="volumeCount" hidden initialValue={1}>
              <InputNumber />
            </Form.Item>
            <Form.Item name="currentVolumeNumber" hidden initialValue={1}>
              <InputNumber />
            </Form.Item>
            <Form.Item
              name="volumeTemplateId"
              label={
                <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '4px' }}>
                  <span style={{ fontSize: '14px', fontWeight: 600, color: '#334155' }}>当前卷蓝图模板</span>
                  <Tooltip title="确认大纲后，将使用这里选定的模板来生成当前卷蓝图">
                    <InfoCircleOutlined style={{ color: '#94a3b8', fontSize: '13px' }} />
                  </Tooltip>
                </div>
              }
            >
              <OutlineTemplateSelect
                value={selectedVolumeTemplateId}
                options={volumeTemplates}
                loading={loadingVolumeTemplates}
                onChange={(val) => {
                  setSelectedVolumeTemplateId(val);
                  outlineForm.setFieldValue('volumeTemplateId', val);
                  saveGenerationParams({ volumeTemplateId: val });
                }}
              />

              <div className="vm-template-hint">
                {selectedVolumeTemplate?.description || '会在确认大纲后用于当前卷蓝图，未选择时使用系统默认模板。'}
              </div>
            </Form.Item>
            {/* 模板选择器 - 使用原生 select（更稳定，避免某些环境下 antd Select 无法展开） */}
            <Form.Item 
              name="templateId" 
              label={
                <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '4px' }}>
                  <span style={{ fontSize: '14px', fontWeight: 600, color: '#334155' }}>大纲模板</span>
                  <Tooltip title="选择一个模板来指导大纲生成结构">
                    <InfoCircleOutlined style={{ color: '#94a3b8', fontSize: '13px' }} />
                  </Tooltip>
                </div>
              }
            >
              <OutlineTemplateSelect
                value={selectedTemplateId}
                options={outlineTemplates}
                loading={loadingTemplates}
                onChange={(val) => {
                  setSelectedTemplateId(val);
                  outlineForm.setFieldValue('templateId', val);
                  saveGenerationParams({ templateId: val });
                }}
              />

              {(() => {
                const selected = Array.isArray(outlineTemplates)
                  ? outlineTemplates.find((t: any) => t?.id === selectedTemplateId)
                  : null;
                return selected?.description ? (
                  <div className="vm-template-hint">{selected.description}</div>
                ) : null;
              })()}
            </Form.Item>

            <Form.Item
              label={
                <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '4px' }}>
                  <span style={{ fontSize: '14px', fontWeight: 600, color: '#334155' }}>生成模型</span>
                  <Tooltip title="用于本次大纲与当前卷蓝图生成">
                    <InfoCircleOutlined style={{ color: '#94a3b8', fontSize: '13px' }} />
                  </Tooltip>
                </div>
              }
            >
              <AIModelSelect
                value={selectedOutlineModel}
                options={availableModels}
                loading={loadingModels}
                onChange={(value) => {
                  setSelectedOutlineModel(value);
                  saveGenerationParams({ model: value });
                }}
              />

              {selectedOutlineModelInfo && (
                <div className="vm-template-hint">
                  {selectedOutlineModelInfo.description || '已选择当前模型'}
                </div>
              )}
            </Form.Item>

            {/* 隐藏的构思字段，从创建页面自动填充 */}
            <Form.Item name="basicIdea" hidden>
              <Input />
            </Form.Item>
          </Form>

          <Alert
            type="info"
            showIcon
            message="这些参数将影响大纲与当前卷蓝图的生成效果，后续流程仍可继续调整。"
            style={{ marginTop: 16, borderRadius: 12 }}
          />
        </div>
      </Modal>
  )
}
