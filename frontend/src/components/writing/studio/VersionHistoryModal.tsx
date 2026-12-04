import type { MessageInstance } from 'antd/es/message/interface'

import React, { useRef } from 'react'

import { App, Spin, Modal, List, Button, Tag } from 'antd'

import type { NovelDocument } from '@/services/documentService'

import type { Chapter } from '@/services/chapterServiceForStudio'

import { type WritingVersionHistory } from '@/services/writingHistoryService'

interface VersionHistoryModalProps {
  editingType: "chapter" | "document"
  historyModalVisible: boolean
  setHistoryModalVisible: React.Dispatch<React.SetStateAction<boolean>>
  historyLoading: boolean
  versionHistory: WritingVersionHistory[]
  setHistoryPreviewItem: React.Dispatch<React.SetStateAction<WritingVersionHistory | null>>
  setHistoryPreviewVisible: React.Dispatch<React.SetStateAction<boolean>>
  selectedChapter: Chapter | null
  setSelectedChapter: React.Dispatch<React.SetStateAction<Chapter | null>>
  selectedDocument: NovelDocument | null
  setSelectedDocument: React.Dispatch<React.SetStateAction<NovelDocument | null>>
  onContentChange: (content: string) => void
  message: MessageInstance
}

export default function VersionHistoryModal({
  editingType,
  historyModalVisible,
  setHistoryModalVisible,
  historyLoading,
  versionHistory,
  setHistoryPreviewItem,
  setHistoryPreviewVisible,
  selectedChapter,
  setSelectedChapter,
  selectedDocument,
  setSelectedDocument,
  onContentChange,
  message
}: VersionHistoryModalProps) {
  const { modal } = App.useApp()
  const target = editingType === 'chapter' ? selectedChapter : selectedDocument
  const currentRef = useRef({ type: editingType, id: target?.id, content: target?.content })
  currentRef.current = { type: editingType, id: target?.id, content: target?.content }
  return (
    <Modal
        title={editingType === 'chapter' ? '章节历史版本' : '文档历史版本'}
        open={historyModalVisible}
        onCancel={() => setHistoryModalVisible(false)}
        footer={null}
        width={900}
      >
        <div
          style={{
            maxHeight: '70vh',
            overflow: 'auto',
          }}
        >
          {historyLoading ? (
            <div style={{ textAlign: 'center', padding: '40px 0' }}>
              <Spin size="large" />
            </div>
          ) : versionHistory.length === 0 ? (
            <div style={{ textAlign: 'center', padding: '40px 0', color: '#999' }}>
              暂无历史版本
            </div>
          ) : (
            <List
              dataSource={versionHistory}
              renderItem={(item) => (
                <List.Item
                  key={item.id}
                  actions={[
                    <Button
                      key="preview"
                      type="link"
                      onClick={() => {
                        setHistoryPreviewItem(item)
                        setHistoryPreviewVisible(true)
                        setHistoryModalVisible(false)
                      }}
                    >
                      查看
                    </Button>,
                    <Button
                      key="apply"
                      type="link"
                      onClick={() => {
                        const content = item.content || ''
                        const sourceId = editingType === 'chapter' ? item.chapterId : item.documentId
                        if (!target || (sourceId != null && sourceId !== target.id)) {
                          message.info('历史版本属于其他正文，请重新打开当前章节的历史版本')
                          return
                        }
                        const expected = currentRef.current
                        modal.confirm({
                          title: '恢复历史版本', content: '将用此历史版本替换当前正文，是否继续？', okText: '恢复此版本', cancelText: '保留当前正文',
                          onOk: () => {
                            const current = currentRef.current
                            if (current.id !== expected.id || current.type !== expected.type || current.content !== expected.content) {
                              message.info('正文已变化，请重新确认需要恢复的版本')
                              return
                            }
                            onContentChange(content)
                            setHistoryModalVisible(false)
                            message.success('已恢复该历史版本内容')
                          },
                        })
                      }}
                    >
                      应用此版本
                    </Button>,
                  ]}
                >
                  <List.Item.Meta
                    title={
                      <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                        <span>{new Date(item.createdAt).toLocaleString()}</span>
                        <Tag>
                          {item.sourceType === 'AUTO_SAVE'
                            ? '自动保存'
                            : item.sourceType === 'MANUAL_SAVE'
                            ? '手动保存'
                            : item.sourceType === 'AI_REPLACE'
                            ? 'AI替换正文'
                            : item.sourceType}
                        </Tag>
                        {typeof item.diffRatio === 'number' && (
                          <span style={{ color: '#999', fontSize: 12 }}>
                            变动约 {item.diffRatio.toFixed(1)}%
                          </span>
                        )}
                      </div>
                    }
                    description={
                      <div
                        style={{
                          marginTop: 8,
                          maxHeight: 80,
                          overflow: 'hidden',
                          whiteSpace: 'pre-wrap',
                          fontSize: 12,
                          color: '#666',
                          background: '#fafafa',
                          padding: 8,
                          borderRadius: 4,
                        }}
                      >
                        {(item.content || '').slice(0, 300)}
                        {(item.content || '').length > 300 ? '...' : ''}
                      </div>
                    }
                  />
                </List.Item>
              )}
            />
          )}
        </div>
      </Modal>
  )
}
