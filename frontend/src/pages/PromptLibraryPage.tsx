import React, { useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Button, Empty, Form, Input, Modal, Spin, Tooltip, message } from 'antd'
import {
  BranchesOutlined,
  CheckOutlined,
  CompassOutlined,
  CopyOutlined,
  DeleteOutlined,
  EditOutlined,
  EyeOutlined,
  FileTextOutlined,
  OrderedListOutlined,
  PlusOutlined,
  SafetyCertificateOutlined,
  SearchOutlined,
} from '@ant-design/icons'
import { ArrowRightIcon } from '@heroicons/react/24/outline'

/**
 * 个人提示词库定制图标：双层手稿提示卡 + 钢笔笔尖（无星星元素，自适应主题色）
 */
const PromptQuillCardIcon: React.FC<{ className?: string }> = ({ className }) => (
  <svg
    viewBox="0 0 24 24"
    fill="none"
    xmlns="http://www.w3.org/2000/svg"
    className={className}
    aria-hidden="true"
  >
    {/* 底层卡片偏移轮廓 */}
    <path
      d="M7.5 3.5H15.2C16.47 3.5 17.5 4.53 17.5 5.8V7.2"
      stroke="currentColor"
      strokeOpacity="0.48"
      strokeWidth="1.6"
      strokeLinecap="round"
    />
    {/* 主提示词手稿卡 */}
    <rect
      x="3.5"
      y="5.5"
      width="13.5"
      height="15"
      rx="2.6"
      fill="currentColor"
      fillOpacity="0.12"
      stroke="currentColor"
      strokeWidth="1.7"
    />
    {/* 提示词指令符号 >_ */}
    <path
      d="M6.8 10L8.55 11.45L6.8 12.9"
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
      strokeLinejoin="round"
    />
    <path
      d="M10.4 12.9H13.6"
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
    />
    {/* 稿纸文本行 */}
    <path
      d="M6.8 16.3H11.6"
      stroke="currentColor"
      strokeOpacity="0.65"
      strokeWidth="1.55"
      strokeLinecap="round"
    />
    {/* 右下角斜向钢笔笔尖 */}
    <path
      d="M14.2 20.1L15.15 15.15L19.85 10.65C20.38 10.14 21.22 10.16 21.73 10.69C22.24 11.22 22.22 12.06 21.69 12.57L17 17.05L14.2 20.1Z"
      fill="currentColor"
      fillOpacity="0.22"
      stroke="currentColor"
      strokeWidth="1.65"
      strokeLinejoin="round"
    />
  </svg>
)
import {
  createCustomPromptTemplate,
  deleteCustomPromptTemplate,
  getPromptTemplateDetail,
  getUserCustomTemplates,
  updateCustomPromptTemplate,
  type PromptTemplate,
} from '@/services/promptTemplateService'
import novelService, { type Novel } from '@/services/novelService'
import {
  readWritingStudioPreferences,
  writeWritingStudioPreferences,
} from '@/utils/writingStudioStorage'
import './PromptLibraryPage.css'

const { TextArea } = Input

interface PromptStageMeta {
  key: string
  label: string
  shortHint: string
  toneClass: string
  targetLabel: string
  placeholder: string
  targetWorkspace: 'volumes' | 'studio'
  icon: React.ReactNode
  applyHint: (templateName: string) => string
}

