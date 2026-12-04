import { useEffect, useMemo, useState } from 'react'
import dayjs from 'dayjs'
import {
  Button,
  DatePicker,
  Drawer,
  Form,
  Input,
  InputNumber,
  Modal,
  Popconfirm,
  Radio,
  Select,
  Space,
  Table,
  Tag,
  Typography,
} from 'antd'
import type { ColumnsType } from 'antd/es/table'
import {
  EyeOutlined,
  NotificationOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
} from '@ant-design/icons'
import { PageContainer, InfoCard } from '@/components'
import {
  adminNotificationService,
  type AdminNotificationDetail,
  type AdminNotificationListItem,
  type AdminNotificationPayload,
  type NotificationTargetUserOption,
} from '@/services/adminNotificationService'

const { Search, TextArea } = Input
const { Text } = Typography

const statusColorMap: Record<string, string> = {
  DRAFT: 'default',
  PUBLISHED: 'green',
  REVOKED: 'red',
}

const statusLabelMap: Record<string, string> = {
  DRAFT: '草稿',
  PUBLISHED: '已发布',
  REVOKED: '已撤回',
}

const receiverLabelMap: Record<string, string> = {
  ALL: '全部用户',
  USER: '指定用户',
}

const categoryOptions = [
  { label: '系统通知', value: 'SYSTEM' },
  { label: '活动通知', value: 'ACTIVITY' },
  { label: '额度通知', value: 'CREDIT' },
  { label: '安全通知', value: 'SECURITY' },
  { label: '其他', value: 'OTHER' },
]

type DrawerMode = 'create' | 'edit'

