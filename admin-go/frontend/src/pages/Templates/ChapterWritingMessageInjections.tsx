import { useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Alert,
  Button,
  Card,
  Col,
  Empty,
  Input,
  InputNumber,
  Row,
  Select,
  Space,
  Statistic,
  Switch,
  Tag,
  Typography,
  message,
} from 'antd'
import {
  ArrowDownOutlined,
  ArrowUpOutlined,
  CodeOutlined,
  DatabaseOutlined,
  PlusOutlined,
  ReloadOutlined,
  SaveOutlined,
  SettingOutlined,
  DeleteOutlined,
} from '@ant-design/icons'
import styled from '@emotion/styled'
import { PageContainer } from '@/components'
import { adminTemplateService } from '@/services/adminTemplateService'
import type { Template } from '@/types'
import { designTokens } from '@/theme'

const { Text } = Typography
const { TextArea } = Input

const PROMPT_KEY = 'agentic.chapter_writing.message_injections'
const TEMPLATE_NAME = '章节写作消息插入规则'
const TEMPLATE_DESCRIPTION = '用于在章节写作链中按指定位置插入额外消息的 JSON 数组配置。'
const TEMPLATE_VARIABLES = 'enabled, position, role, sortOrder, name, content, novel_title, chapter_number, outline_context_mode, volume_title, volume_number, volume_chapter_range, current_chapter_outline, user_adjustment, core_settings'
const TEMPLATE_CATEGORY = 'system_chain'
const TEMPLATE_SORT_ORDER = 545

type InjectionRole = 'system' | 'user' | 'assistant'
type TemplateState = 'missing' | 'empty' | 'ready' | 'invalid'

interface InjectionRule {
  enabled: boolean
  position: string
  role: InjectionRole
  sortOrder: number
  name: string
  content: string
}

interface PositionMeta {
  value: string
  label: string
  description: string
}

interface TimelineEntry {
  key: string
  title: string
  description: string
  promptKeys?: string[]
  position?: string
  kind: 'context' | 'slot'
}

const POSITION_OPTIONS: PositionMeta[] = [
  { value: 'after_outline_context', label: '大纲后', description: '整体大纲或核心设定上下文之后。' },
  { value: 'after_volume_blueprint', label: '卷蓝图后', description: '当前卷蓝图插入完成后。' },
  { value: 'after_recent_chapters', label: '最近章节后', description: '最近章节摘要和正文上下文之后。' },
  { value: 'after_character_context', label: '角色上下文后', description: '角色、关系图、图谱和参考资料之后。' },
  { value: 'before_writing_requirements', label: '正文要求前', description: '写作要求消息之前。' },
  { value: 'after_writing_requirements', label: '正文要求后', description: '写作要求消息之后。' },
  { value: 'after_system_prompt', label: '系统提示词后', description: '系统提示词包裹消息之后。' },
  { value: 'after_chapter_outline', label: '本章细纲后', description: '当前章节细纲消息之后。' },
  { value: 'after_intent', label: '创作方向后', description: '本章创作方向消息之后。' },
  { value: 'after_task_description', label: '任务说明后', description: '开始写第 N 章的任务说明之后。' },
  { value: 'after_word_count_limit', label: '字数限制后', description: '字数范围限制消息之后。' },
  { value: 'after_user_adjustment', label: '用户附加要求后', description: '作者临时要求消息之后。' },
  { value: 'final', label: '最终尾部', description: '所有消息拼装完后，追加到最末尾。' },
]

const ROLE_OPTIONS: Array<{ value: InjectionRole; label: string; description: string }> = [
  { value: 'system', label: 'system', description: '最高优先级约束，适合规则和硬约束。' },
  { value: 'user', label: 'user', description: '像补充需求，适合明确额外要求。' },
  { value: 'assistant', label: 'assistant', description: '模拟已有上下文，不建议常用。' },
]