const PROMPT_STAGES: PromptStageMeta[] = [
  {
    key: 'outline',
    label: '全书大纲',
    shortHint: '主线架构与节奏',
    toneClass: 'tone-violet',
    targetLabel: '卷与大纲管理',
    placeholder: '例如：采用强冲突三幕式结构，开篇前两章确立核心矛盾与主角目标；感情线服务于主线推进，避免支线分散……',
    targetWorkspace: 'volumes',
    icon: <CompassOutlined />,
    applyHint: (name) => `进入作品「卷与大纲管理」，在全局大纲模板中选择「[个人] ${name}」。`,
  },
  {
    key: 'volume_split',
    label: '卷纲 / 蓝图',
    shortHint: '分卷推进与高潮',
    toneClass: 'tone-teal',
    targetLabel: '卷与大纲管理',
    placeholder: '例如：每一卷围绕一个独立核心危机展开，前半卷积蓄矛盾、中段反转破局、卷末打出大高潮并引出下一卷钩子……',
    targetWorkspace: 'volumes',
    icon: <BranchesOutlined />,
    applyHint: (name) => `进入作品「卷与大纲管理」，在「当前卷蓝图模板」中选择「[个人] ${name}」。`,
  },
  {
    key: 'chapter_outline',
    label: '章节细纲',
    shortHint: '单章剧情与冲突',
    toneClass: 'tone-amber',
    targetLabel: '大纲 / 写作台',
    placeholder: '例如：每章至少安排一次预期违背或信息反转，结尾停在动作或悬念决策上，避免平铺直叙的流水账……',
    targetWorkspace: 'volumes',
    icon: <OrderedListOutlined />,
    applyHint: (name) => `进入作品「卷与大纲管理」或写作台「生成章节细纲」，在提示词模板中选择「[个人] ${name}」。`,
  },
  {
    key: 'chapter',
    label: '正文文风',
    shortHint: '叙事质感与文笔',
    toneClass: 'tone-slate',
    targetLabel: '写作工作台',
    placeholder: '例如：冷峻克制的第三人称有限视角，多用动词与具体动作反馈，少形容词堆砌；对话讲究潜台词与交锋感……',
    targetWorkspace: 'studio',
    icon: <FileTextOutlined />,
    applyHint: () => '确认后将进入「写作工作台」并自动选中这篇正文文风。',
  },
  {
    key: 'review',
    label: 'AI 审稿',
    shortHint: '审校重点与标准',
    toneClass: 'tone-emerald',
    targetLabel: 'AI 审稿',
    placeholder: '例如：重点排查剧情因果漏洞、人物动机突兀与水字数段落；每条问题直接给出可落地的修改建议……',
    targetWorkspace: 'studio',
    icon: <SafetyCertificateOutlined />,
    applyHint: (name) => `进入「写作工作台」后打开右侧「AI 审稿」，在模板中选择「[个人] ${name}」。`,
  },
]

const STAGE_MAP: Record<string, PromptStageMeta> = Object.fromEntries(
  PROMPT_STAGES.map(stage => [stage.key, stage])
)

// 将历史遗留的 writing 分类统一归并到正文文风，保证筛选和展示一致。
const normalizeStageCategory = (rawCategory?: string): string => {
  const category = (rawCategory || '').trim()
  if (!category || category === 'writing') return 'chapter'
  return STAGE_MAP[category] ? category : 'chapter'
}

const getStageMeta = (rawCategory?: string): PromptStageMeta => {
  const normalized = normalizeStageCategory(rawCategory)
  return STAGE_MAP[normalized] || STAGE_MAP.chapter
}

const formatTemplateDate = (raw?: string): string => {
  if (!raw) return ''
  const parsed = new Date(raw)
  if (Number.isNaN(parsed.getTime())) return ''
  return parsed.toLocaleDateString('zh-CN')
}

