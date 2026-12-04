import { Drawer, Button, Spin } from 'antd'

export interface SummaryViewData {
  mode: 'chapter' | 'document'
  chapterId?: number
  chapterNumber?: number | null
  title: string
  wordCount: number
  updatedAt: string
  summary?: string
  characterCount?: number
  eventCount?: number
  message?: string
  preview?: string
}

interface SummaryDrawerProps {
  data: SummaryViewData | null
  open: boolean
  onOpenChange: (value: boolean) => void
  loading: boolean
  generating: boolean
  onGenerate: () => void
}

export default function SummaryDrawer({
  data: summaryData,
  open: summaryDrawerVisible,
  onOpenChange: setSummaryDrawerVisible,
  loading: summaryLoading,
  generating: summaryGenerating,
  onGenerate: handleGenerateSummary,
}: SummaryDrawerProps) {
  return (
    <Drawer
      title={
        <span style={{ fontSize: '16px', fontWeight: 600 }}>
          {summaryData?.mode === 'document' ? '📝 文档说明' : '📝 章节概要'}
        </span>
      }
      placement="right"
      width={620}
      mask={false}
      open={summaryDrawerVisible}
      onClose={() => {
        setSummaryDrawerVisible(false)
      }}
    >
      <div style={{ padding: 0 }}>
        {summaryLoading ? (
          <div style={{ textAlign: 'center', padding: '40px 0' }}>
            <Spin size="large" />
            <div style={{ marginTop: '16px', color: '#666' }}>加载中...</div>
          </div>
        ) : summaryData ? (
          <div style={{ fontSize: 14, lineHeight: 1.8 }}>
            <div style={{ marginBottom: 20, background: '#f8fafc', padding: 16, borderRadius: 10, border: '1px solid #e2e8f0' }}>
              <div style={{ marginBottom: 8 }}>
                <span style={{ fontWeight: 500, color: '#64748b' }}>标题：</span>
                <span style={{ color: '#1f2937' }}>{summaryData.title || '未命名'}</span>
              </div>
              {summaryData.chapterNumber != null && (
                <div style={{ marginBottom: 8 }}>
                  <span style={{ fontWeight: 500, color: '#64748b' }}>章节：</span>
                  <span style={{ color: '#1f2937' }}>第 {summaryData.chapterNumber} 章</span>
                </div>
              )}
              <div style={{ marginBottom: summaryData.updatedAt ? 8 : 0 }}>
                <span style={{ fontWeight: 500, color: '#64748b' }}>字数：</span>
                <span style={{ color: '#1f2937' }}>{Number(summaryData.wordCount || 0).toLocaleString()} 字</span>
              </div>
              {summaryData.updatedAt && (
                <div>
                  <span style={{ fontWeight: 500, color: '#64748b' }}>更新时间：</span>
                  <span style={{ color: '#1f2937' }}>{summaryData.updatedAt}</span>
                </div>
              )}
            </div>

            {summaryData.mode === 'chapter' ? (
              <>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 12 }}>
                  <h3 style={{ fontSize: 16, fontWeight: 600, color: '#1677ff', margin: 0 }}>概要内容</h3>
                  <Button
                    type="primary"
                    loading={summaryGenerating}
                    onClick={handleGenerateSummary}
                  >
                    {summaryData.summary ? '重新生成概要' : '生成概要'}
                  </Button>
                </div>

                {summaryData.summary ? (
                  <div style={{ background: '#f0f7ff', padding: 16, borderRadius: 10, border: '1px solid #bae0ff', color: '#1f2937', whiteSpace: 'pre-wrap' }}>
                    {summaryData.summary}
                  </div>
                ) : (
                  <div style={{ background: '#fff7e6', padding: 16, borderRadius: 10, border: '1px solid #ffd591', color: '#8c5a16' }}>
                    当前章节还没有概要。点击右上角“生成概要”即可生成。
                  </div>
                )}

                {(summaryData.characterCount || summaryData.eventCount || summaryData.message) && (
                  <div style={{ marginTop: 16, background: '#fafafa', padding: 14, borderRadius: 10, border: '1px solid #f0f0f0', color: '#475569' }}>
                    {summaryData.message && <div style={{ marginBottom: (summaryData.characterCount || summaryData.eventCount) ? 8 : 0 }}>{summaryData.message}</div>}
                    {(summaryData.characterCount || summaryData.eventCount) && (
                      <div>
                        提取结果：角色 {Number(summaryData.characterCount || 0)} 个，事件 {Number(summaryData.eventCount || 0)} 个
                      </div>
                    )}
                  </div>
                )}
              </>
            ) : (
              <>
                <div style={{ background: '#fff7e6', padding: 16, borderRadius: 10, border: '1px solid #ffd591', color: '#8c5a16', marginBottom: 16 }}>
                  {summaryData.message}
                </div>
                {summaryData.preview ? (
                  <div>
                    <h3 style={{ fontSize: 16, fontWeight: 600, color: '#1677ff', marginBottom: 12 }}>文档预览</h3>
                    <div style={{ background: '#f8fafc', padding: 16, borderRadius: 10, border: '1px solid #e2e8f0', color: '#1f2937', whiteSpace: 'pre-wrap' }}>
                      {String(summaryData.preview).slice(0, 1000)}
                      {String(summaryData.preview).length > 1000 ? '\n\n...' : ''}
                    </div>
                  </div>
                ) : (
                  <div style={{ textAlign: 'center', padding: '32px 0', color: '#94a3b8' }}>
                    当前文档没有可预览内容
                  </div>
                )}
              </>
            )}
          </div>
        ) : (
          <div style={{ textAlign: 'center', padding: '40px 0', color: '#999' }}>
            暂无数据
          </div>
        )}
      </div>
    </Drawer>
  )
}
