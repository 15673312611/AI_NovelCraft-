import { useEffect, useState } from 'react'
import { App, Button, Card, Form, Input, InputNumber, Modal, Select, Space, Switch, Table, Tag, Typography } from 'antd'
import { DeleteOutlined, EditOutlined, PlusOutlined, ReloadOutlined, RobotOutlined } from '@ant-design/icons'
import PageContainer from '@/components/PageContainer'
import { adminGeneratorService, type GeneratorAdmin } from '@/services/adminGeneratorService'

const categoryOptions = [
  { value: 'visual', label: '视觉设计' }, { value: 'planning', label: '剧情规划' },
  { value: 'writing', label: '正文写作' }, { value: 'character', label: '角色塑造' }, { value: 'general', label: '通用灵感' },
]

const Generators = () => {
  const { message, modal } = App.useApp()
  const [rows, setRows] = useState<GeneratorAdmin[]>([])
  const [loading, setLoading] = useState(false)
  const [editing, setEditing] = useState<GeneratorAdmin | null>(null)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  const load = async () => {
    setLoading(true)
    try {
      const response = await adminGeneratorService.list()
      setRows(response.records || response.data || [])
    } catch { setRows([]) } finally { setLoading(false) }
  }
  useEffect(() => { void load() }, [])

  const showEditor = (row?: GeneratorAdmin) => {
    setEditing(row || null)
    form.setFieldsValue(row || { category: 'general', icon: 'chat-bubble', sortOrder: 100, status: 1 })
    setOpen(true)
  }
  const save = async () => {
    const values = await form.validateFields()
    try {
      if (editing) await adminGeneratorService.update(editing.id, values)
      else await adminGeneratorService.create(values)
      message.success('已保存')
      setOpen(false)
      await load()
    } catch { /* request interceptor shows the error */ }
  }
  const remove = (row: GeneratorAdmin) => modal.confirm({ title: `删除「${row.name}」？`, content: '删除后用户端将不再显示此生成器。', okType: 'danger', onOk: async () => { await adminGeneratorService.remove(row.id); message.success('已删除'); await load() } })

  return <PageContainer title="生成器提示词" description="管理 AI 写作工坊卡片、排序与实际调用的系统提示词。" icon={<RobotOutlined />} breadcrumb={[{ title: '生成器提示词' }]}>
    <Card
      title={<Typography.Text strong>工具箱生成器</Typography.Text>}
      extra={<Space><Button icon={<ReloadOutlined />} onClick={() => void load()} /><Button type="primary" icon={<PlusOutlined />} onClick={() => showEditor()}>新增生成器</Button></Space>}
    >
      <Table rowKey="id" loading={loading} dataSource={rows} pagination={{ pageSize: 12 }} columns={[
        { title: '名称', dataIndex: 'name', width: 180, render: (value: string, row: GeneratorAdmin) => <Space direction="vertical" size={0}><Typography.Text strong>{value}</Typography.Text><Typography.Text type="secondary" ellipsis style={{ maxWidth: 300 }}>{row.description}</Typography.Text></Space> },
        { title: '分类', dataIndex: 'category', width: 120, render: (value: string) => <Tag color="blue">{categoryOptions.find(item => item.value === value)?.label || value}</Tag> },
        { title: 'Prompt', dataIndex: 'prompt', render: (value: string) => <Typography.Paragraph ellipsis={{ rows: 2 }} style={{ margin: 0, maxWidth: 650, whiteSpace: 'pre-wrap' }}>{value}</Typography.Paragraph> },
        { title: '状态', dataIndex: 'status', width: 90, render: (value: number) => value ? <Tag color="green">启用</Tag> : <Tag>停用</Tag> },
        { title: '操作', width: 130, render: (_: unknown, row: GeneratorAdmin) => <Space><Button type="text" icon={<EditOutlined />} onClick={() => showEditor(row)} /><Button danger type="text" icon={<DeleteOutlined />} onClick={() => remove(row)} /></Space> },
      ]} />
    </Card>
    <Modal title={editing ? '编辑生成器提示词' : '新增生成器'} open={open} onCancel={() => setOpen(false)} onOk={() => void save()} width={780} okText="保存">
      <Form form={form} layout="vertical">
        <Space style={{ display: 'flex' }} align="start"><Form.Item name="name" label="名称" rules={[{ required: true }]} style={{ flex: 1 }}><Input /></Form.Item><Form.Item name="category" label="分类" style={{ width: 180 }}><Select options={categoryOptions} /></Form.Item><Form.Item name="sortOrder" label="排序" style={{ width: 100 }}><InputNumber min={0} style={{ width: '100%' }} /></Form.Item></Space>
        <Space style={{ display: 'flex' }} align="start"><Form.Item name="description" label="描述" style={{ flex: 1 }}><Input /></Form.Item><Form.Item name="icon" label="图标名" style={{ width: 180 }}><Input placeholder="如 document" /></Form.Item><Form.Item name="status" label="启用" valuePropName="checked" getValueFromEvent={(checked: boolean) => checked ? 1 : 0}><Switch /></Form.Item></Space>
        <Form.Item name="prompt" label="系统提示词" rules={[{ required: true, message: '请输入提示词' }]} extra="用户从工具箱进入聊天时，后端会自动把此提示词注入请求。"><Input.TextArea rows={15} showCount /></Form.Item>
      </Form>
    </Modal>
  </PageContainer>
}

export default Generators
