import { useEffect, useState, type ReactNode } from 'react'
import {
  Alert,
  Button,
  Card,
  Drawer,
  Empty,
  Form,
  Input,
  InputNumber,
  Row,
  Col,
  Segmented,
  Select,
  Space,
  Switch,
  Table,
  Tooltip,
  Typography,
  message,
} from 'antd'
import {
  AppstoreOutlined,
  BgColorsOutlined,
  ClusterOutlined,
  CodeOutlined,
  DeleteOutlined,
  EditOutlined,
  EyeOutlined,
  FileTextOutlined,
  KeyOutlined,
  PartitionOutlined,
  PlusOutlined,
  ReloadOutlined,
  RobotOutlined,
  SearchOutlined,
  StarFilled,
  ToolOutlined,
} from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import styled from '@emotion/styled'
import { adminTemplateService } from '@/services/adminTemplateService'
import type { Template } from '@/types'
import { ActionButton, PageContainer, StatCard, StatusTag } from '@/components'
import { designTokens } from '@/theme'

const { Text, Paragraph } = Typography

type ScopeFilter = 'all' | 'required' | 'official' | 'custom'
type StatusFilter = 'all' | 'active' | 'inactive'

const shouldForwardProp = (prop: string) => !prop.startsWith('$')

const ScopeGrid = styled.div`
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;

  @media (max-width: 960px) {
    grid-template-columns: 1fr;
  }
`

const ScopeButton = styled('button', { shouldForwardProp })<{ $active: boolean; $accent: string; $background: string }>`
  width: 100%;
  padding: 16px;
  border: 1px solid ${({ $active, $accent }) => ($active ? `${$accent}55` : designTokens.surfaces.border)};
  border-radius: ${designTokens.radii.lg};
  background: ${({ $active, $background }) => ($active ? $background : '#fff')};
  text-align: left;
  cursor: pointer;
`

const ChipWrap = styled.div`
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
`

const CategoryChip = styled('button', { shouldForwardProp })<{ $active: boolean; $accent: string; $background: string }>`
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border: 1px solid ${({ $active, $accent }) => ($active ? `${$accent}55` : designTokens.surfaces.border)};
  border-radius: 999px;
  background: ${({ $active, $background }) => ($active ? $background : '#fff')};
  color: ${({ $active, $accent }) => ($active ? $accent : designTokens.text.secondary)};
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
`

const Block = styled.div`
  margin-bottom: 20px;
`

const CATEGORY_META: Record<string, { label: string; icon: ReactNode; accent: string; background: string }> = {
  inspiration_read: { label: '灵感·单章重读', icon: <FileTextOutlined />, accent: '#d97706', background: '#fff7ed' },
  inspiration_consolidate: { label: '灵感·去重整合', icon: <ClusterOutlined />, accent: '#d97706', background: '#fff7ed' },
  inspiration_outline: { label: '灵感·章纲采用', icon: <PartitionOutlined />, accent: '#d97706', background: '#fff7ed' },
  chapter_outline: { label: '卷内细纲', icon: <PartitionOutlined />, accent: '#7c3aed', background: '#f5f3ff' },
  review: { label: 'AI 审稿', icon: <FileTextOutlined />, accent: '#0f766e', background: '#ecfeff' },
  system_chain: { label: '系统链路', icon: <KeyOutlined />, accent: '#1d4ed8', background: '#dbeafe' },
  '创作设定·世界观': { label: '创作设定·世界观', icon: <ClusterOutlined />, accent: '#0f766e', background: '#ecfeff' },
  '创作设定·角色档案': { label: '创作设定·角色档案', icon: <ClusterOutlined />, accent: '#0f766e', background: '#ecfeff' },
  '创作设定·爽点体系': { label: '创作设定·爽点体系', icon: <ClusterOutlined />, accent: '#0f766e', background: '#ecfeff' },
  '创作设定·第一卷蓝图': { label: '创作设定·第一卷蓝图', icon: <ClusterOutlined />, accent: '#0f766e', background: '#ecfeff' },
  short_story: { label: '短篇专用', icon: <AppstoreOutlined />, accent: '#ea580c', background: '#fff7ed' },
  script: { label: '剧本专用', icon: <CodeOutlined />, accent: '#475569', background: '#f8fafc' },
  writing: { label: '正文写作', icon: <BgColorsOutlined />, accent: '#2563eb', background: '#eff6ff' },
  outline: { label: '大纲规划', icon: <PartitionOutlined />, accent: '#7c3aed', background: '#f5f3ff' },
  volume: { label: '卷蓝图', icon: <ClusterOutlined />, accent: '#0f766e', background: '#ecfeff' },
  volume_split: { label: '大纲拆分卷', icon: <ClusterOutlined />, accent: '#0f766e', background: '#ecfeff' },
  editing: { label: '编辑润色', icon: <ToolOutlined />, accent: '#d97706', background: '#fff7ed' },
  summary: { label: '概要提取', icon: <FileTextOutlined />, accent: '#0891b2', background: '#ecfeff' },
  agentic: { label: '图谱 Agent', icon: <RobotOutlined />, accent: '#4338ca', background: '#eef2ff' },
  chapter: { label: '章节写作', icon: <FileTextOutlined />, accent: '#2563eb', background: '#eff6ff' },
  polish: { label: 'AI 润色', icon: <ToolOutlined />, accent: '#d97706', background: '#fff7ed' },
  remove: { label: 'AI 消痕', icon: <ToolOutlined />, accent: '#64748b', background: '#f8fafc' },
  remove_strong: { label: '强力消痕', icon: <ToolOutlined />, accent: '#64748b', background: '#f8fafc' },
  remove_strong_review: { label: '强力消痕·全文校对', icon: <ToolOutlined />, accent: '#64748b', background: '#f8fafc' },
}