const VARIABLE_TAGS = [
  'novel_title',
  'chapter_number',
  'outline_context_mode',
  'volume_title',
  'volume_number',
  'volume_chapter_range',
  'current_chapter_outline',
  'user_adjustment',
  'core_settings',
]

const POSITION_RANK = new Map(POSITION_OPTIONS.map((item, index) => [item.value, index]))

const CHAIN_TIMELINE: TimelineEntry[] = [
  {
    key: 'outline_context',
    kind: 'context',
    title: '整体大纲 / 核心设定',
    description: '先拼大纲上下文。根据模式不同，会走整体大纲或核心设定固定模板。',
    promptKeys: ['agentic.chapter_writing.outline_context', 'agentic.chapter_writing.core_settings_context'],
  },
  { key: 'after_outline_context', kind: 'slot', title: '插入点：大纲后', description: '紧跟大纲上下文后执行。', position: 'after_outline_context' },
  {
    key: 'volume_blueprint',
    kind: 'context',
    title: '当前卷蓝图',
    description: '再拼当前卷蓝图固定消息。',
    promptKeys: ['agentic.chapter_writing.volume_blueprint'],
  },
  { key: 'after_volume_blueprint', kind: 'slot', title: '插入点：卷蓝图后', description: '紧跟卷蓝图后执行。', position: 'after_volume_blueprint' },
  { key: 'recent_chapters', kind: 'context', title: '最近章节上下文', description: '这里会拼卷内人物卡、最近章节摘要和正文上下文。' },
  { key: 'after_recent_chapters', kind: 'slot', title: '插入点：最近章节后', description: '紧跟最近章节上下文后执行。', position: 'after_recent_chapters' },
  {
    key: 'character_context',
    kind: 'context',
    title: '角色 / 图谱 / 参考资料',
    description: '这里会拼角色信息、关系图、图谱上下文和用户参考资料。',
    promptKeys: ['agentic.chapter_writing.user_references'],
  },
  { key: 'after_character_context', kind: 'slot', title: '插入点：角色上下文后', description: '紧跟角色相关上下文后执行。', position: 'after_character_context' },
  { key: 'before_writing_requirements', kind: 'slot', title: '插入点：正文要求前', description: '这是唯一插在固定消息前面的插入点。', position: 'before_writing_requirements' },
  {
    key: 'writing_requirements',
    kind: 'context',
    title: '正文写作要求',
    description: '这里是固定写作要求消息。',
    promptKeys: ['agentic.chapter_writing.writing_requirements'],
  },
  { key: 'after_writing_requirements', kind: 'slot', title: '插入点：正文要求后', description: '紧跟正文写作要求后执行。', position: 'after_writing_requirements' },
  {
    key: 'system_prompt',
    kind: 'context',
    title: '系统提示词包裹',
    description: '这里会拼默认系统提示词，再用 envelope 包裹成正式消息。',
    promptKeys: ['agentic.chapter_writing.default', 'agentic.chapter_writing.system_prompt_envelope'],
  },
  { key: 'after_system_prompt', kind: 'slot', title: '插入点：系统提示词后', description: '紧跟系统提示词消息后执行。', position: 'after_system_prompt' },
  {
    key: 'chapter_outline',
    kind: 'context',
    title: '当前章节细纲',
    description: '如果当前章节已有细纲，这里会把细纲消息塞进主链。',
    promptKeys: ['agentic.chapter_writing.chapter_outline'],
  },
  { key: 'after_chapter_outline', kind: 'slot', title: '插入点：本章细纲后', description: '紧跟当前章节细纲后执行。', position: 'after_chapter_outline' },
  {
    key: 'intent',
    kind: 'context',
    title: '本章创作方向',
    description: '当没有当前章节细纲时，这里会补一条创作方向消息。',
    promptKeys: ['agentic.chapter_writing.intent_direction'],
  },
  { key: 'after_intent', kind: 'slot', title: '插入点：创作方向后', description: '紧跟创作方向消息后执行。', position: 'after_intent' },
  {
    key: 'task_description',
    kind: 'context',
    title: '任务说明',
    description: '“开始写第 N 章”这条任务说明固定在这里。',
    promptKeys: ['agentic.chapter_writing.task_description.simple'],
  },
  { key: 'after_task_description', kind: 'slot', title: '插入点：任务说明后', description: '紧跟任务说明后执行。', position: 'after_task_description' },
  {
    key: 'word_count_limit',
    kind: 'context',
    title: '字数限制',
    description: '这里是固定的章节字数要求消息。',
    promptKeys: ['agentic.chapter_writing.word_count.simple'],
  },
  { key: 'after_word_count_limit', kind: 'slot', title: '插入点：字数限制后', description: '紧跟字数限制后执行。', position: 'after_word_count_limit' },
  {
    key: 'user_adjustment',
    kind: 'context',
    title: '用户附加要求',
    description: '如果作者临时补了要求，会在这里进入主链。',
    promptKeys: ['agentic.chapter_writing.user_adjustment'],
  },
  { key: 'after_user_adjustment', kind: 'slot', title: '插入点：用户附加要求后', description: '紧跟用户附加要求后执行。', position: 'after_user_adjustment' },
  { key: 'final', kind: 'slot', title: '插入点：最终尾部', description: '所有固定消息拼完后，最后再追加这里的规则。', position: 'final' },
]