const NotificationPage = () => {
  const [form] = Form.useForm()
  const receiverType = Form.useWatch('receiverType', form) || 'ALL'
  const [rows, setRows] = useState<AdminNotificationListItem[]>([])
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [drawerMode, setDrawerMode] = useState<DrawerMode>('create')
  const [editing, setEditing] = useState<AdminNotificationDetail | null>(null)
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState('')
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(10)
  const [total, setTotal] = useState(0)
  const [targetUserOptions, setTargetUserOptions] = useState<NotificationTargetUserOption[]>([])
  const [targetUserLoading, setTargetUserLoading] = useState(false)
  const [previewModalOpen, setPreviewModalOpen] = useState(false)
  const [previewData, setPreviewData] = useState<{
    title: string
    category: string
    summary?: string
    content: string
    actionText?: string
    actionUrl?: string
  } | null>(null)

  const columns = useMemo<ColumnsType<AdminNotificationListItem>>(
    () => [
      {
        title: '通知',
        dataIndex: 'title',
        key: 'title',
        width: 320,
        render: (_, record) => (
          <div>
            <div style={{ fontWeight: 700, color: '#0f172a', marginBottom: 4 }}>{record.title}</div>
            <Text style={{ color: '#64748b', fontSize: 12 }}>
              {record.summary || '未填写摘要'}
            </Text>
          </div>
        ),
      },
      {
        title: '分类',
        dataIndex: 'category',
        key: 'category',
        width: 110,
        render: (value: string) => <Tag color="blue">{value}</Tag>,
      },
      {
        title: '弹窗提醒',
        dataIndex: 'popupType',
        key: 'popupType',
        width: 130,
        render: (value?: string) => {
          const type = value || 'ONCE'
          if (type === 'ONCE') return <Tag color="purple">首次未读弹窗</Tag>
          if (type === 'DAILY') return <Tag color="orange">每日弹窗提醒</Tag>
          return <Tag color="default">仅站内信</Tag>
        },
      },
      {
        title: '接收范围',
        dataIndex: 'receiverType',
        key: 'receiverType',
        width: 120,
        render: (value: string, record) => (
          <div>
            <div>{receiverLabelMap[value] || value}</div>
            {value === 'USER' && (
              <Text style={{ fontSize: 12, color: '#64748b' }}>{record.targetUserCount} 人</Text>
            )}
          </div>
        ),
      },
      {
        title: '状态',
        dataIndex: 'status',
        key: 'status',
        width: 110,
        render: (value: string) => <Tag color={statusColorMap[value] || 'default'}>{statusLabelMap[value] || value}</Tag>,
      },
      {
        title: '时间',
        key: 'time',
        width: 180,
        render: (_, record) => (
          <div>
            <div>{record.publishTime || '未设置生效时间'}</div>
            <Text style={{ fontSize: 12, color: '#64748b' }}>
              {record.publishedAt ? `发布于 ${record.publishedAt}` : `创建于 ${record.createdAt}`}
            </Text>
          </div>
        ),
      },
      {
        title: '操作',
        key: 'actions',
        width: 220,
        fixed: 'right',
        render: (_, record) => (
          <Space size={8} wrap>
            <Button size="small" onClick={() => void openEdit(record.id)}>
              编辑
            </Button>
            {record.status !== 'PUBLISHED' && (
              <Button size="small" type="primary" onClick={() => void handlePublish(record.id)}>
                发布
              </Button>
            )}
            {record.status === 'PUBLISHED' && (
              <Popconfirm
                title="确认撤回这条通知？"
                okText="撤回"
                cancelText="取消"
                onConfirm={() => void handleRevoke(record.id)}
              >
                <Button size="small" danger>
                  撤回
                </Button>
              </Popconfirm>
            )}
          </Space>
        ),
      },
    ],
    [],
  )

  useEffect(() => {
    void loadNotifications(page, size, keyword, status)
  }, [page, size, status])

  const loadNotifications = async (nextPage = page, nextSize = size, nextKeyword = keyword, nextStatus = status) => {
    setLoading(true)
    try {
      const res = await adminNotificationService.list({
        page: nextPage,
        size: nextSize,
        keyword: nextKeyword || undefined,
        status: nextStatus || undefined,
      })
      setRows(res.content || res.records || [])
      setTotal(res.totalElements || res.total || 0)
    } finally {
      setLoading(false)
    }
  }

  const openCreate = () => {
    setDrawerMode('create')
    setEditing(null)
    setTargetUserOptions([])
    form.setFieldsValue({
      title: '',
      summary: '',
      content: '',
      category: 'SYSTEM',
      priority: 0,
      popupType: 'ONCE',
      receiverType: 'ALL',
      actionText: '',
      actionUrl: '',
      publishTime: null,
      expireTime: null,
      targetUserIds: [],
    })
    setDrawerOpen(true)
  }

  const openEdit = async (id: number) => {
    const detail = await adminNotificationService.get(id)
    setDrawerMode('edit')
    setEditing(detail)
    setTargetUserOptions(detail.targetUsers || [])
    form.setFieldsValue({
      title: detail.title,
      summary: detail.summary,
      content: detail.content,
      category: detail.category,
      priority: detail.priority,
      popupType: detail.popupType || 'ONCE',
      receiverType: detail.receiverType,
      actionText: detail.actionText,
      actionUrl: detail.actionUrl,
      publishTime: detail.publishTime ? dayjs(detail.publishTime) : null,
      expireTime: detail.expireTime ? dayjs(detail.expireTime) : null,
      targetUserIds: detail.targetUserIds || [],
    })
    setDrawerOpen(true)
  }

  const loadTargetUsers = async (searchText: string) => {
    setTargetUserLoading(true)
    try {
      const options = await adminNotificationService.searchUsers(searchText)
      setTargetUserOptions((current) => {
        const merged = [...current]
        options.forEach((option) => {
          if (!merged.find((item) => item.value === option.value)) {
            merged.push(option)
          }
        })
        return merged
      })
    } finally {
      setTargetUserLoading(false)
    }
  }

  const handleOpenPreview = () => {
    const values = form.getFieldsValue()
    setPreviewData({
      title: values.title?.trim() || '通知预览标题',
      category: values.category || 'SYSTEM',
      summary: values.summary?.trim() || '',
      content: values.content?.trim() || '这里将展示通知正文内容...',
      actionText: values.actionText?.trim() || '',
      actionUrl: values.actionUrl?.trim() || '',
    })
    setPreviewModalOpen(true)
  }

  const buildPayload = async (): Promise<AdminNotificationPayload> => {
    const values = await form.validateFields()
    return {
      title: values.title.trim(),
      summary: values.summary?.trim() || '',
      content: values.content.trim(),
      category: values.category,
      priority: values.priority ?? 0,
      popupType: values.popupType || 'ONCE',
      receiverType: values.receiverType,
      actionText: values.actionText?.trim() || '',
      actionUrl: values.actionUrl?.trim() || '',
      publishTime: values.publishTime ? values.publishTime.toISOString() : '',
      expireTime: values.expireTime ? values.expireTime.toISOString() : '',
      targetUserIds: values.receiverType === 'USER' ? values.targetUserIds || [] : [],
    }
  }

  const handleSave = async () => {
    setSaving(true)
    try {
      const payload = await buildPayload()
      if (drawerMode === 'create') {
        await adminNotificationService.create(payload)
      } else if (editing) {
        await adminNotificationService.update(editing.id, payload)
      }
      setDrawerOpen(false)
      await loadNotifications()
    } finally {
      setSaving(false)
    }
  }

  const handlePublish = async (id: number) => {
    await adminNotificationService.publish(id)
    await loadNotifications()
  }

  const handleRevoke = async (id: number) => {
    await adminNotificationService.revoke(id)
    await loadNotifications()
  }

  return (
    <PageContainer
      title="通知管理"
      description="管理用户端顶部通知中心。支持红色未读数字、懒加载正文、单条已读和一键已读。"
      icon={<NotificationOutlined />}
      breadcrumb={[{ title: '通知管理' }]}
      extra={
        <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
          新建通知
        </Button>
      }
    >
      <InfoCard
        title="通知列表"
        description="这里维护后台通知。用户端打开页面时只会请求未读数，点开通知中心后才请求通知列表和正文。"
        icon={<NotificationOutlined />}
        iconGradient="linear-gradient(135deg, #ef4444, #dc2626)"
        extra={
          <Space wrap>
            <Search
              allowClear
              placeholder="搜索标题或摘要"
              prefix={<SearchOutlined />}
              style={{ width: 220 }}
              onSearch={(value) => {
                setKeyword(value)
                setPage(1)
                void loadNotifications(1, size, value, status)
              }}
            />
            <Select
              allowClear
              placeholder="状态筛选"
              style={{ width: 140 }}
              value={status || undefined}
              options={[
                { label: '草稿', value: 'DRAFT' },
                { label: '已发布', value: 'PUBLISHED' },
                { label: '已撤回', value: 'REVOKED' },
              ]}
              onChange={(value) => {
                setStatus(value || '')
                setPage(1)
              }}
            />
            <Button icon={<ReloadOutlined />} onClick={() => void loadNotifications()}>
              刷新
            </Button>
          </Space>
        }
      >
        <Table
          rowKey="id"
          loading={loading}
          dataSource={rows}
          columns={columns}
          scroll={{ x: 1120 }}
          pagination={{
            current: page,
            pageSize: size,
            total,
            showSizeChanger: true,
            onChange: (nextPage, nextSize) => {
              setPage(nextPage)
              setSize(nextSize)
            },
          }}
        />
      </InfoCard>

      <Drawer
        title={drawerMode === 'create' ? '新建通知' : '编辑通知'}
        open={drawerOpen}
        width={640}
        onClose={() => setDrawerOpen(false)}
        extra={
          <Space>
            <Button icon={<EyeOutlined />} onClick={handleOpenPreview}>
              弹窗效果预览
            </Button>
            <Button onClick={() => setDrawerOpen(false)}>取消</Button>
            <Button type="primary" loading={saving} onClick={() => void handleSave()}>
              保存
            </Button>
          </Space>
        }
      >
        <Form form={form} layout="vertical">
          <Form.Item label="通知标题" name="title" rules={[{ required: true, message: '请输入通知标题' }]}>
            <Input maxLength={120} showCount />
          </Form.Item>

          <Form.Item label="列表摘要" name="summary">
            <Input maxLength={255} showCount placeholder="用户点开通知中心前，不会请求正文，只会在列表里看到这段摘要" />
          </Form.Item>

          <Form.Item label="通知正文" name="content" rules={[{ required: true, message: '请输入通知正文' }]}>
            <TextArea rows={10} placeholder="支持 HTML 或普通文本" />
          </Form.Item>

          <Space size={16} style={{ width: '100%' }} align="start" wrap>
            <Form.Item label="通知分类" name="category" initialValue="SYSTEM" style={{ minWidth: 180 }}>
              <Select options={categoryOptions} />
            </Form.Item>

            <Form.Item label="优先级" name="priority" initialValue={0} style={{ minWidth: 140 }}>
              <InputNumber min={0} max={9} style={{ width: '100%' }} />
            </Form.Item>
          </Space>

          <Form.Item
            label="弹窗提醒策略"
            name="popupType"
            initialValue="ONCE"
            extra="【首次未读弹窗】：用户登录后若未读或后台更新此条通知时，自动居中弹出公告卡片；【每日弹窗】：有效期内每天弹窗提醒一次；【仅站内信】：仅在右上角铃铛及跑马灯显示，不弹窗。"
          >
            <Radio.Group
              options={[
                { label: '首次未读弹窗 (更新时再弹)', value: 'ONCE' },
                { label: '每日弹窗提醒', value: 'DAILY' },
                { label: '仅站内信 (不弹窗)', value: 'NONE' },
              ]}
            />
          </Form.Item>

          <Form.Item label="接收范围" name="receiverType" initialValue="ALL">
            <Radio.Group
              options={[
                { label: '全部用户', value: 'ALL' },
                { label: '指定用户', value: 'USER' },
              ]}
            />
          </Form.Item>

          {receiverType === 'USER' && (
            <Form.Item
              label="指定用户"
              name="targetUserIds"
              rules={[{ required: true, message: '请选择至少一个用户' }]}
            >
              <Select
                mode="multiple"
                showSearch
                filterOption={false}
                placeholder="输入用户名搜索目标用户"
                options={targetUserOptions}
                loading={targetUserLoading}
                onSearch={(value) => {
                  void loadTargetUsers(value)
                }}
              />
            </Form.Item>
          )}

          <Space size={16} style={{ width: '100%' }} align="start" wrap>
            <Form.Item label="生效时间" name="publishTime" style={{ minWidth: 250 }}>
              <DatePicker showTime style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item label="过期时间" name="expireTime" style={{ minWidth: 250 }}>
              <DatePicker showTime style={{ width: '100%' }} />
            </Form.Item>
          </Space>

          <Space size={16} style={{ width: '100%' }} align="start" wrap>
            <Form.Item label="按钮文案" name="actionText" style={{ minWidth: 180 }}>
              <Input placeholder="例如：立即查看" />
            </Form.Item>
            <Form.Item label="跳转链接" name="actionUrl" style={{ minWidth: 360, flex: 1 }}>
              <Input placeholder="例如：/settings 或 https://example.com" />
            </Form.Item>
          </Space>
        </Form>
      </Drawer>

      {/* 用户端弹窗效果实时模拟预览 */}
      <Modal
        open={previewModalOpen}
        onCancel={() => setPreviewModalOpen(false)}
        footer={null}
        width={580}
        centered
        title={null}
        destroyOnClose
      >
        <div style={{ padding: '24px 20px 16px' }}>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 12 }}>
            <Tag color="processing" style={{ borderRadius: 999, padding: '2px 10px', fontWeight: 600 }}>
              {previewData?.category || '系统通知'}
            </Tag>
            <span style={{ fontSize: 12, color: '#94a3b8' }}>预览效果（当前时间）</span>
          </div>

          <h3 style={{ fontSize: 18, fontWeight: 700, color: '#0f172a', margin: '0 0 10px 0', lineHeight: 1.4 }}>
            {previewData?.title || '通知标题预览'}
          </h3>

          {previewData?.summary && (
            <p style={{ fontSize: 13, color: '#64748b', background: '#f8fafc', padding: '8px 12px', borderRadius: 8, margin: '0 0 14px 0' }}>
              {previewData.summary}
            </p>
          )}

          <div
            style={{
              maxHeight: 320,
              overflowY: 'auto',
              fontSize: 14,
              lineHeight: 1.8,
              color: '#334155',
              padding: '12px 14px',
              border: '1px solid #e2e8f0',
              borderRadius: 12,
              background: '#ffffff',
              whiteSpace: 'pre-wrap',
            }}
          >
            {previewData?.content}
          </div>

          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10, marginTop: 20 }}>
            {previewData?.actionText && (
              <Button type="default" style={{ borderRadius: 8 }}>
                {previewData.actionText}
              </Button>
            )}
            <Button
              type="primary"
              style={{
                borderRadius: 8,
                background: 'linear-gradient(135deg, #4f46e5 0%, #6366f1 100%)',
                borderColor: '#4f46e5',
              }}
              onClick={() => setPreviewModalOpen(false)}
            >
              我知道了
            </Button>
          </div>
        </div>
      </Modal>
    </PageContainer>
  )
}

export default NotificationPage