const CATEGORY_ORDER = [
  'inspiration_read',
  'inspiration_consolidate',
  'inspiration_outline',
  'chapter_outline',
  'review',
  'system_chain',
  '创作设定·世界观',
  '创作设定·角色档案',
  '创作设定·爽点体系',
  '创作设定·第一卷蓝图',
  'short_story',
  'script',
  'outline',
  'volume',
  'volume_split',
  'writing',
  'summary',
  'agentic',
  'editing',
  'chapter',
  'polish',
  'remove',
  'remove_strong',
  'remove_strong_review',
  'other',
] as const

const SCOPE_META = {
  required: { label: '系统必需', desc: '带 prompt_key，代码直接读取', accent: '#2563eb', background: '#eff6ff', icon: <KeyOutlined /> },
  official: { label: '官方模板', desc: '官方维护，但未硬绑定流程', accent: '#7c3aed', background: '#f5f3ff', icon: <StarFilled /> },
  custom: { label: '用户自定义', desc: '建议后台以审阅和排查为主', accent: '#475569', background: '#f8fafc', icon: <ToolOutlined /> },
} as const

const SYSTEM_CHAIN_PROMPT_KEYS = new Set([
  'novel.outline.advanced',
  'volume.plan.legacy',
  'core.settings.extraction',
  'volume.character.profile',
  'volume.chapter_outline.next_batch.text',
  'agentic.plot_reasoning.default',
  'agentic.chapter_writing.default',
  'agentic.chapter_writing.message_injections',
  'agentic.chapter_writing.outline_context',
  'agentic.chapter_writing.core_settings_context',
  'agentic.chapter_writing.system_prompt_envelope',
  'agentic.chapter_writing.writing_requirements',
  'agentic.chapter_writing.volume_blueprint',
  'agentic.chapter_writing.chapter_outline',
  'agentic.chapter_writing.user_references',
  'agentic.chapter_writing.word_count.simple',
  'agentic.chapter_writing.opening_booster',
  'agentic.chapter_writing.task_description',
  'agentic.chapter_writing.word_count.strict',
  'agentic.chapter_writing.intent_direction',
  'agentic.chapter_writing.task_description.simple',
  'agentic.chapter_writing.user_adjustment',
  'chapter.summary.basic',
  'agentic.core_state.extraction.system',
  'agentic.core_state.extraction.user',
  'agentic.graph.entity_extraction.single',
  'editing.chapter_title.generation',
  'editing.manuscript_review.system',
  'editing.trace_removal.system',
  'editing.proofread.system',
  'editing.smart_suggestion.system',
  'editing.polish.selection',
])

function readTemplates(response: { records?: Template[]; content?: Template[]; data?: Template[] }) {
  if (Array.isArray(response)) return response
  if (Array.isArray(response?.records)) return response.records
  if (Array.isArray(response?.content)) return response.content
  if (Array.isArray(response?.data)) return response.data
  return []
}

function getCategoryMeta(category?: string) {
  return CATEGORY_META[category || ''] || {
    label: category || '其他',
    icon: <AppstoreOutlined />,
    accent: '#64748b',
    background: '#f8fafc',
  }
}