const GridCard = styled(Card)`
  border-radius: ${designTokens.radii.xl};
  border-color: rgba(37, 99, 235, 0.14);
`

const HeroCard = styled(Card)`
  border-radius: ${designTokens.radii.xl};
  border-color: rgba(37, 99, 235, 0.14);
  background:
    radial-gradient(circle at right top, rgba(37, 99, 235, 0.16), transparent 28%),
    linear-gradient(135deg, rgba(255, 255, 255, 0.98) 0%, rgba(248, 250, 252, 0.96) 100%);
`

const TimelineGrid = styled.div`
  display: grid;
  gap: 12px;
`

const RuleCard = styled(Card)`
  border-radius: ${designTokens.radii.lg};

  .ant-card-head {
    border-bottom-color: ${designTokens.surfaces.borderSubtle};
  }
`

const RuleList = styled.div`
  display: grid;
  gap: 16px;
`

const VariableWrap = styled.div`
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
`

const HelperGrid = styled.div`
  display: grid;
  gap: 12px;
`

function emptyRule(sortOrder = 100): InjectionRule {
  return {
    enabled: true,
    position: 'after_system_prompt',
    role: 'user',
    sortOrder,
    name: '',
    content: '',
  }
}

function readTemplates(response: { records?: Template[]; content?: Template[]; data?: Template[] }) {
  if (Array.isArray(response)) return response
  if (Array.isArray(response?.records)) return response.records
  if (Array.isArray(response?.content)) return response.content
  if (Array.isArray(response?.data)) return response.data
  return []
}

function orderRules(rules: InjectionRule[]) {
  return [...rules].sort((left, right) => {
    const positionRank = (POSITION_RANK.get(left.position) ?? POSITION_OPTIONS.length) - (POSITION_RANK.get(right.position) ?? POSITION_OPTIONS.length)
    if (positionRank !== 0) return positionRank
    return left.sortOrder - right.sortOrder
  })
}

function buildStarterRules() {
  return orderRules([
    {
      enabled: false,
      position: 'after_system_prompt',
      role: 'user',
      sortOrder: 100,
      name: '系统提示词后补一条额外要求',
      content: '你正在创作《{{novel_title}}》第{{chapter_number}}章。开篇前三段直接进入冲突，不要先做背景铺陈。',
    },
    {
      enabled: false,
      position: 'after_task_description',
      role: 'system',
      sortOrder: 200,
      name: '任务说明后补一条硬约束',
      content: '本章必须保持当前卷《{{volume_title}}》的目标，不允许提前兑现后文的大反转。',
    },
  ])
}

