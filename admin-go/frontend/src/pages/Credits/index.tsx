import { useEffect, useState } from 'react'
import {
  Input,
  Space,
  Modal,
  Form,
  InputNumber,
  message,
  Row,
  Col,
  Select,
  DatePicker,
  Tabs,
  Typography,
  Button,
  Popconfirm,
  Switch,
  Divider,
} from 'antd'
import {
  GiftOutlined,
  DollarOutlined,
  EditOutlined,
  ThunderboltOutlined,
  WalletOutlined,
  PlusOutlined,
  DeleteOutlined,
  CopyOutlined,
  DownloadOutlined,
  TeamOutlined,
} from '@ant-design/icons'
import styled from '@emotion/styled'
import dayjs from 'dayjs'
import {
  adminCreditService,
  UserCredit,
  CreditTransaction,
  CreditStatistics,
  ModelUsageStats,
  CreditPackage,
  CreditRedeemCode,
  CreditRedeemCodePayload,
  YiPayConfig,
  InviteRecord,
} from '@/services/adminCreditService'
import { PageContainer, DataTable, StatCard, StatusTag, ActionButton, InfoCard } from '@/components'

const { Text } = Typography

const shouldForwardProp = (prop: string) => !prop.startsWith('$')

const BalanceText = styled.span`
  color: #0ea5e9;
  font-weight: 700;
  font-size: 14px;
`

const AmountText = styled('span', { shouldForwardProp })<{ $positive?: boolean }>`
  color: ${props => (props.$positive ? '#22c55e' : '#ef4444')};
  font-weight: 600;
`

const OverviewGrid = styled.div`
  display: grid;
  gap: 20px;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
`

const SectionStack = styled.div`
  display: grid;
  gap: 24px;
`

const ConfigGrid = styled.div`
  display: grid;
  gap: 20px;
  grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
`

const InlineConfigForm = styled(Form)`
  .ant-form-item {
    margin-bottom: 0;
  }
`

const CurrentValue = styled.span`
  display: inline-flex;
  align-items: center;
  padding: 6px 10px;
  border-radius: 999px;
  background: #eff6ff;
  color: #2563eb;
  font-size: 12px;
  font-weight: 700;
`

const PaymentActions = styled.div`
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
`

const yiPayTypeOptions = ['alipay', 'wxpay', 'qqpay', 'cashier'] as const
const defaultSupportedTypes: YiPayConfig['supportedTypes'] = ['alipay', 'wxpay']

const normalizeSupportedTypes = (value: unknown): YiPayConfig['supportedTypes'] => {
  const rawValues = Array.isArray(value)
    ? value
    : typeof value === 'string'
      ? value.split(',')
      : []

  const supportedTypes = rawValues
    .map(item => String(item).trim())
    .filter((item): item is YiPayConfig['supportedTypes'][number] =>
      yiPayTypeOptions.includes(item as YiPayConfig['supportedTypes'][number]),
    )

  return supportedTypes.length > 0 ? supportedTypes : defaultSupportedTypes
}

const normalizePaymentConfig = (config: Record<string, unknown>): YiPayConfig => ({
  enabled: Boolean(config.enabled ?? config.payment_yipay_enabled),
  gatewayUrl: String(config.gatewayUrl ?? config.payment_yipay_gateway_url ?? ''),
  pid: String(config.pid ?? config.payment_yipay_pid ?? ''),
  key: String(config.key ?? config.payment_yipay_key ?? ''),
  notifyUrl: String(config.notifyUrl ?? config.payment_yipay_notify_url ?? ''),
  returnUrl: String(config.returnUrl ?? config.payment_yipay_return_url ?? ''),
  orderExpireMinutes: Number(config.orderExpireMinutes ?? config.payment_order_expire_minutes ?? 30),
  supportedTypes: normalizeSupportedTypes(config.supportedTypes ?? config.payment_yipay_supported_types),
})

const buildPaymentConfigPayload = (config: YiPayConfig) => ({
  enabled: !!config.enabled,
  gatewayUrl: config.gatewayUrl || '',
  pid: config.pid || '',
  key: config.key || '',
  notifyUrl: config.notifyUrl || '',
  returnUrl: config.returnUrl || '',
  orderExpireMinutes: Number(config.orderExpireMinutes || 30),
  supportedTypes: config.supportedTypes || defaultSupportedTypes,
  payment_yipay_enabled: !!config.enabled,
  payment_yipay_gateway_url: config.gatewayUrl || '',
  payment_yipay_pid: config.pid || '',
  payment_yipay_key: config.key || '',
  payment_yipay_notify_url: config.notifyUrl || '',
  payment_yipay_return_url: config.returnUrl || '',
  payment_order_expire_minutes: Number(config.orderExpireMinutes || 30),
  payment_yipay_supported_types: (config.supportedTypes || defaultSupportedTypes).join(','),
})

const normalizeModelUsage = (item: ModelUsageStats): ModelUsageStats => ({
  ...item,
  totalInputTokens: Number(item.totalInputTokens ?? item.inputTokens ?? 0),
  totalOutputTokens: Number(item.totalOutputTokens ?? item.outputTokens ?? 0),
  totalCost: Number(item.totalCost ?? 0),
})

type RedeemUsageType = 'SINGLE_USE' | 'PER_USER_ONCE'

const getRedeemUsageType = (record?: CreditRedeemCode | null): RedeemUsageType => {
  if (!record) {
    return 'SINGLE_USE'
  }
  return record.maxTotalUses && record.maxTotalUses > 0 ? 'SINGLE_USE' : 'PER_USER_ONCE'
}

const getRedeemUsageLabel = (record: CreditRedeemCode) => {
  if (record.maxTotalUses && record.maxTotalUses > 0) {
    return `全局最多 ${record.maxTotalUses} 次`
  }
  return `每个用户最多 ${record.maxUsesPerUser || 1} 次`
}

const getRedeemUsageProgress = (record: CreditRedeemCode) => {
  if (record.maxTotalUses && record.maxTotalUses > 0) {
    return `${record.usedCount || 0} / ${record.maxTotalUses}`
  }
  return `${record.usedCount || 0} / 不限`
}

