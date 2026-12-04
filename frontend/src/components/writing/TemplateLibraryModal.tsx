import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Button, Checkbox, Form, Input, Modal, Spin, message } from 'antd'
import {
  AppstoreOutlined,
  ArrowLeftOutlined,
  CheckOutlined,
  CloseOutlined,
  CompassOutlined,
  DeleteOutlined,
  EditOutlined,
  PlusOutlined,
  SearchOutlined,
  StarFilled,
  StarOutlined,
  UserOutlined,
} from '@ant-design/icons'
import {
  createCustomPromptTemplate,
  deleteCustomPromptTemplate,
  favoriteTemplate,
  getPromptTemplateDetail,
  getUserCustomTemplates,
  getUserFavoriteTemplates,
  getWritingStyleTemplates,
  unfavoriteTemplate,
  updateCustomPromptTemplate,
  type PromptTemplate,
} from '@/services/promptTemplateService'
import './TemplateLibraryModal.css'

type TemplateTab = 'public' | 'favorites' | 'custom'

type EditorViewState =
  | null
  | { mode: 'create' }
  | { mode: 'edit'; template: PromptTemplate }

interface CustomPromptFormValues {
  name: string
  description?: string
  content: string
}

export interface TemplateLibraryModalProps {
  open: boolean
  onClose: () => void
  selectedStyleId: number | null
  onSelectStyle: (style: PromptTemplate | null) => void
  onTemplatesSynced?: (templates: PromptTemplate[]) => void
  currentModelName: string
  category?: string
}

const TAB_META: Record<TemplateTab, { title: string; subtitle: string }> = {
  public: {
    title: '公开模板',
    subtitle: '挑选适合当前章节的优质写作风格预设',
  },
  favorites: {
    title: '我的收藏',
    subtitle: '您最常用的写作风格与提示词',
  },
  custom: {
    title: '自定义模板',
    subtitle: '为您量身定制的专属正文提示词',
  },
}

const formatShortDate = (raw?: string): string => {
  if (!raw) return ''
  const parsed = new Date(raw)
  if (Number.isNaN(parsed.getTime())) return ''
  const month = String(parsed.getMonth() + 1).padStart(2, '0')
  const day = String(parsed.getDate()).padStart(2, '0')
  return `${month}-${day}`
}

const getErrorMessage = (error: unknown, fallback: string): string => {
  if (typeof error === 'object' && error !== null) {
    const errObj = error as {
      response?: { data?: { message?: string } }
      message?: string
    }
    if (errObj.response?.data?.message) {
      return errObj.response.data.message
    }
    if (errObj.message) {
      return errObj.message
    }
  }
  return fallback
}

const isFormValidationError = (error: unknown): boolean =>
  typeof error === 'object' && error !== null && 'errorFields' in error

const mergeUniqueTemplates = (lists: PromptTemplate[][]): PromptTemplate[] => {
  const map = new Map<number, PromptTemplate>()
  for (const list of lists) {
    for (const item of list) {
      if (item && typeof item.id === 'number') {
        map.set(item.id, item)
      }
    }
  }
  return Array.from(map.values())
}