function getPromptTagColor(template?: Template) {
  if (!template) return 'default'
  if (!String(template.content || '').trim()) return 'gold'
  return template.isActive ? 'green' : 'default'
}

function normalizeRule(input: Partial<InjectionRule> | null | undefined): InjectionRule {
  const role = String(input?.role || 'system').trim().toLowerCase()
  return {
    enabled: Boolean(input?.enabled),
    position: String(input?.position || 'after_system_prompt').trim() || 'after_system_prompt',
    role: (ROLE_OPTIONS.some((item) => item.value === role as InjectionRole) ? role : 'system') as InjectionRole,
    sortOrder: Number.isFinite(Number(input?.sortOrder)) ? Number(input?.sortOrder) : 0,
    name: String(input?.name || '').trim(),
    content: String(input?.content || ''),
  }
}

function parseRules(raw: string): InjectionRule[] {
  const trimmed = String(raw || '').trim()
  if (!trimmed) return []

  const parsed = JSON.parse(trimmed) as unknown
  let source: unknown[] = []
  if (Array.isArray(parsed)) {
    source = parsed
  } else if (parsed && typeof parsed === 'object') {
    const record = parsed as { rules?: unknown[]; messages?: unknown[] }
    if (Array.isArray(record.rules)) source = record.rules
    else if (Array.isArray(record.messages)) source = record.messages
  }

  if (!Array.isArray(source)) return []
  return orderRules(source.map((item, index) => normalizeRule({ ...(typeof item === 'object' && item ? item : {}), sortOrder: (item as InjectionRule | undefined)?.sortOrder ?? index * 100 })))
}

function stringifyRules(rules: InjectionRule[]) {
  return JSON.stringify(
    orderRules(rules).map((rule) => ({
      enabled: rule.enabled,
      position: rule.position,
      role: rule.role,
      sortOrder: rule.sortOrder,
      name: rule.name.trim(),
      content: rule.content,
    })),
    null,
    2,
  )
}

