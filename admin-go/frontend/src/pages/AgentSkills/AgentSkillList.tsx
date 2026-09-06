import { useEffect, useState } from 'react'
import {
  Button,
  Card,
  Drawer,
  Empty,
  Form,
  Input,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Typography,
  message,
} from 'antd'
import { DeleteOutlined, EditOutlined, PlusOutlined, RobotOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { adminAgentSkillService } from '@/services/adminAgentSkillService'
import type { AgentSkillAdmin } from '@/types'
import { PageContainer } from '@/components'

const { TextArea } = Input
const { Paragraph } = Typography

function readRecords(response: any): AgentSkillAdmin[] {
  if (Array.isArray(response)) return response
  if (Array.isArray(response?.records)) return response.records
  if (Array.isArray(response?.content)) return response.content
  if (Array.isArray(response?.data)) return response.data
  return []
}

const AgentSkillList = () => {
  const [skills, setSkills] = useState<AgentSkillAdmin[]>([])
  const [loading, setLoading] = useState(false)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [editingSkill, setEditingSkill] = useState<AgentSkillAdmin | null>(null)
  const [form] = Form.useForm()

  const loadSkills = async () => {
    setLoading(true)
    try {
      const response = await adminAgentSkillService.getSkills({ page: 1, size: 1000 })
      setSkills(readRecords(response))
    } catch (error) {
      console.error(error)
      message.error('加载 Agent Skills 失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void loadSkills()
  }, [])

  const openCreate = () => {
    setEditingSkill(null)
    form.resetFields()
    form.setFieldsValue({
      scope: 'admin',
      category: 'writing',
      isEnabled: true,
      isManualOnly: false,
      isSystem: false,
    })
    setDrawerOpen(true)
  }

  const openEdit = (skill: AgentSkillAdmin) => {
    setEditingSkill(skill)
    form.setFieldsValue(skill)
    setDrawerOpen(true)
  }

  const handleSubmit = async () => {
    try {
      const values = await form.validateFields()
      if (editingSkill) {
        await adminAgentSkillService.updateSkill(editingSkill.id, values)
        message.success('Skill 已更新')
      } else {
        await adminAgentSkillService.createSkill(values)
        message.success('Skill 已创建')
      }
      setDrawerOpen(false)
      setEditingSkill(null)
      form.resetFields()
      await loadSkills()
    } catch (error: any) {
      message.error(error?.message || '保存 Skill 失败')
    }
  }

  const handleDelete = async (id: number) => {
    try {
      await adminAgentSkillService.deleteSkill(id)
      message.success('Skill 已删除')
      await loadSkills()
    } catch (error: any) {
      message.error(error?.message || '删除 Skill 失败')
    }
  }

  const columns: ColumnsType<AgentSkillAdmin> = [
    {
      title: 'Skill',
      key: 'name',
      render: (_, record) => (
        <div>
          <div style={{ fontWeight: 700 }}>{record.name}</div>
          <div style={{ fontSize: 12, color: '#64748b' }}>{record.slug}</div>
        </div>
      ),
    },
    {
      title: '范围',
      dataIndex: 'scope',
      render: (value) => <Tag color={value === 'system' ? 'purple' : value === 'admin' ? 'blue' : 'gold'}>{value}</Tag>,
    },
    {
      title: '分类',
      dataIndex: 'category',
      render: (value) => <Tag>{value}</Tag>,
    },
    {
      title: '状态',
      key: 'status',
      render: (_, record) => (
        <Space wrap>
          <Tag color={record.isEnabled ? 'green' : 'red'}>{record.isEnabled ? '启用' : '停用'}</Tag>
          {record.isManualOnly && <Tag>仅手动</Tag>}
          {record.isSystem && <Tag color="purple">系统</Tag>}
        </Space>
      ),
    },
    {
      title: '描述',
      dataIndex: 'description',
      render: (value) => <Paragraph ellipsis={{ rows: 2 }} style={{ marginBottom: 0 }}>{value || '-'}</Paragraph>,
    },
    {
      title: '操作',
      key: 'actions',
      width: 180,
      render: (_, record) => (
        <Space>
          <Button size="small" icon={<EditOutlined />} onClick={() => openEdit(record)}>
            编辑
          </Button>
          <Button size="small" danger icon={<DeleteOutlined />} onClick={() => void handleDelete(record.id)}>
            删除
          </Button>
        </Space>
      ),
    },
  ]

  return (
    <PageContainer
      title="Agent Skills"
      description="管理系统和后台下发给前台 Agent 使用的 skills。"
      icon={<RobotOutlined />}
      breadcrumb={[{ title: 'Agent Skills' }]}
      extra={
        <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
          新建 Skill
        </Button>
      }
    >
      <Card>
        {skills.length === 0 && !loading ? (
          <Empty description="暂无 Agent Skill" />
        ) : (
          <Table rowKey="id" loading={loading} columns={columns} dataSource={skills} pagination={false} />
        )}
      </Card>

      <Drawer
        open={drawerOpen}
        onClose={() => {
          setDrawerOpen(false)
          setEditingSkill(null)
        }}
        title={editingSkill ? '编辑 Agent Skill' : '新建 Agent Skill'}
        width={620}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]}>
            <Input prefix={<RobotOutlined />} />
          </Form.Item>
          <Form.Item name="slug" label="Slug" rules={[{ required: true, message: '请输入 slug' }]}>
            <Input />
          </Form.Item>
          <Form.Item name="description" label="描述">
            <TextArea autoSize={{ minRows: 3, maxRows: 6 }} />
          </Form.Item>
          <Form.Item name="category" label="分类">
            <Select options={[
              { label: '正文写作', value: 'writing' },
              { label: '分析诊断', value: 'analysis' },
              { label: '大纲规划', value: 'outline' },
              { label: '润色修复', value: 'editing' },
            ]} />
          </Form.Item>
          <Form.Item name="scope" label="范围">
            <Select options={[
              { label: '后台', value: 'admin' },
              { label: '系统', value: 'system' },
              { label: '用户', value: 'user' },
            ]} />
          </Form.Item>
          <Form.Item name="triggerKeywords" label="触发词">
            <Input placeholder="例如：悬疑, 埋线, 节奏" />
          </Form.Item>
          <Form.Item name="toolPreferences" label="工具偏好">
            <Input placeholder="例如：generate, review, outline" />
          </Form.Item>
          <Form.Item name="configJson" label="配置 JSON">
            <TextArea autoSize={{ minRows: 10, maxRows: 18 }} />
          </Form.Item>
          <Space size="large">
            <Form.Item name="isEnabled" label="启用" valuePropName="checked">
              <Switch />
            </Form.Item>
            <Form.Item name="isManualOnly" label="仅手动" valuePropName="checked">
              <Switch />
            </Form.Item>
            <Form.Item name="isSystem" label="系统内置" valuePropName="checked">
              <Switch />
            </Form.Item>
          </Space>
        </Form>
        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 24 }}>
          <Button onClick={() => setDrawerOpen(false)}>取消</Button>
          <Button type="primary" onClick={() => void handleSubmit()}>保存</Button>
        </div>
      </Drawer>
    </PageContainer>
  )
}

export default AgentSkillList
