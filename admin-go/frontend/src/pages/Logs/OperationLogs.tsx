import { useEffect, useState } from 'react'
import { Alert, Button, DatePicker, Input, Select, Space, message } from 'antd'
import { DownloadOutlined, FileSearchOutlined, SearchOutlined, UserOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import styled from '@emotion/styled'
import { adminLogService } from '@/services/adminLogService'
import { DataTable, PageContainer, StatCard, StatusTag, UserAvatar } from '@/components'

const { RangePicker } = DatePicker

interface LogRecord {
  id: number
  username: string
  action: string
  module: string
  ip: string
  statusCode: number
  createdAt: string
}

interface LogStats {
  todayCount: number
  activeUsers: number
  activeIps: number
  errorCount: number
}

interface LogFilters {
  username?: string
  ip?: string
  module?: string
  action?: string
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

const moduleStatusMap: Record<string, string> = {
  dashboard: 'processing',
  users: 'success',
  novels: 'warning',
  'ai-tasks': 'default',
  credits: 'error',
  'ai-models': 'processing',
  templates: 'warning',
  announcement: 'default',
  system: 'success',
  qimao: 'warning',
}

const OperationLogs = () => {
  const [loading, setLoading] = useState(false)
  const [stats, setStats] = useState<LogStats>({ todayCount: 0, activeUsers: 0, activeIps: 0, errorCount: 0 })
  const [logs, setLogs] = useState<LogRecord[]>([])
  const [keyword, setKeyword] = useState('')
  const [ipKeyword, setIpKeyword] = useState('')
  const [moduleFilter, setModuleFilter] = useState<string | undefined>()
  const [actionKeyword, setActionKeyword] = useState('')
  const [dateRange, setDateRange] = useState<[string, string] | null>(null)
  const [pagination, setPagination] = useState({ current: 1, pageSize: 20, total: 0 })

  useEffect(() => {
    void loadStats()
  }, [])

  useEffect(() => {
    void loadLogs()
  }, [pagination.current, pagination.pageSize])

  const loadStats = async () => {
    try {
      const response = await adminLogService.getLogStats()
      setStats({
        todayCount: Number((response as any)?.todayCount ?? 0),
        activeUsers: Number((response as any)?.activeUsers ?? 0),
        activeIps: Number((response as any)?.activeIps ?? 0),
        errorCount: Number((response as any)?.errorCount ?? 0),
      })
    } catch (error: any) {
      message.error(error?.message || '加载日志统计失败')
    }
  }

  const currentFilters = (): LogFilters => ({
    username: keyword || undefined,
    ip: ipKeyword || undefined,
    module: moduleFilter,
    action: actionKeyword || undefined,
    startDate: dateRange?.[0],
    endDate: dateRange?.[1],
  })

  const loadLogs = async (page = pagination.current, pageSize = pagination.pageSize, filters = currentFilters()) => {
    setLoading(true)
    try {
      const response = await adminLogService.getLogs({
        ...filters,
        page,
        size: pageSize,
      })

      const records = Array.isArray((response as any)?.records)
        ? (response as any).records
        : Array.isArray((response as any)?.content)
          ? (response as any).content
          : []

      setLogs(records)
      setPagination((prev) => ({
        ...prev,
        current: Number((response as any)?.current ?? page),
        pageSize: Number((response as any)?.size ?? pageSize),
        total: Number((response as any)?.total ?? (response as any)?.totalElements ?? 0),
      }))
    } catch (error: any) {
      message.error(error?.message || '加载日志列表失败')
      setLogs([])
    } finally {
      setLoading(false)
    }
  }

  const handleSearch = async () => {
    setPagination((prev) => ({ ...prev, current: 1 }))
    await loadLogs(1, pagination.pageSize)
    await loadStats()
  }

  const handleExportCSV = () => {
    if (logs.length === 0) {
      message.warning('当前列表无数据可导出')
      return
    }

    const headers = ['日志ID', '管理员用户名', '操作动作', '模块', '客户端IP', '状态码', '记录时间']
    const rows = logs.map((l) => [
      l.id,
      `"${(l.username || '').replace(/"/g, '""')}"`,
      `"${(l.action || '').replace(/"/g, '""')}"`,
      l.module || '-',
      l.ip || '-',
      l.statusCode,
      l.createdAt || '-',
    ])

    const csvContent = '\uFEFF' + [headers.join(','), ...rows.map((r) => r.join(','))].join('\n')
    const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.setAttribute('href', url)
    link.setAttribute('download', `operation_logs_${new Date().toISOString().slice(0, 10)}.csv`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
    message.success('已导出操作日志为 CSV')
  }

  const columns: ColumnsType<LogRecord> = [
    {
      title: 'ID',
      dataIndex: 'id',
      key: 'id',
      width: 80,
      render: (value: number) => <span style={{ color: '#6b7280', fontFamily: 'monospace' }}>#{value}</span>,
    },
    {
      title: '用户',
      dataIndex: 'username',
      key: 'username',
      render: (value: string) => <UserAvatar name={value || '-'} showName={true} size="small" />,
    },
    {
      title: '操作',
      dataIndex: 'action',
      key: 'action',
    },
    {
      title: '模块',
      dataIndex: 'module',
      key: 'module',
      width: 140,
      render: (value: string) => (
        <StatusTag
          status={moduleStatusMap[value] || 'default'}
          text={value || '-'}
          showIcon={false}
        />
      ),
    },
    {
      title: 'IP',
      dataIndex: 'ip',
      key: 'ip',
      width: 160,
      render: (value: string) => <IpCode>{value || '-'}</IpCode>,
    },
    {
      title: '状态',
      dataIndex: 'statusCode',
      key: 'statusCode',
      width: 90,
      render: (value: number) => (
        <StatusTag
          status={value >= 500 ? 'error' : value >= 400 ? 'warning' : value >= 300 ? 'processing' : 'success'}
          text={value ? String(value) : '-'}
          showIcon={false}
        />
      ),
    },
    {
      title: '时间',
      dataIndex: 'createdAt',
      key: 'createdAt',
      width: 180,
    },
  ]

  const noData = logs.length === 0 && stats.todayCount === 0 && stats.activeUsers === 0

  return (
    <PageContainer
      title="操作日志"
      description="展示当前 Go 管理后台自身产生的真实访问与操作记录"
      icon={<FileSearchOutlined />}
      breadcrumb={[{ title: '操作日志' }]}
      extra={
        <Button icon={<DownloadOutlined />} onClick={handleExportCSV}>
          导出日志 CSV
        </Button>
      }
    >
      <div style={{ display: 'grid', gap: 20 }}>
        {noData && (
          <Alert
            type="info"
            showIcon
            message="当前还没有日志数据"
            description="现在的日志来自 admin_operation_logs。后端已接入记录逻辑，后续访问和操作会逐步出现在这里。"
          />
        )}

        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: 20 }}>
          <StatCard
            title="今日请求数"
            value={stats.todayCount}
            icon={<FileSearchOutlined />}
            gradient={['#0ea5e9', '#06b6d4']}
            loading={loading}
          />
          <StatCard
            title="今日活跃管理员"
            value={stats.activeUsers}
            icon={<UserOutlined />}
            gradient={['#22c55e', '#16a34a']}
            loading={loading}
          />
          <StatCard
            title="今日活跃IP"
            value={stats.activeIps}
            icon={<FileSearchOutlined />}
            gradient={['#f97316', '#ea580c']}
            loading={loading}
          />
          <StatCard
            title="今日异常状态"
            value={stats.errorCount}
            icon={<FileSearchOutlined />}
            gradient={['#ef4444', '#dc2626']}
            loading={loading}
          />
        </div>

        <DataTable
          title="日志明细"
          columns={columns}
          dataSource={logs}
          rowKey="id"
          loading={loading}
          showSearch={false}
          onRefresh={() => void handleSearch()}
          toolbar={
            <Space size={12} wrap>
              <Input
                placeholder="按管理员用户名搜索"
                prefix={<SearchOutlined style={{ color: '#9ca3af' }} />}
                value={keyword}
                onChange={(event) => setKeyword(event.target.value)}
                onPressEnter={() => void handleSearch()}
                style={{ width: 200 }}
                allowClear
              />
              <Input
                placeholder="按IP搜索"
                prefix={<SearchOutlined style={{ color: '#9ca3af' }} />}
                value={ipKeyword}
                onChange={(event) => setIpKeyword(event.target.value)}
                onPressEnter={() => void handleSearch()}
                style={{ width: 160 }}
                allowClear
              />
              <Input
                placeholder="按动作搜索"
                prefix={<SearchOutlined style={{ color: '#9ca3af' }} />}
                value={actionKeyword}
                onChange={(event) => setActionKeyword(event.target.value)}
                onPressEnter={() => void handleSearch()}
                style={{ width: 160 }}
                allowClear
              />
              <Select
                allowClear
                placeholder="模块"
                style={{ width: 130 }}
                value={moduleFilter}
                onChange={setModuleFilter}
                options={[
                  { label: '用户', value: 'users' },
                  { label: '字数点', value: 'credits' },
                  { label: '模型', value: 'ai-models' },
                  { label: '小说', value: 'novels' },
                  { label: '任务', value: 'ai-tasks' },
                  { label: '系统', value: 'system' },
                  { label: '日志', value: 'logs' },
                ]}
              />
              <RangePicker
                onChange={(_, dateStrings) => {
                  if (dateStrings[0] && dateStrings[1]) {
                    setDateRange([dateStrings[0], dateStrings[1]])
                  } else {
                    setDateRange(null)
                  }
                }}
              />
              <Button type="primary" onClick={() => void handleSearch()}>
                查询
              </Button>
              <Button
                onClick={() => {
                  setKeyword('')
                  setIpKeyword('')
                  setActionKeyword('')
                  setModuleFilter(undefined)
                  setDateRange(null)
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
        />
      </div>
    </PageContainer>
  )
}

export default OperationLogs