const ChapterWritingMessageInjections = () => {
  const navigate = useNavigate()
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [template, setTemplate] = useState<Template | null>(null)
  const [relatedTemplates, setRelatedTemplates] = useState<Template[]>([])
  const [rules, setRules] = useState<InjectionRule[]>([])
  const [rawContent, setRawContent] = useState('')
  const [parseError, setParseError] = useState('')
  const [templateState, setTemplateState] = useState<TemplateState>('missing')

  const enabledCount = useMemo(() => rules.filter((item) => item.enabled).length, [rules])
  const slotCountMap = useMemo(() => {
    const record = new Map<string, { total: number; enabled: number }>()
    POSITION_OPTIONS.forEach((item) => record.set(item.value, { total: 0, enabled: 0 }))
    rules.forEach((rule) => {
      const current = record.get(rule.position) || { total: 0, enabled: 0 }
      current.total += 1
      if (rule.enabled) current.enabled += 1
      record.set(rule.position, current)
    })
    return record
  }, [rules])
  const relatedTemplateMap = useMemo(() => {
    const record = new Map<string, Template>()
    relatedTemplates.forEach((item) => {
      const key = String(item.promptKey || '').trim()
      if (key) record.set(key, item)
    })
    return record
  }, [relatedTemplates])

  const syncRules = (nextRules: InjectionRule[]) => {
    const ordered = orderRules(nextRules)
    setRules(ordered)
    setRawContent(stringifyRules(ordered))
    setParseError('')
  }

  const loadTemplate = async () => {
    setLoading(true)
    try {
      const response = await adminTemplateService.getTemplates({ page: 1, size: 1000, scope: 'required' })
      const templates = readTemplates(response as { records?: Template[]; content?: Template[]; data?: Template[] })
      setRelatedTemplates(templates)
      const matched = templates.find((item) => (item.promptKey || '').trim() === PROMPT_KEY) || null
      setTemplate(matched)

      if (!matched) {
        setTemplateState('missing')
        setRules([])
        setRawContent('')
        setParseError('')
        return
      }

      if (!String(matched.content || '').trim()) {
        setTemplateState('empty')
        setRules([])
        setRawContent('')
        setParseError('')
        return
      }

      try {
        const parsedRules = parseRules(matched.content)
        setTemplateState('ready')
        setRules(parsedRules)
        setRawContent(stringifyRules(parsedRules))
        setParseError('')
      } catch {
        setTemplateState('invalid')
        setRules([])
        setRawContent(matched.content || '')
        setParseError('当前数据库里的 content 不是可识别的规则列表。你可以直接在下方 JSON 区修正，或者点“填充示例规则”。')
      }
    } catch (error) {
      console.error(error)
      message.error('加载章节写作消息插入配置失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void loadTemplate()
  }, [])

  const updateRule = (index: number, patch: Partial<InjectionRule>) => {
    const nextRules = rules.map((rule, current) => (current === index ? normalizeRule({ ...rule, ...patch }) : rule))
    syncRules(nextRules)
  }

  const addRule = () => {
    const sortOrder = rules.length > 0 ? Math.max(...rules.map((item) => item.sortOrder || 0)) + 100 : 100
    syncRules([...rules, emptyRule(sortOrder)])
  }

  const removeRule = (index: number) => {
    const nextRules = rules.filter((_, current) => current !== index)
    syncRules(nextRules)
  }

  const moveRule = (index: number, direction: -1 | 1) => {
    const target = index + direction
    if (target < 0 || target >= rules.length) return
    const nextRules = [...rules]
    ;[nextRules[index], nextRules[target]] = [nextRules[target], nextRules[index]]
    syncRules(nextRules)
  }

  const resetStructuredRules = () => {
    syncRules(buildStarterRules())
  }

  const fillStarterRules = () => {
    syncRules(buildStarterRules())
  }

  const saveTemplate = async () => {
    setSaving(true)
    try {
      let nextRules = rules
      if (parseError) {
        nextRules = parseRules(rawContent)
        setRules(nextRules)
        setParseError('')
      }

      if (nextRules.length === 0) {
        message.warning('至少新增一条规则再保存，否则这里不会有任何插入内容。')
        return
      }

      const content = stringifyRules(nextRules)
      const payload: Partial<Template> = {
        name: template?.name || TEMPLATE_NAME,
        category: TEMPLATE_CATEGORY,
        description: template?.description || TEMPLATE_DESCRIPTION,
        content,
        type: 'official',
        promptKey: PROMPT_KEY,
        variables: template?.variables || TEMPLATE_VARIABLES,
        isActive: template?.isActive ?? true,
        sortOrder: template?.sortOrder ?? TEMPLATE_SORT_ORDER,
        usageCount: template?.usageCount ?? 0,
      }

      if (template?.id) {
        await adminTemplateService.updateTemplate(template.id, payload)
      } else {
        await adminTemplateService.createTemplate(payload)
      }

      message.success('章节写作消息插入配置已保存')
      await loadTemplate()
    } catch (error) {
      console.error(error)
      message.error('保存失败，请检查规则内容或 JSON 结构')
    } finally {
      setSaving(false)
    }
  }

  return (
    <PageContainer
      title="章节消息插入"
      description="这页只管理 `agentic.chapter_writing.message_injections`。上面先看代码真实执行顺序，下面再配每个插入点的规则。"
      icon={<SettingOutlined />}
      breadcrumb={[
        { title: '模板管理', path: '/templates' },
        { title: '章节消息插入' },
      ]}
      extra={
        <Space wrap>
          <Button icon={<ReloadOutlined />} onClick={() => void loadTemplate()} loading={loading}>
            刷新
          </Button>
          <Button icon={<PlusOutlined />} onClick={addRule}>
            新增规则
          </Button>
          <Button onClick={fillStarterRules}>填充示例规则</Button>
          <Button type="primary" icon={<SaveOutlined />} onClick={() => void saveTemplate()} loading={saving}>
            保存配置
          </Button>
        </Space>
      }
    >
      <Row gutter={[16, 16]}>
        <Col xs={24}>
          <HeroCard loading={loading}>
            <Space direction="vertical" size={14} style={{ display: 'flex' }}>
              <Alert
                type="info"
                showIcon
                message="先说清楚这个页面是干什么的"
                description="这页改的是“插入消息”，不是把整条固定主链都改掉。固定主链本身的 prompt_key 也已经列在下方“代码真实执行顺序”里，你可以去模板管理里按 prompt_key 搜索后修改。"
                action={
                  <Button size="small" onClick={() => navigate('/templates')}>
                    去模板管理
                  </Button>
                }
              />
              {templateState === 'missing' ? (
                <Alert
                  type="warning"
                  showIcon
                  message="数据库里还没有这条插入配置"
                  description="如果你只更新了前端，或者 SQL 没有插入 `agentic.chapter_writing.message_injections` 这条 prompt_key，就会是这个状态。第一次保存时后台会自动创建。"
                />
              ) : null}
              {templateState === 'empty' ? (
                <Alert
                  type="warning"
                  showIcon
                  message="SQL 已导入占位模板，但 content 还是空"
                  description="这就是你执行 SQL 后“啥都没看到”的原因。当前数据库里只有这条 prompt_key 的壳，没有任何规则内容，所以运行时不会插入任何消息。"
                />
              ) : null}
              {templateState === 'invalid' ? (
                <Alert type="error" showIcon message="数据库里的规则 JSON 结构不对" description={parseError} />
              ) : null}
              {templateState === 'ready' && enabledCount === 0 ? (
                <Alert
                  type="warning"
                  showIcon
                  message="数据库里有规则，但全部是停用状态"
                  description="规则存在不代表会生效，只有 `enabled = true` 的规则才会插进消息链。"
                />
              ) : null}
              <Space wrap size={8}>
                <Tag color="blue">{PROMPT_KEY}</Tag>
                <Tag color={templateState === 'ready' ? 'green' : templateState === 'invalid' ? 'red' : 'gold'}>
                  {templateState === 'missing'
                    ? '数据库未创建'
                    : templateState === 'empty'
                      ? '数据库已创建但 content 为空'
                      : templateState === 'invalid'
                        ? '数据库 JSON 无法解析'
                        : '数据库已加载'}
                </Tag>
                {template ? <Tag>模板 ID: {template.id}</Tag> : null}
                {template?.updatedAt ? <Tag>最近更新: {template.updatedAt}</Tag> : null}
              </Space>
            </Space>
          </HeroCard>
        </Col>
        <Col xs={24} md={6}>
          <GridCard loading={loading}>
            <Statistic title="代码顺序节点" value={CHAIN_TIMELINE.length} />
          </GridCard>
        </Col>
        <Col xs={24} md={6}>
          <GridCard loading={loading}>
            <Statistic title="规则总数" value={rules.length} />
          </GridCard>
        </Col>
        <Col xs={24} md={6}>
          <GridCard loading={loading}>
            <Statistic title="已启用规则" value={enabledCount} />
          </GridCard>
        </Col>
        <Col xs={24} md={6}>
          <GridCard loading={loading}>
            <Statistic
              title="数据库状态"
              value={
                templateState === 'missing'
                  ? '未创建'
                  : templateState === 'empty'
                    ? '空配置'
                    : templateState === 'invalid'
                      ? '待修复'
                      : '正常'
              }
              valueStyle={{ fontSize: 22 }}
            />
          </GridCard>
        </Col>
      </Row>

      <GridCard title="代码真实执行顺序" extra={<Tag icon={<CodeOutlined />}>和 `buildMessagesFromIntent` 顺序一致</Tag>}>
        <TimelineGrid>
          {CHAIN_TIMELINE.map((item, index) => {
            const slotStats = item.position ? slotCountMap.get(item.position) : null
            return (
              <Card
                key={item.key}
                size="small"
                title={
                  <Space wrap>
                    <Tag color={item.kind === 'slot' ? 'blue' : 'default'}>{index + 1}</Tag>
                    <Text strong>{item.title}</Text>
                    {item.position ? <Tag>{item.position}</Tag> : null}
                  </Space>
                }
              >
                <Space direction="vertical" size={8} style={{ display: 'flex' }}>
                  <Text type="secondary">{item.description}</Text>
                  {item.position ? (
                    <Space wrap size={8}>
                      <Tag color={slotStats && slotStats.total > 0 ? 'blue' : 'default'}>规则 {slotStats?.total ?? 0} 条</Tag>
                      <Tag color={slotStats && slotStats.enabled > 0 ? 'green' : 'default'}>启用 {slotStats?.enabled ?? 0} 条</Tag>
                    </Space>
                  ) : null}
                  {item.promptKeys && item.promptKeys.length > 0 ? (
                    <Space wrap size={8}>
                      {item.promptKeys.map((promptKey) => (
                        <Tag key={promptKey} color={getPromptTagColor(relatedTemplateMap.get(promptKey))}>
                          {promptKey}
                          {relatedTemplateMap.get(promptKey)
                            ? String(relatedTemplateMap.get(promptKey)?.content || '').trim()
                              ? ' · 已入库'
                              : ' · 空内容'
                            : ' · 未入库'}
                        </Tag>
                      ))}
                    </Space>
                  ) : null}
                </Space>
              </Card>
            )
          })}
        </TimelineGrid>
      </GridCard>

      <GridCard title="可插入位置" extra={<Tag icon={<DatabaseOutlined />}>这里只改插入规则</Tag>}>
        <Space direction="vertical" size={14} style={{ display: 'flex' }}>
          <Alert
            type="info"
            showIcon
            message="使用方式"
            description="启用后，规则会按 position 和 sortOrder 插到章节写作消息链里。system 适合硬约束，user 适合补充要求。变量写成 {{chapter_number}} 这种形式，运行时会自动替换。"
          />
          <VariableWrap>
            {VARIABLE_TAGS.map((item) => (
              <Tag key={item}>{`{{${item}}}`}</Tag>
            ))}
          </VariableWrap>
          <HelperGrid>
            {POSITION_OPTIONS.map((item) => (
              <Alert key={item.value} type="success" showIcon message={item.label} description={`${item.value}：${item.description}`} />
            ))}
          </HelperGrid>
        </Space>
      </GridCard>

      <GridCard title="结构化规则">
        {parseError ? (
          <Alert
            type="error"
            showIcon
            message="当前配置无法结构化展示"
            description={parseError}
            action={
              <Button size="small" onClick={resetStructuredRules}>
                填充示例规则
              </Button>
            }
          />
        ) : null}

        {!parseError && rules.length === 0 ? (
          <Empty description="当前没有规则。可以先点“填充示例规则”，也可以直接新增你自己的规则。" />
        ) : null}

        {!parseError && rules.length > 0 ? (
          <RuleList>
            {rules.map((rule, index) => {
              const positionMeta = POSITION_OPTIONS.find((item) => item.value === rule.position)
              return (
                <RuleCard
                  key={`${index}-${rule.sortOrder}`}
                  title={
                    <Space wrap>
                      <Text strong>{rule.name || `规则 ${index + 1}`}</Text>
                      <Tag color={rule.enabled ? 'green' : 'default'}>{rule.enabled ? '启用' : '停用'}</Tag>
                      <Tag>{positionMeta?.label || rule.position}</Tag>
                      <Tag>{rule.role}</Tag>
                    </Space>
                  }
                  extra={
                    <Space size={4}>
                      <Button icon={<ArrowUpOutlined />} size="small" onClick={() => moveRule(index, -1)} disabled={index === 0} />
                      <Button icon={<ArrowDownOutlined />} size="small" onClick={() => moveRule(index, 1)} disabled={index === rules.length - 1} />
                      <Button danger icon={<DeleteOutlined />} size="small" onClick={() => removeRule(index)} />
                    </Space>
                  }
                >
                  <Row gutter={[16, 16]}>
                    <Col xs={24} md={6}>
                      <Text type="secondary">启用状态</Text>
                      <div style={{ marginTop: 8 }}>
                        <Switch checked={rule.enabled} onChange={(checked) => updateRule(index, { enabled: checked })} checkedChildren="启用" unCheckedChildren="停用" />
                      </div>
                    </Col>
                    <Col xs={24} md={8}>
                      <Text type="secondary">插入位置</Text>
                      <Select
                        style={{ width: '100%', marginTop: 8 }}
                        value={rule.position}
                        options={POSITION_OPTIONS.map((item) => ({ value: item.value, label: `${item.label} · ${item.value}` }))}
                        onChange={(value) => updateRule(index, { position: value })}
                      />
                    </Col>
                    <Col xs={24} md={5}>
                      <Text type="secondary">消息角色</Text>
                      <Select
                        style={{ width: '100%', marginTop: 8 }}
                        value={rule.role}
                        options={ROLE_OPTIONS.map((item) => ({ value: item.value, label: item.label }))}
                        onChange={(value) => updateRule(index, { role: value })}
                      />
                    </Col>
                    <Col xs={24} md={5}>
                      <Text type="secondary">排序值</Text>
                      <InputNumber
                        min={0}
                        step={10}
                        style={{ width: '100%', marginTop: 8 }}
                        value={rule.sortOrder}
                        onChange={(value) => updateRule(index, { sortOrder: Number(value || 0) })}
                      />
                    </Col>
                    <Col xs={24}>
                      <Text type="secondary">规则名称</Text>
                      <Input style={{ marginTop: 8 }} value={rule.name} placeholder="给这条规则起一个后台能看懂的名字" onChange={(event) => updateRule(index, { name: event.target.value })} />
                    </Col>
                    <Col xs={24}>
                      <Text type="secondary">插入内容</Text>
                      <TextArea
                        rows={6}
                        style={{ marginTop: 8 }}
                        value={rule.content}
                        placeholder="这里填最终要插进消息链的文本，可以使用 {{chapter_number}} 之类变量。"
                        onChange={(event) => updateRule(index, { content: event.target.value })}
                      />
                      <div style={{ marginTop: 8 }}>
                        <Text type="secondary">{positionMeta?.description}</Text>
                      </div>
                    </Col>
                  </Row>
                </RuleCard>
              )
            })}
          </RuleList>
        ) : null}
      </GridCard>

      <GridCard title="高级 JSON">
        <Space direction="vertical" size={12} style={{ display: 'flex' }}>
          <Text type="secondary">结构化界面会实时同步到下面这段 JSON。只有在修复历史坏配置时，才建议直接编辑这里。</Text>
          <TextArea
            rows={16}
            value={rawContent}
            placeholder="这里显示最终会保存到 prompt_templates.content 的 JSON 数组。"
            onChange={(event) => {
              setRawContent(event.target.value)
              try {
                const nextRules = parseRules(event.target.value)
                setRules(nextRules)
                setParseError('')
              } catch {
                setParseError('当前 JSON 还不能被结构化解析，保存前请修正。')
              }
            }}
            style={{ fontFamily: 'var(--font-mono)', lineHeight: 1.7 }}
          />
          {parseError ? <Alert type="error" showIcon message={parseError} /> : null}
        </Space>
      </GridCard>
    </PageContainer>
  )
}

export default ChapterWritingMessageInjections
