import React, { useEffect, useMemo, useState } from 'react'
import {
  Alert,
  Button,
  Card,
  Drawer,
  Empty,
  Form,
  Input,
  Modal,
  Select,
  Space,
  Switch,
  Tag,
  Typography,
  message,
} from 'antd'
import {
  ControlOutlined,
  DeleteOutlined,
  EditOutlined,
  PlusOutlined,
  RobotOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons'
import agentSkillService, { AgentSkill, AgentSkillUpsertPayload } from '@/services/agentSkillService'
import { getUserCustomTemplates, type PromptTemplate } from '@/services/promptTemplateService'
import './AgentSkillCenterPage.css'

const { Paragraph, Text } = Typography
const { TextArea } = Input

const CATEGORY_OPTIONS = [
  { label: '正文写作', value: 'writing' },
  { label: '诊断分析', value: 'analysis' },
  { label: '规划大纲', value: 'outline' },
  { label: '润色修复', value: 'editing' },
]

const AgentSkillCenterPage: React.FC = () => {
  const [skills, setSkills] = useState<AgentSkill[]>([])
  const [templates, setTemplates] = useState<PromptTemplate[]>([])
  const [loading, setLoading] = useState(false)
  const [drawerVisible, setDrawerVisible] = useState(false)
  const [draftVisible, setDraftVisible] = useState(false)
  const [editingSkill, setEditingSkill] = useState<AgentSkill | null>(null)
  const [draftIdea, setDraftIdea] = useState('')
  const [saving, setSaving] = useState(false)
  const [drafting, setDrafting] = useState(false)
  const [form] = Form.useForm()

  const systemSkills = useMemo(() => skills.filter((item) => item.scope !== 'user'), [skills])
  const userSkills = useMemo(() => skills.filter((item) => item.scope === 'user'), [skills])

  const loadData = async () => {
    setLoading(true)
    try {
      const [skillList, templateList] = await Promise.all([
        agentSkillService.list(),
        getUserCustomTemplates('chapter'),
      ])
      setSkills(skillList)
      setTemplates(templateList)
    } catch (error) {
      console.error(error)
      message.error('加载 Skill 中心失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void loadData()
  }, [])

  const openCreate = () => {
    setEditingSkill(null)
    form.resetFields()
    form.setFieldsValue({
      category: 'writing',
      enabled: true,
      manualOnly: false,
      triggerKeywordsText: '',
      toolPreferencesText: '',
      configJson: JSON.stringify(
        {
          goal: '',
          recommendedModules: [],
          defaultActions: [],
          qualityChecks: [],
        },
        null,
        2
      ),
    })
    setDrawerVisible(true)
  }

  const openEdit = (skill: AgentSkill) => {
    setEditingSkill(skill)
    form.setFieldsValue({
      name: skill.name,
      slug: skill.slug,
      description: skill.description,
      category: skill.category,
      promptTemplateId: skill.promptTemplateId ?? undefined,
      enabled: skill.enabled,
      manualOnly: skill.manualOnly,
      triggerKeywordsText: skill.triggerKeywords.join(', '),
      toolPreferencesText: skill.toolPreferences.join(', '),
      configJson: JSON.stringify(skill.config || {}, null, 2),
    })
    setDrawerVisible(true)
  }

  const closeDrawer = () => {
    setDrawerVisible(false)
    setEditingSkill(null)
    form.resetFields()
  }

  const parsePayload = async (): Promise<AgentSkillUpsertPayload> => {
    const values = await form.validateFields()
    let config: Record<string, any> = {}
    try {
      config = values.configJson ? JSON.parse(values.configJson) : {}
    } catch (error) {
      throw new Error('配置 JSON 格式错误')
    }

    return {
      name: values.name,
      slug: values.slug,
      description: values.description,
      category: values.category,
      promptTemplateId: values.promptTemplateId ?? null,
      enabled: values.enabled,
      manualOnly: values.manualOnly,
      triggerKeywords: String(values.triggerKeywordsText || '')
        .split(/[,，\n]/)
        .map((item: string) => item.trim())
        .filter(Boolean),
      toolPreferences: String(values.toolPreferencesText || '')
        .split(/[,，\n]/)
        .map((item: string) => item.trim())
        .filter(Boolean),
      config,
    }
  }

  const handleSubmit = async () => {
    try {
      setSaving(true)
      const payload = await parsePayload()
      if (editingSkill) {
        await agentSkillService.update(editingSkill.id, payload)
        message.success('Skill 已更新')
      } else {
        await agentSkillService.create(payload)
        message.success('Skill 已创建')
      }
      closeDrawer()
      await loadData()
    } catch (error: any) {
      message.error(error?.message || '保存 Skill 失败')
    } finally {
      setSaving(false)
    }
  }

  const handleDelete = async (skill: AgentSkill) => {
    try {
      await agentSkillService.remove(skill.id)
      message.success('Skill 已删除')
      await loadData()
    } catch (error: any) {
      message.error(error?.message || '删除 Skill 失败')
    }
  }

  const handleGenerateDraft = async () => {
    if (!draftIdea.trim()) {
      message.warning('请输入你的 skill 想法')
      return
    }
    try {
      setDrafting(true)
      const skill = await agentSkillService.generateDraft({
        idea: draftIdea,
        preferredCategory: 'writing',
        targetOutcome: '帮助 Agent 稳定地完成小说创作链路',
      })
      message.success('已生成 Skill 草案')
      setDraftVisible(false)
      setDraftIdea('')
      await loadData()
      openEdit(skill)
    } catch (error: any) {
      message.error(error?.message || '生成 Skill 草案失败')
    } finally {
      setDrafting(false)
    }
  }

  const renderSkillCard = (skill: AgentSkill, editable: boolean) => (
    <Card
      key={skill.id}
      className="agent-skill-center-card"
      title={
        <Space wrap>
          <span>{skill.name}</span>
          <Tag color={skill.scope === 'user' ? 'gold' : skill.scope === 'admin' ? 'blue' : 'purple'}>
            {skill.scope}
          </Tag>
          {skill.manualOnly && <Tag>仅手动</Tag>}
          {!skill.enabled && <Tag color="red">已关闭</Tag>}
        </Space>
      }
      extra={
        editable ? (
          <Space>
            <Button size="small" icon={<EditOutlined />} onClick={() => openEdit(skill)}>
              编辑
            </Button>
            <Button size="small" danger icon={<DeleteOutlined />} onClick={() => void handleDelete(skill)}>
              删除
            </Button>
          </Space>
        ) : null
      }
    >
      <Paragraph className="agent-skill-center-desc">
        {skill.description || '暂无描述'}
      </Paragraph>
      <div className="agent-skill-center-meta">
        <Tag>{skill.category}</Tag>
        {skill.promptTemplateName ? <Tag color="blue">{skill.promptTemplateName}</Tag> : null}
        <Tag icon={<ThunderboltOutlined />}>使用 {skill.usageCount || 0}</Tag>
      </div>
      {skill.triggerKeywords.length > 0 && (
        <div className="agent-skill-center-row">
          <Text type="secondary">触发词：</Text>
          <span>{skill.triggerKeywords.join(' / ')}</span>
        </div>
      )}
      {skill.toolPreferences.length > 0 && (
        <div className="agent-skill-center-row">
          <Text type="secondary">偏好工具：</Text>
          <span>{skill.toolPreferences.join(' / ')}</span>
        </div>
      )}
    </Card>
  )

  return (
    <div className="agent-skill-center-page">
      <div className="agent-skill-center-hero">
        <div>
          <div className="agent-skill-center-title">
            <RobotOutlined />
            <span>Skill Center</span>
          </div>
          <div className="agent-skill-center-subtitle">
            Skill 负责承载创作策略，主 Agent 只做选择、调度和执行。
          </div>
        </div>
        <Space>
          <Button icon={<ControlOutlined />} onClick={() => setDraftVisible(true)}>
            自动生成 Skill
          </Button>
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
            新建 Skill
          </Button>
        </Space>
      </div>

      <Alert
        showIcon
        type="info"
        message="设计边界"
        description="不要把所有质量都压到主 Agent 上。优先把特定场景的方法论、提示词和模块选择放进 skill。"
      />

      <div className="agent-skill-center-section">
        <div className="agent-skill-center-section-title">我的 Skills</div>
        {loading ? (
          <div className="agent-skill-center-loading">加载中...</div>
        ) : userSkills.length === 0 ? (
          <Empty description="还没有自建 Skill" />
        ) : (
          <div className="agent-skill-center-grid">
            {userSkills.map((skill) => renderSkillCard(skill, true))}
          </div>
        )}
      </div>

      <div className="agent-skill-center-section">
        <div className="agent-skill-center-section-title">系统 / 后台 Skills</div>
        {loading ? (
          <div className="agent-skill-center-loading">加载中...</div>
        ) : systemSkills.length === 0 ? (
          <Empty description="暂无系统 Skill" />
        ) : (
          <div className="agent-skill-center-grid">
            {systemSkills.map((skill) => renderSkillCard(skill, false))}
          </div>
        )}
      </div>

      <Drawer
        open={drawerVisible}
        onClose={closeDrawer}
        title={editingSkill ? '编辑 Skill' : '新建 Skill'}
        width={620}
        destroyOnClose
      >
        <Form form={form} layout="vertical">
          <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入 Skill 名称' }]}>
            <Input placeholder="例如：慢热铺垫增强" />
          </Form.Item>
          <Form.Item name="slug" label="标识">
            <Input placeholder="slow-burn-enhancer" />
          </Form.Item>
          <Form.Item name="description" label="描述">
            <TextArea autoSize={{ minRows: 3, maxRows: 6 }} placeholder="说明它解决什么问题、适合什么任务" />
          </Form.Item>
          <Form.Item name="category" label="分类">
            <Select options={CATEGORY_OPTIONS} />
          </Form.Item>
          <Form.Item name="promptTemplateId" label="关联模板">
            <Select
              allowClear
              placeholder="可选：绑定一个用户模板"
              options={templates.map((item) => ({ label: item.name, value: item.id }))}
            />
          </Form.Item>
          <Form.Item name="triggerKeywordsText" label="触发词">
            <Input placeholder="例如：慢热，铺垫，埋线" />
          </Form.Item>
          <Form.Item name="toolPreferencesText" label="偏好工具">
            <Input placeholder="例如：generate, review, outline" />
          </Form.Item>
          <Form.Item name="configJson" label="配置 JSON">
            <TextArea autoSize={{ minRows: 10, maxRows: 18 }} />
          </Form.Item>
          <div className="agent-skill-center-switches">
            <Form.Item name="enabled" label="启用" valuePropName="checked">
              <Switch />
            </Form.Item>
            <Form.Item name="manualOnly" label="仅手动使用" valuePropName="checked">
              <Switch />
            </Form.Item>
          </div>
        </Form>
        <div className="agent-skill-center-drawer-actions">
          <Button onClick={closeDrawer}>取消</Button>
          <Button type="primary" loading={saving} onClick={() => void handleSubmit()}>
            保存
          </Button>
        </div>
      </Drawer>

      <Modal
        open={draftVisible}
        title="自动生成 Skill"
        onCancel={() => setDraftVisible(false)}
        onOk={() => void handleGenerateDraft()}
        confirmLoading={drafting}
        okText="生成草案"
      >
        <TextArea
          value={draftIdea}
          onChange={(e) => setDraftIdea(e.target.value)}
          autoSize={{ minRows: 5, maxRows: 8 }}
          placeholder="描述你想要的 Skill，例如：我想做一个适合悬疑小说的证据链校验 Skill，能在续写前检查前文线索有没有断掉。"
        />
      </Modal>
    </div>
  )
}

export default AgentSkillCenterPage
