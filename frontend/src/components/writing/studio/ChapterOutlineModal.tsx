import { getOutlinePreview } from '@/features/writing-studio/planningViewData'

import React from 'react'

import { Spin, Modal, Button } from 'antd'
import { FileTextOutlined, CompassOutlined, BookOutlined, MenuFoldOutlined, MenuUnfoldOutlined, SaveOutlined, AimOutlined } from '@ant-design/icons'

import { getChapterOutlinesByVolume, type VolumeChapterOutline } from '@/services/volumeChapterOutlineService'

interface ChapterOutlineModalProps {
  chapterOutlineLoading: boolean
  editingChapterOutline: { outlineId?: number; globalChapterNumber?: number; chapterInVolume?: number; volumeNumber?: number; direction: string; foreshadowAction?: string; foreshadowDetail?: string; status?: string; keyPlotPoints?: string; emotionalTone?: string; subplot?: string; antagonism?: string; } | null
  chapterOutlineListVisible: boolean
  setChapterOutlineListVisible: React.Dispatch<React.SetStateAction<boolean>>
  setChapterOutlineVolumeId: React.Dispatch<React.SetStateAction<number | null>>
  setEditingChapterOutline: React.Dispatch<React.SetStateAction<{ outlineId?: number; globalChapterNumber?: number; chapterInVolume?: number; volumeNumber?: number; direction: string; foreshadowAction?: string; foreshadowDetail?: string; status?: string; keyPlotPoints?: string; emotionalTone?: string; subplot?: string; antagonism?: string; } | null>>
  chapterOutlineListLoading: boolean
  chapterOutlineVolumeId: number | null
  chapterOutlineList: VolumeChapterOutline[]
  handleSelectOutlineChapter: (globalChapterNumber: number | undefined) => Promise<void>
  setChapterOutlineListLoading: React.Dispatch<React.SetStateAction<boolean>>
  setChapterOutlineList: React.Dispatch<React.SetStateAction<VolumeChapterOutline[]>>
  handleSaveChapterOutline: () => Promise<void>
}

