import React, { useEffect, useState, useRef, useMemo } from 'react'
import {
  Button,
  Input,
  Select,
  Tooltip,
  message,
  Modal,
  Drawer,
  Spin,
  Tag,
  Empty,
} from 'antd'
import {
  PictureOutlined,
  ThunderboltFilled,
  DownloadOutlined,
  EyeOutlined,
  CheckOutlined,
  HistoryOutlined,
  BookOutlined,
  LoadingOutlined,
  SearchOutlined,
  CloseOutlined,
  SwapOutlined,
  RightOutlined,
  ClockCircleOutlined,
  FileTextOutlined,
} from '@ant-design/icons'
import { useSearchParams } from 'react-router-dom'
import {
  coverGeneratorService,
  type AIImageModelInfo,
  type CoverHistoryRecord,
} from '@/services/coverGeneratorService'
import { novelService } from '@/services/novelService'
import { creditService, type UserCreditInfo } from '@/services/creditService'
import './CoverGeneratorPage.css'

const { TextArea } = Input

const ASPECT_RATIOS = [
  { key: '3:4', label: '3:4 标准小说封面', size: '768x1024' },
  { key: '9:16', label: '9:16 短剧竖屏', size: '720x1280' },
  { key: '1:1', label: '1:1 方形大图', size: '1024x1024' },
  { key: '16:9', label: '16:9 横版插图', size: '1280x720' },
]

