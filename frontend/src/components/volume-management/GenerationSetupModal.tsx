import type { FormInstance } from 'antd'
import React from 'react'
import { Form, Input, InputNumber, Modal, Row, Col } from 'antd'
import { RobotOutlined } from '@ant-design/icons'

import { type AIModel } from '@/services/creditService'

import { AIModelSelect } from '@/components/volume-management/VolumePlanningSelects'

const { TextArea } = Input

interface GenerationSetupModalProps {
  generateModalVisible: boolean
  setGenerateModalVisible: React.Dispatch<React.SetStateAction<boolean>>
  generateForm: FormInstance<any>
  loading: boolean
  handleGenerateVolumes: (values: any) => Promise<void>
  setTotalWordsGenerate: React.Dispatch<React.SetStateAction<number>>
  totalWordsGenerate: number
  selectedOutlineModel: string
  availableModels: AIModel[]
  loadingModels: boolean
  setSelectedOutlineModel: React.Dispatch<React.SetStateAction<string>>
  selectedOutlineModelInfo: AIModel | undefined
}

export default function GenerationSetupModal({
  generateModalVisible,
  setGenerateModalVisible,
  generateForm,
  loading,
  handleGenerateVolumes,
  setTotalWordsGenerate,
  totalWordsGenerate,
  selectedOutlineModel,
  availableModels,
  loadingModels,
  setSelectedOutlineModel,
  selectedOutlineModelInfo
}: GenerationSetupModalProps) {
  return (
    <Modal
        title={
          <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
            <RobotOutlined style={{ color: '#1890ff' }} />
            配置AI创作工作室
          </div>
        }
        open={generateModalVisible}
        onCancel={() => setGenerateModalVisible(false)}
        onOk={() => generateForm.submit()}
        confirmLoading={loading}
        width={600}
      >
        <Form
          form={generateForm}
          layout="vertical"
          onFinish={handleGenerateVolumes}
          initialValues={{}}
        >
          <Form.Item
            name="basicIdea"
            label="基本创作构思"
            rules={[
              { required: true, message: '请输入创作构思' },
              {
                validator: (_, value) => {
                  if (value && value.length > 20000) {
                    return Promise.reject(new Error(`基本创作构思字数不能超过20000字（当前 ${value.length} 字）`));
                  }
                  return Promise.resolve();
                },
              },
            ]}
          >
            <TextArea
              rows={6}
              placeholder="请详细描述您的小说构思，包括故事背景、主要角色、核心冲突、独特设定等...&#10;&#10;描述越详细，后续当前卷蓝图越精准！"
              showCount={{
                formatter: ({ count }) => {
                  if (count > 20000) {
                    return <span style={{ color: '#ef4444' }}>已超过20000字限制（当前 {count} 字）</span>;
                  }
                  return null;
                },
              }}
            />
          </Form.Item>

          {/* 大纲字数限制 */}
          <Form.Item
            name="outlineWordLimit"
            label="大纲字数限制"
            initialValue={2000}
            tooltip="控制生成的大纲长度，建议2000-4000字"
          >
            <InputNumber
              min={1000}
              max={10000}
              step={500}
              style={{ width: '100%' }}
              addonAfter="字"
            />
          </Form.Item>

          {/* 移除启用超级大纲模式勾选 */}

          {/* 移除模式说明提示，统一为流式大纲生成 */}

          <Row gutter={16}>
            <Col span={12}>
              <Form.Item
                name="targetChapters"
                label="目标章数"
                initialValue={300}
              >
                <InputNumber
                  min={50}
                  max={1000}
                  style={{ width: '100%' }}
                  addonAfter="章"
                  onChange={(value) => {
                    const wordsPerChapter = generateForm.getFieldValue('wordsPerChapter') || 2000;
                    const total = (value || 300) * wordsPerChapter;
                    setTotalWordsGenerate(total);
                    generateForm.setFieldValue('targetWords', total);
                  }}
                />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item
                name="wordsPerChapter"
                label="每章字数"
                initialValue={2000}
              >
                <InputNumber
                  min={2000}
                  max={10000}
                  style={{ width: '100%' }}
                  addonAfter="字/章"
                  onChange={(value) => {
                    const chapters = generateForm.getFieldValue('targetChapters') || 300;
                    const total = (value || 2000) * chapters;
                    setTotalWordsGenerate(total);
                    generateForm.setFieldValue('targetWords', total);
                  }}
                />
              </Form.Item>
            </Col>
          </Row>

          {/* 显示计算出的总字数 */}
          <div style={{
            marginBottom: '16px',
            padding: '10px 12px',
            background: '#f0f9ff',
            borderRadius: '6px',
            border: '1px solid #bfdbfe',
            fontSize: '13px',
            color: '#1e40af',
          }}>
            <strong>预计总字数：</strong>
            <span style={{ fontSize: '16px', fontWeight: 600, color: '#2563eb', marginLeft: '8px' }}>
              {(totalWordsGenerate / 10000).toFixed(1)}
            </span>
            <span> 万字</span>
            <span style={{ marginLeft: '8px', fontSize: '12px', color: '#3b82f6' }}>
              ({totalWordsGenerate.toLocaleString()}字)
            </span>
          </div>

          {/* 隐藏的总字数字段 */}
          <Form.Item name="targetWords" hidden initialValue={1000000}>
            <InputNumber />
          </Form.Item>

          <Form.Item name="volumeCount" hidden initialValue={1}>
            <InputNumber />
          </Form.Item>

          <Form.Item
            label="生成模型"
            tooltip="用于本次大纲与当前卷蓝图生成"
          >
            <AIModelSelect
              value={selectedOutlineModel}
              options={availableModels}
              loading={loadingModels}
              onChange={setSelectedOutlineModel}
            />
            {selectedOutlineModelInfo && (
              <div className="vm-template-hint">
                {selectedOutlineModelInfo.description || '已选择当前模型'}
              </div>
            )}
          </Form.Item>
        </Form>
      </Modal>
  )
}
