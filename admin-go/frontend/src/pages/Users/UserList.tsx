import { useEffect, useMemo, useState } from 'react'
import {
  Alert,
  Button,
  Descriptions,
  Drawer,
  Dropdown,
  Form,
  Input,
  InputNumber,
  Modal,
  Popconfirm,
  Radio,
  Select,
  Space,
  Table,
  Tabs,
  Tag,
  Tooltip,
  Typography,
  message,
} from 'antd'
import {
  BookOutlined,
  CheckCircleOutlined,
  DeleteOutlined,
  DollarOutlined,
  DownloadOutlined,
  EditOutlined,
  EyeOutlined,
  GiftOutlined,
  KeyOutlined,
  MoreOutlined,
  PlusOutlined,
  RadarChartOutlined,
  RobotOutlined,
  SafetyCertificateOutlined,
  StopOutlined,
  UserOutlined,
} from '@ant-design/icons'
import type { ColumnsType, TablePaginationConfig } from 'antd/es/table'
import { adminUserService } from '@/services/adminUserService'
import { adminCreditService } from '@/services/adminCreditService'
import { ActionButton, DataTable, PageContainer, StatCard, StatusTag, UserAvatar } from '@/components'
import { designTokens } from '@/theme'

const { Text } = Typography

interface User {
  id: number
  username: string
  email: string
  roles: string
  status: string
  createdAt: string
  lastLoginAt: string
  balance: number
  totalRecharged: number
  totalConsumed: number
  totalGifted: number
  frozenAmount: number
  dailyFreeBalance: number
  lastLoginIp: string
  registerIp: string
  browserId: string
  fingerprintHash: string
  novelCount: number
  aiTaskCount: number
}

interface DeviceCluster {
  groupBy: 'browser_id' | 'fingerprint_hash' | 'ip_address'
  groupKey: string
  uniqueUserCount: number
  registerCount: number
  loginCount: number
  firstSeenAt?: string
  lastSeenAt?: string
  usernames: string
  userIds: string
  sampleIp: string
  sampleUserAgent: string
}

interface AccountMetrics {
  total: number
  active: number
  admins: number
  totalBalance: number
  highGiftUsers: number
}

interface UserDetailData {
  user: User
  novels: Array<{
    id: number
    title: string
    genre: string
    status: string
    word_count: number
    chapter_count: number
    created_at: string
    updated_at: string
  }>
  tasks: Array<{
    id: number
    name: string
    type: string
    status: string
    progress: number
    actual_cost: number
    created_at: string
    completed_at?: string
  }>
  authLogs: Array<{
    id: number
    event_type: string
    ip_address: string
    browser_id: string
    fingerprint_hash: string
    user_agent: string
    created_at: string
  }>
}

const getPrimaryRole = (roles?: string) =>
  (roles || '')
    .split(',')
    .map((role) => role.trim())
    .find(Boolean) || ''

const normalizeUser = (user: Record<string, unknown>): User => ({
  id: Number(user.id || 0),
  username: String(user.username || ''),
  email: String(user.email || ''),
  roles: String(user.roles || user.role || ''),
  status: String(user.status || 'ACTIVE'),
  createdAt: String(user.createdAt || ''),
  lastLoginAt: String(user.lastLoginAt || user.lastAuthAt || ''),
  balance: Number(user.balance || 0),
  totalRecharged: Number(user.totalRecharged || 0),
  totalConsumed: Number(user.totalConsumed || 0),
  totalGifted: Number(user.totalGifted || 0),
  frozenAmount: Number(user.frozenAmount || 0),
  dailyFreeBalance: Number(user.dailyFreeBalance || 0),
  lastLoginIp: String(user.lastLoginIp || ''),
  registerIp: String(user.registerIp || ''),
  browserId: String(user.browserId || ''),
  fingerprintHash: String(user.fingerprintHash || ''),
  novelCount: Number(user.novelCount || 0),
  aiTaskCount: Number(user.aiTaskCount || 0),
})

const normalizeDeviceCluster = (item: Record<string, unknown>): DeviceCluster => ({
  groupBy: (item.groupBy as DeviceCluster['groupBy']) || 'browser_id',
  groupKey: String(item.groupKey || ''),
  uniqueUserCount: Number(item.uniqueUserCount || 0),
  registerCount: Number(item.registerCount || 0),
  loginCount: Number(item.loginCount || 0),
  firstSeenAt: item.firstSeenAt ? String(item.firstSeenAt) : '',
  lastSeenAt: item.lastSeenAt ? String(item.lastSeenAt) : '',
  usernames: String(item.usernames || ''),
  userIds: String(item.userIds || ''),
  sampleIp: String(item.sampleIp || ''),
  sampleUserAgent: String(item.sampleUserAgent || ''),
})

const extractRecords = <T,>(response: unknown): T[] => {
  if (Array.isArray(response)) {
    return response as T[]
  }
  if (response && typeof response === 'object') {
    const source = response as Record<string, unknown>
    const candidates = [source.records, source.content, source.data, source.list]
    const matched = candidates.find((value) => Array.isArray(value))
    if (Array.isArray(matched)) {
      return matched as T[]
    }
  }
  return []
}

const extractTotal = (response: unknown, fallback: number) => {
  if (!response || typeof response !== 'object') {
    return fallback
  }
  const source = response as Record<string, unknown>
  return Number(source.totalElements ?? source.total ?? fallback)
}

const groupByLabelMap: Record<DeviceCluster['groupBy'], string> = {
  browser_id: '浏览器 ID',
  fingerprint_hash: '设备指纹',
  ip_address: 'IP 地址',
}

const generateRandomPassword = () => {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%^&*'
  let pass = ''
  for (let i = 0; i < 12; i++) {
    pass += chars.charAt(Math.floor(Math.random() * chars.length))
  }
  return pass
}