const CoverGeneratorPage: React.FC = () => {
  const [searchParams] = useSearchParams()

  // Data State
  const [models, setModels] = useState<AIImageModelInfo[]>([])
  const [userNovels, setUserNovels] = useState<any[]>([])
  const [creditInfo, setCreditInfo] = useState<UserCreditInfo | null>(null)

  // Form State
  const [selectedNovelId, setSelectedNovelId] = useState<number | null>(null)
  const [novelTitle, setNovelTitle] = useState('')
  const [authorName, setAuthorName] = useState(() => {
    try {
      const u = JSON.parse(localStorage.getItem('user') || '{}')
      return u.nickname || u.username || ''
    } catch {
      return ''
    }
  })
  const [novelDescription, setNovelDescription] = useState('')
  const [selectedModelId, setSelectedModelId] = useState('')
  const [aspectRatio, setAspectRatio] = useState('3:4')
  const [batchCount, setBatchCount] = useState(1)

  // Import Novel Modal State
  const [importModalOpen, setImportModalOpen] = useState(false)
  const [novelSearchQuery, setNovelSearchQuery] = useState('')
  const [novelFilterStatus, setNovelFilterStatus] = useState<'all' | 'ONGOING' | 'COMPLETED'>('all')

  // Generation & Result State
  const [generating, setGenerating] = useState(false)
  const [generatedImages, setGeneratedImages] = useState<string[]>([])
  const [generatedPrompt, setGeneratedPrompt] = useState('')
  const [generatedPrompts, setGeneratedPrompts] = useState<string[]>([])
  const [activePreviewIndex, setActivePreviewIndex] = useState(0)
  const [generationTime, setGenerationTime] = useState(0)

  // Lightbox & Apply Modal
  const [lightboxOpen, setLightboxOpen] = useState(false)
  const [lightboxImg, setLightboxImg] = useState('')
  const [promptModalOpen, setPromptModalOpen] = useState(false)
  const [applyModalOpen, setApplyModalOpen] = useState(false)
  const [selectedNovelToApply, setSelectedNovelToApply] = useState<number | null>(null)
  const [applying, setApplying] = useState(false)

  // History Drawer
  const [historyDrawerOpen, setHistoryDrawerOpen] = useState(false)
  const [historyList, setHistoryList] = useState<CoverHistoryRecord[]>([])
  const [historyLoading, setHistoryLoading] = useState(false)

  const timerRef = useRef<NodeJS.Timeout | null>(null)

  useEffect(() => {
    loadModels()
    loadUserNovels()
    loadCreditInfo()
  }, [])

  // Check URL query param for novelId
  useEffect(() => {
    const novelIdParam = searchParams.get('novelId')
    if (novelIdParam && userNovels.length > 0) {
      const nid = Number(novelIdParam)
      const found = userNovels.find((n) => n.id === nid)
      if (found) {
        handleApplyNovelData(found)
      }
    }
  }, [searchParams, userNovels])

  const loadModels = async () => {
    try {
      const list = await coverGeneratorService.getAvailableModels()
      setModels(list)
      if (list.length > 0) {
        const def = list.find((m) => m.isDefault) || list[0]
        setSelectedModelId(def.modelId)
      }
    } catch (e: any) {
      message.error(e?.message || '加载图片模型列表失败')
    }
  }

  const loadUserNovels = async () => {
    try {
      setUserNovels(await novelService.getNovels(0, 100))
    } catch (e) {
      console.error('加载小说列表失败', e)
    }
  }

  const loadCreditInfo = async () => {
    try {
      const info = await creditService.getBalance()
      setCreditInfo(info)
    } catch (e) {
      console.error('加载余额失败', e)
    }
  }

  const loadHistory = async () => {
    setHistoryLoading(true)
    try {
      const res = await coverGeneratorService.getHistory(1, 30)
      setHistoryList(res.records || [])
    } catch (e) {
      message.error('加载历史记录失败')
    } finally {
      setHistoryLoading(false)
    }
  }

  const handleApplyNovelData = (novel: any) => {
    setSelectedNovelId(novel.id)
    setNovelTitle(novel.title || '')
    if (novel.author) {
      setAuthorName(novel.author)
    } else if (novel.penName) {
      setAuthorName(novel.penName)
    }
    if (novel.description) {
      setNovelDescription(novel.description)
    }
    setImportModalOpen(false)
    message.success(`已导入小说《${novel.title}》的信息`)
  }

  const handleClearSelectedNovel = () => {
    setSelectedNovelId(null)
  }

  // Filtered novels for import modal
  const filteredNovels = useMemo(() => {
    let list = [...userNovels]
    if (novelFilterStatus !== 'all') {
      list = list.filter((n) => n.status === novelFilterStatus)
    }
    if (novelSearchQuery.trim()) {
      const q = novelSearchQuery.trim().toLowerCase()
      list = list.filter(
        (n) =>
          n.title?.toLowerCase().includes(q) ||
          n.genre?.toLowerCase().includes(q) ||
          n.description?.toLowerCase().includes(q)
      )
    }
    return list
  }, [userNovels, novelSearchQuery, novelFilterStatus])

  const selectedNovelObj = userNovels.find((n) => n.id === selectedNovelId)

  // Calculate current cost
  const currentModel = models.find((m) => m.modelId === selectedModelId) || models[0]
  const costPerImage = currentModel?.costCredits || 3000
  const totalCost = costPerImage * batchCount
  const availableBalance = (creditInfo?.availableBalance || 0) + (creditInfo?.dailyFreeBalance || 0)
  const isBalanceEnough = availableBalance >= totalCost

  const handleGenerate = async () => {
    if (!novelTitle.trim() && !novelDescription.trim()) {
      message.warning('请输入小说名称或封面画面描述')
      return
    }

    if (!isBalanceEnough) {
      message.error(`字数点余额不足，本次需要消耗 ${totalCost.toLocaleString()} 点，当前可用余额 ${availableBalance.toLocaleString()} 点`)
      return
    }

    setGenerating(true)
    setGeneratedPrompt('')
    setGeneratedPrompts([])
    setGenerationTime(0)
    timerRef.current = setInterval(() => {
      setGenerationTime((t) => t + 1)
    }, 1000)

    try {
      const res = await coverGeneratorService.generateCover({
        novelId: selectedNovelId || undefined,
        novelTitle: novelTitle.trim(),
        authorName: authorName.trim() || undefined,
        novelDescription: novelDescription.trim(),
        modelId: selectedModelId,
        aspectRatio,
        count: batchCount,
      })

      if (res.imageUrls && res.imageUrls.length > 0) {
        setGeneratedImages(res.imageUrls)
        setGeneratedPrompt(res.enhancedPrompt || res.prompt || '')
        setGeneratedPrompts(res.prompts || (res.enhancedPrompt ? res.enhancedPrompt.split('\n\n') : []))
        setActivePreviewIndex(0)
        message.success(`成功生成 ${res.imageUrls.length} 张精美封面！已消耗 ${res.costCredits.toLocaleString()} 字数点`)
        loadCreditInfo()
      } else {
        throw new Error('未获取到生成的图片')
      }
    } catch (e: any) {
      message.error(e?.message || '封面生成失败，请重试')
    } finally {
      if (timerRef.current) {
        clearInterval(timerRef.current)
      }
      setGenerating(false)
    }
  }

  const handleDownloadImage = (url: string, index: number) => {
    const link = document.createElement('a')
    link.href = url
    link.download = `${novelTitle || 'novel-cover'}_${index + 1}.png`
    link.target = '_blank'
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    message.success('已触发图片下载')
  }

  const handleApplyCover = async (novelId: number, imageUrl: string) => {
    setApplying(true)
    try {
      await coverGeneratorService.applyCoverToNovel(novelId, imageUrl)
      message.success('已成功将此封面应用到小说！')
      setApplyModalOpen(false)
      loadUserNovels()
    } catch (e: any) {
      message.error(e?.message || '应用封面失败')
    } finally {
      setApplying(false)
    }
  }

  const currentActiveImage = generatedImages[activePreviewIndex] || ''

  return (
    <div className="cover-generator-page">
      {/* 主工作台双栏布局 */}
      <div className="cover-workbench-grid">
        {/* 左侧：参数与创作面板 */}
        <div className="control-panel-card">
          {/* 顶部工具条：标题与历史记录入口 */}
          <div className="panel-header-bar">
            <div className="panel-header-title">
              <PictureOutlined className="panel-header-icon" />
              <span>封面生成配置</span>
            </div>
            <Button
              className="panel-history-btn"
              icon={<HistoryOutlined />}
              onClick={() => {
                setHistoryDrawerOpen(true)
                loadHistory()
              }}
            >
              生成历史
            </Button>
          </div>

          {/* 从已有小说快速导入 */}
          <div className="form-section">
            <div className="section-label">
              <span>从已有小说快速导入</span>
              <span className="section-optional">选填</span>
            </div>

            {selectedNovelObj ? (
              <div className="selected-novel-card">
                <div className="selected-novel-info">
                  <div className="selected-novel-icon-wrap">
                    <BookOutlined className="selected-book-icon" />
                  </div>
                  <div className="selected-novel-texts">
                    <span className="selected-novel-title">《{selectedNovelObj.title}》</span>
                    <span className="selected-novel-meta">
                      {selectedNovelObj.genre || '小说'} · {selectedNovelObj.wordCount ? `${Math.round(selectedNovelObj.wordCount / 1000)}k字` : '未统计'}
                    </span>
                  </div>
                </div>
                <div className="selected-novel-actions">
                  <Button
                    type="text"
                    size="small"
                    icon={<SwapOutlined />}
                    onClick={() => setImportModalOpen(true)}
                    className="action-change-btn"
                  >
                    更换
                  </Button>
                  <Button
                    type="text"
                    size="small"
                    danger
                    icon={<CloseOutlined />}
                    onClick={handleClearSelectedNovel}
                    className="action-remove-btn"
                  />
                </div>
              </div>
            ) : (
              <div
                className="novel-import-trigger"
                onClick={() => setImportModalOpen(true)}
              >
                <div className="import-trigger-left">
                  <div className="import-icon-wrap">
                    <BookOutlined className="import-trigger-icon" />
                  </div>
                  <div className="import-trigger-text">
                    <span className="trigger-main">点击选择已有小说快速导入</span>
                    <span className="trigger-sub">自动填入书名与简介，支持搜索与最近作品</span>
                  </div>
                </div>
                <RightOutlined className="import-trigger-arrow" />
              </div>
            )}
          </div>

          {/* 小说名称 与 作者名称 */}
          <div className="form-section title-author-row-grid">
            <div>
              <div className="section-label">
                <span>小说书名 <span className="req-star">*</span></span>
                <span className="char-count">{novelTitle.length}/30</span>
              </div>
              <Input
                placeholder="输入小说书名，例如：《诡秘之主》"
                value={novelTitle}
                onChange={(e) => setNovelTitle(e.target.value)}
                maxLength={30}
                allowClear
                className="exquisite-input title-input"
              />
            </div>

            <div>
              <div className="section-label">
                <span>作者署名</span>
                <span className="section-optional">选填</span>
              </div>
              <Input
                placeholder="作者笔名，例如：爱潜水的乌贼"
                value={authorName}
                onChange={(e) => setAuthorName(e.target.value)}
                maxLength={20}
                allowClear
                className="exquisite-input author-input"
              />
            </div>
          </div>

          {/* 画面描述 / 构思 */}
          <div className="form-section">
            <div className="section-label">
              <span>封面画面描述 / 构思细节</span>
              <span className="section-optional">自然语言描述</span>
            </div>
            <TextArea
              placeholder="自然语言描述你期望的画面构想（例如：白发少年手持长剑伫立于冰雪山巅，背后浮现万丈光芒与浩瀚星空，唯美史诗感，8k画质...）"
              value={novelDescription}
              onChange={(e) => setNovelDescription(e.target.value)}
              rows={5}
              maxLength={800}
              showCount
              className="exquisite-textarea"
            />
          </div>

          {/* 模型与尺寸双列配置 */}
          <div className="form-section params-row-grid">
            <div>
              <div className="section-label">
                <span>生成模型</span>
              </div>
              <Select
                value={selectedModelId}
                onChange={setSelectedModelId}
                optionLabelProp="label"
                popupClassName="exquisite-model-popup"
                className="exquisite-select"
              >
                {models.map((m) => (
                  <Select.Option key={m.modelId} value={m.modelId} label={m.displayName}>
                    <div className="model-dropdown-card">
                      <div className="model-dropdown-row">
                        <div className="model-dropdown-name-wrap">
                          <span className="model-dropdown-name">{m.displayName}</span>
                          {m.isDefault && <span className="model-recommend-badge">推荐</span>}
                        </div>
                        <span className="model-dropdown-cost">{m.costCredits?.toLocaleString() || 0} 点/张</span>
                      </div>
                      {m.description && (
                        <div className="model-dropdown-desc">{m.description}</div>
                      )}
                    </div>
                  </Select.Option>
                ))}
              </Select>
            </div>

            <div>
              <div className="section-label">
                <span>画面比例 / 尺寸</span>
              </div>
              <Select
                value={aspectRatio}
                onChange={setAspectRatio}
                popupClassName="exquisite-dropdown-popup"
                className="exquisite-select"
                options={ASPECT_RATIOS.map((r) => ({
                  value: r.key,
                  label: `${r.label} (${r.size})`,
                }))}
              />
            </div>
          </div>

          {/* 批量生成张数 */}
          <div className="form-section">
            <div className="section-label">
              <span>批量生成数量</span>
              <span className="batch-hint">一次生成多张以供挑选最佳效果</span>
            </div>
            <div className="batch-segmented-grid">
              {[1, 2, 3, 4].map((num) => (
                <button
                  type="button"
                  key={num}
                  className={`batch-seg-btn ${batchCount === num ? 'active' : ''}`}
                  onClick={() => setBatchCount(num)}
                >
                  <span className="count-num">{num}</span>
                  <span className="count-text">张</span>
                </button>
              ))}
            </div>
          </div>

          {/* 计费汇总与生成按钮 */}
          <div className="generation-action-area">
            <div className="cost-summary-bar">
              <div className="cost-details">
                <span className="cost-formula">
                  {costPerImage.toLocaleString()} 点 × {batchCount} 张 =
                </span>
                <span className="cost-total">{totalCost.toLocaleString()} 字数点</span>
              </div>
              <div className="balance-status">
                {isBalanceEnough ? (
                  <span className="status-ok">余额可用 ({availableBalance.toLocaleString()})</span>
                ) : (
                  <span className="status-low">余额不足 ({availableBalance.toLocaleString()})</span>
                )}
              </div>
            </div>

            <Button
              type="primary"
              className="generate-trigger-btn"
              icon={generating ? <LoadingOutlined /> : <ThunderboltFilled />}
              loading={generating}
              onClick={handleGenerate}
            >
              {generating ? `正在绘制封面中 (${generationTime}s)...` : '一键生成小说封面'}
            </Button>
          </div>
        </div>

        {/* 右侧：3D 书模预览与批量画廊 */}
        <div className="preview-panel-card">
          {generating ? (
            <div className="generating-loading-state">
              <div className="magic-orb-animation">
                <div className="magic-orb-pulse" />
                <PictureOutlined className="magic-orb-icon" />
              </div>
              <h3 className="loading-title">AI 正在为《{novelTitle || '小说'}》绘制封面...</h3>
              <p className="loading-subtitle">
                已耗时 {generationTime} 秒 | 正在使用【{currentModel?.displayName || 'AI模型'}】高精渲染
              </p>
              <div className="loading-tips">
                <span>💡 正在通过标准图像模型接口精细渲染画面，请稍候片刻</span>
              </div>
            </div>
          ) : generatedImages.length > 0 ? (
            <div className="results-container">
              {/* 封面图片展示区：直接展示图片，不套任何文字和额外修饰 */}
              <div className="mockup-display-area">
                <div className="mockup-book-wrapper">
                  <div className={`cover-image-container ratio-${aspectRatio.replace(':', '-')}`}>
                    <img
                      src={currentActiveImage}
                      alt={novelTitle || '封面'}
                      className="cover-direct-image"
                    />
                  </div>
                </div>

                <div className="mockup-quick-toolbar">
                  <Button
                    type="primary"
                    icon={<BookOutlined />}
                    className="toolbar-apply-btn"
                    onClick={() => {
                      setSelectedNovelToApply(selectedNovelId || (userNovels[0]?.id || null))
                      setApplyModalOpen(true)
                    }}
                  >
                    应用为此小说封面
                  </Button>
                  <Button
                    icon={<DownloadOutlined />}
                    onClick={() => handleDownloadImage(currentActiveImage, activePreviewIndex)}
                  >
                    下载高清原图
                  </Button>
                  <Button
                    icon={<EyeOutlined />}
                    onClick={() => {
                      setLightboxImg(currentActiveImage)
                      setLightboxOpen(true)
                    }}
                  >
                    全屏查看
                  </Button>
                  <Button
                    icon={<FileTextOutlined />}
                    onClick={() => setPromptModalOpen(true)}
                  >
                    查看生成提示词
                  </Button>
                </div>
              </div>

              {/* 批量多张封面画廊列表 */}
              <div className="batch-gallery-section">
                <div className="gallery-header">
                  <span className="gallery-title">本次生成结果 ({generatedImages.length}张)</span>
                  <span className="gallery-hint">点击卡片切换预览图片</span>
                </div>
                <div className="gallery-grid">
                  {generatedImages.map((imgUrl, idx) => (
                    <div
                      key={idx}
                      className={`gallery-card-item ${activePreviewIndex === idx ? 'selected' : ''}`}
                      onClick={() => setActivePreviewIndex(idx)}
                    >
                      <img src={imgUrl} alt={`Cover ${idx + 1}`} className="gallery-card-img" />
                      <div className="gallery-card-actions">
                        <Tooltip title="设为当前预览">
                          <button
                            type="button"
                            className="card-act-btn select-btn"
                            onClick={(e) => {
                              e.stopPropagation()
                              setActivePreviewIndex(idx)
                            }}
                          >
                            <CheckOutlined />
                          </button>
                        </Tooltip>
                        <Tooltip title="下载">
                          <button
                            type="button"
                            className="card-act-btn"
                            onClick={(e) => {
                              e.stopPropagation()
                              handleDownloadImage(imgUrl, idx)
                            }}
                          >
                            <DownloadOutlined />
                          </button>
                        </Tooltip>
                        <Tooltip title="放大预览">
                          <button
                            type="button"
                            className="card-act-btn"
                            onClick={(e) => {
                              e.stopPropagation()
                              setLightboxImg(imgUrl)
                              setLightboxOpen(true)
                            }}
                          >
                            <EyeOutlined />
                          </button>
                        </Tooltip>
                      </div>
                      <div className="gallery-card-badge">方案 {idx + 1}</div>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          ) : (
            /* 初始空状态引导 */
            <div className="empty-workbench-placeholder">
              <div className={`cover-placeholder-card ratio-${aspectRatio.replace(':', '-')}`}>
                <div className="placeholder-content">
                  <div className="placeholder-icon-wrap">
                    <PictureOutlined />
                  </div>
                  <div className="placeholder-title-group">
                    <div className="placeholder-title">
                      {novelTitle.trim() ? `《${novelTitle.trim()}》` : '封面生成预览'}
                    </div>
                    <div className="placeholder-desc">
                      在左侧配置参数并点击一键生成，生成的封面图片将直接在此展示
                    </div>
                  </div>
                </div>
              </div>
            </div>
          )}
        </div>
      </div>

      {/* 从已有小说快速导入 Modal */}
      <Modal
        title={
          <div className="import-modal-title">
            <BookOutlined className="import-modal-icon" />
            <span>从已有小说快速导入</span>
            <span className="import-modal-count">({filteredNovels.length} 部作品)</span>
          </div>
        }
        open={importModalOpen}
        onCancel={() => setImportModalOpen(false)}
        footer={null}
        width={780}
        centered
        className="novel-import-modal"
      >
        <div className="novel-import-modal-content">
          {/* 搜索栏与状态过滤 */}
          <div className="novel-import-search-bar">
            <Input
              prefix={<SearchOutlined style={{ color: '#94a3b8' }} />}
              placeholder="搜索小说书名、题材分类或简介关键词..."
              value={novelSearchQuery}
              onChange={(e) => setNovelSearchQuery(e.target.value)}
              allowClear
              className="novel-search-input"
            />

            <div className="novel-status-filter-pills">
              {[
                { key: 'all', label: '全部作品' },
                { key: 'ONGOING', label: '连载中' },
                { key: 'COMPLETED', label: '已完结' },
              ].map((tab) => (
                <button
                  type="button"
                  key={tab.key}
                  className={`status-pill ${novelFilterStatus === tab.key ? 'active' : ''}`}
                  onClick={() => setNovelFilterStatus(tab.key as any)}
                >
                  {tab.label}
                </button>
              ))}
            </div>
          </div>

          {/* 小说卡片网格列表 */}
          <div className="novel-cards-scroll-grid">
            {filteredNovels.length === 0 ? (
              <Empty
                image={Empty.PRESENTED_IMAGE_SIMPLE}
                description={novelSearchQuery ? '没有找到符合条件的小说' : '您还没有创建小说作品'}
              />
            ) : (
              filteredNovels.map((novel) => {
                const isCurrent = novel.id === selectedNovelId
                const coverImg = novel.coverImageUrl || novel.coverImageURL
                return (
                  <div
                    key={novel.id}
                    className={`import-novel-card ${isCurrent ? 'selected' : ''}`}
                    onClick={() => handleApplyNovelData(novel)}
                  >
                    <div className="novel-card-cover-box">
                      {coverImg ? (
                        <img src={coverImg} alt="cover" className="novel-card-cover-img" />
                      ) : (
                        <div className="novel-card-cover-placeholder">
                          <BookOutlined />
                        </div>
                      )}
                    </div>

                    <div className="novel-card-main-info">
                      <div className="novel-card-header-row">
                        <span className="novel-card-title">《{novel.title}》</span>
                        {isCurrent && <Tag color="purple">当前选中</Tag>}
                      </div>

                      <div className="novel-card-tags-row">
                        {novel.genre && <span className="novel-genre-tag">{novel.genre}</span>}
                        <span className="novel-meta-tag">
                          <FileTextOutlined /> {novel.wordCount ? `${Math.round(novel.wordCount / 1000)}k字` : '0字'}
                        </span>
                        <span className="novel-meta-tag">
                          <ClockCircleOutlined /> {novel.updatedAt ? new Date(novel.updatedAt).toLocaleDateString() : ''}
                        </span>
                      </div>

                      <p className="novel-card-desc-snippet">
                        {novel.description || '暂无简介描述...'}
                      </p>
                    </div>

                    <div className="novel-card-select-btn">
                      <span>导入</span>
                      <RightOutlined />
                    </div>
                  </div>
                )
              })
            )}
          </div>
        </div>
      </Modal>

      {/* 生成提示词 Modal */}
      <Modal
        open={promptModalOpen}
        title={`第 ${activePreviewIndex + 1} 张封面提示词`}
        onCancel={() => setPromptModalOpen(false)}
        footer={null}
        width={720}
      >
        <Input.TextArea
          value={generatedPrompts[activePreviewIndex] || generatedPrompt || '暂无提示词'}
          readOnly
          rows={12}
          showCount
          maxLength={20000}
        />
      </Modal>

      {/* 图片放大 Modal */}
      <Modal
        open={lightboxOpen}
        footer={null}
        onCancel={() => setLightboxOpen(false)}
        width={820}
        centered
        className="cover-lightbox-modal"
      >
        <div style={{ textAlign: 'center', padding: '12px 0' }}>
          <img
            src={lightboxImg}
            alt="Cover Preview"
            style={{ maxWidth: '100%', maxHeight: '80vh', borderRadius: 14, boxShadow: '0 20px 50px rgba(0,0,0,0.35)' }}
          />
          <div style={{ marginTop: 20, display: 'flex', justifyContent: 'center', gap: 12 }}>
            <Button
              type="primary"
              icon={<DownloadOutlined />}
              onClick={() => handleDownloadImage(lightboxImg, 0)}
            >
              下载原图
            </Button>
            <Button
              icon={<BookOutlined />}
              onClick={() => {
                setLightboxOpen(false)
                setSelectedNovelToApply(selectedNovelId || (userNovels[0]?.id || null))
                setApplyModalOpen(true)
              }}
            >
              应用为小说封面
            </Button>
          </div>
        </div>
      </Modal>

      {/* 应用到小说 Modal */}
      <Modal
        title="应用为小说封面"
        open={applyModalOpen}
        onCancel={() => setApplyModalOpen(false)}
        onOk={() => {
          if (!selectedNovelToApply) {
            message.warning('请选择目标小说')
            return
          }
          handleApplyCover(selectedNovelToApply, currentActiveImage)
        }}
        confirmLoading={applying}
        okText="确认应用"
        cancelText="取消"
        className="apply-novel-modal"
      >
        <div style={{ padding: '12px 0' }}>
          <p style={{ color: '#64748b', marginBottom: 12, lineHeight: 1.6 }}>
            选择要绑定此封面图片的小说，设置后在小说列表与详情页中将立即生效：
          </p>
          <Select
            style={{ width: '100%' }}
            placeholder="请选择小说"
            value={selectedNovelToApply}
            onChange={setSelectedNovelToApply}
            popupClassName="exquisite-dropdown-popup"
            className="exquisite-select"
            options={userNovels.map((n) => ({
              value: n.id,
              label: `《${n.title}》 (${n.genre || '小说'})`,
            }))}
          />
        </div>
      </Modal>

      {/* 历史记录抽屉 */}
      <Drawer
        title="封面生成历史记录"
        open={historyDrawerOpen}
        onClose={() => setHistoryDrawerOpen(false)}
        width={480}
        className="cover-history-drawer"
      >
        {historyLoading ? (
          <div style={{ textAlign: 'center', padding: 40 }}>
            <Spin size="large" />
          </div>
        ) : historyList.length === 0 ? (
          <Empty description="暂无历史封面生成记录" />
        ) : (
          <div className="history-records-list">
            {historyList.map((rec) => {
              let urls: string[] = []
              try {
                urls = JSON.parse(rec.imageUrls)
              } catch {
                if (rec.imageUrls) urls = [rec.imageUrls]
              }
              return (
                <div key={rec.id} className="history-card">
                  <div className="history-card-header">
                    <span className="history-novel-title">《{rec.novelTitle || '未命名'}》</span>
                    <span className="history-date">{rec.createdAt ? new Date(rec.createdAt).toLocaleDateString() : ''}</span>
                  </div>
                  <div className="history-style-tag">
                    <Tag color="purple">{rec.aspectRatio || '3:4'}</Tag>
                    <span className="history-cost">消耗 {rec.costCredits?.toLocaleString() || 0} 点</span>
                  </div>
                  <div className="history-images-row">
                    {urls.map((u, i) => (
                      <div
                        key={i}
                        className="history-img-thumb"
                        onClick={() => {
                          setGeneratedImages(urls)
                          setGeneratedPrompt(rec.enhancedPrompt || rec.prompt || '')
                          setGeneratedPrompts(rec.enhancedPrompt ? rec.enhancedPrompt.split('\n\n') : [])
                          setActivePreviewIndex(i)
                          setNovelTitle(rec.novelTitle)
                          setHistoryDrawerOpen(false)
                          message.info(`已载入《${rec.novelTitle}》的历史封面`)
                        }}
                      >
                        <img src={u} alt="thumb" />
                      </div>
                    ))}
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </Drawer>
    </div>
  )
}

export default CoverGeneratorPage