function getBoundCategoryByPromptKey(promptKey?: string | null) {
  const key = String(promptKey || '').trim()
  if (!key) return null
  if (key === 'inspiration.reader.v1') return 'inspiration_read'
  if (key === 'inspiration.consolidate.v1') return 'inspiration_consolidate'
  if (key === 'inspiration.outline.v1') return 'inspiration_outline'
  if (key === 'volume.chapter_outline.next_batch.json.v2') return 'chapter_outline'
  if (key === 'editing.trace_removal.system') return 'remove'
  if (key === 'editing.trace_removal.strong.v1') return 'remove_strong'
  if (key === 'editing.trace_removal.review.v1') return 'remove_strong_review'
  if (key === 'editing.manuscript_review.system') return 'review'
  if (SYSTEM_CHAIN_PROMPT_KEYS.has(key)) return 'system_chain'
  if (key.startsWith('short_story.')) return 'short_story'
  if (key.startsWith('script.')) return 'script'
  return null
}

function getCategoryRank(category?: string) {
  const normalized = category || 'other'
  const index = CATEGORY_ORDER.indexOf(normalized as (typeof CATEGORY_ORDER)[number])
  return index >= 0 ? index : CATEGORY_ORDER.length
}

function getEffectiveCategory(template?: Pick<Template, 'category' | 'promptKey'> | null) {
  const boundCategory = getBoundCategoryByPromptKey(template?.promptKey)
  if (boundCategory) return boundCategory
  return template?.category || 'other'
}

// Group both modes in AI 消痕 while preserving their distinct runtime categories.
function getCategoryGroup(template: Pick<Template, 'category' | 'promptKey'>) {
  const category = getEffectiveCategory(template)
  return category === 'remove_strong' || category === 'remove_strong_review' ? 'remove' : category
}

function getScope(template: Template): Exclude<ScopeFilter, 'all'> {
  if ((template.promptKey || '').trim()) return 'required'
  if ((template.type || 'official') === 'official' && !(template.userId && template.userId > 0)) return 'official'
  return 'custom'
}

function parseVariables(raw?: string) {
  return (raw || '').split(/[,，\n]/).map((item) => item.trim()).filter(Boolean)
}

function makePayload(values: Record<string, unknown>, template?: Template | null) {
  const promptKey = String(values.promptKey || '').trim()
  const boundCategory = getBoundCategoryByPromptKey(promptKey)
  return {
    name: String(values.name || '').trim(),
    category: boundCategory || String(values.category || '').trim(),
    description: String(values.description || '').trim(),
    remark: String(values.remark || '').trim(),
    content: String(values.content || '').trim(),
    type: template?.type || 'official',
    promptKey,
    variables: String(values.variables || '').trim(),
    isActive: Boolean(values.isActive),
    sortOrder: Number(values.sortOrder || 0),
    ...(template ? { usageCount: Number(values.usageCount ?? template.usageCount ?? 0) } : {}),
  }
}