const UserList = () => {
  const [activeTab, setActiveTab] = useState('accounts')

  // User list state
  const [users, setUsers] = useState<User[]>([])
  const [usersLoading, setUsersLoading] = useState(false)
  const [accountSearchText, setAccountSearchText] = useState('')
  const [statusFilter, setStatusFilter] = useState<string | undefined>()
  const [roleFilter, setRoleFilter] = useState<string | undefined>()
  const [accountPagination, setAccountPagination] = useState({ page: 1, size: 20, total: 0 })
  const [accountMetrics, setAccountMetrics] = useState<AccountMetrics>({
    total: 0,
    active: 0,
    admins: 0,
    totalBalance: 0,
    highGiftUsers: 0,
  })

  // Selection for batch actions
  const [selectedRowKeys, setSelectedRowKeys] = useState<React.Key[]>([])

  // Drawer / Modals
  const [drawerVisible, setDrawerVisible] = useState(false)
  const [editingUser, setEditingUser] = useState<User | null>(null)
  const [form] = Form.useForm()

  // Reset Password Modal
  const [passwordModalVisible, setPasswordModalVisible] = useState(false)
  const [passwordTargetUser, setPasswordTargetUser] = useState<User | null>(null)
  const [passwordForm] = Form.useForm()
  const [passwordSubmitting, setPasswordSubmitting] = useState(false)

  // Adjust Credits Modal
  const [creditModalVisible, setCreditModalVisible] = useState(false)
  const [creditTargetUser, setCreditTargetUser] = useState<User | null>(null)
  const [creditForm] = Form.useForm()
  const [creditSubmitting, setCreditSubmitting] = useState(false)

  // Batch Gift Modal
  const [batchGiftModalVisible, setBatchGiftModalVisible] = useState(false)
  const [batchGiftForm] = Form.useForm()
  const [batchGiftSubmitting, setBatchGiftSubmitting] = useState(false)

  // User Detail Drawer
  const [detailDrawerVisible, setDetailDrawerVisible] = useState(false)
  const [detailTargetUser, setDetailTargetUser] = useState<User | null>(null)
  const [detailData, setDetailData] = useState<UserDetailData | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)

  // Device clusters
  const [deviceClusters, setDeviceClusters] = useState<DeviceCluster[]>([])
  const [deviceLoading, setDeviceLoading] = useState(false)
  const [deviceLoaded, setDeviceLoaded] = useState(false)
  const [deviceKeyword, setDeviceKeyword] = useState('')
  const [deviceGroupBy, setDeviceGroupBy] = useState<DeviceCluster['groupBy']>('browser_id')
  const [deviceMinUsers, setDeviceMinUsers] = useState(2)
  const [deviceDays, setDeviceDays] = useState(30)
  const [deviceTableReady, setDeviceTableReady] = useState(true)
  const [devicePagination, setDevicePagination] = useState({ page: 1, size: 20, total: 0 })

  useEffect(() => {
    void loadUsers()
    void loadAccountSummary()
  }, [])

  useEffect(() => {
    if (activeTab === 'device-clues' && !deviceLoaded) {
      void loadDeviceClusters(1, devicePagination.size)
    }
  }, [activeTab, deviceLoaded, devicePagination.size])

  const loadAccountSummary = async () => {
    try {
      const response = (await adminUserService.getSummary()) as Partial<AccountMetrics>
      setAccountMetrics({
        total: Number(response.total || 0),
        active: Number(response.active || 0),
        admins: Number(response.admins || 0),
        totalBalance: Number(response.totalBalance || 0),
        highGiftUsers: Number(response.highGiftUsers || 0),
      })
    } catch (error) {
      console.error('加载用户统计失败:', error)
    }
  }

  const loadUsers = async (
    page = accountPagination.page,
    size = accountPagination.size,
    filters?: { keyword?: string; status?: string; role?: string },
  ) => {
    setUsersLoading(true)
    try {
      const response = await adminUserService.getUsers({
        keyword: filters?.keyword ?? accountSearchText,
        status: filters?.status ?? statusFilter,
        role: filters?.role ?? roleFilter,
        page,
        size,
      })
      const records = extractRecords<User>(response).map((item) =>
        normalizeUser(item as unknown as Record<string, unknown>),
      )
      const total = extractTotal(response, records.length)
      setUsers(records)
      setAccountPagination({ page, size, total })
    } catch (error) {
      console.error('加载用户列表失败:', error)
      message.error('加载用户列表失败')
      setUsers([])
      setAccountPagination((prev) => ({ ...prev, page, size, total: 0 }))
    } finally {
      setUsersLoading(false)
    }
  }

  const loadDeviceClusters = async (page = devicePagination.page, size = devicePagination.size) => {
    setDeviceLoading(true)
    try {
      const response = await adminUserService.getDeviceClusters({
        groupBy: deviceGroupBy,
        minUsers: deviceMinUsers,
        days: deviceDays,
        keyword: deviceKeyword,
        page,
        size,
      })

      const records = extractRecords<DeviceCluster>(response).map((item) =>
        normalizeDeviceCluster(item as unknown as Record<string, unknown>),
      )
      const total = extractTotal(response, records.length)
      const tableReady =
        response && typeof response === 'object'
          ? (response as Record<string, unknown>).tableReady !== false
          : true

      setDeviceClusters(records)
      setDeviceTableReady(tableReady)
      setDeviceLoaded(true)
      setDevicePagination({ page, size, total })
    } catch (error) {
      console.error('加载设备线索失败:', error)
      message.error('加载设备线索失败')
      setDeviceClusters([])
      setDeviceLoaded(true)
      setDeviceTableReady(true)
      setDevicePagination((prev) => ({ ...prev, page, size, total: 0 }))
    } finally {
      setDeviceLoading(false)
    }
  }

  const handleDeviceSearch = () => {
    void loadDeviceClusters(1, devicePagination.size)
  }

  const deviceMetrics = useMemo(
    () => ({
      groups: devicePagination.total,
      linkedAccounts: deviceClusters.reduce((sum, item) => sum + item.uniqueUserCount, 0),
      maxUsers: deviceClusters.reduce((max, item) => Math.max(max, item.uniqueUserCount), 0),
      registerEvents: deviceClusters.reduce((sum, item) => sum + item.registerCount, 0),
    }),
    [deviceClusters, devicePagination.total],
  )

  const openCreateDrawer = () => {
    setEditingUser(null)
    form.resetFields()
    form.setFieldsValue({ roles: 'USER', status: 'ACTIVE' })
    setDrawerVisible(true)
  }

  const openEditDrawer = (user: User) => {
    setEditingUser(user)
    form.setFieldsValue({ ...user, roles: getPrimaryRole(user.roles) })
    setDrawerVisible(true)
  }

  const openPasswordModal = (user: User) => {
    setPasswordTargetUser(user)
    passwordForm.resetFields()
    setPasswordModalVisible(true)
  }

  const openCreditModal = (user: User) => {
    setCreditTargetUser(user)
    creditForm.resetFields()
    creditForm.setFieldsValue({ type: 'GIFT', amount: 10000 })
    setCreditModalVisible(true)
  }

  const openUserDetail = async (user: User) => {
    setDetailTargetUser(user)
    setDetailDrawerVisible(true)
    setDetailLoading(true)
    try {
      const data = (await adminUserService.getUserDetail(user.id)) as unknown as UserDetailData
      setDetailData(data)
    } catch {
      message.error('加载用户详情失败')
    } finally {
      setDetailLoading(false)
    }
  }

  const handleToggleStatus = async (user: User) => {
    const nextStatus = user.status === 'ACTIVE' ? 'BANNED' : 'ACTIVE'
    try {
      await adminUserService.updateStatus(user.id, nextStatus)
      message.success(`用户已${nextStatus === 'ACTIVE' ? '启用' : '封禁'}`)
      await loadUsers()
      await loadAccountSummary()
    } catch {
      message.error('操作失败')
    }
  }

  const handleDelete = async (userId: number) => {
    try {
      await adminUserService.deleteUser(userId)
      message.success('用户已删除')
      setSelectedRowKeys((prev) => prev.filter((key) => key !== userId))
      await loadUsers()
      await loadAccountSummary()
    } catch {
      message.error('删除失败')
    }
  }

  const handleSubmit = async () => {
    try {
      const values = await form.validateFields()
      const payload = {
        username: values.username,
        email: values.email,
        password: values.password,
        status: values.status,
        roles: values.roles,
      }

      if (editingUser) {
        await adminUserService.updateUser(editingUser.id, payload)
        message.success('用户信息已更新')
      } else {
        await adminUserService.createUser(payload)
        message.success('用户创建成功')
      }

      setDrawerVisible(false)
      form.resetFields()
      setEditingUser(null)
      await loadUsers(editingUser ? accountPagination.page : 1, accountPagination.size)
      await loadAccountSummary()
    } catch (error: unknown) {
      if (typeof error === 'object' && error && 'errorFields' in error) {
        return
      }
      message.error('保存失败')
    }
  }

  const handlePasswordSubmit = async () => {
    if (!passwordTargetUser) return
    try {
      const values = await passwordForm.validateFields()
      setPasswordSubmitting(true)
      await adminUserService.updatePassword(passwordTargetUser.id, values.password)
      message.success(`用户 ${passwordTargetUser.username} 的密码已成功修改`)
      setPasswordModalVisible(false)
      passwordForm.resetFields()
    } catch (error: any) {
      if (error?.message) {
        message.error(error.message)
      }
    } finally {
      setPasswordSubmitting(false)
    }
  }

  const handleCreditSubmit = async () => {
    if (!creditTargetUser) return
    try {
      const values = await creditForm.validateFields()
      setCreditSubmitting(true)
      const amount = Number(values.amount)
      const desc = values.description || '管理员后台调整'
      const type = values.type || 'GIFT'

      if (type === 'RECHARGE') {
        await adminCreditService.recharge(creditTargetUser.id, { amount, description: desc })
      } else if (type === 'GIFT') {
        await adminCreditService.gift(creditTargetUser.id, { amount, description: desc })
      } else {
        await adminCreditService.adjustBalance(creditTargetUser.id, { amount, description: desc })
      }

      message.success('字数字额调整成功')
      setCreditModalVisible(false)
      creditForm.resetFields()
      await loadUsers()
      await loadAccountSummary()
    } catch (error: any) {
      if (error?.message) {
        message.error(error.message)
      }
    } finally {
      setCreditSubmitting(false)
    }
  }

  // Batch actions
  const handleBatchStatus = async (status: string) => {
    if (selectedRowKeys.length === 0) return
    try {
      const userIds = selectedRowKeys.map(Number)
      await adminUserService.batchUpdateStatus(userIds, status)
      message.success(`已批量${status === 'ACTIVE' ? '启用' : '封禁'} ${userIds.length} 个账号`)
      setSelectedRowKeys([])
      await loadUsers()
      await loadAccountSummary()
    } catch {
      message.error('批量更新失败')
    }
  }

  const handleBatchDelete = async () => {
    if (selectedRowKeys.length === 0) return
    try {
      const userIds = selectedRowKeys.map(Number)
      await adminUserService.batchDeleteUsers(userIds)
      message.success(`已成功删除 ${userIds.length} 个账号`)
      setSelectedRowKeys([])
      await loadUsers()
      await loadAccountSummary()
    } catch {
      message.error('批量删除失败')
    }
  }

  const handleBatchGiftSubmit = async () => {
    if (selectedRowKeys.length === 0) return
    try {
      const values = await batchGiftForm.validateFields()
      setBatchGiftSubmitting(true)
      const userIds = selectedRowKeys.map(Number)
      await adminUserService.batchGiftCredits(userIds, Number(values.amount), values.description)
      message.success(`已成功向 ${userIds.length} 个用户发放字数奖励`)
      setBatchGiftModalVisible(false)
      batchGiftForm.resetFields()
      setSelectedRowKeys([])
      await loadUsers()
      await loadAccountSummary()
    } catch (error: any) {
      if (error?.message) {
        message.error(error.message)
      }
    } finally {
      setBatchGiftSubmitting(false)
    }
  }

  // Export CSV
  const handleExportCSV = () => {
    if (users.length === 0) {
      message.warning('当前列表无数据可导出')
      return
    }

    const headers = [
      '用户ID',
      '用户名',
      '邮箱',
      '角色',
      '状态',
      '当前字数余额',
      '累计充值字数',
      '累计消费字数',
      '累计赠送字数',
      '作品数',
      'AI任务数',
      '注册IP',
      '最近登录IP',
      '注册时间',
      '最后登录时间',
    ]

    const rows = users.map((u) => [
      u.id,
      `"${u.username.replace(/"/g, '""')}"`,
      `"${u.email.replace(/"/g, '""')}"`,
      getPrimaryRole(u.roles),
      u.status,
      u.balance + u.dailyFreeBalance,
      u.totalRecharged,
      u.totalConsumed,
      u.totalGifted,
      u.novelCount,
      u.aiTaskCount,
      u.registerIp,
      u.lastLoginIp,
      u.createdAt,
      u.lastLoginAt,
    ])

    const csvContent =
      '\uFEFF' + [headers.join(','), ...rows.map((r) => r.join(','))].join('\n')
    const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.setAttribute('href', url)
    link.setAttribute('download', `user_accounts_${new Date().toISOString().slice(0, 10)}.csv`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
    message.success('已导出用户数据为 CSV')
  }

  const accountColumns: ColumnsType<User> = [
    {
      title: 'ID',
      dataIndex: 'id',
      key: 'id',
      width: 75,
      render: (value: number) => <Text code>#{value}</Text>,
    },
    {
      title: '账号 & 邮箱',
      dataIndex: 'username',
      key: 'username',
      render: (_value, record) => (
        <div
          style={{ cursor: 'pointer' }}
          onClick={() => void openUserDetail(record)}
        >
          <UserAvatar
            name={record.username}
            subtitle={record.email}
          />
        </div>
      ),
    },
    {
      title: '角色',
      dataIndex: 'roles',
      key: 'roles',
      width: 100,
      render: (roles: string) => (
        <StatusTag status={getPrimaryRole(roles) || 'default'} text={getPrimaryRole(roles) || '-'} />
      ),
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 95,
      render: (status: string) => <StatusTag status={status} />,
    },
    {
      title: '字数余额',
      key: 'credits',
      width: 170,
      sorter: (a, b) => a.balance + a.dailyFreeBalance - b.balance - b.dailyFreeBalance,
      render: (_value, record) => (
        <div style={{ display: 'grid', gap: 2 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
            <span style={{ color: designTokens.text.primary, fontWeight: 700, fontSize: 14 }}>
              {(record.balance + record.dailyFreeBalance).toLocaleString()}
            </span>
            <Tag color="cyan" style={{ margin: 0, fontSize: 11 }}>字</Tag>
          </div>
          <span style={{ color: designTokens.text.tertiary, fontSize: 12 }}>
            赠送 {record.totalGifted.toLocaleString()} / 消费 {record.totalConsumed.toLocaleString()}
          </span>
        </div>
      ),
    },
    {
      title: '创作资产',
      key: 'content',
      width: 140,
      render: (_value, record) => (
        <div style={{ display: 'grid', gap: 2 }}>
          <span style={{ color: designTokens.text.primary, fontWeight: 600 }}>{record.novelCount} 部作品</span>
          <span style={{ color: designTokens.text.tertiary, fontSize: 12 }}>{record.aiTaskCount} 次 AI 任务</span>
        </div>
      ),
    },
    {
      title: '登录/注册线索',
      key: 'login',
      width: 180,
      render: (_value, record) => (
        <div style={{ display: 'grid', gap: 2 }}>
          <Text code style={{ width: 140 }} ellipsis={{ tooltip: record.lastLoginIp || record.registerIp || '-' }}>
            {record.lastLoginIp || record.registerIp || '-'}
          </Text>
          <span style={{ color: designTokens.text.tertiary, fontSize: 11 }}>
            加入: {record.createdAt ? record.createdAt.slice(0, 10) : '-'}
          </span>
        </div>
      ),
    },
    {
      title: '操作',
      key: 'action',
      width: 250,
      fixed: 'right',
      render: (_value, record) => {
        const isBanned = record.status === 'BANNED' || record.status === 'INACTIVE'
        return (
          <Space size={6} wrap>
            <ActionButton
              variant="default"
              icon={<EyeOutlined />}
              onClick={() => void openUserDetail(record)}
            >
              详情
            </ActionButton>
            <ActionButton
              variant="default"
              icon={<KeyOutlined />}
              onClick={() => openPasswordModal(record)}
            >
              改密
            </ActionButton>
            <ActionButton
              variant="primary"
              icon={<DollarOutlined />}
              onClick={() => openCreditModal(record)}
            >
              调额
            </ActionButton>
            <Dropdown
              menu={{
                items: [
                  {
                    key: 'edit',
                    icon: <EditOutlined />,
                    label: '编辑信息',
                    onClick: () => openEditDrawer(record),
                  },
                  {
                    key: 'toggleStatus',
                    icon: isBanned ? <CheckCircleOutlined style={{ color: '#52c41a' }} /> : <StopOutlined style={{ color: '#fa8c16' }} />,
                    label: isBanned ? '解封 / 启用' : '封禁账号',
                    onClick: () => void handleToggleStatus(record),
                  },
                  {
                    type: 'divider',
                  },
                  {
                    key: 'delete',
                    icon: <DeleteOutlined style={{ color: '#ff4d4f' }} />,
                    label: <span style={{ color: '#ff4d4f' }}>删除账号</span>,
                    onClick: () => {
                      Modal.confirm({
                        title: '确认删除该用户？',
                        content: `账号 ${record.username} 删除后无法恢复，名下角色关联也将被清除。`,
                        okText: '确认删除',
                        okType: 'danger',
                        cancelText: '取消',
                        onOk: () => void handleDelete(record.id),
                      })
                    },
                  },
                ],
              }}
              trigger={['click']}
            >
              <Button type="text" size="small" icon={<MoreOutlined />} />
            </Dropdown>
          </Space>
        )
      },
    },
  ]

  const deviceColumns: ColumnsType<DeviceCluster> = [
    {
      title: '线索类型',
      dataIndex: 'groupBy',
      key: 'groupBy',
      width: 120,
      render: (value: DeviceCluster['groupBy']) => (
        <StatusTag status="processing" text={groupByLabelMap[value]} showIcon={false} />
      ),
    },
    {
      title: '线索值',
      dataIndex: 'groupKey',
      key: 'groupKey',
      width: 260,
      render: (value: string) => (
        <Text code ellipsis={{ tooltip: value }} style={{ maxWidth: 220, display: 'inline-block' }}>
          {value || '-'}
        </Text>
      ),
    },
    {
      title: '关联账号数',
      dataIndex: 'uniqueUserCount',
      key: 'uniqueUserCount',
      width: 120,
      render: (value: number) => <span style={{ fontWeight: 700, color: '#f27362' }}>{value} 个</span>,
    },
    {
      title: '关联用户名',
      dataIndex: 'usernames',
      key: 'usernames',
      render: (value: string) => (
        <Text ellipsis={{ tooltip: value }} style={{ maxWidth: 300, display: 'inline-block' }}>
          {value || '-'}
        </Text>
      ),
    },
    {
      title: '样本 IP',
      dataIndex: 'sampleIp',
      key: 'sampleIp',
      width: 160,
      render: (value: string) => <Text code>{value || '-'}</Text>,
    },
    {
      title: '最后活跃时间',
      dataIndex: 'lastSeenAt',
      key: 'lastSeenAt',
      width: 180,
      render: (value: string) => value || '-',
    },
  ]

  const accountTablePagination: TablePaginationConfig = {
    current: accountPagination.page,
    pageSize: accountPagination.size,
    total: accountPagination.total,
    showSizeChanger: true,
    showTotal: (total) => `共 ${total} 个用户`,
  }

  const deviceTablePagination: TablePaginationConfig = {
    current: devicePagination.page,
    pageSize: devicePagination.size,
    total: devicePagination.total,
    showSizeChanger: true,
    showTotal: (total) => `共 ${total} 条同设备线索`,
  }

  return (
    <PageContainer
      title="用户管理"
      description="全方位管理注册用户、账号密码、字数资产调配与多账号关联溯源"
      icon={<UserOutlined />}
      breadcrumb={[{ title: '用户管理' }]}
      extra={
        <Space>
          <Button icon={<DownloadOutlined />} onClick={handleExportCSV}>
            导出 CSV
          </Button>
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreateDrawer}>
            创建用户
          </Button>
        </Space>
      }
    >
      <Tabs
        activeKey={activeTab}
        onChange={setActiveTab}
        items={[
          {
            key: 'accounts',
            label: '账户列表',
            children: (
              <>
                <div style={{ display: 'grid', gap: 20, gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', marginBottom: 20 }}>
                  <StatCard title="用户总数" value={accountMetrics.total} icon={<UserOutlined />} gradient={['#4ea7ff', '#7070ff']} />
                  <StatCard title="正常状态" value={accountMetrics.active} icon={<CheckCircleOutlined />} gradient={['#38d0a3', '#4ea7ff']} />
                  <StatCard title="全站可用字数" value={accountMetrics.totalBalance.toLocaleString()} icon={<DollarOutlined />} gradient={['#f3a45c', '#f27362']} />
                  <StatCard title="管理员数" value={accountMetrics.admins} icon={<RadarChartOutlined />} gradient={['#b28cff', '#4ea7ff']} />
                </div>

                {/* Batch Action Toolbar */}
                {selectedRowKeys.length > 0 && (
                  <div
                    style={{
                      background: 'rgba(78, 167, 255, 0.08)',
                      border: '1px solid rgba(78, 167, 255, 0.25)',
                      borderRadius: 12,
                      padding: '10px 18px',
                      marginBottom: 16,
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'space-between',
                      flexWrap: 'wrap',
                      gap: 12,
                    }}
                  >
                    <Space size={12}>
                      <Text strong style={{ color: designTokens.text.primary }}>
                        已选中 <span style={{ color: '#1677ff' }}>{selectedRowKeys.length}</span> 个用户
                      </Text>
                      <Button size="small" onClick={() => setSelectedRowKeys([])}>
                        取消选择
                      </Button>
                    </Space>
                    <Space wrap>
                      <Button
                        size="small"
                        icon={<CheckCircleOutlined />}
                        style={{ color: '#52c41a', borderColor: '#52c41a' }}
                        onClick={() => void handleBatchStatus('ACTIVE')}
                      >
                        批量启用
                      </Button>
                      <Button
                        size="small"
                        icon={<StopOutlined />}
                        style={{ color: '#fa8c16', borderColor: '#fa8c16' }}
                        onClick={() => void handleBatchStatus('BANNED')}
                      >
                        批量封禁
                      </Button>
                      <Button
                        size="small"
                        icon={<GiftOutlined />}
                        type="primary"
                        style={{ background: '#722ed1', borderColor: '#722ed1' }}
                        onClick={() => {
                          batchGiftForm.resetFields()
                          batchGiftForm.setFieldsValue({ amount: 10000, description: '管理员批量发放' })
                          setBatchGiftModalVisible(true)
                        }}
                      >
                        批量赠送字数
                      </Button>
                      <Popconfirm
                        title={`确认批量删除选中的 ${selectedRowKeys.length} 个账号？`}
                        description="此操作不可撤销！"
                        okText="确认删除"
                        okType="danger"
                        cancelText="取消"
                        onConfirm={() => void handleBatchDelete()}
                      >
                        <Button size="small" danger icon={<DeleteOutlined />}>
                          批量删除
                        </Button>
                      </Popconfirm>
                    </Space>
                  </div>
                )}

                <DataTable
                  title="用户列表"
                  description="管理用户凭证、账号启停与字数资产明细。"
                  columns={accountColumns}
                  dataSource={users}
                  loading={usersLoading}
                  rowKey="id"
                  searchPlaceholder="搜索用户名 / 邮箱"
                  searchValue={accountSearchText}
                  onSearchChange={setAccountSearchText}
                  onSearch={() => void loadUsers(1, accountPagination.size)}
                  onRefresh={() => void loadUsers(accountPagination.page, accountPagination.size)}
                  rowSelection={{
                    selectedRowKeys,
                    onChange: setSelectedRowKeys,
                  }}
                  toolbar={
                    <Space wrap>
                      <Select
                        allowClear
                        placeholder="账号状态"
                        style={{ width: 130 }}
                        value={statusFilter}
                        onChange={(value) => {
                          setStatusFilter(value)
                          void loadUsers(1, accountPagination.size, { status: value })
                        }}
                        options={[
                          { label: '启用 (ACTIVE)', value: 'ACTIVE' },
                          { label: '停用 (INACTIVE)', value: 'INACTIVE' },
                          { label: '封禁 (BANNED)', value: 'BANNED' },
                        ]}
                      />
                      <Select
                        allowClear
                        placeholder="角色权限"
                        style={{ width: 130 }}
                        value={roleFilter}
                        onChange={(value) => {
                          setRoleFilter(value)
                          void loadUsers(1, accountPagination.size, { role: value })
                        }}
                        options={[
                          { label: '普通用户 (USER)', value: 'USER' },
                          { label: '管理员 (ADMIN)', value: 'ADMIN' },
                        ]}
                      />
                    </Space>
                  }
                  pagination={accountTablePagination}
                  onChange={(pagination) => {
                    const nextPage = pagination.current || 1
                    const nextSize = pagination.pageSize || accountPagination.size
                    void loadUsers(nextPage, nextSize)
                  }}
                  scroll={{ x: 1300 }}
                />
              </>
            ),
          },
          {
            key: 'device-clues',
            label: '设备关联溯源',
            children: (
              <>
                {!deviceTableReady && (
                  <Alert
                    type="warning"
                    showIcon
                    message="设备线索表尚未初始化"
                    description="请先确保用户端已记录 user_auth_activity_logs 表。"
                    style={{ marginBottom: 16 }}
                  />
                )}

                <div style={{ display: 'grid', gap: 20, gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', marginBottom: 20 }}>
                  <StatCard title="命中群组" value={deviceMetrics.groups} icon={<RadarChartOutlined />} gradient={['#38d0a3', '#4ea7ff']} loading={deviceLoading} />
                  <StatCard title="关联账号总数" value={deviceMetrics.linkedAccounts} icon={<UserOutlined />} gradient={['#55c98d', '#38d0a3']} loading={deviceLoading} />
                  <StatCard title="最大同组账号" value={deviceMetrics.maxUsers} icon={<RadarChartOutlined />} gradient={['#f3a45c', '#f27362']} loading={deviceLoading} />
                  <StatCard title="注册事件记录" value={deviceMetrics.registerEvents} icon={<RadarChartOutlined />} gradient={['#b28cff', '#4ea7ff']} loading={deviceLoading} />
                </div>

                <DataTable
                  title="设备线索"
                  description="按浏览器 ID、设备指纹或 IP 聚合，快速排查同设备多账号注册与羊毛刷号行为。"
                  columns={deviceColumns}
                  dataSource={deviceClusters}
                  loading={deviceLoading}
                  rowKey={(record) => `${record.groupBy}-${record.groupKey}`}
                  searchPlaceholder="搜索账号 / 邮箱 / 指纹 / IP"
                  searchValue={deviceKeyword}
                  onSearchChange={setDeviceKeyword}
                  onSearch={handleDeviceSearch}
                  onRefresh={() => void loadDeviceClusters(devicePagination.page, devicePagination.size)}
                  toolbar={
                    <Space wrap>
                      <Select
                        value={deviceGroupBy}
                        style={{ width: 140 }}
                        onChange={(value: DeviceCluster['groupBy']) => setDeviceGroupBy(value)}
                        options={[
                          { label: '浏览器 ID', value: 'browser_id' },
                          { label: '设备指纹', value: 'fingerprint_hash' },
                          { label: 'IP 地址', value: 'ip_address' },
                        ]}
                      />
                      <InputNumber
                        min={1}
                        max={100}
                        value={deviceMinUsers}
                        onChange={(value) => setDeviceMinUsers(Number(value || 1))}
                        addonBefore="至少账号数"
                      />
                      <InputNumber
                        min={1}
                        max={365}
                        value={deviceDays}
                        onChange={(value) => setDeviceDays(Number(value || 30))}
                        addonBefore="近几天"
                      />
                      <Button type="primary" onClick={handleDeviceSearch}>
                        查询
                      </Button>
                    </Space>
                  }
                  pagination={deviceTablePagination}
                  onChange={(pagination) => {
                    const nextPage = pagination.current || 1
                    const nextSize = pagination.pageSize || devicePagination.size
                    void loadDeviceClusters(nextPage, nextSize)
                  }}
                />
              </>
            ),
          },
        ]}
      />

      {/* Create / Edit User Drawer */}
      <Drawer
        title={editingUser ? `编辑用户: ${editingUser.username}` : '创建新用户'}
        open={drawerVisible}
        width={460}
        onClose={() => {
          setDrawerVisible(false)
          setEditingUser(null)
          form.resetFields()
        }}
        extra={
          <Space>
            <Button
              onClick={() => {
                setDrawerVisible(false)
                setEditingUser(null)
                form.resetFields()
              }}
            >
              取消
            </Button>
            <Button type="primary" onClick={() => void handleSubmit()}>
              {editingUser ? '保存修改' : '创建账号'}
            </Button>
          </Space>
        }
      >
        <Form form={form} layout="vertical" requiredMark={false}>
          <Form.Item name="username" label="用户名" rules={[{ required: true, message: '请输入用户名' }]}>
            <Input placeholder="输入登录用户名" disabled={!!editingUser} />
          </Form.Item>
          <Form.Item
            name="email"
            label="邮箱"
            rules={[
              { required: true, message: '请输入邮箱' },
              { type: 'email', message: '请输入有效邮箱地址' },
            ]}
          >
            <Input placeholder="用于通知与找回" />
          </Form.Item>
          {!editingUser && (
            <Form.Item name="password" label="初始密码" rules={[{ required: true, message: '请输入初始密码' }]}>
              <Input.Password placeholder="设置初始密码（至少 6 位）" />
            </Form.Item>
          )}
          <Form.Item name="roles" label="角色权限" rules={[{ required: true, message: '请选择角色' }]}>
            <Select
              options={[
                { label: '普通用户 (USER)', value: 'USER' },
                { label: '管理员 (ADMIN)', value: 'ADMIN' },
              ]}
            />
          </Form.Item>
          <Form.Item name="status" label="账号状态" rules={[{ required: true, message: '请选择状态' }]}>
            <Select
              options={[
                { label: '正常启用 (ACTIVE)', value: 'ACTIVE' },
                { label: '停用 (INACTIVE)', value: 'INACTIVE' },
                { label: '封禁 (BANNED)', value: 'BANNED' },
              ]}
            />
          </Form.Item>
        </Form>
      </Drawer>

      {/* Change Password Modal */}
      <Modal
        title={
          <Space>
            <KeyOutlined style={{ color: '#1677ff' }} />
            <span>修改账号密码 - {passwordTargetUser?.username}</span>
          </Space>
        }
        open={passwordModalVisible}
        onCancel={() => setPasswordModalVisible(false)}
        confirmLoading={passwordSubmitting}
        onOk={() => void handlePasswordSubmit()}
        okText="确认修改密码"
        cancelText="取消"
        destroyOnClose
      >
        <div style={{ margin: '16px 0' }}>
          <Alert
            type="info"
            showIcon
            message="重置提示"
            description="修改密码后该用户需使用新密码登录。密码长度不能少于 6 位。"
            style={{ marginBottom: 16 }}
          />
          <Form form={passwordForm} layout="vertical" requiredMark={false}>
            <Form.Item
              name="password"
              label="新登录密码"
              rules={[
                { required: true, message: '请输入新密码' },
                { min: 6, message: '密码长度至少 6 位' },
              ]}
            >
              <Input.Password
                placeholder="请输入新密码"
                addonAfter={
                  <Tooltip title="一键生成强随机密码">
                    <Button
                      type="link"
                      size="small"
                      style={{ padding: 0 }}
                      onClick={() => {
                        const random = generateRandomPassword()
                        passwordForm.setFieldsValue({ password: random, confirmPassword: random })
                        navigator.clipboard.writeText(random)
                        message.success(`已生成随机密码并复制到剪贴板: ${random}`)
                      }}
                    >
                      随机生成
                    </Button>
                  </Tooltip>
                }
              />
            </Form.Item>
            <Form.Item
              name="confirmPassword"
              label="确认新密码"
              dependencies={['password']}
              rules={[
                { required: true, message: '请再次输入新密码' },
                ({ getFieldValue }) => ({
                  validator(_, value) {
                    if (!value || getFieldValue('password') === value) {
                      return Promise.resolve()
                    }
                    return Promise.reject(new Error('两次输入的密码不一致'))
                  },
                }),
              ]}
            >
              <Input.Password placeholder="再次确认新密码" />
            </Form.Item>
          </Form>
        </div>
      </Modal>

      {/* Adjust Credits Modal */}
      <Modal
        title={
          <Space>
            <DollarOutlined style={{ color: '#fa8c16' }} />
            <span>调整字数资产 - {creditTargetUser?.username}</span>
          </Space>
        }
        open={creditModalVisible}
        onCancel={() => setCreditModalVisible(false)}
        confirmLoading={creditSubmitting}
        onOk={() => void handleCreditSubmit()}
        okText="确认调整"
        cancelText="取消"
        destroyOnClose
      >
        <div style={{ margin: '16px 0' }}>
          <div
            style={{
              background: 'rgba(250, 140, 22, 0.08)',
              padding: '12px 16px',
              borderRadius: 10,
              marginBottom: 16,
              display: 'flex',
              justifyContent: 'space-between',
              alignItems: 'center',
            }}
          >
            <div>
              <span style={{ color: designTokens.text.secondary }}>当前可用总字数：</span>
              <span style={{ fontWeight: 700, fontSize: 16, color: '#fa8c16' }}>
                {creditTargetUser ? (creditTargetUser.balance + creditTargetUser.dailyFreeBalance).toLocaleString() : 0}
              </span>
              <span style={{ fontSize: 12, color: designTokens.text.tertiary, marginLeft: 4 }}>字</span>
            </div>
            <Tag color="orange">用户ID: #{creditTargetUser?.id}</Tag>
          </div>

          <Form form={creditForm} layout="vertical" requiredMark={false}>
            <Form.Item name="type" label="调整类型" rules={[{ required: true }]}>
              <Radio.Group buttonStyle="solid">
                <Radio.Button value="GIFT">🎁 赠送字数 (+)</Radio.Button>
                <Radio.Button value="RECHARGE">💳 人工充值 (+)</Radio.Button>
                <Radio.Button value="ADMIN_ADJUST">⚖️ 增减微调 (+/-)</Radio.Button>
              </Radio.Group>
            </Form.Item>

            <Form.Item
              name="amount"
              label="变动字数"
              rules={[{ required: true, message: '请输入变动字数' }]}
            >
              <InputNumber
                style={{ width: '100%' }}
                min={-100000000}
                max={100000000}
                step={10000}
                addonAfter="字"
                placeholder="输入字数金额"
              />
            </Form.Item>

            {/* Quick preset chips */}
            <div style={{ marginBottom: 16, display: 'flex', flexWrap: 'wrap', gap: 6 }}>
              {[10000, 50000, 100000, 500000, 1000000].map((amt) => (
                <Tag
                  key={amt}
                  color="blue"
                  style={{ cursor: 'pointer', padding: '2px 8px' }}
                  onClick={() => creditForm.setFieldsValue({ amount: amt })}
                >
                  +{amt >= 10000 ? `${amt / 10000}万字` : `${amt}字`}
                </Tag>
              ))}
            </div>

            <Form.Item name="description" label="变动原因备注">
              <Input.TextArea rows={2} placeholder="例如：新用户福利补发、客服工单赠送、异常扣除等" />
            </Form.Item>
          </Form>
        </div>
      </Modal>

      {/* Batch Gift Modal */}
      <Modal
        title={
          <Space>
            <GiftOutlined style={{ color: '#722ed1' }} />
            <span>批量发放字数点</span>
          </Space>
        }
        open={batchGiftModalVisible}
        onCancel={() => setBatchGiftModalVisible(false)}
        confirmLoading={batchGiftSubmitting}
        onOk={() => void handleBatchGiftSubmit()}
        okText={`确认向 ${selectedRowKeys.length} 人发放`}
        cancelText="取消"
        destroyOnClose
      >
        <div style={{ margin: '16px 0' }}>
          <Alert
            type="info"
            showIcon
            message={`本次将同时向 ${selectedRowKeys.length} 位选中的用户发放字数奖励。`}
            style={{ marginBottom: 16 }}
          />
          <Form form={batchGiftForm} layout="vertical" requiredMark={false}>
            <Form.Item
              name="amount"
              label="每人发放字数"
              rules={[{ required: true, message: '请输入发放字数' }]}
            >
              <InputNumber
                style={{ width: '100%' }}
                min={100}
                max={10000000}
                step={10000}
                addonAfter="字"
                placeholder="输入每人赠送字数"
              />
            </Form.Item>

            <div style={{ marginBottom: 16, display: 'flex', flexWrap: 'wrap', gap: 6 }}>
              {[10000, 20000, 50000, 100000, 200000].map((amt) => (
                <Tag
                  key={amt}
                  color="purple"
                  style={{ cursor: 'pointer', padding: '2px 8px' }}
                  onClick={() => batchGiftForm.setFieldsValue({ amount: amt })}
                >
                  +{amt / 10000}万字/人
                </Tag>
              ))}
            </div>

            <Form.Item name="description" label="发放原因">
              <Input placeholder="例如：全服活动赠送、节日福利" />
            </Form.Item>
          </Form>
        </div>
      </Modal>

      {/* User Detail Drawer */}
      <Drawer
        title={
          <Space>
            <UserOutlined />
            <span>用户全景资产详情: {detailTargetUser?.username}</span>
          </Space>
        }
        open={detailDrawerVisible}
        width={720}
        onClose={() => {
          setDetailDrawerVisible(false)
          setDetailTargetUser(null)
          setDetailData(null)
        }}
      >
        {detailTargetUser && (
          <div style={{ display: 'grid', gap: 20 }}>
            {/* Hero Header */}
            <div
              style={{
                background: 'linear-gradient(135deg, rgba(78, 167, 255, 0.12) 0%, rgba(112, 112, 255, 0.06) 100%)',
                border: '1px solid rgba(78, 167, 255, 0.2)',
                borderRadius: 16,
                padding: '20px 24px',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
              }}
            >
              <div style={{ display: 'flex', alignItems: 'center', gap: 16 }}>
                <div
                  style={{
                    width: 54,
                    height: 54,
                    borderRadius: 27,
                    background: 'linear-gradient(135deg, #4ea7ff 0%, #7070ff 100%)',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    color: '#fff',
                    fontSize: 22,
                    fontWeight: 700,
                  }}
                >
                  {detailTargetUser.username.slice(0, 2).toUpperCase()}
                </div>
                <div>
                  <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                    <Text strong style={{ fontSize: 18 }}>
                      {detailTargetUser.username}
                    </Text>
                    <StatusTag status={detailTargetUser.status} />
                    <StatusTag status={getPrimaryRole(detailTargetUser.roles) || 'USER'} />
                  </div>
                  <div style={{ color: designTokens.text.secondary, fontSize: 13, marginTop: 4 }}>
                    {detailTargetUser.email} · ID: #{detailTargetUser.id}
                  </div>
                </div>
              </div>
              <Space>
                <Button size="small" icon={<KeyOutlined />} onClick={() => openPasswordModal(detailTargetUser)}>
                  修改密码
                </Button>
                <Button size="small" type="primary" icon={<DollarOutlined />} onClick={() => openCreditModal(detailTargetUser)}>
                  调整字数
                </Button>
              </Space>
            </div>

            <Tabs
              defaultActiveKey="assets"
              items={[
                {
                  key: 'assets',
                  label: (
                    <span>
                      <DollarOutlined /> 资产与配额
                    </span>
                  ),
                  children: (
                    <div style={{ display: 'grid', gap: 16 }}>
                      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 12 }}>
                        <StatCard
                          title="可用字数总额"
                          value={(detailTargetUser.balance + detailTargetUser.dailyFreeBalance).toLocaleString()}
                          icon={<DollarOutlined />}
                          gradient={['#4ea7ff', '#7070ff']}
                        />
                        <StatCard
                          title="每日免费字数"
                          value={detailTargetUser.dailyFreeBalance.toLocaleString()}
                          icon={<GiftOutlined />}
                          gradient={['#38d0a3', '#4ea7ff']}
                        />
                        <StatCard
                          title="累计充值字数"
                          value={detailTargetUser.totalRecharged.toLocaleString()}
                          icon={<DollarOutlined />}
                          gradient={['#f3a45c', '#f27362']}
                        />
                        <StatCard
                          title="累计获赠字数"
                          value={detailTargetUser.totalGifted.toLocaleString()}
                          icon={<GiftOutlined />}
                          gradient={['#b28cff', '#4ea7ff']}
                        />
                        <StatCard
                          title="累计消费字数"
                          value={detailTargetUser.totalConsumed.toLocaleString()}
                          icon={<DollarOutlined />}
                          gradient={['#f27362', '#ff5722']}
                        />
                        <StatCard
                          title="冻结中字数"
                          value={detailTargetUser.frozenAmount.toLocaleString()}
                          icon={<StopOutlined />}
                          gradient={['#8c8c8c', '#595959']}
                        />
                      </div>

                      <Descriptions bordered column={2} size="small">
                        <Descriptions.Item label="注册时间">{detailTargetUser.createdAt || '-'}</Descriptions.Item>
                        <Descriptions.Item label="最后登录">{detailTargetUser.lastLoginAt || '-'}</Descriptions.Item>
                        <Descriptions.Item label="注册 IP">{detailTargetUser.registerIp || '-'}</Descriptions.Item>
                        <Descriptions.Item label="最后登录 IP">{detailTargetUser.lastLoginIp || '-'}</Descriptions.Item>
                        <Descriptions.Item label="浏览器标识">{detailTargetUser.browserId || '-'}</Descriptions.Item>
                        <Descriptions.Item label="指纹哈希">{detailTargetUser.fingerprintHash || '-'}</Descriptions.Item>
                      </Descriptions>
                    </div>
                  ),
                },
                {
                  key: 'novels',
                  label: (
                    <span>
                      <BookOutlined /> 名下作品 ({detailData?.novels?.length ?? detailTargetUser.novelCount})
                    </span>
                  ),
                  children: (
                    <Table
                      loading={detailLoading}
                      size="small"
                      rowKey="id"
                      dataSource={detailData?.novels || []}
                      pagination={false}
                      columns={[
                        {
                          title: '作品名称',
                          dataIndex: 'title',
                          key: 'title',
                          render: (title: string) => <strong>{title}</strong>,
                        },
                        {
                          title: '题材',
                          dataIndex: 'genre',
                          key: 'genre',
                          render: (genre: string) => <Tag>{genre || '未设定'}</Tag>,
                        },
                        {
                          title: '状态',
                          dataIndex: 'status',
                          key: 'status',
                          render: (status: string) => <StatusTag status={status} />,
                        },
                        {
                          title: '章节数',
                          dataIndex: 'chapter_count',
                          key: 'chapter_count',
                          render: (count: number) => `${count} 章`,
                        },
                        {
                          title: '总字数',
                          dataIndex: 'word_count',
                          key: 'word_count',
                          render: (words: number) => `${(words || 0).toLocaleString()} 字`,
                        },
                        {
                          title: '更新时间',
                          dataIndex: 'updated_at',
                          key: 'updated_at',
                          render: (time: string) => (time ? time.slice(0, 16) : '-'),
                        },
                      ]}
                    />
                  ),
                },
                {
                  key: 'tasks',
                  label: (
                    <span>
                      <RobotOutlined /> AI 任务 ({detailData?.tasks?.length ?? detailTargetUser.aiTaskCount})
                    </span>
                  ),
                  children: (
                    <Table
                      loading={detailLoading}
                      size="small"
                      rowKey="id"
                      dataSource={detailData?.tasks || []}
                      pagination={false}
                      columns={[
                        {
                          title: '任务名称',
                          dataIndex: 'name',
                          key: 'name',
                        },
                        {
                          title: '类型',
                          dataIndex: 'type',
                          key: 'type',
                          render: (type: string) => <Tag color="geekblue">{type}</Tag>,
                        },
                        {
                          title: '状态',
                          dataIndex: 'status',
                          key: 'status',
                          render: (status: string) => <StatusTag status={status} />,
                        },
                        {
                          title: '字数消耗',
                          dataIndex: 'actual_cost',
                          key: 'actual_cost',
                          render: (cost: number) => `${(cost || 0).toLocaleString()} 点`,
                        },
                        {
                          title: '创建时间',
                          dataIndex: 'created_at',
                          key: 'created_at',
                          render: (time: string) => (time ? time.slice(0, 16) : '-'),
                        },
                      ]}
                    />
                  ),
                },
                {
                  key: 'authLogs',
                  label: (
                    <span>
                      <SafetyCertificateOutlined /> 登录与设备轨迹 ({detailData?.authLogs?.length ?? 0})
                    </span>
                  ),
                  children: (
                    <Table
                      loading={detailLoading}
                      size="small"
                      rowKey="id"
                      dataSource={detailData?.authLogs || []}
                      pagination={{ pageSize: 5 }}
                      columns={[
                        {
                          title: '事件',
                          dataIndex: 'event_type',
                          key: 'event_type',
                          render: (type: string) => <Tag color={type === 'REGISTER' ? 'green' : 'blue'}>{type}</Tag>,
                        },
                        {
                          title: 'IP 地址',
                          dataIndex: 'ip_address',
                          key: 'ip_address',
                          render: (ip: string) => <Text code>{ip || '-'}</Text>,
                        },
                        {
                          title: '浏览器 ID',
                          dataIndex: 'browser_id',
                          key: 'browser_id',
                          ellipsis: true,
                        },
                        {
                          title: '时间',
                          dataIndex: 'created_at',
                          key: 'created_at',
                        },
                      ]}
                    />
                  ),
                },
              ]}
            />
          </div>
        )}
      </Drawer>
    </PageContainer>
  )
}

export default UserList
