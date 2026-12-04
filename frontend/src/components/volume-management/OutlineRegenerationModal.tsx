import type { FormInstance } from 'antd'
import React from 'react'
import { Button, Modal, Alert } from 'antd'
import { ReloadOutlined } from '@ant-design/icons'

import { Novel as NovelModel } from '@/services/novelService'
import { NovelOutline as OutlineModel } from '@/services/novelOutlineService'

import { type AIModel } from '@/services/creditService'

interface OutlineRegenerationModalProps {
  outlineGenerationVisible: boolean
  setOutlineGenerationVisible: React.Dispatch<React.SetStateAction<boolean>>
  regenerateSuperOutline: () => Promise<void>
  isGeneratingOutline: boolean
  currentSuperOutline: OutlineModel | null
  readGenerationParams: () => any
  outlineTemplates: any[]
  volumeTemplates: any[]
  novel: NovelModel | null
  outlineForm: FormInstance<any>
  setSelectedTemplateId: React.Dispatch<React.SetStateAction<number | undefined>>
  setSelectedVolumeTemplateId: React.Dispatch<React.SetStateAction<number | undefined>>
  setSelectedOutlineModel: React.Dispatch<React.SetStateAction<string>>
  pickOutlineModel: (models: AIModel[], preferredModel?: string) => any
  availableModels: AIModel[]
  setSettingsOnly: React.Dispatch<React.SetStateAction<boolean>>
  setQuickStartVisible: React.Dispatch<React.SetStateAction<boolean>>
  loadOutlineTemplates: () => Promise<void>
  loadVolumeTemplates: () => Promise<void>
}

