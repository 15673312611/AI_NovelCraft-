import type { MessageInstance } from 'antd/es/message/interface'

import React from 'react'
import { Typography, Spin, Drawer, List, Badge } from 'antd'

import { NovelVolume } from '@/services/novelVolumeService'

const { Text } = Typography

interface ChapterHistoryDrawerProps {
  currentVolume: NovelVolume | null
  historyDrawerVisible: boolean
  setHistoryDrawerVisible: React.Dispatch<React.SetStateAction<boolean>>
  chaptersLoading: boolean
  historicalChapters: any[]
  setChapterNumber: React.Dispatch<React.SetStateAction<number | null>>
  setChapterTitle: React.Dispatch<React.SetStateAction<string>>
  setCurrentContent: React.Dispatch<React.SetStateAction<string>>
  setChapterId: React.Dispatch<React.SetStateAction<string | null>>
  message: MessageInstance
}

export default function ChapterHistoryDrawer({
  currentVolume,
  historyDrawerVisible,
  setHistoryDrawerVisible,
  chaptersLoading,
  historicalChapters,
  setChapterNumber,
  setChapterTitle,
  setCurrentContent,
  setChapterId,
  message
}: ChapterHistoryDrawerProps) {
  return (
    <Drawer
        title={`📚 《${currentVolume?.title || ''}》历史章节`}
        placement="left"
        width={480}
        open={historyDrawerVisible}
        onClose={() => setHistoryDrawerVisible(false)}
        styles={{
          body: { padding: '20px' }
        }}
      >
        <Spin spinning={chaptersLoading}>
          {!chaptersLoading && historicalChapters.length === 0 && (
            <div style={{ textAlign: 'center', padding: '40px 0' }}>
              <Text type="secondary">暂无历史章节</Text>
            </div>
          )}
          {!chaptersLoading && historicalChapters.length > 0 && (
            <List
              dataSource={historicalChapters}
              renderItem={(chapter: any) => (
                <List.Item 
                  key={chapter.id}
                  style={{ cursor: 'pointer', borderRadius: '8px', transition: 'all 0.2s' }}
                  onClick={() => {
                    setChapterNumber(chapter.chapterNumber);
                    setChapterTitle(chapter.title || '');
                    setCurrentContent(chapter.content || '');
                    setChapterId(String(chapter.id));
                    setHistoryDrawerVisible(false);
                    message.success(`已加载第${chapter.chapterNumber}章`);
                  }}
                >
                  <List.Item.Meta
                    title={
                      <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                        <Badge count={chapter.chapterNumber} style={{ backgroundColor: '#52c41a' }} />
                        <Text strong>{chapter.title || '未命名章节'}</Text>
                      </div>
                    }
                    description={
                      <div>
                        <Text type="secondary" style={{ fontSize: '12px' }}>
                          {new Date(chapter.createdAt).toLocaleDateString()}
                        </Text>
                        {chapter.content && (
                          <div style={{
                            marginTop: '8px',
                            padding: '8px',
                            background: '#f5f5f5',
                            borderRadius: '4px',
                            maxHeight: '60px',
                            overflow: 'hidden'
                          }}>
                            <Text ellipsis style={{ fontSize: '12px', color: '#666' }}>
                              {chapter.content.substring(0, 200)}...
                            </Text>
                          </div>
                        )}
                      </div>
                    }
                  />
                </List.Item>
              )}
            />
          )}
        </Spin>
      </Drawer>
  )
}
