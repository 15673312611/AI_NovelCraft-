import React, { useEffect, useState, useRef } from 'react'
import { Button, Input, Empty, Spin, Modal, message, Form } from 'antd'
import { PlusOutlined, SearchOutlined, EditOutlined, DeleteOutlined, FileTextOutlined, ClockCircleOutlined, EllipsisOutlined, ArrowRightOutlined, MoonFilled, PictureOutlined, BookOutlined } from '@ant-design/icons'
import { useNavigate } from 'react-router-dom'
import { useDispatch, useSelector } from 'react-redux'
import { AppDispatch, RootState } from '@/store'
import { fetchNovels, deleteNovel, updateNovel } from '@/store/slices/novelSlice'
import GraphDataModal from '@/components/graph/GraphDataModal'
import novelVolumeService, { NovelVolume } from '@/services/novelVolumeService'
import './NovelListPage.modern.css'

const sortOptions = [
  { key: 'updatedAt', label: '最近更新' },
  { key: 'createdAt', label: '创建时间' },
  { key: 'title', label: '书名' },
  { key: 'wordCount', label: '字数' }
]

const NovelListPage: React.FC = () => {
  const navigate = useNavigate()
  const dispatch = useDispatch<AppDispatch>()
  const { novels, loading, hasMore, currentPage } = useSelector((state: RootState) => state.novel)
  
  const [searchQuery, setSearchQuery] = useState('')
  const [sortBy, setSortBy] = useState<string>('updatedAt') // 排序方式：updatedAt, createdAt, title, wordCount
  const [sortMenuOpen, setSortMenuOpen] = useState(false)
  const currentSortLabel = sortOptions.find((o) => o.key === sortBy)?.label || '最近更新'
  const sortDropdownRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!sortMenuOpen) return
    const handleClickOutside = (e: MouseEvent) => {
      if (sortDropdownRef.current && !sortDropdownRef.current.contains(e.target as Node)) {
        setSortMenuOpen(false)
      }
    }
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setSortMenuOpen(false)
      }
    }
    document.addEventListener('mousedown', handleClickOutside)
    document.addEventListener('keydown', handleKeyDown)
    return () => {
      document.removeEventListener('mousedown', handleClickOutside)
      document.removeEventListener('keydown', handleKeyDown)
    }
  }, [sortMenuOpen])

  const [isLoadingMore, setIsLoadingMore] = useState(false)
  const [isFirstLoad, setIsFirstLoad] = useState(true) // 新增：是否首次加载
  const [editModalVisible, setEditModalVisible] = useState(false)
  const [editingNovel, setEditingNovel] = useState<any | null>(null)
  const [editForm] = Form.useForm()

  const [graphModalVisible, setGraphModalVisible] = useState(false)
  const [selectedNovelForGraph, setSelectedNovelForGraph] = useState<{ id: number; title: string } | null>(null)
  const [openCardMenuId, setOpenCardMenuId] = useState<number | null>(null)


  // 初始加载
  useEffect(() => {
    const init = async () => {
      try {
        await dispatch(fetchNovels({ page: 0, size: 40, append: false })).unwrap()
      } finally {
        setIsFirstLoad(false)
      }
    }
    init()
  }, [dispatch])

  // 无限滚动：监听滚动事件
  useEffect(() => {
    const handleScroll = () => {
      // 检查是否滚动到底部
      const scrollTop = window.pageYOffset || document.documentElement.scrollTop
      const scrollHeight = document.documentElement.scrollHeight
      const clientHeight = document.documentElement.clientHeight
      
      // 距离底部 200px 时触发加载
      if (scrollHeight - scrollTop - clientHeight < 200 && hasMore && !loading && !isLoadingMore) {
        loadMore()
      }
    }

    window.addEventListener('scroll', handleScroll)
    return () => window.removeEventListener('scroll', handleScroll)
  }, [hasMore, loading, isLoadingMore, currentPage])

  // 快捷键支持
  useEffect(() => {
    const handleKeyPress = (e: KeyboardEvent) => {
      // Ctrl/Cmd + N 创建新小说
      if ((e.ctrlKey || e.metaKey) && e.key === 'n') {
        e.preventDefault()
        navigate('/novels/new')
      }
    }

    window.addEventListener('keydown', handleKeyPress)
    return () => window.removeEventListener('keydown', handleKeyPress)
  }, [navigate])

  // 加载更多数据
  const loadMore = async () => {
    if (isLoadingMore || !hasMore) return
    
    setIsLoadingMore(true)
    try {
      await dispatch(fetchNovels({ 
        page: currentPage + 1, 
        size: 40, 
        append: true 
      })).unwrap()
    } catch (error) {
      console.error('加载更多失败:', error)
    } finally {
      setIsLoadingMore(false)
    }
  }

  const novelsArray = Array.isArray(novels) ? novels : []

  // 筛选和排序
  const filteredAndSortedNovels = novelsArray
    .filter(novel => {
      const matchesSearch = novel.title.toLowerCase().includes(searchQuery.toLowerCase()) ||
                           novel.description.toLowerCase().includes(searchQuery.toLowerCase())
      return matchesSearch
    })
    .sort((a, b) => {
      switch (sortBy) {
        case 'updatedAt':
          return new Date(b.updatedAt || b.createdAt).getTime() - new Date(a.updatedAt || a.createdAt).getTime()
        case 'createdAt':
          return new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime()
        case 'title':
          return a.title.localeCompare(b.title, 'zh-CN')
        case 'wordCount':
          return (b.wordCount || 0) - (a.wordCount || 0)
        default:
          return 0
      }
    })

  const handleDeleteNovel = (novelId: number, novelTitle: string) => {
    Modal.confirm({
      title: '确认删除',
      content: `确定要删除小说「${novelTitle}」吗？删除后无法恢复。`,
      okText: '确定删除',
      okType: 'danger',
      cancelText: '取消',
      onOk: async () => {
        try {
          await dispatch(deleteNovel(novelId)).unwrap()
          message.success('小说删除成功')
          // 删除成功后重新加载列表，从第一页开始
          dispatch(fetchNovels({ page: 0, size: 40, append: false }))
        } catch (error: any) {
          console.error('删除失败:', error)
          message.error(error.message || '删除失败，请重试')
        }
      }
    })
  }
  
  const handleViewGraph = (novelId: number, novelTitle: string) => {
    setSelectedNovelForGraph({ id: novelId, title: novelTitle })
    setGraphModalVisible(true)
  }

  /**
   * 智能跳转到写作页面
   * 根据小说的创作阶段(creationStage)和卷的状态，决定跳转到哪个页面
   */
  const handleStartWriting = async (novel: any) => {
    try {
      const novelId = novel.id
      const creationStage = novel.creationStage || 'OUTLINE_PENDING'

      console.log(`[handleStartWriting] 小说ID: ${novelId}, 创作阶段: ${creationStage}`)

      // 1. 如果小说刚创建，还没有生成大纲 → 跳转到卷管理页面（会引导生成大纲）
      if (creationStage === 'OUTLINE_PENDING') {
        message.info('请先生成小说大纲')
        navigate(`/novels/${novelId}/volumes`)
        return
      }

      // 2. 如果已生成大纲，但还没有生成卷 → 跳转到卷管理页面（会引导生成卷）
      if (creationStage === 'OUTLINE_CONFIRMED') {
        message.info('请先生成卷规划')
        navigate(`/novels/${novelId}/volumes`)
        return
      }

      // 3. 如果已生成卷，检查卷的详细大纲状态
      if (creationStage === 'VOLUMES_GENERATED' ||
          creationStage === 'DETAILED_OUTLINE_GENERATED' ||
          creationStage === 'WRITING_IN_PROGRESS' ||
          creationStage === 'WRITING_COMPLETED') {

        // 获取该小说的卷列表
        const volumes: NovelVolume[] = await novelVolumeService.getVolumesByNovelId(String(novelId))

        if (!volumes || volumes.length === 0) {
          message.warning('未找到卷信息，请先生成卷规划')
          navigate(`/novels/${novelId}/volumes`)
          return
        }

        // 查找正在进行中的卷，或者直接使用第一个卷（因为卷已经从大纲拆分出来，包含了必要的信息）
        const byInProgress = volumes.find(v => v.status === 'IN_PROGRESS')
        const target = byInProgress || volumes[0] || null

        if (target && target.id) {
          // 找到可以写作的卷，跳转到写作工作室
          console.log(`[handleStartWriting] 跳转到写作工作室，卷ID: ${target.id}`)
          navigate(`/novels/${novelId}/writing-studio`, {
            state: { initialVolumeId: target.id, sessionData: null }
          })
          return
        }

        // 如果没有找到卷，跳转到卷管理页面
        message.warning('未找到可用的卷')
        navigate(`/novels/${novelId}/volumes`)
        return
      }

      // 默认情况：跳转到卷管理页面
      navigate(`/novels/${novelId}/volumes`)

    } catch (error: any) {
      console.error('[handleStartWriting] 错误:', error)
      message.error(error?.message || '跳转失败，请重试')
      // 出错时跳转到卷管理页面作为兜底
      navigate(`/novels/${novel.id}/volumes`)
    }
  }

  const getNovelStatus = (novel: any) => {
    if (novel.creationStage === 'WRITING_COMPLETED') return { label: '已完结', className: 'completed' }
    if (novel.creationStage === 'OUTLINE_PENDING' || novel.creationStage === 'OUTLINE_CONFIRMED') {
      return { label: '大纲构思', className: 'draft' }
    }
    return { label: '连载中', className: '' }
  }

  const formatWordCount = (wordCount?: number) => {
    const count = Number(wordCount || 0)
    if (count >= 10000) return `${(count / 10000).toFixed(1)}万字`
    return `${count.toLocaleString()}字`
  }

  return (
    <div className="modern-novel-list">
      <div className="page-bg-decoration"></div>
      
      {/* 顶部标题区 */}
      <div className="page-header-modern">
        <div className="page-title-group">
          <h1>我的小说</h1>
          <p><MoonFilled />这里是你创造的所有宇宙，继续书写属于你的传奇。</p>
        </div>
      </div>

      {/* 工具栏：搜索、排序、新建 */}
      <div className="toolbar-container">
        <div className="search-section">
          <Input
            placeholder="搜索书名、角色或世界观..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            prefix={<SearchOutlined style={{ color: '#94a3b8', fontSize: 18 }} />}
            allowClear
            className="modern-search-input-large"
          />
        </div>

        <div className="actions-section">
          {/* 排序与筛选下拉 */}
          <div className="sort-filter-wrapper" ref={sortDropdownRef}>
            <button
              type="button"
              className={`sort-filter-btn ${sortMenuOpen ? 'open' : ''}`}
              onClick={() => setSortMenuOpen((prev) => !prev)}
              aria-label="排序与筛选"
              aria-expanded={sortMenuOpen}
            >
              <span className="sort-filter-lead-icon" aria-hidden="true">
                <svg width="14" height="14" viewBox="0 0 16 16" fill="none" xmlns="http://www.w3.org/2000/svg">
                  <path d="M2.5 4H13.5M4.5 8H11.5M6.5 12H9.5" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
                </svg>
              </span>
              <span className="sort-filter-text">{currentSortLabel}</span>
              <span className="sort-filter-arrow" aria-hidden="true">
                <svg width="10" height="10" viewBox="0 0 10 10" fill="none" xmlns="http://www.w3.org/2000/svg">
                  <path d="M2 3.5L5 6.5L8 3.5" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
                </svg>
              </span>
            </button>

            {sortMenuOpen && (
              <div className="sort-filter-menu" role="menu">
                {sortOptions.map((opt) => {
                  const isSelected = sortBy === opt.key
                  return (
                    <button
                      key={opt.key}
                      type="button"
                      role="menuitem"
                      className={`sort-filter-menu-item ${isSelected ? 'selected' : ''}`}
                      onClick={() => {
                        setSortBy(opt.key)
                        setSortMenuOpen(false)
                      }}
                    >
                      <span>{opt.label}</span>
                      {isSelected && (
                        <span className="sort-filter-check" aria-hidden="true">
                          <svg width="12" height="12" viewBox="0 0 12 12" fill="none" xmlns="http://www.w3.org/2000/svg">
                            <path d="M2.5 6.5L4.5 8.5L9.5 3.5" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
                          </svg>
                        </span>
                      )}
                    </button>
                  )
                })}
              </div>
            )}
          </div>

          {/* 新建按钮 */}
          <Button 
            type="primary" 
            className="create-novel-btn-modern"
            icon={<PlusOutlined />} 
            onClick={() => navigate('/novels/new')}
          >
            构思新书
          </Button>
        </div>
      </div>

      {/* 小说列表 */}
      {loading || isFirstLoad ? (
        <div className="novels-grid-modern">
          {[1, 2, 3, 4, 5, 6, 7, 8].map((i) => (
            <div key={i} className="novel-card-modern" style={{ pointerEvents: 'none', border: '1px solid #f1f5f9', boxShadow: 'none' }}>
              <div className="card-cover-area" style={{ background: '#f8fafc' }}>
                 {/* 骨架屏占位 */}
              </div>
              <div className="card-content">
                <div style={{ height: 24, background: '#f1f5f9', marginBottom: 12, borderRadius: 6, width: '70%' }}></div>
                <div style={{ height: 16, background: '#f1f5f9', marginBottom: 8, borderRadius: 4 }}></div>
                <div style={{ height: 16, background: '#f1f5f9', width: '60%', borderRadius: 4 }}></div>
                <div style={{ marginTop: 'auto', paddingTop: 12, borderTop: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between' }}>
                   <div style={{ width: 60, height: 16, background: '#f1f5f9', borderRadius: 4 }}></div>
                   <div style={{ width: 40, height: 16, background: '#f1f5f9', borderRadius: 4 }}></div>
                </div>
              </div>
            </div>
          ))}
        </div>
      ) : filteredAndSortedNovels.length > 0 ? (
        <div className="novels-grid-modern">
          {filteredAndSortedNovels.map(novel => (
            <div
              key={novel.id}
              className="novel-card-modern"
              onClick={(e) => {
                e.preventDefault()
                handleStartWriting(novel)
              }}
            >
              <div className="novel-card-inner">
                <div className="novel-visual">
                  {(() => {
                    const status = getNovelStatus(novel)
                    return <span className={`novel-status ${status.className}`}>{status.label}</span>
                  })()}
                  <div className="card-menu-wrap" onClick={(event) => event.stopPropagation()}>
                    <button
                      type="button"
                      className="card-menu"
                      aria-label="更多操作"
                      onClick={() => setOpenCardMenuId(openCardMenuId === novel.id ? null : novel.id)}
                    >
                      <EllipsisOutlined />
                    </button>
                    {openCardMenuId === novel.id && (
                      <div className="card-menu-popover">
                        <button type="button" onClick={() => {
                          navigate(`/cover-generator?novelId=${novel.id}`)
                          setOpenCardMenuId(null)
                        }}><PictureOutlined />AI生成封面</button>
                        <button type="button" onClick={() => {
                          setEditingNovel(novel)
                          editForm.setFieldsValue({ title: novel.title, description: novel.description })
                          setEditModalVisible(true)
                          setOpenCardMenuId(null)
                        }}><EditOutlined />编辑信息</button>
                        <button type="button" onClick={() => {
                          handleViewGraph(novel.id, novel.title)
                          setOpenCardMenuId(null)
                        }}><BookOutlined />叙事账本</button>
                        <button type="button" className="danger" onClick={() => {
                          handleDeleteNovel(novel.id, novel.title)
                          setOpenCardMenuId(null)
                        }}><DeleteOutlined />删除小说</button>
                      </div>
                    )}
                  </div>
                  <div className="book-object" aria-hidden="true">
                    <div className="book-pages" />
                    <div
                      className="book-cover"
                      style={
                        novel.coverImageUrl || (novel as any).coverImageURL
                          ? {
                              backgroundImage: `url(${novel.coverImageUrl || (novel as any).coverImageURL})`,
                              backgroundSize: 'cover',
                              backgroundPosition: 'center',
                            }
                          : undefined
                      }
                    >
                      {!(novel.coverImageUrl || (novel as any).coverImageURL) && (
                        <>
                          <div className="cover-mark">
                            <span className="cover-kicker">NovelCraft</span>
                            <span className="cover-symbol"><EditOutlined /></span>
                          </div>
                          <div className="cover-lines" />
                        </>
                      )}
                    </div>
                  </div>
                  <div className="book-shadow" />
                </div>

                <div className="novel-info">
                  <h3 className="novel-title">{novel.title}</h3>
                  <p className="novel-description">{novel.description || '暂无简介，点击编辑添加...'}</p>
                  <div className="novel-footer">
                    <div className="novel-meta">
                      <span className="meta-item"><FileTextOutlined />{formatWordCount(novel.wordCount)}</span>
                      <span className="meta-item"><ClockCircleOutlined />{new Date(novel.updatedAt || novel.createdAt).toLocaleDateString()}</span>
                    </div>
                    <span className="continue-writing"><ArrowRightOutlined /></span>
                  </div>
                </div>
              </div>
            </div>
          ))}
        </div>
      ) : (
        // 空状态
        searchQuery ? (
          <div style={{ textAlign: 'center', padding: '60px 0', color: '#94a3b8' }}>
            <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="未找到相关小说" />
          </div>
        ) : (
          <div style={{ textAlign: 'center', padding: '80px 0' }}>
            <Empty
              image="https://gw.alipayobjects.com/zos/antfincdn/ZHrcdLPrvN/empty.svg"
              imageStyle={{ height: 100 }}
              description={
                <div style={{ color: '#64748b' }}>
                  <p style={{ fontSize: 16, fontWeight: 500, marginBottom: 8 }}>还没有开始创作</p>
                  <p>创建一个新的小说，开始你的故事之旅</p>
                </div>
              }
            >
              <Button type="primary" onClick={() => navigate('/novels/new')}>立即创建</Button>
            </Empty>
          </div>
        )
      )}

      {/* 加载更多 */}
      {filteredAndSortedNovels.length > 0 && (
        <div style={{ textAlign: 'center', marginTop: 40, marginBottom: 20 }}>
           {isLoadingMore ? <Spin /> : hasMore && (
             <span style={{ color: '#cbd5e1', fontSize: 12 }}>滚动加载更多</span>
           )}
        </div>
      )}

      {/* 编辑小说元数据弹窗 */}
      <Modal
        title={
          <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
            <FileTextOutlined style={{ color: '#3b82f6', fontSize: '18px' }} />
            <span style={{ fontWeight: 600 }}>编辑小说信息</span>
          </div>
        }
        open={editModalVisible}
        onCancel={() => { setEditModalVisible(false); setEditingNovel(null); editForm.resetFields() }}
        onOk={async () => {
          try {
            const values = await editForm.validateFields()
            if (!editingNovel) return
            await dispatch(updateNovel({ id: editingNovel.id, data: { title: values.title, description: values.description } })).unwrap()
            message.success('保存成功')
            setEditModalVisible(false)
            setEditingNovel(null)
            editForm.resetFields()
          } catch (err: any) {
            if (err && err.message) message.error(err.message)
          }
        }}
        okText="保存修改"
        cancelText="取消"
        okButtonProps={{ 
          style: { 
            background: 'linear-gradient(135deg, #3b82f6 0%, #2563eb 100%)',
            border: 'none',
            borderRadius: '8px',
            fontWeight: 600,
            height: '40px',
            paddingLeft: '24px',
            paddingRight: '24px'
          } 
        }}
        cancelButtonProps={{
          style: {
            borderRadius: '8px',
            height: '40px'
          }
        }}
        width={520}
      >
        <Form form={editForm} layout="vertical" style={{ marginTop: '24px' }}>
          <Form.Item 
            name="title" 
            label="小说名称"
            rules={[{ required: true, message: '请输入小说名称' }]}
          >
            <Input 
              maxLength={80} 
              placeholder="请输入小说名称" 
              style={{ borderRadius: '8px', height: '40px' }}
              showCount
            />
          </Form.Item>
          <Form.Item 
            name="description" 
            label="小说简介"
          >
            <Input.TextArea 
              rows={4} 
              maxLength={1000} 
              placeholder="请输入小说简介..." 
              showCount
              style={{ borderRadius: '8px', resize: 'none' }}
            />
          </Form.Item>
        </Form>
      </Modal>
      
      {/* 图谱数据弹窗 */}
      <GraphDataModal
        visible={graphModalVisible}
        novelId={selectedNovelForGraph?.id || null}
        novelTitle={selectedNovelForGraph?.title || ''}
        onClose={() => {
          setGraphModalVisible(false)
          setSelectedNovelForGraph(null)
        }}
      />
    </div>
  )
}

export default NovelListPage