export default function OutlineRegenerationModal({
  outlineGenerationVisible,
  setOutlineGenerationVisible,
  regenerateSuperOutline,
  isGeneratingOutline,
  currentSuperOutline,
  readGenerationParams,
  outlineTemplates,
  volumeTemplates,
  novel,
  outlineForm,
  setSelectedTemplateId,
  setSelectedVolumeTemplateId,
  setSelectedOutlineModel,
  pickOutlineModel,
  availableModels,
  setSettingsOnly,
  setQuickStartVisible,
  loadOutlineTemplates,
  loadVolumeTemplates
}: OutlineRegenerationModalProps) {
  return (
    <Modal
        title={
          <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
            <ReloadOutlined style={{ color: '#1890ff' }} />
            重新生成大纲
          </div>
        }
        open={outlineGenerationVisible}
        onCancel={() => setOutlineGenerationVisible(false)}
        onOk={regenerateSuperOutline}
        confirmLoading={isGeneratingOutline}
        width={600}
        okText="确认重新生成"
        cancelText="取消"
        okButtonProps={{
          danger: true
        }}
      >
        <div style={{ padding: '20px 0' }}>
          <Alert
            message="确认重新生成大纲？"
            description={
              <div>
                <p style={{ marginBottom: 8 }}>将使用您之前输入的创作构思和选择的模板重新生成完整大纲。</p>
                <p style={{ marginBottom: 8 }}>• 原有大纲内容将被完全覆盖</p>
                <p style={{ marginBottom: 8 }}>• AI将从零开始生成新的大纲</p>
                <p style={{ marginBottom: 0 }}>• 生成过程采用流式输出，您可以实时看到进度</p>
              </div>
            }
            type="warning"
            showIcon
            style={{ marginBottom: 16 }}
          />

          {currentSuperOutline?.basicIdea && (
            <div style={{
              padding: '12px 16px',
              background: '#f5f5f5',
              borderRadius: '8px',
              marginBottom: 16
            }}>
              <div style={{ fontSize: '13px', color: '#666', marginBottom: 4 }}>原始构思：</div>
              <div style={{ fontSize: '14px', color: '#333', lineHeight: '1.6' }}>
                {currentSuperOutline.basicIdea.length > 200
                  ? currentSuperOutline.basicIdea.substring(0, 200) + '...'
                  : currentSuperOutline.basicIdea}
              </div>
            </div>
          )}

          {(() => {
            try {
              const savedParams: any = readGenerationParams();
              const outlineTemplate = outlineTemplates.find((t: any) => t.id === savedParams.templateId);
              const volumeTemplate = volumeTemplates.find((t: any) => t.id === savedParams.volumeTemplateId);

              return (
                <div style={{ display: 'grid', gap: 12, marginBottom: 16 }}>
                  <div style={{
                    padding: '12px 16px',
                    background: '#e6f7ff',
                    borderRadius: '8px',
                    border: '1px solid #91d5ff'
                  }}>
                    <div style={{ fontSize: '13px', color: '#666', marginBottom: 4 }}>大纲模板：</div>
                    <div style={{ fontSize: '14px', color: '#1890ff', fontWeight: 500 }}>
                      {outlineTemplate?.name || '系统默认'}
                    </div>
                    <div style={{ fontSize: '12px', color: '#666', marginTop: 4 }}>
                      {outlineTemplate?.description || '用于重新生成当前大纲。'}
                    </div>
                  </div>
                  <div style={{
                    padding: '12px 16px',
                    background: '#ecfeff',
                    borderRadius: '8px',
                    border: '1px solid #99f6e4'
                  }}>
                    <div style={{ fontSize: '13px', color: '#666', marginBottom: 4 }}>当前卷蓝图模板：</div>
                    <div style={{ fontSize: '14px', color: '#0f766e', fontWeight: 500 }}>
                      {volumeTemplate?.name || '系统默认'}
                    </div>
                    <div style={{ fontSize: '12px', color: '#666', marginTop: 4 }}>
                      {volumeTemplate?.description || '用于确认大纲后的当前卷蓝图。'}
                    </div>
                  </div>
                </div>
              );
            } catch (e) {
              console.warn('读取模板信息失败', e);
            }
            return null;
          })()}

          <Alert
            message="提示"
            description="如果您想修改构思或模板后再生成，可以点击下方“修改模板和参数”按钮，打开配置弹窗。"
            type="info"
            showIcon
          />

          <div style={{ marginTop: 16, textAlign: 'right' }}>
            <Button
              type="link"
              size="small"
              onClick={() => {
                try {
                  const savedParams: any = readGenerationParams();

                  const basicIdea = (currentSuperOutline as any)?.basicIdea || novel?.description || '';
                  const targetChapters = (novel as any)?.targetTotalChapters || savedParams.targetChapters || 300;
                  const wordsPerChapter = (novel as any)?.wordsPerChapter || savedParams.wordsPerChapter || 2000;
                  const targetWords = (novel as any)?.totalWordTarget || savedParams.targetWords || (targetChapters * wordsPerChapter);
                  outlineForm.setFieldsValue({
                    basicIdea,
                    targetChapters,
                    wordsPerChapter,
                    targetWords,
                    volumeCount: 1,
                    templateId: savedParams.templateId,
                    volumeTemplateId: savedParams.volumeTemplateId
                  });

                  if (savedParams.templateId) {
                    setSelectedTemplateId(savedParams.templateId);
                  }
                  setSelectedVolumeTemplateId(savedParams.volumeTemplateId ?? undefined);
                  if (savedParams.model || savedParams.modelId) {
                    setSelectedOutlineModel(
                      pickOutlineModel(availableModels, savedParams.model || savedParams.modelId)
                    );
                  }
                } catch (e) {
                  console.warn('预填快速开始参数失败', e);
                }

                setOutlineGenerationVisible(false);
                setSettingsOnly(false);
                setQuickStartVisible(true);
                loadOutlineTemplates();
                loadVolumeTemplates();
              }}
            >
              修改模板和参数（打开配置弹窗）
            </Button>
          </div>
        </div>
      </Modal>
  )
}