export default function ChapterOutlineModal({
  chapterOutlineLoading,
  editingChapterOutline,
  chapterOutlineListVisible,
  setChapterOutlineListVisible,
  setChapterOutlineVolumeId,
  setEditingChapterOutline,
  chapterOutlineListLoading,
  chapterOutlineVolumeId,
  chapterOutlineList,
  handleSelectOutlineChapter,
  setChapterOutlineListLoading,
  setChapterOutlineList,
  handleSaveChapterOutline
}: ChapterOutlineModalProps) {
  return (
    <Modal
        title={null}
        open={chapterOutlineLoading || !!editingChapterOutline || chapterOutlineListVisible}
        onCancel={() => {
          setChapterOutlineListVisible(false)
          setChapterOutlineVolumeId(null)
          setEditingChapterOutline(null)
        }}
        footer={null}
        width={1100}
        centered
        destroyOnClose
        styles={{ 
          content: { padding: 0, borderRadius: '16px', overflow: 'hidden' },
          body: { padding: 0, height: '700px' } 
        }}
        closable={false}
      >
        <div style={{ display: 'flex', height: '100%', background: '#fff' }}>
          {/* 左侧列表 (Volume List) */}
          <div 
            className="co-list-sidebar"
            style={{ 
              width: chapterOutlineListVisible ? '280px' : '0', 
              opacity: chapterOutlineListVisible ? 1 : 0,
              padding: chapterOutlineListVisible ? '20px 12px 20px 20px' : '0',
              overflow: 'hidden'
            }}
          >
            <div className="co-list-header">
              <span className="co-list-title">
                <BookOutlined style={{ marginRight: 8, color: '#4f46e5' }} />
                本卷章纲
              </span>
              <button 
                className="co-icon-btn"
                onClick={() => setChapterOutlineListVisible(false)}
                title="收起列表"
              >
                <MenuFoldOutlined />
              </button>
            </div>
            
            <div className="co-list-scroll-area">
              {chapterOutlineListLoading ? (
                <div style={{ textAlign: 'center', padding: '40px 0', color: '#9ca3af' }}>
                  <Spin size="small" />
                  <div style={{ marginTop: 8, fontSize: 12 }}>加载中...</div>
                </div>
              ) : chapterOutlineVolumeId && chapterOutlineList.length > 0 ? (
                chapterOutlineList.map((item) => {
                  const isActive = editingChapterOutline && 
                    item.globalChapterNumber === editingChapterOutline.globalChapterNumber;
                  const preview = getOutlinePreview(item)
                  
                  return (
                    <div
                      key={item.id}
                      className={`co-list-item ${isActive ? 'active' : ''}`}
                      onClick={() => handleSelectOutlineChapter(item.globalChapterNumber)}
                    >
                      <div className="co-item-header">
                        <span className="co-item-title">
                          第 {item.chapterInVolume ?? item.globalChapterNumber ?? '-'} 章
                        </span>
                      </div>
                      {preview && (
                        <div className="co-item-tone" style={{ marginTop: 6 }}>
                          {preview}
                        </div>
                      )}
                    </div>
                  )
                })
              ) : (
                <div style={{ textAlign: 'center', padding: '40px 0', color: '#9ca3af', fontSize: 13 }}>
                  暂无章纲数据
                </div>
              )}
            </div>
          </div>

          {/* 右侧编辑区 (Editor) */}
          <div className="co-editor-area" style={{ padding: '24px 32px' }}>
            {/* Header */}
            <div className="co-editor-header">
              <div className="co-chapter-info">
                {!chapterOutlineListVisible && (
                  <button 
                    className="co-toggle-sidebar-btn"
                    onClick={() => {
                      setChapterOutlineListVisible(true)
                      // 每次展开都重新查询章纲列表，确保数据最新
                      // 使用 summary=true 只查询摘要字段，提升性能
                      if (chapterOutlineVolumeId) {
                        setChapterOutlineListLoading(true)
                        getChapterOutlinesByVolume(chapterOutlineVolumeId, true)
                          .then(list => setChapterOutlineList(list))
                          .finally(() => setChapterOutlineListLoading(false))
                      }
                    }}
                  >
                    <MenuUnfoldOutlined /> 展开列表
                  </button>
                )}
                <div className="co-chapter-title">
                  {editingChapterOutline ? (
                    <>
                      第 {editingChapterOutline.chapterInVolume ?? editingChapterOutline.globalChapterNumber ?? '-'} 章
                      <span style={{ fontWeight: 400, color: '#6b7280', marginLeft: 8, fontSize: 16 }}>
                        {editingChapterOutline.volumeNumber ? `· 第${editingChapterOutline.volumeNumber}卷` : ''}
                      </span>
                    </>
                  ) : '加载中...'}
                </div>
              </div>
              
              <div style={{ display: 'flex', gap: 12 }}>
                <button
                  className="co-close-btn"
                  onClick={() => {
                    setChapterOutlineListVisible(false)
                    setChapterOutlineVolumeId(null)
                    setEditingChapterOutline(null)
                  }}
                >
                  关闭
                </button>
                <Button
                  type="primary"
                  onClick={handleSaveChapterOutline}
                  loading={chapterOutlineLoading}
                  icon={<SaveOutlined />}
                  className="co-save-btn"
                >
                  {editingChapterOutline?.outlineId ? '保存章纲' : '创建章纲'}
                </Button>
              </div>
            </div>

            {/* Form Content */}
            {chapterOutlineLoading && !editingChapterOutline ? (
              <div style={{ flex: 1, display: 'flex', justifyContent: 'center', alignItems: 'center' }}>
                <Spin size="large" tip="正在加载章纲内容..." />
              </div>
            ) : editingChapterOutline ? (
              <div className="co-form-grid">
                {/* 核心字段 */}
                <div className="co-form-group">
                  <div className="co-label">
                    <CompassOutlined className="co-label-icon" />
                    章节细纲（纯文本）
                  </div>
                  <textarea
                    className="co-textarea"
                    value={editingChapterOutline.direction}
                    onChange={(e) =>
                      setEditingChapterOutline({
                        ...editingChapterOutline,
                        direction: e.target.value,
                      })
                    }
                    placeholder={`第N章：章节标题\n主要出场人物：角色A（...）、角色B（...）\n单元内作用：一句话说明本章作用。\n情节：\n（1）...\n（2）...\n（3）...\n（4）...\n（5）...（结尾留钩子）`}
                  />
                </div>

                <div className="co-form-group">
                  <div className="co-label">
                    <AimOutlined className="co-label-icon" />
                    伏笔动作 (Action)
                  </div>
                  <input
                    className="co-input"
                    value={editingChapterOutline.foreshadowAction || ''}
                    onChange={(e) =>
                      setEditingChapterOutline({
                        ...editingChapterOutline,
                        foreshadowAction: e.target.value,
                      })
                    }
                    placeholder="例如：NONE, BURY(埋伏笔), REVEAL(揭伏笔)..."
                  />
                </div>

                <div className="co-form-group">
                  <div className="co-label">
                    <FileTextOutlined className="co-label-icon" />
                    伏笔详情 (Detail)
                  </div>
                  <textarea
                    className="co-textarea large"
                    style={{ minHeight: '180px' }}
                    value={editingChapterOutline.foreshadowDetail || ''}
                    onChange={(e) =>
                      setEditingChapterOutline({
                        ...editingChapterOutline,
                        foreshadowDetail: e.target.value,
                      })
                    }
                    placeholder="描述具体的伏笔内容..."
                  />
                </div>
              </div>
            ) : null}
          </div>
        </div>
      </Modal>
  )
}
