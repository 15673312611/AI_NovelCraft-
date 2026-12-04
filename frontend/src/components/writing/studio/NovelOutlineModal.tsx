import React from 'react'

import { Spin, Modal, Button, Input } from 'antd'
import { BookOutlined, SaveOutlined, EditOutlined } from '@ant-design/icons'

import ReactMarkdown from 'react-markdown'
import rehypeRaw from 'rehype-raw'
import remarkBreaks from 'remark-breaks'
import remarkGfm from 'remark-gfm'

import { normalizeOutlineMarkdown } from '@/utils/writingStreamChunks'

interface NovelOutlineModalProps {
  novelOutlineModalVisible: boolean
  closeNovelOutlineModal: () => void
  editingNovelOutline: boolean
  setNovelOutlineDraft: React.Dispatch<React.SetStateAction<string>>
  novelOutlineContent: string
  setEditingNovelOutline: React.Dispatch<React.SetStateAction<boolean>>
  novelOutlineSaving: boolean
  handleSaveFullNovelOutline: () => Promise<void>
  novelOutlineLoading: boolean
  novelOutlineDraft: string
}

export default function NovelOutlineModal({
  novelOutlineModalVisible,
  closeNovelOutlineModal,
  editingNovelOutline,
  setNovelOutlineDraft,
  novelOutlineContent,
  setEditingNovelOutline,
  novelOutlineSaving,
  handleSaveFullNovelOutline,
  novelOutlineLoading,
  novelOutlineDraft
}: NovelOutlineModalProps) {
  return (
    <Modal
        title={<span className="foundation-modal-title"><BookOutlined />大纲</span>}
        open={novelOutlineModalVisible}
        onCancel={closeNovelOutlineModal}
        footer={editingNovelOutline ? [
          <Button key="cancel-edit" onClick={() => { setNovelOutlineDraft(novelOutlineContent); setEditingNovelOutline(false) }} disabled={novelOutlineSaving}>取消编辑</Button>,
          <Button key="save" type="primary" icon={<SaveOutlined />} onClick={handleSaveFullNovelOutline} loading={novelOutlineSaving}>保存大纲</Button>,
        ] : [<Button key="close" onClick={closeNovelOutlineModal}>关闭</Button>]}
        width={1200}
        className="writing-foundation-modal writing-foundation-modal--single"
      >
        {novelOutlineLoading ? (
          <div className="foundation-modal-loading"><Spin size="large" /></div>
        ) : (
          <div className="foundation-modal-grid foundation-modal-grid--single">
            <section className="foundation-modal-panel">
              <header className="foundation-modal-panel-head">
                <div>
                  <p style={{ margin: 0, fontSize: '14px', color: '#64748b', lineHeight: '1.6' }}>主线、人物、世界规则、卷级推进与伏笔安排</p>
                </div>
                {!editingNovelOutline && (
                  <Button type="text" icon={<EditOutlined />} onClick={() => {
                    setNovelOutlineDraft(novelOutlineContent)
                    setEditingNovelOutline(true)
                  }}>
                    编辑
                  </Button>
                )}
              </header>
              <div className="foundation-modal-panel-body">
                {editingNovelOutline ? (
                  <Input.TextArea
                    value={novelOutlineDraft}
                    onChange={(event) => setNovelOutlineDraft(event.target.value)}
                    placeholder="暂未生成大纲"
                    autoSize={{ minRows: 28, maxRows: 42 }}
                    disabled={novelOutlineSaving}
                    autoFocus
                  />
                ) : novelOutlineContent ? (
                  <div className="foundation-rich-markdown">
                    <ReactMarkdown remarkPlugins={[remarkGfm, remarkBreaks]} rehypePlugins={[rehypeRaw]}>
                      {normalizeOutlineMarkdown(novelOutlineContent)}
                    </ReactMarkdown>
                  </div>
                ) : (
                  <div className="foundation-modal-empty">暂未生成大纲</div>
                )}
              </div>
            </section>
          </div>
        )}
      </Modal>
  )
}