const CreditsPage = () => {
  const [activeTab, setActiveTab] = useState('users')
  const [loading, setLoading] = useState(false)
  const [userCredits, setUserCredits] = useState<UserCredit[]>([])
  const [transactions, setTransactions] = useState<CreditTransaction[]>([])
  const [statistics, setStatistics] = useState<CreditStatistics | null>(null)
  const [modelUsage, setModelUsage] = useState<ModelUsageStats[]>([])
  const [pagination, setPagination] = useState({ current: 1, pageSize: 20, total: 0 })
  const [keyword, setKeyword] = useState('')
  const [transactionType, setTransactionType] = useState<string>('')
  const [transactionUserId, setTransactionUserId] = useState<string>('')

  const [packages, setPackages] = useState<CreditPackage[]>([])
  const [packageModalVisible, setPackageModalVisible] = useState(false)
  const [editingPackage, setEditingPackage] = useState<CreditPackage | null>(null)
  const [packageForm] = Form.useForm()

  const [redeemCodes, setRedeemCodes] = useState<CreditRedeemCode[]>([])
  const [redeemPagination, setRedeemPagination] = useState({ current: 1, pageSize: 20, total: 0 })
  const [redeemKeyword, setRedeemKeyword] = useState('')
  const [redeemStatus, setRedeemStatus] = useState<string>('')
  const [redeemModalVisible, setRedeemModalVisible] = useState(false)
  const [redeemSaving, setRedeemSaving] = useState(false)
  const [editingRedeemCode, setEditingRedeemCode] = useState<CreditRedeemCode | null>(null)
  const [redeemForm] = Form.useForm()

  const [bonusLoading, setBonusLoading] = useState(false)
  const [registrationBonus, setRegistrationBonus] = useState<string>('0')
  const [bonusForm] = Form.useForm()

  const [paymentLoading, setPaymentLoading] = useState(false)
  const [paymentVerifyLoading, setPaymentVerifyLoading] = useState(false)
  const [paymentForm] = Form.useForm<YiPayConfig>()

  const [modalVisible, setModalVisible] = useState(false)
  const [modalType, setModalType] = useState<'recharge' | 'gift' | 'adjust'>('recharge')
  const [selectedUser, setSelectedUser] = useState<UserCredit | null>(null)
  const [form] = Form.useForm()
  const [inviteConfigLoading, setInviteConfigLoading] = useState(false)
  const [inviteForm] = Form.useForm()
  const [inviteRecords, setInviteRecords] = useState<InviteRecord[]>([])
  const [invitePagination, setInvitePagination] = useState({ current: 1, pageSize: 20, total: 0 })
  const [inviteKeyword, setInviteKeyword] = useState('')

  useEffect(() => {
    loadStatistics()
    loadModelUsage()
  }, [])

  useEffect(() => {
    if (activeTab === 'users') {
      loadUserCredits()
    } else if (activeTab === 'transactions') {
      loadTransactions()
    } else if (activeTab === 'redeemCodes') {
      loadRedeemCodes()
    } else if (activeTab === 'inviteConfig') {
      loadInviteConfig()
    } else if (activeTab === 'inviteRecords') {
      loadInviteRecords()
    } else if (activeTab === 'packages') {
      loadPackages()
      loadBonus()
      loadPaymentConfig()
    }
  }, [activeTab, pagination.current, pagination.pageSize, keyword, transactionType, transactionUserId, redeemPagination.current, redeemPagination.pageSize, redeemKeyword, redeemStatus, invitePagination.current, invitePagination.pageSize, inviteKeyword])

  const loadInviteConfig = async () => {
    setInviteConfigLoading(true)
    try {
      const config = await adminCreditService.getInviteConfig()
      if (!config.uninitialized) {
        inviteForm.setFieldsValue(config)
      }
    } catch {
      message.error('加载邀请配置失败')
    } finally {
      setInviteConfigLoading(false)
    }
  }

  const handleSaveInviteConfig = async () => {
    try {
      const values = await inviteForm.validateFields()
      setInviteConfigLoading(true)
      await adminCreditService.updateInviteConfig(values)
      message.success('邀请配置已保存')
      await loadInviteConfig()
    } catch (e: any) {
      message.error(e?.message || '保存邀请配置失败')
    } finally {
      setInviteConfigLoading(false)
    }
  }

  const loadInviteRecords = async () => {
    try {
      const res = await adminCreditService.getInviteRecords({
        page: invitePagination.current - 1,
        size: invitePagination.pageSize,
        keyword: inviteKeyword || undefined,
      })
      setInviteRecords(res.content || [])
      setInvitePagination(prev => ({ ...prev, total: res.totalElements || 0 }))
    } catch {
      message.error('加载邀请记录失败')
    }
  }

  const handleBlockInvite = async (id: number) => {
    try {
      await adminCreditService.blockInviteRelation(id)
      message.success('已封禁该邀请关系，后续返利将停止')
      loadInviteRecords()
    } catch {
      message.error('封禁失败')
    }
  }

  const loadPackages = async () => {
    setLoading(true)
    try {
      const res: any = await adminCreditService.getPackages()
      setPackages(res)
    } catch {
      message.error('加载套餐失败')
    } finally {
      setLoading(false)
    }
  }

  const loadBonus = async () => {
    try {
      const res: any = await adminCreditService.getRegistrationBonus()
      setRegistrationBonus(res)
      bonusForm.setFieldsValue({ amount: res })
    } catch {
      message.error('加载赠送配置失败')
    }
  }

  const loadPaymentConfig = async () => {
    try {
      const res = await adminCreditService.getPaymentConfig()
      paymentForm.setFieldsValue(normalizePaymentConfig((res as Record<string, unknown>) || {}))
    } catch {
      message.error('加载支付配置失败')
    }
  }

  const loadStatistics = async () => {
    try {
      const res = await adminCreditService.getStatistics()
      setStatistics(res as any)
    } catch {
      message.error('加载统计失败')
    }
  }

  const loadModelUsage = async () => {
    try {
      const res = await adminCreditService.getModelUsageStats(30)
      setModelUsage(Array.isArray(res) ? res.map(normalizeModelUsage) : [])
    } catch {
      message.error('加载模型统计失败')
    }
  }

  const loadUserCredits = async () => {
    setLoading(true)
    try {
      const res: any = await adminCreditService.getUserCredits({
        page: pagination.current - 1,
        size: pagination.pageSize,
        keyword: keyword || undefined,
      })
      setUserCredits(res.content || [])
      setPagination(prev => ({ ...prev, total: res.totalElements || 0 }))
    } catch {
      message.error('加载用户字数点失败')
    } finally {
      setLoading(false)
    }
  }

  const loadTransactions = async () => {
    setLoading(true)
    try {
      const res: any = await adminCreditService.getTransactions({
        page: pagination.current - 1,
        size: pagination.pageSize,
        userId: transactionUserId ? Number(transactionUserId) : undefined,
        type: transactionType || undefined,
      })
      setTransactions(res.content || [])
      setPagination(prev => ({ ...prev, total: res.totalElements || 0 }))
    } catch {
      message.error('加载交易记录失败')
    } finally {
      setLoading(false)
    }
  }

  const loadRedeemCodes = async () => {
    setLoading(true)
    try {
      const res: any = await adminCreditService.getRedeemCodes({
        page: redeemPagination.current - 1,
        size: redeemPagination.pageSize,
        keyword: redeemKeyword || undefined,
        status: redeemStatus || undefined,
      })
      setRedeemCodes(res.content || [])
      setRedeemPagination(prev => ({ ...prev, total: res.totalElements || 0 }))
    } catch {
      message.error('加载兑换码失败')
    } finally {
      setLoading(false)
    }
  }

  const handleAddRedeemCode = () => {
    setEditingRedeemCode(null)
    redeemForm.resetFields()
    redeemForm.setFieldsValue({
      status: 'ACTIVE',
      generateCount: 1,
      codePrefix: 'CDK',
      usageType: 'SINGLE_USE',
    })
    setRedeemModalVisible(true)
  }

  const handleEditRedeemCode = (record: CreditRedeemCode) => {
    setEditingRedeemCode(record)
    redeemForm.setFieldsValue({
      name: record.name,
      code: record.code,
      credits: record.credits,
      description: record.description,
      status: record.status === 'USED' ? 'USED' : record.status,
      expiresAt: record.expiresAt ? dayjs(record.expiresAt) : null,
      generateCount: 1,
      codePrefix: record.code.split('-')[0] || 'CDK',
      usageType: getRedeemUsageType(record),
    })
    setRedeemModalVisible(true)
  }

  const handleDeleteRedeemCode = async (id: number) => {
    try {
      await adminCreditService.deleteRedeemCode(id)
      message.success('兑换码已删除')
      loadRedeemCodes()
    } catch (error: any) {
      message.error(error?.message || '删除兑换码失败')
    }
  }

  const handleToggleRedeemCodeStatus = async (record: CreditRedeemCode) => {
    try {
      await adminCreditService.toggleRedeemCodeStatus(record.id)
      message.success(record.status === 'ACTIVE' ? '兑换码已停用' : '兑换码已启用')
      loadRedeemCodes()
    } catch (error: any) {
      message.error(error?.message || '更新状态失败')
    }
  }

  const copyRedeemCode = async (code: string) => {
    try {
      await navigator.clipboard.writeText(code)
      message.success('兑换码已复制')
    } catch {
      message.error('复制失败')
    }
  }

  const handleRedeemModalOk = async () => {
    try {
      const values = await redeemForm.validateFields()
      const usageType: RedeemUsageType = values.usageType || 'SINGLE_USE'
      const payload: CreditRedeemCodePayload = {
        name: values.name,
        code: values.code,
        codePrefix: values.codePrefix,
        generateCount: values.generateCount,
        credits: Number(values.credits),
        description: values.description,
        status: values.status,
        expiresAt: values.expiresAt ? dayjs(values.expiresAt).toISOString() : null,
        maxTotalUses: usageType === 'SINGLE_USE' ? 1 : null,
        maxUsesPerUser: 1,
      }

      setRedeemSaving(true)
      if (editingRedeemCode) {
        await adminCreditService.updateRedeemCode(editingRedeemCode.id, payload)
        message.success('兑换码已更新')
      } else {
        const res = await adminCreditService.createRedeemCodes(payload)
        message.success(res?.message || '兑换码已创建')
      }

      setRedeemModalVisible(false)
      setRedeemPagination(prev => ({ ...prev, current: 1 }))
      loadRedeemCodes()
    } catch (error: any) {
      if (error?.errorFields) {
        return
      }
      message.error(error?.message || '保存兑换码失败')
    } finally {
      setRedeemSaving(false)
    }
  }

  const handleOperation = (type: 'recharge' | 'gift' | 'adjust', user: UserCredit) => {
    setModalType(type)
    setSelectedUser(user)
    setModalVisible(true)
    form.resetFields()
  }

  const handleAddPackage = () => {
    setEditingPackage(null)
    packageForm.resetFields()
    packageForm.setFieldsValue({ isActive: true, sortOrder: 0 })
    setPackageModalVisible(true)
  }

  const handleEditPackage = (record: CreditPackage) => {
    setEditingPackage(record)
    packageForm.setFieldsValue(record)
    setPackageModalVisible(true)
  }

  const handleDeletePackage = async (id: number) => {
    try {
      await adminCreditService.deletePackage(id)
      message.success('删除成功')
      loadPackages()
    } catch {
      message.error('删除失败')
    }
  }

  const handlePackageModalOk = async () => {
    try {
      const values = await packageForm.validateFields()
      if (editingPackage) {
        await adminCreditService.updatePackage(editingPackage.id, values)
        message.success('更新成功')
      } else {
        await adminCreditService.createPackage(values)
        message.success('创建成功')
      }
      setPackageModalVisible(false)
      loadPackages()
    } catch {
      message.error('保存套餐失败')
    }
  }

  const handleSaveBonus = async () => {
    try {
      setBonusLoading(true)
      const values = await bonusForm.validateFields()
      await adminCreditService.updateRegistrationBonus(String(values.amount))
      setRegistrationBonus(String(values.amount))
      message.success('全局赠送配置已保存')
    } catch {
      message.error('保存失败')
    } finally {
      setBonusLoading(false)
    }
  }

  const handleSavePaymentConfig = async () => {
    try {
      const values = await paymentForm.validateFields()
      setPaymentLoading(true)
      await adminCreditService.updatePaymentConfig(buildPaymentConfigPayload(values as YiPayConfig))
      message.success('支付配置已保存')
      await loadPaymentConfig()
    } catch {
      message.error('支付配置保存失败')
    } finally {
      setPaymentLoading(false)
    }
  }

  const handleVerifyPaymentConfig = async () => {
    try {
      const values = await paymentForm.validateFields()
      setPaymentVerifyLoading(true)
      const res: any = await adminCreditService.verifyPaymentConfig(buildPaymentConfigPayload(values as YiPayConfig))
      if (res?.success) {
        message.success(res?.message || '连接测试成功')
      } else {
        message.error(res?.message || '连接测试失败')
      }
    } catch (error: any) {
      message.error(error?.message || '连接测试失败')
    } finally {
      setPaymentVerifyLoading(false)
    }
  }

  const handleModalOk = async () => {
    try {
      const values = await form.validateFields()
      if (!selectedUser) return

      const data = { amount: values.amount, description: values.description }

      if (modalType === 'recharge') {
        await adminCreditService.recharge(selectedUser.userId, data)
        message.success('充值成功')
      } else if (modalType === 'gift') {
        await adminCreditService.gift(selectedUser.userId, data)
        message.success('赠送成功')
      } else {
        await adminCreditService.adjustBalance(selectedUser.userId, data)
        message.success('调整成功')
      }

      setModalVisible(false)
      loadUserCredits()
      loadStatistics()
    } catch {
      message.error('操作失败')
    }
  }

  const handleExportUserCredits = () => {
    if (userCredits.length === 0) return message.warning('暂无数据可导出')
    const headers = ['用户ID', '用户名', '邮箱', '可用余额', '每日免费字数', '累计充值', '累计赠送', '累计消费', '冻结额度', '最后登录IP', '注册IP', '最后登录时间']
    const rows = userCredits.map(u => [
      u.userId,
      `"${(u.username || '').replace(/"/g, '""')}"`,
      `"${(u.email || '').replace(/"/g, '""')}"`,
      u.balance || 0,
      u.dailyFreeBalance || 0,
      u.totalRecharged || 0,
      u.totalGifted || 0,
      u.totalConsumed || 0,
      u.frozenAmount || 0,
      u.lastLoginIp || '-',
      u.registerIp || '-',
      u.lastLoginAt || '-',
    ])
    const csvContent = '\uFEFF' + [headers.join(','), ...rows.map(r => r.join(','))].join('\n')
    const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.setAttribute('href', url)
    link.setAttribute('download', `user_credits_${new Date().toISOString().slice(0, 10)}.csv`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
    message.success('已导出用户字数资产数据')
  }

  const handleExportTransactions = () => {
    if (transactions.length === 0) return message.warning('暂无流水数据可导出')
    const headers = ['流水ID', '用户ID', '用户名', '类型', '金额变动', '变动前余额', '变动后余额', '来源/模型', '输入Token', '输出Token', '操作人', '描述', '时间']
    const rows = transactions.map(t => [
      t.id,
      t.userId,
      `"${(t.username || '').replace(/"/g, '""')}"`,
      t.type,
      t.amount || 0,
      t.balanceBefore || 0,
      t.balanceAfter || 0,
      `"${(t.creditSource || t.modelId || '').replace(/"/g, '""')}"`,
      t.inputTokens || 0,
      t.outputTokens || 0,
      `"${(t.operatorName || (t.operatorId ? '#' + t.operatorId : '-')).replace(/"/g, '""')}"`,
      `"${(t.description || '').replace(/"/g, '""')}"`,
      t.createdAt || '-',
    ])
    const csvContent = '\uFEFF' + [headers.join(','), ...rows.map(r => r.join(','))].join('\n')
    const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.setAttribute('href', url)
    link.setAttribute('download', `credit_transactions_${new Date().toISOString().slice(0, 10)}.csv`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
    message.success('已导出字数交易流水')
  }

  const handleExportRedeemCodes = () => {
    if (redeemCodes.length === 0) return message.warning('暂无兑换码可导出')
    const headers = ['兑换码', '名称', '赠送字数', '使用规则', '已使用/上限', '状态', '过期时间', '最近兑换用户', '最近兑换时间', '说明']
    const rows = redeemCodes.map(r => [
      r.code,
      `"${(r.name || '').replace(/"/g, '""')}"`,
      r.credits,
      `"${getRedeemUsageLabel(r)}"`,
      `"${getRedeemUsageProgress(r)}"`,
      r.status,
      r.expiresAt ? dayjs(r.expiresAt).format('YYYY-MM-DD HH:mm') : '长期有效',
      `"${(r.usedByUsername || '-').replace(/"/g, '""')}"`,
      r.usedAt ? dayjs(r.usedAt).format('YYYY-MM-DD HH:mm') : '-',
      `"${(r.description || '').replace(/"/g, '""')}"`,
    ])
    const csvContent = '\uFEFF' + [headers.join(','), ...rows.map(r => r.join(','))].join('\n')
    const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.setAttribute('href', url)
    link.setAttribute('download', `redeem_codes_${new Date().toISOString().slice(0, 10)}.csv`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
    message.success('已导出兑换码列表')
  }

  const userColumns = [
    {
      title: '用户ID',
      dataIndex: 'userId',
      key: 'userId',
      width: 90,
      render: (id: number) => <Text style={{ color: '#6b7280', fontFamily: 'monospace' }}>#{id}</Text>,
    },
    {
      title: '用户名',
      dataIndex: 'username',
      key: 'username',
      width: 140,
      render: (text: string, record: UserCredit) => (
        <div style={{ display: 'grid', gap: 2 }}>
          <Text style={{ fontWeight: 600, color: '#111827' }}>{text || '-'}</Text>
          <Text style={{ color: '#6b7280', fontSize: 12 }}>{record.status || '-'} / {record.role || '-'}</Text>
        </div>
      ),
    },
    {
      title: '邮箱',
      dataIndex: 'email',
      key: 'email',
      width: 220,
      render: (text: string) => <Text style={{ color: '#4b5563' }}>{text || '-'}</Text>,
    },
    {
      title: '当前余额',
      dataIndex: 'balance',
      key: 'balance',
      width: 130,
      render: (val: number, record: UserCredit) => (
        <div style={{ display: 'grid', gap: 2 }}>
          <BalanceText>{(val || 0).toFixed(4)}</BalanceText>
          <Text style={{ color: '#6b7280', fontSize: 12 }}>每日 {((record.dailyFreeBalance || 0)).toFixed(0)}</Text>
        </div>
      ),
    },
    {
      title: '累计充值',
      dataIndex: 'totalRecharged',
      key: 'totalRecharged',
      width: 120,
      render: (val: number) => <Text style={{ color: '#22c55e' }}>{(val || 0).toFixed(4)}</Text>,
    },
    {
      title: '累计赠送',
      dataIndex: 'totalGifted',
      key: 'totalGifted',
      width: 120,
      sorter: (a: UserCredit, b: UserCredit) => (a.totalGifted || 0) - (b.totalGifted || 0),
      render: (val: number) => <Text style={{ color: '#0ea5e9' }}>{(val || 0).toFixed(4)}</Text>,
    },
    {
      title: '累计消费',
      dataIndex: 'totalConsumed',
      key: 'totalConsumed',
      width: 120,
      render: (val: number) => <Text style={{ color: '#ef4444' }}>{(val || 0).toFixed(4)}</Text>,
    },
    {
      title: '冻结/注册',
      key: 'frozenAndCreated',
      width: 180,
      render: (_: any, record: UserCredit) => (
        <div style={{ display: 'grid', gap: 2 }}>
          <Text style={{ color: '#4b5563' }}>冻结 {(record.frozenAmount || 0).toFixed(4)}</Text>
          <Text style={{ color: '#6b7280', fontSize: 12 }}>{record.userCreatedAt || record.createdAt || '-'}</Text>
        </div>
      ),
    },
    {
      title: '登录线索',
      key: 'loginClue',
      width: 220,
      render: (_: any, record: UserCredit) => (
        <div style={{ display: 'grid', gap: 2 }}>
          <Text code ellipsis={{ tooltip: record.lastLoginIp || record.registerIp || '-' }} style={{ maxWidth: 150 }}>
            {record.lastLoginIp || record.registerIp || '-'}
          </Text>
          <Text style={{ color: '#6b7280', fontSize: 12 }}>注册IP: {record.registerIp || '-'}</Text>
        </div>
      ),
    },
    {
      title: '设备',
      key: 'device',
      width: 220,
      render: (_: any, record: UserCredit) => (
        <div style={{ display: 'grid', gap: 2 }}>
          <Text ellipsis={{ tooltip: record.browserId || '-' }} style={{ maxWidth: 180 }}>
            {record.browserId || '-'}
          </Text>
          <Text ellipsis={{ tooltip: record.fingerprintHash || '-' }} style={{ color: '#6b7280', fontSize: 12, maxWidth: 180 }}>
            {record.fingerprintHash || '-'}
          </Text>
        </div>
      ),
    },
    {
      title: '操作',
      key: 'action',
      width: 220,
      render: (_: any, record: UserCredit) => (
        <Space size={4}>
          <ActionButton variant="primary" icon={<DollarOutlined />} onClick={() => handleOperation('recharge', record)}>充值</ActionButton>
          <ActionButton variant="success" icon={<GiftOutlined />} onClick={() => handleOperation('gift', record)}>赠送</ActionButton>
          <ActionButton variant="warning" icon={<EditOutlined />} onClick={() => handleOperation('adjust', record)}>调整</ActionButton>
        </Space>
      ),
    },
  ]

  const transactionColumns = [
    {
      title: 'ID',
      dataIndex: 'id',
      key: 'id',
      width: 70,
      render: (id: number) => <Text style={{ color: '#6b7280', fontFamily: 'monospace' }}>#{id}</Text>,
    },
    { title: '用户', dataIndex: 'username', key: 'username' },
    {
      title: '用户ID',
      dataIndex: 'userId',
      key: 'userId',
      width: 90,
      render: (id: number) => <Text style={{ color: '#6b7280', fontFamily: 'monospace' }}>#{id}</Text>,
    },
    {
      title: '类型',
      dataIndex: 'type',
      key: 'type',
      render: (type: string) => {
        if (type === 'REDEEM_CODE') {
          return <StatusTag status="processing" text="兑换码" showIcon={false} />
        }
        const typeMap: Record<string, { status: string; text: string }> = {
          RECHARGE: { status: 'success', text: '充值' },
          CONSUME: { status: 'error', text: '消费' },
          GIFT: { status: 'processing', text: '赠送' },
          INVITE_REWARD: { status: 'success', text: '邀请奖励' },
          REFUND: { status: 'warning', text: '退款' },
          ADMIN_ADJUST: { status: 'default', text: '调整' },
        }
        const info = typeMap[type] || { status: 'default', text: type }
        return <StatusTag status={info.status} text={info.text} showIcon={false} />
      },
    },
    {
      title: '金额',
      dataIndex: 'amount',
      key: 'amount',
      width: 130,
      render: (val: number) => (
        <AmountText $positive={(val || 0) >= 0}>{(val || 0) >= 0 ? '+' : ''}{(val || 0).toFixed(4)}</AmountText>
      ),
    },
    {
      title: '前后余额',
      key: 'balanceChange',
      width: 180,
      render: (_: any, record: CreditTransaction) => (
        <Text style={{ color: '#4b5563' }}>
          {`${(record.balanceBefore || 0).toFixed(4)} -> ${(record.balanceAfter || 0).toFixed(4)}`}
        </Text>
      ),
    },
    {
      title: '来源/模型',
      key: 'sourceModel',
      width: 180,
      render: (_: any, record: CreditTransaction) => (
        <div style={{ display: 'grid', gap: 2 }}>
          <Text>{record.creditSource || '-'}</Text>
          <Text style={{ color: '#6b7280', fontSize: 12 }}>{record.modelId || '-'}</Text>
        </div>
      ),
    },
    {
      title: 'Token',
      key: 'tokens',
      width: 150,
      render: (_: any, record: CreditTransaction) => (
        <Text style={{ color: '#4b5563' }}>入 {record.inputTokens || 0} / 出 {record.outputTokens || 0}</Text>
      ),
    },
    {
      title: '操作人',
      key: 'operator',
      width: 140,
      render: (_: any, record: CreditTransaction) => record.operatorName || (record.operatorId ? `#${record.operatorId}` : '-'),
    },
    { title: '描述', dataIndex: 'description', key: 'description', ellipsis: true, width: 260 },
    { title: '时间', dataIndex: 'createdAt', key: 'createdAt', width: 190 },
  ]

  const modelUsageColumns = [
    { title: '模型', dataIndex: 'modelId', key: 'modelId' },
    { title: '调用次数', dataIndex: 'callCount', key: 'callCount' },
    { title: '输入字数', dataIndex: 'totalInputTokens', key: 'totalInputTokens' },
    { title: '输出字数', dataIndex: 'totalOutputTokens', key: 'totalOutputTokens' },
    {
      title: '总消费',
      dataIndex: 'totalCost',
      key: 'totalCost',
      render: (val: number) => <Text style={{ color: '#ef4444', fontWeight: 600 }}>{(val || 0).toFixed(4)}</Text>,
    },
  ]

  const packageColumns = [
    { title: '排序', dataIndex: 'sortOrder', width: 80 },
    { title: '名称', dataIndex: 'name' },
    { title: '价格(元)', dataIndex: 'price', render: (val: number) => `¥${val}` },
    { title: '包含字数', dataIndex: 'credits', render: (val: number) => `${((val || 0) / 10000).toFixed(1)}万字` },
    { title: '描述', dataIndex: 'description' },
    {
      title: '状态',
      dataIndex: 'isActive',
      render: (val: boolean) => (val ? <StatusTag status="success" text="启用" /> : <StatusTag status="default" text="停用" />),
    },
    {
      title: '操作',
      key: 'action',
      render: (_: any, record: CreditPackage) => (
        <Space>
          <Button type="link" icon={<EditOutlined />} onClick={() => handleEditPackage(record)}>编辑</Button>
          <Popconfirm title="确认删除该套餐?" onConfirm={() => handleDeletePackage(record.id)}>
            <Button type="link" danger icon={<DeleteOutlined />}>删除</Button>
          </Popconfirm>
        </Space>
      ),
    },
  ]

  const redeemCodeColumns = [
    {
      title: '兑换码',
      dataIndex: 'code',
      key: 'code',
      width: 220,
      render: (code: string) => (
        <Space size={8}>
          <Text style={{ fontFamily: 'monospace', fontWeight: 600 }}>{code}</Text>
          <Button type="link" size="small" icon={<CopyOutlined />} onClick={() => copyRedeemCode(code)}>
            复制
          </Button>
        </Space>
      ),
    },
    { title: '名称', dataIndex: 'name', key: 'name', width: 180 },
    {
      title: '字数',
      dataIndex: 'credits',
      key: 'credits',
      width: 120,
      render: (val: number) => <Text style={{ color: '#0ea5e9', fontWeight: 600 }}>{(val || 0).toLocaleString()}</Text>,
    },
    {
      title: '使用规则',
      key: 'usageRule',
      width: 180,
      render: (_: any, record: CreditRedeemCode) => <Text style={{ color: '#111827' }}>{getRedeemUsageLabel(record)}</Text>,
    },
    {
      title: '已用次数',
      key: 'usageProgress',
      width: 120,
      render: (_: any, record: CreditRedeemCode) => <Text style={{ color: '#4b5563' }}>{getRedeemUsageProgress(record)}</Text>,
    },
    { title: '说明', dataIndex: 'description', key: 'description', ellipsis: true },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 120,
      render: (status: CreditRedeemCode['status']) => {
        const statusMap: Record<string, { text: string; tone: 'success' | 'default' | 'processing' | 'warning' }> = {
          ACTIVE: { text: '可用', tone: 'success' },
          DISABLED: { text: '停用', tone: 'default' },
          USED: { text: '已兑完', tone: 'processing' },
          EXPIRED: { text: '已过期', tone: 'warning' },
        }
        const info = statusMap[status] || { text: status, tone: 'default' as const }
        return <StatusTag status={info.tone} text={info.text} showIcon={false} />
      },
    },
    {
      title: '过期时间',
      dataIndex: 'expiresAt',
      key: 'expiresAt',
      width: 180,
      render: (val?: string | null) => (val ? dayjs(val).format('YYYY-MM-DD HH:mm') : '长期有效'),
    },
    {
      title: '最近兑换用户',
      dataIndex: 'usedByUsername',
      key: 'usedByUsername',
      width: 120,
      render: (val?: string) => val || '-',
    },
    {
      title: '最近兑换时间',
      dataIndex: 'usedAt',
      key: 'usedAt',
      width: 180,
      render: (val?: string | null) => (val ? dayjs(val).format('YYYY-MM-DD HH:mm') : '-'),
    },
    {
      title: '操作',
      key: 'action',
      width: 240,
      render: (_: any, record: CreditRedeemCode) => (
        <Space size={4}>
          {record.status !== 'USED' && (
            <Button type="link" icon={<EditOutlined />} onClick={() => handleEditRedeemCode(record)}>
              编辑
            </Button>
          )}
          {record.status !== 'USED' && (
            <Button type="link" onClick={() => handleToggleRedeemCodeStatus(record)}>
              {record.status === 'ACTIVE' ? '停用' : '启用'}
            </Button>
          )}
          <Popconfirm title="确认删除该兑换码？" onConfirm={() => handleDeleteRedeemCode(record.id)}>
            <Button type="link" danger icon={<DeleteOutlined />}>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ]

  const tabItems = [
    {
      key: 'users',
      label: '用户字数点',
      children: (
        <DataTable
          title="用户字数点"
          description="查看余额、累计充值与累计消费，支持后台人工充值、赠送与调账。"
          columns={userColumns}
          dataSource={userCredits}
          rowKey="id"
          loading={loading}
          searchPlaceholder="搜索用户名/邮箱"
          searchValue={keyword}
          onSearchChange={setKeyword}
          onSearch={loadUserCredits}
          onRefresh={loadUserCredits}
          toolbar={
            <Button icon={<DownloadOutlined />} onClick={handleExportUserCredits}>
              导出额度 CSV
            </Button>
          }
          pagination={{
            ...pagination,
            onChange: (page, pageSize) => setPagination(prev => ({ ...prev, current: page, pageSize })),
          }}
          scroll={{ x: 1650 }}
        />
      ),
    },
    {
      key: 'transactions',
      label: '交易记录',
      children: (
        <DataTable
          title="交易记录"
          description="统一查看充值、消费、赠送、退款与兑换码到账流水。"
          columns={transactionColumns}
          dataSource={transactions}
          rowKey="id"
          loading={loading}
          showSearch={false}
          onRefresh={loadTransactions}
          toolbar={
            <Space wrap>
              <Input
                placeholder="用户ID"
                style={{ width: 120 }}
                value={transactionUserId}
                onChange={(event) => {
                  setTransactionUserId(event.target.value.replace(/\D/g, ''))
                  setPagination(prev => ({ ...prev, current: 1 }))
                }}
                allowClear
              />
              <Select
                placeholder="交易类型"
                allowClear
                style={{ width: 140 }}
                value={transactionType || undefined}
                onChange={(value) => {
                  setTransactionType(value || '')
                  setPagination(prev => ({ ...prev, current: 1 }))
                }}
              >
                <Select.Option value="RECHARGE">充值</Select.Option>
                <Select.Option value="CONSUME">消费</Select.Option>
                <Select.Option value="GIFT">赠送</Select.Option>
                <Select.Option value="REDEEM_CODE">兑换码</Select.Option>
                <Select.Option value="INVITE_REWARD">邀请奖励</Select.Option>
                <Select.Option value="REFUND">退款</Select.Option>
                <Select.Option value="ADMIN_ADJUST">调整</Select.Option>
              </Select>
              <Button icon={<DownloadOutlined />} onClick={handleExportTransactions}>
                导出流水 CSV
              </Button>
            </Space>
          }
          pagination={{
            ...pagination,
            onChange: (page, pageSize) => setPagination(prev => ({ ...prev, current: page, pageSize })),
          }}
          scroll={{ x: 1200 }}
        />
      ),
    },
    {
      key: 'redeemCodes',
      label: '兑换码',
      children: (
        <DataTable
          title="兑换码管理"
          description="生成、筛选和停用兑换码，控制活动发放与失效状态。"
          columns={redeemCodeColumns}
          dataSource={redeemCodes}
          rowKey="id"
          loading={loading}
          searchPlaceholder="搜索兑换码 / 名称 / 说明"
          searchValue={redeemKeyword}
          onSearchChange={(value) => {
            setRedeemKeyword(value)
            setRedeemPagination(prev => ({ ...prev, current: 1 }))
          }}
          onSearch={loadRedeemCodes}
          onRefresh={loadRedeemCodes}
          toolbar={
            <Space wrap>
              <Select
                placeholder="状态"
                allowClear
                style={{ width: 140 }}
                value={redeemStatus || undefined}
                onChange={(value) => {
                  setRedeemStatus(value || '')
                  setRedeemPagination(prev => ({ ...prev, current: 1 }))
                }}
              >
                <Select.Option value="ACTIVE">可用</Select.Option>
                <Select.Option value="DISABLED">停用</Select.Option>
                <Select.Option value="USED">已兑换</Select.Option>
                <Select.Option value="EXPIRED">已过期</Select.Option>
              </Select>
              <Button icon={<DownloadOutlined />} onClick={handleExportRedeemCodes}>
                导出兑换码 CSV
              </Button>
              <Button type="primary" icon={<PlusOutlined />} onClick={handleAddRedeemCode}>
                新增兑换码
              </Button>
            </Space>
          }
          pagination={{
            ...redeemPagination,
            onChange: (page, pageSize) => setRedeemPagination(prev => ({ ...prev, current: page, pageSize })),
          }}
          scroll={{ x: 1500 }}
        />
      ),
    },
    {
      key: 'modelUsage',
      label: '模型使用统计',
      children: (
        <DataTable
          title="近30天模型使用统计"
          columns={modelUsageColumns}
          dataSource={modelUsage}
          rowKey="modelId"
          showSearch={false}
          pagination={false}
        />
      ),
    },
    {
      key: 'packages',
      label: '套餐与支付配置',
      children: (
        <SectionStack>
          <ConfigGrid>
            <InfoCard
              title="全局配置"
              description="设置新用户注册赠送字数，直接影响默认起始额度。"
              icon={<GiftOutlined />}
              iconGradient="linear-gradient(135deg, #f97316, #ea580c)"
              extra={<CurrentValue>当前值 {registrationBonus}</CurrentValue>}
            >
              <InlineConfigForm layout="inline" form={bonusForm}>
                <Form.Item label="新用户注册送字数" name="amount" rules={[{ required: true, message: '请输入字数' }]}>
                  <InputNumber min={0} step={1000} style={{ width: 220 }} addonAfter="字" />
                </Form.Item>
                <Form.Item>
                  <Button type="primary" onClick={handleSaveBonus} loading={bonusLoading}>保存配置</Button>
                </Form.Item>
              </InlineConfigForm>
            </InfoCard>

            <InfoCard
              title="易支付配置"
              description="配置在线充值网关、支持的支付方式以及订单有效期。"
              icon={<DollarOutlined />}
              iconGradient="linear-gradient(135deg, #0ea5e9, #06b6d4)"
            >
              <Form form={paymentForm} layout="vertical">
                <Row gutter={16}>
                  <Col span={8}>
                    <Form.Item name="enabled" label="启用在线充值" valuePropName="checked">
                      <Switch checkedChildren="启用" unCheckedChildren="关闭" />
                    </Form.Item>
                  </Col>
                  <Col span={8}>
                    <Form.Item name="orderExpireMinutes" label="订单过期(分钟)" rules={[{ required: true, message: '请输入过期分钟数' }]}>
                      <InputNumber min={5} max={180} style={{ width: '100%' }} />
                    </Form.Item>
                  </Col>
                  <Col span={8}>
                    <Form.Item name="pid" label="商户PID">
                      <Input placeholder="例如: 10001" />
                    </Form.Item>
                  </Col>
                </Row>

                <Row gutter={16}>
                  <Col span={12}>
                    <Form.Item name="gatewayUrl" label="支付网关地址">
                      <Input placeholder="https://xxx.com/submit.php" />
                    </Form.Item>
                  </Col>
                  <Col span={12}>
                    <Form.Item name="key" label="商户密钥">
                      <Input.Password placeholder="留空或保持掩码将沿用已保存密钥" />
                    </Form.Item>
                  </Col>
                </Row>

                <Row gutter={16}>
                  <Col span={12}>
                    <Form.Item name="supportedTypes" label="可用支付方式" rules={[{ required: true, message: '请至少选择一种支付方式' }]}>
                      <Select mode="multiple" placeholder="选择用户端可用支付方式">
                        <Select.Option value="alipay">支付宝</Select.Option>
                        <Select.Option value="wxpay">微信支付</Select.Option>
                        <Select.Option value="qqpay">QQ钱包</Select.Option>
                        <Select.Option value="cashier">收银台(不指定支付方式)</Select.Option>
                      </Select>
                    </Form.Item>
                  </Col>
                </Row>

                <Row gutter={16}>
                  <Col span={12}>
                    <Form.Item name="notifyUrl" label="异步回调地址(可选)">
                      <Input placeholder="留空则由后端自动拼接" />
                    </Form.Item>
                  </Col>
                  <Col span={12}>
                    <Form.Item name="returnUrl" label="支付完成跳转地址(可选)">
                      <Input placeholder="例如: https://your-domain.com/settings" />
                    </Form.Item>
                  </Col>
                </Row>

                <Divider style={{ margin: '4px 0 0', borderColor: '#eef2f7' }} />
                <PaymentActions>
                  <Button loading={paymentVerifyLoading} onClick={handleVerifyPaymentConfig}>测试连接</Button>
                  <Button type="primary" loading={paymentLoading} onClick={handleSavePaymentConfig}>保存支付配置</Button>
                </PaymentActions>
              </Form>
            </InfoCard>
          </ConfigGrid>

          <DataTable
            title="字数包套餐"
            description="管理前台可购买套餐的价格、字数、排序与上下架状态。"
            columns={packageColumns}
            dataSource={packages}
            rowKey="id"
            loading={loading}
            showSearch={false}
            pagination={false}
            toolbar={<Button type="primary" icon={<PlusOutlined />} onClick={handleAddPackage}>新增套餐</Button>}
          />
        </SectionStack>
      ),
    },
    {
      key: 'inviteConfig',
      label: '邀请配置',
      children: (
        <SectionStack>
          <InfoCard
            title="邀请奖励配置"
            description="默认每成功邀请一人赠送邀请人 100,000 字，好友每次充值返套餐字数的 10%。只返平台字数；关闭总开关后停止绑定与发奖。"
            icon={<TeamOutlined />}
            iconGradient="linear-gradient(135deg, #667eea, #764ba2)"
          >
            <Form form={inviteForm} layout="vertical" disabled={inviteConfigLoading} initialValues={{ enabled: true, rewardMode: 'BOTH', registerInviterCredits: 100000, registerInviteeCredits: 0, rebatePercent: 10, inviteeBonusPercent: 0, rechargeMinAmount: 0, rebateMaxPerOrder: 0, maxRewardedInvitees: 0, dailyRewardCap: 0, blockSameIP: true, blockSameDevice: true, requireInviteeVerified: true, maxBindPerIPPerDay: 2 }}>
              <Row gutter={16}>
                <Col span={8}>
                  <Form.Item name="enabled" label="启用邀请功能" valuePropName="checked">
                    <Switch checkedChildren="启用" unCheckedChildren="关闭" />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item name="rewardMode" label="奖励模式" rules={[{ required: true, message: '请选择奖励模式' }]}>
                    <Select>
                      <Select.Option value="REGISTER_ONLY">仅注册奖励</Select.Option>
                      <Select.Option value="RECHARGE_ONLY">仅充值返字数</Select.Option>
                      <Select.Option value="BOTH">注册奖励 + 充值返字数</Select.Option>
                    </Select>
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item name="requireInviteeVerified" label="要求被邀请人邮箱已验证" valuePropName="checked">
                    <Switch checkedChildren="是" unCheckedChildren="否" />
                  </Form.Item>
                </Col>
              </Row>

              <Divider style={{ margin: '4px 0 16px', borderColor: '#eef2f7' }}>注册奖励</Divider>
              <Row gutter={16}>
                <Col span={8}>
                  <Form.Item name="registerInviterCredits" label="每成功邀请一人奖励(字)" extra="发给邀请人，默认 10 万字；0 表示不发放。" rules={[{ required: true, message: '请输入字数' }]}>
                    <InputNumber min={0} max={1000000} step={1000} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item name="registerInviteeCredits" label="被邀请人注册奖励(字)" rules={[{ required: true, message: '请输入字数' }]}>
                    <InputNumber min={0} max={1000000} step={1000} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item name="maxRewardedInvitees" label="计奖被邀请人上限(0=不限)" rules={[{ required: true, message: '请输入上限' }]}>
                    <InputNumber min={0} max={100000} step={1} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
              </Row>

              <Divider style={{ margin: '4px 0 16px', borderColor: '#eef2f7' }}>充值返字数（每笔付费订单）</Divider>
              <Row gutter={16}>
                <Col span={6}>
                  <Form.Item name="rebatePercent" label="邀请人返字数比例(%)" extra="按套餐字数计算，赠送和兑换码不计入。" rules={[{ required: true, message: '请输入比例' }]}>
                    <InputNumber min={0} max={100} precision={2} step={0.5} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={6}>
                  <Form.Item name="inviteeBonusPercent" label="被邀请人充值加成(%)" rules={[{ required: true, message: '请输入比例' }]}>
                    <InputNumber min={0} max={100} precision={2} step={0.5} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={6}>
                  <Form.Item name="rechargeMinAmount" label="单笔最低充值字数(0=不限)" rules={[{ required: true, message: '请输入字数' }]}>
                    <InputNumber min={0} max={100000000} step={1000} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={6}>
                  <Form.Item name="rebateMaxPerOrder" label="单笔返利上限(0=不限)" rules={[{ required: true, message: '请输入上限' }]}>
                    <InputNumber min={0} max={100000000} step={1000} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
              </Row>

              <Divider style={{ margin: '4px 0 16px', borderColor: '#eef2f7' }}>防刷限制</Divider>
              <Row gutter={16}>
                <Col span={6}>
                  <Form.Item name="blockSameIP" label="拒绝同IP(与邀请人注册IP相同)" valuePropName="checked">
                    <Switch checkedChildren="拦截" unCheckedChildren="放行" />
                  </Form.Item>
                </Col>
                <Col span={6}>
                  <Form.Item name="blockSameDevice" label="拒绝同设备(浏览器指纹相同)" valuePropName="checked">
                    <Switch checkedChildren="拦截" unCheckedChildren="放行" />
                  </Form.Item>
                </Col>
                <Col span={6}>
                  <Form.Item name="maxBindPerIPPerDay" label="同IP 24小时绑定上限(0=不限)" rules={[{ required: true, message: '请输入上限' }]}>
                    <InputNumber min={0} max={100} precision={0} step={1} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col span={6}>
                  <Form.Item name="dailyRewardCap" label="邀请人单日奖励上限(0=不限)" extra="注册奖励与充值返字数共用上限，超出部分不补发。" rules={[{ required: true, message: '请输入上限' }]}>
                    <InputNumber min={0} max={100000000} step={1000} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
              </Row>

              <Button type="primary" loading={inviteConfigLoading} onClick={handleSaveInviteConfig}>保存邀请配置</Button>
            </Form>
          </InfoCard>
        </SectionStack>
      ),
    },
    {
      key: 'inviteRecords',
      label: '邀请记录',
      children: (
        <DataTable
          title="邀请记录"
          description="邀请关系与奖励发放情况。封禁关系后停止后续返利，已发放奖励不回收。"
          columns={[
            { title: 'ID', dataIndex: 'id', key: 'id', width: 80 },
            { title: '邀请人', dataIndex: 'inviterName', key: 'inviterName', render: (v: string, r: InviteRecord) => `${v} (#${r.inviterId})` },
            { title: '被邀请人', dataIndex: 'inviteeName', key: 'inviteeName', render: (v: string, r: InviteRecord) => `${v} (#${r.inviteeId})` },
            { title: '被邀请人邮箱', dataIndex: 'inviteeEmail', key: 'inviteeEmail', render: (v: string) => v || '-' },
            { title: '注册IP', dataIndex: 'inviteeIP', key: 'inviteeIP', render: (v: string) => v || '-' },
            { title: '注册奖励', dataIndex: 'registerReward', key: 'registerReward', render: (v: number) => Number(v || 0).toFixed(2) },
            { title: '充值返利累计', dataIndex: 'rebateTotal', key: 'rebateTotal', render: (v: number) => Number(v || 0).toFixed(2) },
            { title: '注册时间', dataIndex: 'createdAt', key: 'createdAt', width: 170, render: (v: string) => (v ? dayjs(v).format('YYYY-MM-DD HH:mm:ss') : '-') },
            {
              title: '状态',
              dataIndex: 'status',
              key: 'status',
              render: (v: string) => (v === 'BLOCKED' ? <StatusTag status="error" text="已封禁" /> : <StatusTag status="success" text="正常" />),
            },
            {
              title: '操作',
              key: 'action',
              width: 120,
              render: (_: unknown, r: InviteRecord) =>
                r.status === 'BLOCKED' ? (
                  <span style={{ color: '#999' }}>—</span>
                ) : (
                  <Popconfirm title="确定封禁该邀请关系？" description="封禁后停止后续返利，已发放奖励不回收" onConfirm={() => handleBlockInvite(r.id)}>
                    <ActionButton danger>封禁</ActionButton>
                  </Popconfirm>
                ),
            },
          ]}
          dataSource={inviteRecords}
          rowKey="id"
          showSearch={false}
          pagination={{
            ...invitePagination,
            onChange: (page, pageSize) => setInvitePagination(prev => ({ ...prev, current: page, pageSize })),
          }}
          toolbar={
            <Space>
              <Input
                allowClear
                placeholder="搜索邀请人/被邀请人"
                value={inviteKeyword}
                onChange={e => {
                  setInviteKeyword(e.target.value)
                  setInvitePagination(prev => ({ ...prev, current: 1 }))
                }}
                style={{ width: 220 }}
              />
            </Space>
          }
        />
      ),
    },
  ]

  return (
    <PageContainer
      title="字数点管理"
      description="管理用户余额、交易记录、套餐和易支付充值配置"
      icon={<ThunderboltOutlined />}
      breadcrumb={[{ title: '字数点管理' }]}
    >
      <OverviewGrid>
        <div>
          <StatCard title="总余额" value={(statistics?.totalBalance || 0).toFixed(2)} icon={<WalletOutlined />} gradient={['#0ea5e9', '#06b6d4']} />
        </div>
        <div>
          <StatCard title="总消费" value={(statistics?.totalConsumed || 0).toFixed(2)} icon={<ThunderboltOutlined />} gradient={['#ef4444', '#dc2626']} />
        </div>
        <div>
          <StatCard title="总充值" value={(statistics?.totalRecharged || 0).toFixed(2)} icon={<DollarOutlined />} gradient={['#22c55e', '#16a34a']} />
        </div>
        <div>
          <StatCard title="今日消费" value={(statistics?.todayConsumed || 0).toFixed(2)} icon={<ThunderboltOutlined />} gradient={['#f97316', '#ea580c']} />
        </div>
        <div>
          <StatCard title="本月消费" value={(statistics?.monthConsumed || 0).toFixed(2)} icon={<ThunderboltOutlined />} gradient={['#a855f7', '#9333ea']} />
        </div>
        <div>
          <StatCard title="本月充值" value={(statistics?.monthRecharged || 0).toFixed(2)} icon={<DollarOutlined />} gradient={['#06b6d4', '#0891b2']} />
        </div>
      </OverviewGrid>

      <Tabs activeKey={activeTab} onChange={setActiveTab} items={tabItems} />

      <Modal
        title={modalType === 'recharge' ? '充值字数点' : modalType === 'gift' ? '赠送字数点' : '调整余额'}
        open={modalVisible}
        onOk={handleModalOk}
        onCancel={() => setModalVisible(false)}
        okText="确定"
        cancelText="取消"
      >
        <Form form={form} layout="vertical" style={{ marginTop: 16 }}>
          <Form.Item label="当前余额">
            <Input value={selectedUser?.balance?.toFixed(4)} disabled />
          </Form.Item>
          <Form.Item
            name="amount"
            label={modalType === 'adjust' ? '调整金额(正数增加, 负数减少)' : '金额'}
            rules={[{ required: true, message: '请输入金额' }]}
          >
            <InputNumber
              style={{ width: '100%' }}
              precision={4}
              min={modalType === 'adjust' ? undefined : 0}
              size="large"
            />
          </Form.Item>
          <Form.Item name="description" label="备注">
            <Input.TextArea rows={3} placeholder="请输入备注信息" />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={editingPackage ? '编辑套餐' : '新增套餐'}
        open={packageModalVisible}
        onOk={handlePackageModalOk}
        onCancel={() => setPackageModalVisible(false)}
        okText="确定"
        cancelText="取消"
      >
        <Form form={packageForm} layout="vertical" style={{ marginTop: 16 }}>
          <Form.Item label="套餐名称" name="name" rules={[{ required: true, message: '请输入套餐名称' }]}>
            <Input placeholder="例如: 体验包" />
          </Form.Item>
          <Row gutter={16}>
            <Col span={12}>
              <Form.Item label="价格(元)" name="price" rules={[{ required: true, message: '请输入价格' }]}>
                <InputNumber min={0} precision={2} style={{ width: '100%' }} prefix="¥" />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item label="包含字数" name="credits" rules={[{ required: true, message: '请输入字数' }]}>
                <InputNumber min={0} step={1000} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>
          <Form.Item label="描述" name="description">
            <Input.TextArea rows={2} placeholder="套餐描述" />
          </Form.Item>
          <Row gutter={16}>
            <Col span={12}>
              <Form.Item label="排序" name="sortOrder">
                <InputNumber min={0} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="isActive" valuePropName="checked" label="是否启用">
                <Switch />
              </Form.Item>
            </Col>
          </Row>
        </Form>
      </Modal>

      <Modal
        title={editingRedeemCode ? '编辑兑换码' : '新增兑换码'}
        open={redeemModalVisible}
        onOk={handleRedeemModalOk}
        onCancel={() => setRedeemModalVisible(false)}
        okText="确定"
        cancelText="取消"
        confirmLoading={redeemSaving}
      >
        <Form form={redeemForm} layout="vertical" style={{ marginTop: 16 }}>
          <Form.Item label="兑换码名称" name="name" rules={[{ required: true, message: '请输入兑换码名称' }]}>
            <Input placeholder="例如：春节活动包" />
          </Form.Item>

          <Row gutter={16}>
            <Col span={12}>
              <Form.Item label="到账字数" name="credits" rules={[{ required: true, message: '请输入到账字数' }]}>
                <InputNumber min={1} step={1000} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item label="状态" name="status" rules={[{ required: true, message: '请选择状态' }]}>
                <Select>
                  <Select.Option value="ACTIVE">可用</Select.Option>
                  <Select.Option value="DISABLED">停用</Select.Option>
                  {editingRedeemCode?.status === 'EXPIRED' && (
                    <Select.Option value="EXPIRED">已过期</Select.Option>
                  )}
                </Select>
              </Form.Item>
            </Col>
          </Row>

          <Form.Item label="使用规则" name="usageType" rules={[{ required: true, message: '请选择使用规则' }]}>
            <Select disabled={!!editingRedeemCode && editingRedeemCode.usedCount > 0}>
              <Select.Option value="SINGLE_USE">全局仅一次</Select.Option>
              <Select.Option value="PER_USER_ONCE">每个用户限一次</Select.Option>
            </Select>
          </Form.Item>

          {!!editingRedeemCode && editingRedeemCode.usedCount > 0 && (
            <div style={{ marginTop: -8, marginBottom: 16, color: '#6b7280', fontSize: 12 }}>
              已有兑换记录的兑换码不允许修改码值和使用规则。
            </div>
          )}

          {!editingRedeemCode && (
            <Row gutter={16}>
              <Col span={12}>
                <Form.Item label="生成数量" name="generateCount" rules={[{ required: true, message: '请输入生成数量' }]}>
                  <InputNumber min={1} max={100} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col span={12}>
                <Form.Item label="兑换码前缀" name="codePrefix">
                  <Input placeholder="默认 CDK" />
                </Form.Item>
              </Col>
            </Row>
          )}

          <Form.Item
            noStyle
            shouldUpdate={(prevValues, currentValues) => prevValues.generateCount !== currentValues.generateCount}
          >
            {({ getFieldValue }) => {
              const generateCount = Number(getFieldValue('generateCount') || 1)
              const canCustomCode = editingRedeemCode || generateCount === 1
              if (!canCustomCode) {
                return null
              }

              return (
                <Form.Item label="兑换码" name="code">
                  <Input placeholder={editingRedeemCode ? '' : '留空则自动生成'} disabled={!!editingRedeemCode} />
                </Form.Item>
              )
            }}
          </Form.Item>

          <Form.Item label="过期时间" name="expiresAt">
            <DatePicker showTime style={{ width: '100%' }} placeholder="留空表示长期有效" />
          </Form.Item>

          <Form.Item label="说明" name="description">
            <Input.TextArea rows={3} placeholder="可选，用于标注活动来源或用途" />
          </Form.Item>
        </Form>
      </Modal>
    </PageContainer>
  )
}

export default CreditsPage
