import { useEffect, useState } from 'react'
import { Button, DatePicker, Input, Select, Space, Typography, message } from 'antd'
import { FileSearchOutlined, SearchOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import styled from '@emotion/styled'
import { DataTable, PageContainer, StatusTag, UserAvatar } from '@/components'
import { adminLogService } from '@/services/adminLogService'

const { RangePicker } = DatePicker
const { Text } = Typography

interface EmailVerificationLog {
  id: number
  email: string
  codeType: string
  ip: string
  userAgent: string
  success: boolean
  errorMessage: string
  userId?: number | null
  username: string
  createdAt: string
}

interface EmailVerificationFilters {
  email?: string
  ip?: string
  type?: string
  success?: string
  startDate?: string
  endDate?: string
}

const IpCode = styled.code`
  background: rgba(14, 165, 233, 0.1);
  padding: 4px 10px;
  border-radius: 6px;
  color: #0ea5e9;
  font-family: 'SF Mono', Monaco, Consolas, monospace;
  font-size: 12px;
`

const extractRecords = (response: unknown): EmailVerificationLog[] => {
  if (!response || typeof response !== 'object') {
    return []
  }
  const source = response as Record<string, unknown>
  const records = Array.isArray(source.records)
    ? source.records
    : Array.isArray(source.content)
      ? source.content
      : []
  return records as EmailVerificationLog[]
}

const EmailVerificationLogs = () => {
  const [loading, setLoading] = useState(false)
  const [logs, setLogs] = useState<EmailVerificationLog[]>([])
  const [email, setEmail] = useState('')
  const [ip, setIp] = useState('')
  const [type, setType] = useState<string | undefined>()
  const [success, setSuccess] = useState<string | undefined>()
  const [dateRange, setDateRange] = useState<[string, string] | null>(null)
  const [pagination, setPagination] = useState({ current: 1, pageSize: 20, total: 0 })

  useEffect(() => {
    void loadLogs()
  }, [pagination.current, pagination.pageSize])

  const currentFilters = (): EmailVerificationFilters => ({
    email: email || undefined,
    ip: ip || undefined,
    type,
    success,
    startDate: dateRange?.[0],
    endDate: dateRange?.[1],
  })

  const loadLogs = async (page = pagination.current, pageSize = pagination.pageSize, filters = currentFilters()) => {
    setLoading(true)
    try {
      const response = await adminLogService.getEmailVerificationLogs({
        ...filters,
        page,
        size: pageSize,
      })

      const records = extractRecords(response)
      setLogs(records)
      setPagination((prev) => ({
        ...prev,
        current: Number((response as any)?.current ?? page),
        pageSize: Number((response as any)?.size ?? pageSize),
        total: Number((response as any)?.total ?? (response as any)?.totalElements ?? records.length),
      }))
    } catch (error: any) {
      message.error(error?.message || '加载邮箱验证码日志失败')
      setLogs([])
    } finally {
      setLoading(false)
    }
  }

  const handleSearch = () => {
    setPagination((prev) => ({ ...prev, current: 1 }))
    void loadLogs(1, pagination.pageSize)
  }

  const columns: ColumnsType<EmailVerificationLog> = [
    {
      title: 'ID',
      dataIndex: 'id',
      width: 80,
      render: (value: number) => <Text code>#{value}</Text>,
    },
    {
      title: '邮箱 / 用户',
      key: 'emailUser',
      width: 260,
      render: (_value, record) => (
        <div style={{ display: 'grid', gap: 2 }}>
          <Text style={{ fontWeight: 600 }}>{record.email || '-'}</Text>
          {record.username ? (
            <UserAvatar name={record.username} subtitle={record.userId ? `ID: ${record.userId}` : undefined} size="small" />
          ) : (
            <Text style={{ color: '#6b7280', fontSize: 12 }}>未注册用户</Text>
          )}
        </div>
      ),
    },
    {
      title: '类型',
      dataIndex: 'codeType',
      width: 110,
      render: (value: string) => <StatusTag status="processing" text={value || '-'} showIcon={false} />,
    },
    {
      title: '结果',
      dataIndex: 'success',
      width: 110,
      render: (value: boolean) => (
        <StatusTag status={value ? 'success' : 'error'} text={value ? '成功' : '失败'} showIcon={false} />
      ),
    },
    {
      title: 'IP',
      dataIndex: 'ip',
      width: 170,
      render: (value: string) => <IpCode>{value || '-'}</IpCode>,
    },
    {
      title: '失败原因',
      dataIndex: 'errorMessage',
      ellipsis: true,
      render: (value: string) => value || '-',
    },
    {
      title: '时间',
      dataIndex: 'createdAt',
      width: 180,
    },
    {
      title: 'UA',
      dataIndex: 'userAgent',
      width: 260,
      ellipsis: true,
      render: (value: string) => value || '-',
    },
  ]

  return (
    <PageContainer
      title="邮箱验证码日志"
      description="查看用户端触发邮箱验证码的邮箱、IP、结果和失败原因。"
      icon={<FileSearchOutlined />}
      breadcrumb={[{ title: '邮箱验证码日志' }]}
    >
      <DataTable
        title="验证码发送记录"
        columns={columns}
        dataSource={logs}
        rowKey="id"
        loading={loading}
        showSearch={false}
        onRefresh={() => void loadLogs()}
        toolbar={
          <Space size={12} wrap>
            <Input
              placeholder="按邮箱搜索"
              prefix={<SearchOutlined style={{ color: '#9ca3af' }} />}
              value={email}
              onChange={(event) => setEmail(event.target.value)}
              onPressEnter={handleSearch}
              style={{ width: 220 }}
              allowClear
            />
            <Input
              placeholder="按IP搜索"
              prefix={<SearchOutlined style={{ color: '#9ca3af' }} />}
              value={ip}
              onChange={(event) => setIp(event.target.value)}
              onPressEnter={handleSearch}
              style={{ width: 170 }}
              allowClear
            />
            <Select
              allowClear
              placeholder="类型"
              style={{ width: 130 }}
              value={type}
              onChange={setType}
              options={[
                { label: '注册', value: 'REGISTER' },
                { label: '登录', value: 'LOGIN' },
                { label: '重置密码', value: 'RESET_PASSWORD' },
              ]}
            />
            <Select
              allowClear
              placeholder="结果"
              style={{ width: 120 }}
              value={success}
              onChange={setSuccess}
              options={[
                { label: '成功', value: 'true' },
                { label: '失败', value: 'false' },
              ]}
            />
            <RangePicker
              onChange={(_, dateStrings) => {
                setDateRange(dateStrings[0] && dateStrings[1] ? [dateStrings[0], dateStrings[1]] : null)
              }}
            />
            <Button type="primary" onClick={handleSearch}>
              查询
            </Button>
            <Button
              onClick={() => {
                setEmail('')
                setIp('')
                setType(undefined)
                setSuccess(undefined)
                setDateRange(null)
                setPagination((prev) => ({ ...prev, current: 1 }))
                void loadLogs(1, pagination.pageSize, {})
              }}
            >
              重置
            </Button>
          </Space>
        }
        pagination={{
          ...pagination,
          onChange: (page, pageSize) => setPagination((prev) => ({ ...prev, current: page, pageSize })),
        }}
        scroll={{ x: 1300 }}
      />
    </PageContainer>
  )
}

export default EmailVerificationLogs