const TemplateLibraryModal: React.FC<TemplateLibraryModalProps> = ({
  open,
  onClose,
  selectedStyleId,
  onSelectStyle,
  onTemplatesSynced,
  currentModelName,
  category = 'chapter',
}) => {
  const [form] = Form.useForm<CustomPromptFormValues>()

  const [activeTab, setActiveTab] = useState<TemplateTab>('public')
  const [searchKeyword, setSearchKeyword] = useState('')
  const [loading, setLoading] = useState(false)

  const [publicTemplates, setPublicTemplates] = useState<PromptTemplate[]>([])
  const [favoriteTemplates, setFavoriteTemplates] = useState<PromptTemplate[]>([])
  const [customTemplates, setCustomTemplates] = useState<PromptTemplate[]>([])

  const [editorView, setEditorView] = useState<EditorViewState>(null)
  const [detailLoading, setDetailLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [applyAfterSave, setApplyAfterSave] = useState(true)

  const detailRequestIdRef = useRef(0)

  const refreshAllLists = useCallback(async (showSpinner = false) => {
    if (showSpinner) {
      setLoading(true)
    }
    try {
      const [publicList, favoriteList, customList] = await Promise.all([
        getWritingStyleTemplates(category || undefined),
        getUserFavoriteTemplates(category || undefined),
        getUserCustomTemplates(category || undefined),
      ])

      const safePublic = Array.isArray(publicList) ? publicList : []
      const safeFavorite = Array.isArray(favoriteList) ? favoriteList : []
      const safeCustom = Array.isArray(customList) ? customList : []

      setPublicTemplates(safePublic)
      setFavoriteTemplates(safeFavorite)
      setCustomTemplates(safeCustom)
      onTemplatesSynced?.(mergeUniqueTemplates([safePublic, safeCustom, safeFavorite]))

      return {
        publicList: safePublic,
        favoriteList: safeFavorite,
        customList: safeCustom,
      }
    } catch (error) {
      console.error('加载模板库失败:', error)
      message.error('加载模板列表失败')
      return null
    } finally {
      if (showSpinner) {
        setLoading(false)
      }
    }
  }, [category, onTemplatesSynced])

  useEffect(() => {
    if (!open) {
      setEditorView(null)
      setSearchKeyword('')
      setDetailLoading(false)
      detailRequestIdRef.current += 1
      return
    }
    refreshAllLists(true)
  }, [open, refreshAllLists])

  const activeList = useMemo(() => {
    if (activeTab === 'public') return publicTemplates
    if (activeTab === 'favorites') return favoriteTemplates
    return customTemplates
  }, [activeTab, publicTemplates, favoriteTemplates, customTemplates])

  const filteredList = useMemo(() => {
    const keyword = searchKeyword.trim().toLowerCase()
    if (!keyword) return activeList
    return activeList.filter(
      (item) =>
        item.name?.toLowerCase().includes(keyword) ||
        item.description?.toLowerCase().includes(keyword),
    )
  }, [activeList, searchKeyword])

  const handleTabChange = (tab: TemplateTab) => {
    setActiveTab(tab)
    if (editorView) {
      setEditorView(null)
      setDetailLoading(false)
      detailRequestIdRef.current += 1
    }
  }

  const handleSelectCard = (style: PromptTemplate) => {
    onSelectStyle(style)
    message.success(`已应用：${style.name}`)
  }

  const handleToggleFavorite = async (e: React.MouseEvent, template: PromptTemplate) => {
    e.stopPropagation()
    try {
      if (template.isFavorited) {
        await unfavoriteTemplate(template.id)
        message.success('已取消收藏')
      } else {
        await favoriteTemplate(template.id)
        message.success('收藏成功')
      }
      await refreshAllLists(false)
    } catch (error) {
      console.error('收藏操作失败:', error)
      message.error('操作失败，请稍后重试')
    }
  }

  const openCreateEditor = () => {
    detailRequestIdRef.current += 1
    setDetailLoading(false)
    setActiveTab('custom')
    setApplyAfterSave(true)
    form.resetFields()
    form.setFieldsValue({
      name: '',
      description: '',
      content: '',
    })
    setEditorView({ mode: 'create' })
  }

  const openEditEditor = async (e: React.MouseEvent, template: PromptTemplate) => {
    e.stopPropagation()
    const requestId = ++detailRequestIdRef.current
    setActiveTab('custom')
    form.resetFields()
    form.setFieldsValue({
      name: template.name || '',
      description: template.description || '',
      content: template.content || '',
    })
    setEditorView({ mode: 'edit', template })
    setDetailLoading(true)

    try {
      const detail = await getPromptTemplateDetail(template.id)
      if (detailRequestIdRef.current !== requestId) return
      setEditorView({ mode: 'edit', template: detail })
      form.setFieldsValue({
        name: detail.name || '',
        description: detail.description || '',
        content: detail.content || '',
      })
    } catch (error) {
      if (detailRequestIdRef.current !== requestId) return
      console.error('加载自定义提示词详情失败:', error)
      message.error('加载提示词正文失败')
    } finally {
      if (detailRequestIdRef.current === requestId) {
        setDetailLoading(false)
      }
    }
  }

  const handleCloseEditor = () => {
    detailRequestIdRef.current += 1
    setDetailLoading(false)
    setEditorView(null)
  }

  const handleSaveCustomPrompt = async () => {
    try {
      const values = await form.validateFields()
      const trimmedName = values.name.trim()
      const trimmedDesc = (values.description || '').trim()
      const rawContent = values.content.trim()

      if (!trimmedName) {
        message.warning('请输入提示词名称')
        return
      }
      if (!rawContent) {
        message.warning('请输入提示词正文')
        return
      }

      setSaving(true)

      if (editorView?.mode === 'edit') {
        const target = editorView.template
        await updateCustomPromptTemplate(target.id, {
          name: trimmedName,
          description: trimmedDesc,
          content: values.content,
          category: target.category || category,
        })

        const refreshed = await refreshAllLists(false)
        if (selectedStyleId === target.id && refreshed) {
          const updated = refreshed.customList.find((item) => item.id === target.id)
          if (updated) {
            onSelectStyle(updated)
          }
        }
        message.success('自定义提示词已更新')
        setEditorView(null)
      } else {
        const prevIds = new Set(customTemplates.map((item) => item.id))
        const created = await createCustomPromptTemplate({
          name: trimmedName,
          description: trimmedDesc,
          content: values.content,
          category,
        })

        const refreshed = await refreshAllLists(false)
        let createdItem: PromptTemplate | undefined

        if (refreshed) {
          if (created?.id) {
            createdItem = refreshed.customList.find((item) => item.id === created.id)
          }
          if (!createdItem) {
            const newlyAdded = refreshed.customList.filter((item) => !prevIds.has(item.id))
            createdItem =
              newlyAdded.find((item) => item.name === trimmedName) ??
              newlyAdded[0] ??
              refreshed.customList.find((item) => item.name === trimmedName)
          }
        }

        if (applyAfterSave && createdItem) {
          onSelectStyle(createdItem)
          message.success(`已添加并应用：${createdItem.name}`)
        } else {
          message.success('已添加自定义提示词')
        }
        setActiveTab('custom')
        setEditorView(null)
      }
    } catch (error: unknown) {
      if (isFormValidationError(error)) return
      console.error('保存自定义提示词失败:', error)
      message.error(getErrorMessage(error, '保存失败，请稍后重试'))
    } finally {
      setSaving(false)
    }
  }

  const handleDeleteCustomPrompt = (e: React.MouseEvent, template: PromptTemplate) => {
    e.stopPropagation()
    Modal.confirm({
      title: '删除自定义提示词',
      content: `确定要删除「${template.name}」吗？删除后无法恢复。`,
      okText: '确认删除',
      okType: 'danger',
      cancelText: '取消',
      centered: true,
      onOk: async () => {
        try {
          await deleteCustomPromptTemplate(template.id)
          const refreshed = await refreshAllLists(false)
          if (selectedStyleId === template.id) {
            const fallback = refreshed?.publicList.find((item) => item.isDefault) ?? null
            onSelectStyle(fallback)
          }
          message.success('已删除提示词')
        } catch (error: unknown) {
          console.error('删除自定义提示词失败:', error)
          message.error(getErrorMessage(error, '删除失败'))
        }
      },
    })
  }

  const isEditing = editorView?.mode === 'edit'

  return (
    <Modal
      title={null}
      open={open}
      onCancel={onClose}
      footer={null}
      width={960}
      className="tpl-library-modal"
      centered
      closable={false}
      destroyOnClose
      styles={{
        content: { padding: 0, borderRadius: '18px', overflow: 'hidden' },
        body: { padding: 0 },
      }}
    >
      <div className="tpl-layout">
        {/* 左侧导航栏 */}
        <aside className="tpl-sidebar">
          <div className="tpl-sidebar-header">
            <div className="tpl-brand">
              <div className="tpl-brand-icon">
                <AppstoreOutlined />
              </div>
              <span className="tpl-brand-title">模板库</span>
            </div>
          </div>

          <nav className="tpl-nav" aria-label="模板分类">
            <div className="tpl-nav-section-label">分类</div>

            <button
              type="button"
              className={`tpl-nav-item ${activeTab === 'public' ? 'is-active' : ''}`}
              onClick={() => handleTabChange('public')}
            >
              <span className="tpl-nav-icon"><CompassOutlined /></span>
              <span className="tpl-nav-text">公开模板</span>
              {publicTemplates.length > 0 && (
                <span className="tpl-nav-count">{publicTemplates.length}</span>
              )}
            </button>

            <button
              type="button"
              className={`tpl-nav-item ${activeTab === 'favorites' ? 'is-active' : ''}`}
              onClick={() => handleTabChange('favorites')}
            >
              <span className="tpl-nav-icon"><StarOutlined /></span>
              <span className="tpl-nav-text">我的收藏</span>
              {favoriteTemplates.length > 0 && (
                <span className="tpl-nav-count">{favoriteTemplates.length}</span>
              )}
            </button>

            <button
              type="button"
              className={`tpl-nav-item ${activeTab === 'custom' ? 'is-active' : ''}`}
              onClick={() => handleTabChange('custom')}
            >
              <span className="tpl-nav-icon"><UserOutlined /></span>
              <span className="tpl-nav-text">自定义</span>
              {customTemplates.length > 0 && (
                <span className="tpl-nav-count">{customTemplates.length}</span>
              )}
            </button>
          </nav>

          <div className="tpl-sidebar-footer">
            <div className="tpl-sidebar-meta">
              <span className="tpl-meta-label">当前模型</span>
              <span className="tpl-meta-value" title={currentModelName}>
                {currentModelName}
              </span>
            </div>
          </div>
        </aside>

        {/* 右侧主区域 */}
        <section className="tpl-main">
          {editorView ? (
            /* 添加 / 编辑自定义提示词视图 */
            <div className="tpl-editor-view">
              <div className="tpl-header is-editor">
                <div className="tpl-editor-header-left">
                  <button
                    type="button"
                    className="tpl-back-btn"
                    onClick={handleCloseEditor}
                    title="返回自定义列表"
                  >
                    <ArrowLeftOutlined />
                    <span>返回</span>
                  </button>
                  <div className="tpl-header-titles">
                    <h2 className="tpl-page-title">
                      {isEditing ? '编辑自定义提示词' : '添加自定义提示词'}
                    </h2>
                    <span className="tpl-page-subtitle">
                      保存后可直接在写作台使用，并同步到个人提示词库
                    </span>
                  </div>
                </div>
                <button
                  type="button"
                  className="tpl-close-btn"
                  onClick={onClose}
                  aria-label="关闭模板库"
                >
                  <CloseOutlined />
                </button>
              </div>

              <div className="tpl-editor-body">
                <Spin spinning={detailLoading} tip="正在加载提示词正文...">
                  <Form
                    form={form}
                    layout="vertical"
                    className="tpl-editor-form"
                    requiredMark={false}
                  >
                    <Form.Item
                      name="name"
                      label={<span className="tpl-form-label">提示词名称 <em>*</em></span>}
                      rules={[
                        { required: true, whitespace: true, message: '请输入提示词名称' },
                        { max: 50, message: '名称不超过 50 个字' },
                      ]}
                    >
                      <Input
                        placeholder="例如：冷峻悬疑文风 / 轻快日常对话"
                        maxLength={50}
                        className="tpl-form-input"
                      />
                    </Form.Item>

                    <Form.Item
                      name="description"
                      label={<span className="tpl-form-label">适用说明 <small>选填</small></span>}
                      rules={[{ max: 200, message: '说明不超过 200 个字' }]}
                    >
                      <Input
                        placeholder="简短备注适合什么题材、文风或场景"
                        maxLength={200}
                        className="tpl-form-input"
                      />
                    </Form.Item>

                    <Form.Item
                      name="content"
                      label={<span className="tpl-form-label">提示词正文 <em>*</em></span>}
                      rules={[
                        { required: true, whitespace: true, message: '请输入提示词正文内容' },
                      ]}
                    >
                      <Input.TextArea
                        rows={8}
                        showCount
                        placeholder="例如：冷峻克制的第三人称有限视角，多用动词与具体动作反馈，少形容词堆砌；对话讲究潜台词与交锋感，每段结尾自然留下悬念或张力……"
                        className="tpl-form-textarea"
                      />
                    </Form.Item>
                  </Form>
                </Spin>
              </div>

              <div className="tpl-editor-footer">
                <div className="tpl-editor-footer-left">
                  {!isEditing && (
                    <Checkbox
                      checked={applyAfterSave}
                      onChange={(e) => setApplyAfterSave(e.target.checked)}
                    >
                      <span className="tpl-apply-checkbox-text">保存后立即设为当前模板</span>
                    </Checkbox>
                  )}
                </div>
                <div className="tpl-editor-footer-actions">
                  <Button onClick={handleCloseEditor} disabled={saving} className="tpl-cancel-btn">
                    取消
                  </Button>
                  <Button
                    type="primary"
                    loading={saving}
                    disabled={detailLoading}
                    onClick={handleSaveCustomPrompt}
                    className="tpl-primary-btn"
                  >
                    {isEditing ? '保存修改' : applyAfterSave ? '保存并使用' : '保存提示词'}
                  </Button>
                </div>
              </div>
            </div>
          ) : (
            /* 模板列表视图 */
            <>
              <div className="tpl-header">
                <div className="tpl-header-titles">
                  <h2 className="tpl-page-title">{TAB_META[activeTab].title}</h2>
                  <span className="tpl-page-subtitle">{TAB_META[activeTab].subtitle}</span>
                </div>

                <div className="tpl-header-actions">
                  <div className={`tpl-search-box ${activeTab === 'custom' ? 'is-compact' : ''}`}>
                    <SearchOutlined className="tpl-search-icon" />
                    <input
                      type="text"
                      placeholder="搜索模板..."
                      value={searchKeyword}
                      onChange={(e) => setSearchKeyword(e.target.value)}
                      className="tpl-search-input"
                    />
                    {searchKeyword && (
                      <button
                        type="button"
                        className="tpl-search-clear"
                        onClick={() => setSearchKeyword('')}
                        aria-label="清空搜索"
                      >
                        <CloseOutlined />
                      </button>
                    )}
                  </div>

                  {activeTab === 'custom' && (
                    <button
                      type="button"
                      className="tpl-add-btn"
                      onClick={openCreateEditor}
                    >
                      <PlusOutlined />
                      <span>添加提示词</span>
                    </button>
                  )}

                  <button
                    type="button"
                    className="tpl-close-btn"
                    onClick={onClose}
                    aria-label="关闭模板库"
                  >
                    <CloseOutlined />
                  </button>
                </div>
              </div>

              <div className="tpl-content-scroll">
                {loading ? (
                  <div className="tpl-loading-state">
                    <Spin />
                  </div>
                ) : filteredList.length > 0 ? (
                  <div className="tpl-grid">
                    {filteredList.map((style) => {
                      const isSelected = selectedStyleId === style.id
                      const isCustom = style.type === 'custom'
                      const isOfficial =
                        !isCustom &&
                        (style.type === 'official' || style.type === 'system' || style.isDefault)
                      const updatedLabel = formatShortDate(style.updatedTime || style.createdTime)

                      return (
                        <div
                          key={style.id}
                          className={`tpl-card ${isSelected ? 'is-selected' : ''}`}
                          onClick={() => handleSelectCard(style)}
                          role="button"
                          tabIndex={0}
                          onKeyDown={(e) => {
                            if (e.key === 'Enter' || e.key === ' ') {
                              e.preventDefault()
                              handleSelectCard(style)
                            }
                          }}
                        >
                          <div className="tpl-card-head">
                            <div className="tpl-card-title-wrap">
                              <h3 className="tpl-card-title" title={style.name}>
                                {style.name}
                              </h3>
                              {style.isDefault && (
                                <span className="tpl-badge is-default">默认</span>
                              )}
                              {!style.isDefault && isOfficial && (
                                <span className="tpl-badge is-official">官方</span>
                              )}
                              {isCustom && (
                                <span className="tpl-badge is-custom">个人</span>
                              )}
                            </div>

                            <div className={`tpl-check-indicator ${isSelected ? 'is-checked' : ''}`}>
                              {isSelected && <CheckOutlined />}
                            </div>
                          </div>

                          <p className="tpl-card-desc">
                            {style.description?.trim() ||
                              (isCustom
                                ? '个人自定义正文提示词，点击即可应用到当前写作'
                                : '点击即可应用此写作风格预设')}
                          </p>

                          <div className="tpl-card-footer">
                            <span className="tpl-card-meta">
                              {isCustom ? (
                                updatedLabel ? `更新于 ${updatedLabel}` : '自定义提示词'
                              ) : (
                                <>
                                  <UserOutlined />
                                  <span>{style.usageCount ?? 0} 人使用</span>
                                </>
                              )}
                            </span>

                            <div className="tpl-card-actions">
                              {isCustom && (
                                <span className="tpl-custom-ops">
                                  <button
                                    type="button"
                                    className="tpl-icon-btn"
                                    onClick={(e) => openEditEditor(e, style)}
                                    title="编辑提示词"
                                    aria-label={`编辑 ${style.name}`}
                                  >
                                    <EditOutlined />
                                  </button>
                                  <button
                                    type="button"
                                    className="tpl-icon-btn is-danger"
                                    onClick={(e) => handleDeleteCustomPrompt(e, style)}
                                    title="删除提示词"
                                    aria-label={`删除 ${style.name}`}
                                  >
                                    <DeleteOutlined />
                                  </button>
                                </span>
                              )}
                              <button
                                type="button"
                                className={`tpl-icon-btn is-fav ${style.isFavorited ? 'is-favorited' : ''}`}
                                onClick={(e) => handleToggleFavorite(e, style)}
                                title={style.isFavorited ? '取消收藏' : '收藏模板'}
                                aria-label={style.isFavorited ? '取消收藏' : '收藏模板'}
                              >
                                {style.isFavorited ? <StarFilled /> : <StarOutlined />}
                              </button>
                            </div>
                          </div>
                        </div>
                      )
                    })}
                  </div>
                ) : (
                  <div className="tpl-empty-state">
                    <div className="tpl-empty-icon">
                      {activeTab === 'custom' && !searchKeyword ? (
                        <PlusOutlined />
                      ) : activeTab === 'favorites' && !searchKeyword ? (
                        <StarOutlined />
                      ) : (
                        <AppstoreOutlined />
                      )}
                    </div>
                    <h3 className="tpl-empty-title">
                      {searchKeyword
                        ? '没有找到相关模板'
                        : activeTab === 'custom'
                          ? '还没有自定义提示词'
                          : activeTab === 'favorites'
                            ? '还没有收藏的模板'
                            : '暂无公开模板'}
                    </h3>
                    <p className="tpl-empty-desc">
                      {searchKeyword
                        ? '换个关键词试试，或清空当前搜索条件'
                        : activeTab === 'custom'
                          ? '在这里写下您的专属文风或写作规则，保存后即可立即使用'
                          : activeTab === 'favorites'
                            ? '点击卡片右下角星标，把常用模板收藏到这里'
                            : '请稍后重试'}
                    </p>
                    {searchKeyword ? (
                      <Button onClick={() => setSearchKeyword('')}>清空搜索</Button>
                    ) : activeTab === 'custom' ? (
                      <Button
                        type="primary"
                        icon={<PlusOutlined />}
                        onClick={openCreateEditor}
                        className="tpl-primary-btn"
                      >
                        添加自定义提示词
                      </Button>
                    ) : null}
                  </div>
                )}
              </div>
            </>
          )}
        </section>
      </div>
    </Modal>
  )
}

export default TemplateLibraryModal