const TemplateList = () => {
  const [templates, setTemplates] = useState<Template[]>([])
  const [loading, setLoading] = useState(false)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [editingTemplate, setEditingTemplate] = useState<Template | null>(null)
  const [scopeFilter, setScopeFilter] = useState<ScopeFilter>('all')
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all')
  const [hideDisabled, setHideDisabled] = useState(true)
  const [categoryFilter, setCategoryFilter] = useState('all')
  const [keyword, setKeyword] = useState('')
  const [form] = Form.useForm()

  useEffect(() => {
    void loadTemplates()
  }, [])

  const loadTemplates = async () => {
    setLoading(true)
    try {
      const response = await adminTemplateService.getTemplates({ page: 1, size: 1000 })
      setTemplates(readTemplates(response as { records?: Template[]; content?: Template[]; data?: Template[] }))
    } catch (error) {
      console.error('加载提示词模板失败:', error)
      message.error('加载提示词模板失败')
      setTemplates([])
    } finally {
      setLoading(false)
    }
  }

  const openCreate = () => {
    setEditingTemplate(null)
    form.resetFields()
    form.setFieldsValue({
      name: '',
      category: categoryFilter !== 'all' ? categoryFilter : 'writing',
      description: '',
      remark: '',
      content: '',
      promptKey: '',
      variables: '',
      isActive: true,
      sortOrder: 0,
    })
    setDrawerOpen(true)
  }

  const openEdit = (template: Template) => {
    setEditingTemplate(template)
    form.setFieldsValue({
      name: template.name,
      category: getEffectiveCategory(template) || 'writing',
      description: template.description || '',
      remark: template.remark || '',
      content: template.content,
      promptKey: template.promptKey || '',
      variables: template.variables || '',
      usageCount: template.usageCount || 0,
      isActive: template.isActive,
      sortOrder: template.sortOrder || 0,
    })
    setDrawerOpen(true)
  }

  const closeDrawer = () => {
    setDrawerOpen(false)
    setEditingTemplate(null)
    form.resetFields()
  }

  const handleSubmit = async () => {
    try {
      const values = await form.validateFields()
      const payload = makePayload(values, editingTemplate)
      if (editingTemplate) {
        await adminTemplateService.updateTemplate(editingTemplate.id, payload)
        message.success('模板已更新')
      } else {
        await adminTemplateService.createTemplate(payload)
        message.success('官方模板已创建')
      }
      closeDrawer()
      void loadTemplates()
    } catch (error) {
      if (error instanceof Error) console.error(error)
    }
  }

  const handleDelete = async (template: Template) => {
    try {
      await adminTemplateService.deleteTemplate(template.id)
      message.success('模板已删除')
      void loadTemplates()
    } catch (error) {
      console.error(error)
    }
  }

  const handleSetDefault = async (template: Template) => {
    try {
      await adminTemplateService.setDefaultTemplate(template.id)
      message.success('默认模板已更新')
      void loadTemplates()
    } catch (error) {
      console.error(error)
    }
  }

  const handleToggleActive = async (template: Template, checked: boolean) => {
    try {
      await adminTemplateService.updateTemplate(template.id, {
        name: template.name,
        category: getEffectiveCategory(template),
        description: template.description || '',
        remark: template.remark || '',
        content: template.content,
        type: template.type,
        promptKey: template.promptKey || '',
        variables: template.variables || '',
        usageCount: template.usageCount || 0,
        isActive: checked,
        sortOrder: template.sortOrder || 0,
      })
      message.success(checked ? '模板已启用' : '模板已停用')
      void loadTemplates()
    } catch (error) {
      console.error(error)
    }
  }

  const handleSort = async (template: Template, value: number | null) => {
    if (value === null) return
    try {
      await adminTemplateService.updateTemplateSortOrder(template.id, value)
      message.success('排序已更新')
      void loadTemplates()
    } catch (error) {
      console.error(error)
    }
  }

  const requiredTemplates = templates.filter((item) => getScope(item) === 'required')
  const officialTemplates = templates.filter((item) => getScope(item) === 'official')
  const customTemplates = templates.filter((item) => getScope(item) === 'custom')

  const categoryCounts = templates.reduce<Record<string, number>>((counts, item) => {
    if (item.isActive) {
      const category = getCategoryGroup(item)
      counts[category] = (counts[category] || 0) + 1
    }
    return counts
  }, {})
  const compareCategories = (a: string, b: string) => {
    const countDiff = (categoryCounts[b] || 0) - (categoryCounts[a] || 0)
    if (countDiff !== 0) return countDiff
    const rankDiff = getCategoryRank(a) - getCategoryRank(b)
    if (rankDiff !== 0) return rankDiff
    return getCategoryMeta(a).label.localeCompare(getCategoryMeta(b).label, 'zh-CN')
  }
  const categories = Array.from(new Set(['chapter_outline', 'remove', 'review', ...templates.map((item) => getCategoryGroup(item))])).sort(compareCategories)

  const searchText = keyword.trim().toLowerCase()
  const filteredTemplates = templates
    .filter((template) => {
      if (hideDisabled && !template.isActive) return false
      if (scopeFilter !== 'all' && getScope(template) !== scopeFilter) return false
      if (statusFilter === 'active' && !template.isActive) return false
      if (statusFilter === 'inactive' && template.isActive) return false
      if (categoryFilter !== 'all' && getCategoryGroup(template) !== categoryFilter) return false
      if (!searchText) return true
      return [template.name, template.description, template.promptKey, template.variables, template.content].join(' ').toLowerCase().includes(searchText)
    })
    .sort((a, b) => {
      const order = { required: 0, official: 1, custom: 2 }
      const scopeDiff = order[getScope(a)] - order[getScope(b)]
      if (scopeDiff !== 0) return scopeDiff
      const categoryDiff = compareCategories(getCategoryGroup(a), getCategoryGroup(b))
      if (categoryDiff !== 0) return categoryDiff
      const sortDiff = (a.sortOrder || 0) - (b.sortOrder || 0)
      if (sortDiff !== 0) return sortDiff
      return b.id - a.id
    })

  const editingScope = editingTemplate ? getScope(editingTemplate) : 'official'
  const promptKeyLocked = Boolean(editingTemplate?.promptKey) || (editingTemplate?.type || 'official') !== 'official'
  // Form.useWatch is undefined during the first render before the drawer
  // initializes its fields. Keep all category checks render-safe so the page
  // can open even when no template has been selected yet.
  const editingCategory = Form.useWatch<string>('category', form) || ''
  const variablePreview = parseVariables(Form.useWatch('variables', form))

  const columns: ColumnsType<Template> = [
    {
      title: '模板',
      key: 'template',
      width: 420,
      render: (_, record) => {
        const categoryMeta = getCategoryMeta(getEffectiveCategory(record))
        const scopeMeta = SCOPE_META[getScope(record)]
        return (
          <div>
            <Space wrap size={8} style={{ marginBottom: 6 }}>
              <Text style={{ color: designTokens.text.primary, fontSize: 15, fontWeight: 700 }}>{record.name}</Text>
              <StatusTag status={record.isDefault ? 'warning' : 'default'} text={scopeMeta.label} showIcon={false} size="small" />
            </Space>
            {record.promptKey ? (
              <Typography.Text copyable={{ text: record.promptKey }}>
                <Text code>{record.promptKey}</Text>
              </Typography.Text>
            ) : (
              <Text style={{ color: designTokens.text.quaternary, fontSize: 12 }}>未绑定 prompt_key</Text>
            )}
            <Paragraph ellipsis={{ rows: 2 }} style={{ margin: '10px 0 8px', color: designTokens.text.secondary }}>
              {record.description || record.content}
            </Paragraph>
            {record.remark && <Text style={{ display: 'block', marginBottom: 8, color: designTokens.text.tertiary, fontSize: 12 }}>备注：{record.remark}</Text>}
            <ChipWrap>
              <StatusTag status="default" text={categoryMeta.label} showIcon={false} size="small" />
              <StatusTag status="default" text={record.type === 'official' ? '官方' : '自定义'} showIcon={false} size="small" />
              <StatusTag status="default" text={`${record.content?.length || 0} 字`} showIcon={false} size="small" />
            </ChipWrap>
          </div>
        )
      },
    },
    {
      title: '绑定与变量',
      key: 'binding',
      width: 260,
      render: (_, record) => {
        const variables = parseVariables(record.variables)
        return (
          <div>
            <Text style={{ display: 'block', color: designTokens.text.tertiary, fontSize: 12, marginBottom: 8 }}>变量说明</Text>
            <ChipWrap>
              {variables.length > 0 ? variables.slice(0, 4).map((item) => <Text key={item} code>{`{{${item}}}`}</Text>) : <Text style={{ color: designTokens.text.quaternary, fontSize: 12 }}>未声明变量</Text>}
            </ChipWrap>
            <Text style={{ display: 'block', marginTop: 10, color: designTokens.text.secondary, fontSize: 12 }}>
              {record.promptKey ? '系统已直接绑定该模板。' : record.type === 'official' ? '官方候选模板。' : '用户自定义模板。'}
            </Text>
          </div>
        )
      },
    },
    {
      title: '状态',
      key: 'status',
      width: 220,
      render: (_, record) => (
        <Space direction="vertical" size={10} style={{ width: '100%' }}>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
            <Text style={{ color: designTokens.text.secondary, fontSize: 13 }}>启用状态</Text>
            <Switch checked={record.isActive} onChange={(checked) => void handleToggleActive(record, checked)} />
          </div>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
            <Text style={{ color: designTokens.text.secondary, fontSize: 13 }}>排序值</Text>
            <InputNumber min={0} size="small" value={record.sortOrder || 0} onChange={(value) => void handleSort(record, value)} style={{ width: 92 }} />
          </div>
          <ChipWrap>
            <StatusTag status={record.isActive ? 'ACTIVE' : 'INACTIVE'} showIcon={false} size="small" />
            {record.isDefault && <StatusTag status="warning" text="默认模板" showIcon={false} size="small" />}
          </ChipWrap>
        </Space>
      ),
    },
    {
      title: '调用',
      key: 'usage',
      width: 180,
      render: (_, record) => (
        <Space direction="vertical" size={6}>
          <Text style={{ color: designTokens.text.primary, fontWeight: 700 }}>调用 {record.usageCount || 0} 次</Text>
          <Text style={{ color: designTokens.text.secondary, fontSize: 12 }}>收藏 {record.favoriteCount || 0} 人</Text>
          <Text style={{ color: designTokens.text.tertiary, fontSize: 12 }}>更新 {record.updatedAt || record.createdAt || '-'}</Text>
        </Space>
      ),
    },
    {
      title: '操作',
      key: 'action',
      width: 240,
      fixed: 'right',
      render: (_, record) => {
        const scope = getScope(record)
        const canSetDefault = record.type === 'official' && (scope !== 'required' || ['chapter_outline', 'remove', 'review', 'inspiration_read', 'inspiration_consolidate', 'inspiration_outline'].includes(getEffectiveCategory(record))) && !record.isDefault
        const canDelete = scope !== 'required'
        return (
          <Space wrap size={6}>
            <ActionButton variant="primary" icon={scope === 'custom' ? <EyeOutlined /> : <EditOutlined />} onClick={() => openEdit(record)}>
              {scope === 'custom' ? '查看' : '编辑'}
            </ActionButton>
            <ActionButton variant={record.isDefault ? 'default' : 'warning'} icon={<StarFilled />} onClick={() => void handleSetDefault(record)} disabled={!canSetDefault}>
              默认
            </ActionButton>
            <ActionButton
              variant="danger"
              icon={<DeleteOutlined />}
              confirmTitle="确认删除模板"
              confirmDescription={`删除后无法恢复，确认删除「${record.name}」吗？`}
              onConfirm={() => void handleDelete(record)}
              disabled={!canDelete}
            >
              删除
            </ActionButton>
          </Space>
        )
      },
    },
  ]

  return (
    <PageContainer
      title="提示词模板治理台"
      description="先按系统绑定关系分层，再按业务分类、状态和变量细化管理。"
      icon={<FileTextOutlined />}
      breadcrumb={[{ title: '提示词模板' }]}
      extra={
        <Space size={10}>
          <Tooltip title="刷新数据">
            <Button icon={<ReloadOutlined />} onClick={() => void loadTemplates()} />
          </Tooltip>
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
            新建官方模板
          </Button>
        </Space>
      }
    >
      <Row gutter={[20, 20]}>
        <Col xs={24} sm={12} xl={6}><StatCard title="模板总数" value={templates.length} icon={<FileTextOutlined />} gradient={['#2563eb', '#60a5fa']} loading={loading} /></Col>
        <Col xs={24} sm={12} xl={6}><StatCard title="系统必需" value={requiredTemplates.length} icon={<KeyOutlined />} gradient={['#2563eb', '#3b82f6']} loading={loading} /></Col>
        <Col xs={24} sm={12} xl={6}><StatCard title="官方模板" value={officialTemplates.length} icon={<StarFilled />} gradient={['#7c3aed', '#8b5cf6']} loading={loading} /></Col>
        <Col xs={24} sm={12} xl={6}><StatCard title="用户自定义" value={customTemplates.length} icon={<ToolOutlined />} gradient={['#475569', '#64748b']} loading={loading} /></Col>
      </Row>

      <Card styles={{ body: { padding: 22 } }}>
        <Space direction="vertical" size={18} style={{ display: 'flex' }}>
          <div>
            <Text style={{ color: designTokens.text.primary, fontSize: 16, fontWeight: 700 }}>范围与筛选</Text>
            <Text style={{ display: 'block', marginTop: 6, color: designTokens.text.tertiary }}>
              当前筛出 {filteredTemplates.length} 条模板。系统必需模板优先排在最前面。
            </Text>
          </div>

          <ScopeGrid>
            {(Object.keys(SCOPE_META) as Array<Exclude<ScopeFilter, 'all'>>).map((scopeKey) => {
              const meta = SCOPE_META[scopeKey]
              const count = scopeKey === 'required' ? requiredTemplates.length : scopeKey === 'official' ? officialTemplates.length : customTemplates.length
              return (
                <ScopeButton key={scopeKey} $active={scopeFilter === scopeKey} $accent={meta.accent} $background={meta.background} onClick={() => setScopeFilter(scopeFilter === scopeKey ? 'all' : scopeKey)}>
                  <Space direction="vertical" size={8} style={{ display: 'flex' }}>
                    <Space align="center" size={8}>
                      {meta.icon}
                      <Text style={{ color: meta.accent, fontWeight: 700 }}>{meta.label}</Text>
                    </Space>
                    <Text style={{ color: designTokens.text.secondary }}>{meta.desc}</Text>
                    <Text style={{ color: meta.accent, fontSize: 24, fontWeight: 800 }}>{count}</Text>
                  </Space>
                </ScopeButton>
              )
            })}
          </ScopeGrid>

          <Space wrap size={12}>
            <Input
              allowClear
              prefix={<SearchOutlined style={{ color: designTokens.text.tertiary }} />}
              placeholder="搜索名称、描述、prompt_key、变量或内容"
              value={keyword}
              onChange={(event) => setKeyword(event.target.value)}
              style={{ width: 360 }}
            />
            <Segmented value={scopeFilter} onChange={(value) => setScopeFilter(value as ScopeFilter)} options={[{ label: '全部范围', value: 'all' }, { label: '系统必需', value: 'required' }, { label: '官方模板', value: 'official' }, { label: '用户自定义', value: 'custom' }]} />
            <Segmented value={statusFilter} onChange={(value) => setStatusFilter(value as StatusFilter)} options={[{ label: '全部状态', value: 'all' }, { label: '启用中', value: 'active' }, { label: '已停用', value: 'inactive' }]} />
            <Button icon={<EyeOutlined />} onClick={() => setHideDisabled((value) => !value)}>{hideDisabled ? '显示已禁用模板' : '隐藏已禁用模板'}</Button>
          </Space>

          <ChipWrap>
            <CategoryChip $active={categoryFilter === 'all'} $accent="#2563eb" $background="#eff6ff" onClick={() => setCategoryFilter('all')}>
              <AppstoreOutlined />
              全部分类
            </CategoryChip>
            {categories.map((category) => {
              const meta = getCategoryMeta(category)
              return (
                <CategoryChip key={category} $active={categoryFilter === category} $accent={meta.accent} $background={meta.background} onClick={() => setCategoryFilter(categoryFilter === category ? 'all' : category)}>
                  {meta.icon}
                  {meta.label}
                </CategoryChip>
              )
            })}
          </ChipWrap>
        </Space>
      </Card>

      <Card
        title="模板清单"
        extra={<Text style={{ color: designTokens.text.tertiary }}>优先治理真正被代码绑定的 prompt</Text>}
        styles={{ body: { padding: 0 } }}
      >
        <Table<Template>
          rowKey="id"
          loading={loading}
          columns={columns}
          dataSource={filteredTemplates}
          scroll={{ x: 1400 }}
          pagination={{ showSizeChanger: true, showQuickJumper: true, pageSizeOptions: ['10', '20', '50', '100'], showTotal: (total) => `共 ${total} 条模板` }}
          locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="当前筛选条件下没有模板" style={{ padding: '48px 0' }} /> }}
        />
      </Card>

      <Drawer
        title={editingTemplate ? '编辑提示词模板' : '新建官方模板'}
        width={820}
        open={drawerOpen}
        onClose={closeDrawer}
        destroyOnClose
        extra={<Space><Button onClick={closeDrawer}>取消</Button><Button type="primary" onClick={() => void handleSubmit()}>{editingTemplate ? '保存修改' : '创建模板'}</Button></Space>}
      >
        <Form form={form} layout="vertical" initialValues={{ isActive: true, sortOrder: 0, usageCount: 0 }}>
          <Block>
            <Alert
              type={editingScope === 'required' ? 'warning' : editingScope === 'official' ? 'info' : 'success'}
              showIcon
              message={editingScope === 'required' ? '这是系统必需模板' : editingScope === 'official' ? '这是官方模板' : '这是用户自定义模板'}
              description={editingScope === 'required' ? '修改内容会直接影响真实业务链路。现有 prompt_key 已锁定。' : editingScope === 'official' ? '官方模板适合做默认方案、备用版本和实验模板。' : '用户自定义模板更适合查看和排查，建议不要直接改造成系统模板。'}
            />
          </Block>

          <Block>
            <Space direction="vertical" size={14} style={{ display: 'flex' }}>
              <Text style={{ color: designTokens.text.primary, fontWeight: 700 }}>基本信息</Text>
              <Form.Item name="name" label="模板名称" rules={[{ required: true, message: '请输入模板名称' }]}><Input placeholder="例如：卷规划批量章纲 JSON 输出模板" /></Form.Item>
              <Form.Item name="category" label="业务分类" rules={[{ required: true, message: '请选择业务分类' }]}><Select style={{ width: '100%' }} options={['chapter_outline', 'inspiration_read', 'inspiration_consolidate', 'inspiration_outline', 'remove', 'remove_strong', 'remove_strong_review', 'review', 'system_chain', '创作设定·世界观', '创作设定·角色档案', '创作设定·爽点体系', '创作设定·第一卷蓝图', 'short_story', 'script', 'outline', 'volume', 'volume_split', 'writing', 'summary', 'agentic', 'editing'].map((category) => ({ label: getCategoryMeta(category).label, value: category }))} /></Form.Item>
              {editingCategory === 'remove_strong' && (
                <Alert type="info" showIcon message="AI 消痕 · 强力模式"
                  description="v5第一阶段重组句法、转成普通白话，清理空套话，保留事实与设定；每批12段只返回正文，段数异常自动逐段重试。第二阶段对照全文修错漏，保留通顺白话。" />
              )}
              {editingCategory === 'remove_strong_review' && (
                <Alert type="info" showIcon message="强力消痕 · 全文校对"
                  description={'v5对照 i/src/out（编号/原稿/初改稿）检查人名、设定、数字、动作和对白，清除残留空套话与重复，保留初稿通顺白话。仅输出修改段落：{"i":1,"out":"修订后的完整自然段"}，无修改输出 {"none":true}。不统一压缩，不合并或删除自然段。'} />
              )}
              {editingCategory.startsWith('inspiration_') && (
                <Alert type="info" showIcon message="自动使用本分类的默认官方模板"
                  description={editingCategory === 'inspiration_read'
                    ? '每章正文保存后独立调用，只提供该章完整正文；输出 candidates，最多三条，每条包含原文 evidence、expectation、possibilities、entities。'
                    : editingCategory === 'inspiration_consolidate'
                      ? '生成章纲前单独调用。输入候选、相关旧条目和近期真实账本证据，输出 actions 和 resolutions；不要整份改写灵感池。'
                      : '追加到章纲系统提示词，不额外调用模型。规定事实、世界观、灵感、卷蓝图的关系，以及每章 inspirationUses 的采用记录。'} />
              )}
              {editingCategory === 'volume_split' && (
                <Alert
                  type="info"
                  showIcon
                  message="拆分卷模板变量"
                  description="推荐使用 {{novel_title}}、{{outline_content}}、{{volume_count}}。历史模板里的 %s / %d 占位符也兼容。"
                />
              )}
              {['chapter_outline', 'remove', 'review'].includes(editingCategory) && (
                <Alert type="info" showIcon message="可在写作工作台选择，也可设为本分类默认模板"
                  description={editingCategory === 'chapter_outline'
                    ? '填写细纲规划要求即可，小说设定、卷蓝图、角色和历史章节会自动提供。输出需为 JSON 数组，每章包含 chapterInVolume、title、mainCharacters、unitPurpose 和恰好五条 plotPoints。新模板无需填写 Prompt Key。'
                    : '填写处理要求即可，原文与章节上下文会自动提供。消痕请要求只输出改写正文；审稿可使用 Markdown 输出问题与建议。新模板无需填写 Prompt Key。'} />
              )}
              <Form.Item name="description" label="模板说明"><Input.TextArea rows={3} placeholder="说明这个模板对应的业务步骤、作用范围和修改注意事项" /></Form.Item>
              <Form.Item name="remark" label="调用备注"><Input.TextArea rows={3} placeholder="说明实际调用入口、触发条件和当前是否属于兼容链路" /></Form.Item>
            </Space>
          </Block>

          <Block>
            <Space direction="vertical" size={14} style={{ display: 'flex' }}>
              <Text style={{ color: designTokens.text.primary, fontWeight: 700 }}>系统绑定与变量</Text>
              <Form.Item name="promptKey" label="Prompt Key" extra={promptKeyLocked ? '当前模板已绑定系统或不是官方模板，后台默认锁定 prompt_key。' : '留空表示普通官方模板；填写后表示系统按该 key 直接调用。'}>
                <Input disabled={promptKeyLocked} placeholder="例如：volume.chapter_outline.batch.json" suffix={<KeyOutlined style={{ color: designTokens.text.quaternary }} />} />
              </Form.Item>
              <Form.Item name="variables" label="变量说明" extra="支持英文逗号、中文逗号或换行分隔，例如 chapter_title, chapter_content, plot_structure">
                <Input.TextArea rows={3} placeholder="输入模板变量列表" />
              </Form.Item>
              <ChipWrap>
                {variablePreview.length > 0 ? variablePreview.map((item) => <Text key={item} code>{`{{${item}}}`}</Text>) : <Text style={{ color: designTokens.text.quaternary }}>未声明变量</Text>}
              </ChipWrap>
            </Space>
          </Block>

          <Block>
            <Space direction="vertical" size={14} style={{ display: 'flex' }}>
              <Text style={{ color: designTokens.text.primary, fontWeight: 700 }}>启用与排序</Text>
              <Form.Item name="isActive" label="是否启用" valuePropName="checked"><Switch checkedChildren="启用" unCheckedChildren="停用" /></Form.Item>
              {editingTemplate && <Form.Item name="usageCount" label="调用次数"><InputNumber min={0} precision={0} style={{ width: '100%' }} /></Form.Item>}
              <Form.Item name="sortOrder" label="排序值"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
            </Space>
          </Block>

          <Block>
            <Text style={{ display: 'block', color: designTokens.text.primary, fontWeight: 700, marginBottom: 14 }}>模板内容</Text>
            <Form.Item name="content" label="Prompt 内容" rules={[{ required: true, message: '请输入模板内容' }]} extra="系统运行时会替换 {{variable_name}} 形式的占位符。">
              <Input.TextArea rows={18} showCount placeholder="请输入完整提示词模板内容" style={{ fontFamily: 'var(--font-mono)', lineHeight: 1.7 }} />
            </Form.Item>
          </Block>
        </Form>
      </Drawer>
    </PageContainer>
  )
}

export default TemplateList