const PromptLibraryPage: React.FC = () => {
  const navigate = useNavigate()
  const [form] = Form.useForm()

  const [loading, setLoading] = useState(true)
  const [templates, setTemplates] = useState<PromptTemplate[]>([])
  const [activeCategory, setActiveCategory] = useState<string>('all')
  const [searchKeyword, setSearchKeyword] = useState<string>('')

  const [editModalVisible, setEditModalVisible] = useState(false)
  const [editingTemplate, setEditingTemplate] = useState<PromptTemplate | null>(null)
  const [savingTemplate, setSavingTemplate] = useState(false)
  const [detailLoading, setDetailLoading] = useState(false)

  const [viewModalVisible, setViewModalVisible] = useState(false)
  const [viewingTemplate, setViewingTemplate] = useState<PromptTemplate | null>(null)
  const [viewLoading, setViewLoading] = useState(false)
  const [copiedInModal, setCopiedInModal] = useState(false)

  const [novelSelectVisible, setNovelSelectVisible] = useState(false)
  const [novels, setNovels] = useState<Novel[]>([])
  const [novelsLoading, setNovelsLoading] = useState(false)
  const [selectedNovelId, setSelectedNovelId] = useState<number | null>(null)
  const [applyingTemplate, setApplyingTemplate] = useState<PromptTemplate | null>(null)

  const watchedFormCategory = Form.useWatch('category', form)
  const activeStageMeta = getStageMeta(watchedFormCategory || 'chapter')

  const loadTemplates = async () => {
    setLoading(true)
    try {
      const list = await getUserCustomTemplates()
      setTemplates(Array.isArray(list) ? list : [])
    } catch (error) {
      console.error('加载个人提示词失败:', error)
      message.error('加载个人提示词失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    loadTemplates()
  }, [])

  const categoryCounts = useMemo(() => {
    const counts: Record<string, number> = { all: templates.length }
    for (const stage of PROMPT_STAGES) {
      counts[stage.key] = 0
    }
    for (const item of templates) {
      const key = normalizeStageCategory(item.category)
      counts[key] = (counts[key] || 0) + 1
    }
    return counts
  }, [templates])

  const librarySummary = useMemo(() => {
    const totalUsage = templates.reduce((sum, item) => sum + (item.usageCount || 0), 0)
    const coveredStages = PROMPT_STAGES.filter(stage => (categoryCounts[stage.key] || 0) > 0).length
    return { totalUsage, coveredStages }
  }, [categoryCounts, templates])

  const filteredTemplates = useMemo(() => {
    const keyword = searchKeyword.trim().toLowerCase()
    return templates.filter((item) => {
      const stageKey = normalizeStageCategory(item.category)
      if (activeCategory !== 'all' && stageKey !== activeCategory) {
        return false
      }
      if (!keyword) return true
      const stageLabel = getStageMeta(stageKey).label.toLowerCase()
      return (
        item.name?.toLowerCase().includes(keyword) ||
        item.description?.toLowerCase().includes(keyword) ||
        stageLabel.includes(keyword)
      )
    })
  }, [activeCategory, searchKeyword, templates])

  const openCreateModal = (presetCategory?: string) => {
    const initialCategory = presetCategory || (activeCategory !== 'all' ? activeCategory : 'chapter')
    setEditingTemplate(null)
    form.resetFields()
    form.setFieldsValue({
      category: initialCategory,
      name: '',
      description: '',
      content: '',
    })
    setEditModalVisible(true)
  }

  const openEditModal = async (template: PromptTemplate) => {
    setEditingTemplate(template)
    form.setFieldsValue({
      category: normalizeStageCategory(template.category),
      name: template.name,
      description: template.description || '',
      content: template.content || '',
    })
    setEditModalVisible(true)
    setDetailLoading(true)
    try {
      const detail = await getPromptTemplateDetail(template.id)
      setEditingTemplate(detail)
      form.setFieldsValue({
        category: normalizeStageCategory(detail.category),
        name: detail.name,
        description: detail.description || '',
        content: detail.content || '',
      })
    } catch (error) {
      console.error('加载提示词详情失败:', error)
      message.error('加载提示词正文失败')
    } finally {
      setDetailLoading(false)
    }
  }

  const openDuplicateModal = async (template: PromptTemplate) => {
    setEditingTemplate(null)
    form.resetFields()
    form.setFieldsValue({
      category: normalizeStageCategory(template.category),
      name: `${template.name}（副本）`,
      description: template.description || '',
      content: template.content || '',
    })
    setEditModalVisible(true)
    if (template.content) return
    setDetailLoading(true)
    try {
      const detail = await getPromptTemplateDetail(template.id)
      form.setFieldValue('content', detail.content || '')
    } catch (error) {
      console.error('复制提示词正文失败:', error)
      message.error('读取原提示词内容失败')
    } finally {
      setDetailLoading(false)
    }
  }

  const openViewModal = async (template: PromptTemplate) => {
    setCopiedInModal(false)
    setViewingTemplate(template)
    setViewModalVisible(true)
    setViewLoading(true)
    try {
      const detail = await getPromptTemplateDetail(template.id)
      setViewingTemplate(detail)
    } catch (error) {
      console.error('加载提示词详情失败:', error)
      message.error('加载提示词内容失败')
    } finally {
      setViewLoading(false)
    }
  }

  const handleSaveTemplate = async () => {
    try {
      const values = await form.validateFields()
      const payload = {
        name: values.name.trim(),
        category: normalizeStageCategory(values.category),
        description: (values.description || '').trim(),
        content: values.content,
      }
      setSavingTemplate(true)
      if (editingTemplate) {
        await updateCustomPromptTemplate(editingTemplate.id, payload)
        message.success('提示词已更新')
      } else {
        await createCustomPromptTemplate(payload)
        message.success('已添加到个人提示词库')
      }
      setEditModalVisible(false)
      await loadTemplates()
    } catch (error: any) {
      if (error?.errorFields) return
      console.error('保存提示词失败:', error)
      message.error(error?.response?.data?.message || error?.message || '保存失败')
    } finally {
      setSavingTemplate(false)
    }
  }

  const handleDeleteTemplate = (template: PromptTemplate) => {
    Modal.confirm({
      title: '确认删除这条提示词？',
      content: `删除后「${template.name}」将无法恢复，已运行过的历史记录不受影响。`,
      okText: '确认删除',
      okType: 'danger',
      cancelText: '取消',
      onOk: async () => {
        try {
          await deleteCustomPromptTemplate(template.id)
          message.success('删除成功')
          if (viewingTemplate?.id === template.id) {
            setViewModalVisible(false)
            setViewingTemplate(null)
          }
          await loadTemplates()
        } catch (error: any) {
          message.error(error?.response?.data?.message || '删除失败')
        }
      },
    })
  }

  const handleCopyText = async (text?: string) => {
    if (!text) return
    try {
      await navigator.clipboard.writeText(text)
      setCopiedInModal(true)
      window.setTimeout(() => setCopiedInModal(false), 1800)
      message.success('已复制提示词正文')
    } catch {
      message.error('复制失败，请手动选中复制')
    }
  }

  const openUseModal = async (template: PromptTemplate) => {
    setApplyingTemplate(template)
    setSelectedNovelId(null)
    setNovelSelectVisible(true)
    if (novels.length > 0) return
    setNovelsLoading(true)
    try {
      const list = await novelService.getNovels(0, 100)
      setNovels(Array.isArray(list) ? list : [])
    } catch (error) {
      console.error('加载作品列表失败:', error)
      message.error('加载作品列表失败')
    } finally {
      setNovelsLoading(false)
    }
  }

  const handleConfirmUseNovel = () => {
    if (!selectedNovelId || !applyingTemplate) {
      message.warning('请先选择一部作品')
      return
    }
    const stageKey = normalizeStageCategory(applyingTemplate.category)
    const stageMeta = getStageMeta(stageKey)
    setNovelSelectVisible(false)

    if (stageKey === 'chapter') {
      const currentPrefs = readWritingStudioPreferences(selectedNovelId)
      writeWritingStudioPreferences(selectedNovelId, {
        ...currentPrefs,
        writingStyleId: applyingTemplate.id,
      })
      navigate(`/novels/${selectedNovelId}/writing-studio?templateId=${applyingTemplate.id}`)
      return
    }

    if (stageMeta.targetWorkspace === 'volumes') {
      message.info(stageMeta.applyHint(applyingTemplate.name), 5)
      navigate(`/novels/${selectedNovelId}/volumes`)
      return
    }

    message.info(stageMeta.applyHint(applyingTemplate.name), 5)
    navigate(`/novels/${selectedNovelId}/writing-studio`)
  }

  return (
    <div className="prompt-library-page">
      <div className="prompt-library-container">
        <div className="prompt-workshop-header">
          <div className="prompt-header-top">
            <div className="prompt-header-left">
              <div className="prompt-title-row">
                <span className="prompt-title-icon-wrap">
                  <PromptQuillCardIcon className="prompt-title-svg" />
                </span>
                <h1 className="prompt-workshop-title">
                  <span>个人提示词库</span>
                  <span className="prompt-total-chip">{templates.length}</span>
                </h1>
              </div>
              <p className="prompt-subtitle">
                沉淀你的全书大纲、卷蓝图、细纲、正文文风与 AI 审稿指令，写作时随时选用。
                {templates.length > 0 && (
                  <span className="prompt-subtitle-stats">
                    <span>覆盖 {librarySummary.coveredStages}/{PROMPT_STAGES.length} 环节</span>
                    {librarySummary.totalUsage > 0 && (
                      <span>累计使用 {librarySummary.totalUsage} 次</span>
                    )}
                  </span>
                )}
              </p>
            </div>

            <Button
              type="primary"
              icon={<PlusOutlined />}
              className="prompt-create-btn"
              onClick={() => openCreateModal()}
            >
              新建提示词
            </Button>
          </div>

          <div className="prompt-filter-row">
            <div className="prompt-stage-pills" role="tablist" aria-label="提示词分类">
              <button
                type="button"
                className={`prompt-stage-pill ${activeCategory === 'all' ? 'active' : ''}`}
                onClick={() => setActiveCategory('all')}
              >
                <span>全部</span>
                <span className="prompt-pill-count">{categoryCounts.all || 0}</span>
              </button>
              {PROMPT_STAGES.map(stage => (
                <button
                  key={stage.key}
                  type="button"
                  className={`prompt-stage-pill ${stage.toneClass} ${activeCategory === stage.key ? 'active' : ''}`}
                  onClick={() => setActiveCategory(stage.key)}
                >
                  <span className={`prompt-pill-dot ${stage.toneClass}`} aria-hidden="true" />
                  <span>{stage.label}</span>
                  {(categoryCounts[stage.key] || 0) > 0 && (
                    <span className="prompt-pill-count">{categoryCounts[stage.key]}</span>
                  )}
                </button>
              ))}
            </div>

            <Input
              allowClear
              prefix={<SearchOutlined className="prompt-search-icon" />}
              placeholder="搜索名称、说明或环节..."
              value={searchKeyword}
              onChange={(e) => setSearchKeyword(e.target.value)}
              className="prompt-search-input"
            />
          </div>
        </div>

        {loading ? (
          <div className="prompt-loading-box">
            <Spin size="large" tip="正在加载个人提示词..." />
          </div>
        ) : filteredTemplates.length === 0 ? (
          <div className="prompt-empty-box">
            <div className="prompt-empty-visual">
              <PromptQuillCardIcon className="prompt-empty-svg" />
            </div>
            <h3>
              {templates.length === 0 ? '还没有保存个人提示词' : '没有找到匹配的提示词'}
            </h3>
            <p>
              {templates.length === 0
                ? '把顺手的大纲要求、文风偏好或审稿标准存下来，之后每本书都能直接套用。'
                : '可以切换上方的创作环节，或清空搜索条件再看看。'}
            </p>
            {templates.length === 0 && (
              <div className="prompt-empty-stage-picks">
                {PROMPT_STAGES.map(stage => (
                  <button
                    key={stage.key}
                    type="button"
                    className={`prompt-empty-stage-btn ${stage.toneClass}`}
                    onClick={() => openCreateModal(stage.key)}
                  >
                    {stage.icon}
                    <span>+ {stage.label}</span>
                  </button>
                ))}
              </div>
            )}
            <Button
              type="primary"
              icon={<PlusOutlined />}
              className="prompt-create-btn"
              onClick={() => openCreateModal()}
            >
              {activeCategory !== 'all'
                ? `新建「${getStageMeta(activeCategory).label}」提示词`
                : '新建第一条提示词'}
            </Button>
          </div>
        ) : (
          <div className="prompt-grid">
            {filteredTemplates.map(template => {
              const stageMeta = getStageMeta(template.category)
              const dateLabel = formatTemplateDate(template.updatedTime || template.createdTime)
              return (
                <article
                  key={template.id}
                  className={`prompt-card-note ${stageMeta.toneClass}`}
                  onClick={() => openViewModal(template)}
                >
                  <div className="prompt-note-top">
                    <div className="prompt-stage-group">
                      <span className={`prompt-stage-tag ${stageMeta.toneClass}`}>
                        <span className="prompt-stage-dot" aria-hidden="true" />
                        <span>{stageMeta.label}</span>
                      </span>
                      <span className="prompt-stage-hint">{stageMeta.targetLabel}</span>
                    </div>
                    <div
                      className="prompt-card-icon-actions"
                      onClick={(e) => e.stopPropagation()}
                    >
                      <Tooltip title="查看正文">
                        <Button
                          type="text"
                          size="small"
                          icon={<EyeOutlined />}
                          onClick={() => openViewModal(template)}
                        />
                      </Tooltip>
                      <Tooltip title="复制一份">
                        <Button
                          type="text"
                          size="small"
                          icon={<CopyOutlined />}
                          onClick={() => openDuplicateModal(template)}
                        />
                      </Tooltip>
                      <Tooltip title="删除">
                        <Button
                          type="text"
                          size="small"
                          danger
                          icon={<DeleteOutlined />}
                          onClick={() => handleDeleteTemplate(template)}
                        />
                      </Tooltip>
                    </div>
                  </div>

                  <div className="prompt-card-body">
                    <h3 className="prompt-card-title" title={template.name}>{template.name}</h3>
                    <p className={`prompt-card-description ${!template.description ? 'is-muted' : ''}`}>
                      {template.description || '暂未填写适用说明，点击卡片可预览或修改完整提示词正文。'}
                    </p>
                  </div>

                  <div className="prompt-card-footer" onClick={(e) => e.stopPropagation()}>
                    <span className="prompt-card-date">
                      <span>{dateLabel ? `${dateLabel} 更新` : '个人预设'}</span>
                      {template.usageCount > 0 && (
                        <span className="prompt-card-usage">· 已用 {template.usageCount} 次</span>
                      )}
                    </span>
                    <div className="prompt-card-actions">
                      <button
                        type="button"
                        className="prompt-link-btn"
                        onClick={() => openEditModal(template)}
                      >
                        编辑
                      </button>
                      <button
                        type="button"
                        className="prompt-link-btn primary"
                        onClick={() => openUseModal(template)}
                      >
                        <span>去使用</span>
                        <ArrowRightIcon className="prompt-arrow-svg" />
                      </button>
                    </div>
                  </div>
                </article>
              )
            })}
          </div>
        )}
      </div>

      {/* 新建 / 编辑提示词弹窗 */}
      <Modal
        title={editingTemplate ? '编辑个人提示词' : '新建个人提示词'}
        open={editModalVisible}
        onCancel={() => setEditModalVisible(false)}
        onOk={handleSaveTemplate}
        okText={editingTemplate ? '保存修改' : '确认创建'}
        cancelText="取消"
        confirmLoading={savingTemplate}
        width={740}
        className="prompt-modal"
        destroyOnClose
      >
        <Spin spinning={detailLoading}>
          <Form form={form} layout="vertical" initialValues={{ category: 'chapter' }}>
            <Form.Item
              name="category"
              label="适用环节"
              rules={[{ required: true, message: '请选择适用环节' }]}
            >
              <StageSelectorGrid />
            </Form.Item>

            <Form.Item
              name="name"
              label="提示词名称"
              rules={[
                { required: true, message: '请输入提示词名称' },
                { max: 80, message: '名称不超过 80 个字' },
              ]}
            >
              <Input placeholder={`例如：我的常用${activeStageMeta.label}`} />
            </Form.Item>

            <Form.Item
              name="description"
              label="适用说明（选填）"
              rules={[{ max: 200, message: '说明不超过 200 个字' }]}
            >
              <Input placeholder="简短备注适合什么题材或场景" />
            </Form.Item>

            <Form.Item
              name="content"
              label="提示词正文"
              rules={[{ required: true, message: '请输入提示词内容' }]}
            >
              <TextArea
                autoSize={{ minRows: 8, maxRows: 16 }}
                showCount
                placeholder={activeStageMeta.placeholder}
              />
            </Form.Item>
          </Form>
        </Spin>
      </Modal>

      {/* 查看详情弹窗 */}
      <Modal
        title={null}
        open={viewModalVisible}
        onCancel={() => setViewModalVisible(false)}
        footer={
          viewingTemplate ? (
            <div className="prompt-view-footer">
              <Button
                icon={copiedInModal ? <CheckOutlined /> : <CopyOutlined />}
                onClick={() => handleCopyText(viewingTemplate.content)}
                disabled={!viewingTemplate.content}
              >
                {copiedInModal ? '已复制' : '复制正文'}
              </Button>
              <Button
                onClick={() => {
                  const target = viewingTemplate
                  setViewModalVisible(false)
                  openDuplicateModal(target)
                }}
              >
                复制新建
              </Button>
              <Button
                icon={<EditOutlined />}
                onClick={() => {
                  const target = viewingTemplate
                  setViewModalVisible(false)
                  openEditModal(target)
                }}
              >
                编辑
              </Button>
              <Button
                type="primary"
                onClick={() => {
                  const target = viewingTemplate
                  setViewModalVisible(false)
                  openUseModal(target)
                }}
              >
                <span style={{ display: 'inline-flex', alignItems: 'center', gap: 5 }}>
                  去使用
                  <ArrowRightIcon style={{ width: 14, height: 14 }} />
                </span>
              </Button>
            </div>
          ) : null
        }
        width={720}
        className="prompt-modal"
      >
        <Spin spinning={viewLoading}>
          {viewingTemplate && (() => {
            const stageMeta = getStageMeta(viewingTemplate.category)
            const dateLabel = formatTemplateDate(viewingTemplate.updatedTime || viewingTemplate.createdTime)
            return (
              <div className="prompt-detail-card">
                <div className="prompt-detail-meta-row">
                  <span className={`prompt-detail-badge ${stageMeta.toneClass}`}>
                    <span className="prompt-stage-tag-icon">{stageMeta.icon}</span>
                    <span>{stageMeta.label}</span>
                  </span>
                  {dateLabel && <span className="prompt-detail-date">更新于 {dateLabel}</span>}
                </div>

                <h2 className="prompt-detail-title">{viewingTemplate.name}</h2>

                {viewingTemplate.description && (
                  <div className="prompt-detail-section">
                    <div className="prompt-detail-section-title">适用说明</div>
                    <div className="prompt-detail-description">
                      {viewingTemplate.description}
                    </div>
                  </div>
                )}

                <div className="prompt-detail-section">
                  <div className="prompt-detail-section-title">提示词正文</div>
                  <div className="prompt-detail-content-box">
                    {viewingTemplate.content || '暂无正文内容'}
                  </div>
                </div>

                <div className="prompt-detail-tip">
                  <div className="prompt-detail-tip-content">
                    <div className="prompt-detail-tip-title">选用位置</div>
                    <div className="prompt-detail-tip-text">
                      {stageMeta.applyHint(viewingTemplate.name)}
                    </div>
                  </div>
                </div>
              </div>
            )
          })()}
        </Spin>
      </Modal>

      {/* 选择作品弹窗 */}
      <Modal
        title="选择要应用的作品"
        open={novelSelectVisible}
        onCancel={() => setNovelSelectVisible(false)}
        onOk={handleConfirmUseNovel}
        okText="前往创作"
        cancelText="取消"
        width={540}
        className="prompt-modal"
      >
        {applyingTemplate && (
          <div className="prompt-apply-hint">
            {getStageMeta(applyingTemplate.category).applyHint(applyingTemplate.name)}
          </div>
        )}
        <Spin spinning={novelsLoading}>
          {novels.length === 0 ? (
            <Empty description="暂无作品，请先在首页创建一本小说">
              <Button type="primary" onClick={() => navigate('/')}>
                前往首页
              </Button>
            </Empty>
          ) : (
            <div className="novel-select-list">
              {novels.map((novel) => {
                const selected = selectedNovelId === novel.id
                return (
                  <div
                    key={novel.id}
                    className={`novel-select-card ${selected ? 'selected' : ''}`}
                    onClick={() => setSelectedNovelId(novel.id)}
                  >
                    <div className="novel-select-row">
                      <div>
                        <div className="novel-select-card-title">{novel.title}</div>
                        <div className="novel-select-card-meta">
                          {novel.genre || '未分类'} · {novel.chapterCount || 0} 章 · {(novel.wordCount || 0).toLocaleString()} 字
                        </div>
                      </div>
                      {selected && (
                        <div className="novel-select-check">
                          <CheckOutlined />
                        </div>
                      )}
                    </div>
                  </div>
                )
              })}
            </div>
          )}
        </Spin>
      </Modal>
    </div>
  )
}

interface StageSelectorGridProps {
  value?: string
  onChange?: (val: string) => void
}

const StageSelectorGrid: React.FC<StageSelectorGridProps> = ({ value, onChange }) => {
  const normalized = normalizeStageCategory(value)
  return (
    <div className="stage-selector-grid">
      {PROMPT_STAGES.map((stage) => {
        const selected = normalized === stage.key
        return (
          <button
            key={stage.key}
            type="button"
            className={`stage-selector-item ${stage.toneClass} ${selected ? 'selected' : ''}`}
            onClick={() => onChange?.(stage.key)}
          >
            <span className="stage-selector-head">
              <span className="stage-selector-icon">{stage.icon}</span>
              <span className="stage-selector-title">{stage.label}</span>
            </span>
            <span className="stage-selector-hint">{stage.shortHint}</span>
          </button>
        )
      })}
    </div>
  )
}

export default PromptLibraryPage
