import { type CSSProperties, useEffect, useMemo, useState } from 'react'
import {
  Button,
  Descriptions,
  Drawer,
  Input,
  Modal,
  Popconfirm,
  Progress,
  Radio,
  Select,
  Space,
  Tabs,
  Tag,
  Typography,
  message,
} from 'antd'
import {
  CopyOutlined,
  DeleteOutlined,
  DownloadOutlined,
  EyeOutlined,
  RedoOutlined,
  ReloadOutlined,
  RobotOutlined,
  SyncOutlined,
} from '@ant-design/icons'
import { adminAITaskService } from '@/services/adminAITaskService'
import { ActionButton, DataTable, InfoCard, PageContainer, StatCard, StatusTag } from '@/components'
import { designTokens } from '@/theme'

const { Text } = Typography

interface AITaskItem {
  id: number
  name: string
  type: string
  status: string
  progressPercentage: number
  costEstimate: number
  actualCost: number
  retryCount: number
  maxRetries: number
  username: string
  novelTitle: string
  createdAt: string
  startedAt?: string
  completedAt?: string
  error?: string
}

interface AITaskDetail extends AITaskItem {
  userId: number
  createdBy: number
  novelId: number
  input: string
  output: string
  parameters: string
}

interface TaskStats {
  total: number
  pending: number
  running: number
  completed: number
  failed: number
  cancelled: number
  averageCost: number
  averageRetry: number
}

const tryFormatJSON = (str: string) => {
  if (!str) return ''
  try {
    const parsed = JSON.parse(str)
    return JSON.stringify(parsed, null, 2)
  } catch {
    return str
  }
}

const AITaskList = () => {
  const [loading, setLoading] = useState(false)
  const [tasks, setTasks] = useState<AITaskItem[]>([])
  const [stats, setStats] = useState<TaskStats | null>(null)
  const [total, setTotal] = useState(0)
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState<string | undefined>()
  const [selectedTask, setSelectedTask] = useState<AITaskDetail | null>(null)
  const [selectedRowKeys, setSelectedRowKeys] = useState<React.Key[]>([])

  // Auto refresh poll interval: 0 (disabled), 5, 10, 30 seconds
  const [refreshInterval, setRefreshInterval] = useState<number>(0)

  useEffect(() => {
    void loadData()
  }, [status])

  useEffect(() => {
    if (refreshInterval <= 0) return
    const timer = setInterval(() => {
      void loadData(false)
    }, refreshInterval * 1000)
    return () => clearInterval(timer)
  }, [refreshInterval, status, keyword])

  const loadData = async (showLoading = true) => {
    if (showLoading) setLoading(true)
    try {
      const [listResp, statsResp] = await Promise.all([
        adminAITaskService.getAITasks({ status, keyword }),
        adminAITaskService.getTaskStats(),
      ])

      setTasks(Array.isArray(listResp?.records) ? listResp.records : [])
      setTotal(listResp?.total ?? 0)
      setStats(statsResp)
    } finally {
      if (showLoading) setLoading(false)
    }
  }

  const handleView = async (id: number) => {
    const detail = await adminAITaskService.getAITaskById(id)
    setSelectedTask(detail)
  }

  const handleRetry = async (id: number) => {
    await adminAITaskService.retryTask(id)
    message.success('任务已重新排队')
    await loadData()
  }

  const handleDelete = async (id: number) => {
    await adminAITaskService.deleteTask(id)
    message.success('任务已删除')
    await loadData()
  }

  const handleBatchRetry = async () => {
    if (selectedRowKeys.length === 0) return
    try {
      const taskIds = selectedRowKeys.map(Number)
      const res = await adminAITaskService.batchRetryTasks({ taskIds })
      message.success(`已重试 ${res.retriedCount ?? taskIds.length} 个任务`)
      setSelectedRowKeys([])
      await loadData()
    } catch {
      message.error('批量重试失败')
    }
  }

  const handleRetryAllFailed = async () => {
    try {
      const res = await adminAITaskService.batchRetryTasks({ retryAllFailed: true })
      message.success(`已一键将全部 ${res.retriedCount ?? 0} 个失败任务重新排队`)
      await loadData()
    } catch {
      message.error('重试所有失败任务失败')
    }
  }

  const handleBatchDelete = async () => {
    if (selectedRowKeys.length === 0) return
    try {
      const taskIds = selectedRowKeys.map(Number)
      const res = await adminAITaskService.batchDeleteTasks(taskIds)
      message.success(`已批量删除 ${res.deletedCount ?? taskIds.length} 个任务`)
      setSelectedRowKeys([])
      await loadData()
    } catch {
      message.error('批量删除失败')
    }
  }

  const handleCopy = (content: string, label: string) => {
    if (!content) return
    navigator.clipboard.writeText(content)
    message.success(`已复制 ${label} 到剪贴板`)
  }

  const handleExportCSV = () => {
    if (tasks.length === 0) {
      message.warning('当前列表无数据可导出')
      return
    }

    const headers = [
      '任务ID',
      '任务名称',
      '类型',
      '状态',
      '进度',
      '预估成本',
      '实际成本',
      '重试次数',
      '所属用户',
      '关联作品',
      '创建时间',
      '开始时间',
      '完成时间',
      '错误信息',
    ]

    const rows = tasks.map((t) => [
      t.id,
      `"${(t.name || '').replace(/"/g, '""')}"`,
      t.type,
      t.status,
      `${t.progressPercentage}%`,
      t.costEstimate,
      t.actualCost,
      `${t.retryCount}/${t.maxRetries}`,
      `"${(t.username || '').replace(/"/g, '""')}"`,
      `"${(t.novelTitle || '').replace(/"/g, '""')}"`,
      t.createdAt || '-',
      t.startedAt || '-',
      t.completedAt || '-',
      `"${(t.error || '').replace(/"/g, '""')}"`,
    ])

    const csvContent =
      '\uFEFF' + [headers.join(','), ...rows.map((r) => r.join(','))].join('\n')
    const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.setAttribute('href', url)
    link.setAttribute('download', `ai_tasks_${new Date().toISOString().slice(0, 10)}.csv`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
    message.success('已导出 AI 任务数据为 CSV')
  }

  const completionRate = useMemo(() => {
    if (!stats?.total) {
      return 0
    }
    return Math.round(((stats.completed ?? 0) / stats.total) * 100)
  }, [stats])

  return (
    <PageContainer
      title="AI 任务中台"
      description="以队列视角管理任务执行、失败重试、调用成本和输入输出审查。"
      icon={<RobotOutlined />}
      breadcrumb={[{ title: 'AI 任务管理' }]}
      extra={
        <Space>
          <Button icon={<DownloadOutlined />} onClick={handleExportCSV}>
            导出任务 CSV
          </Button>
          {(stats?.failed ?? 0) > 0 && (
            <Button
              type="primary"
              icon={<RedoOutlined />}
              style={{ background: '#fa8c16', borderColor: '#fa8c16' }}
              onClick={() => {
                Modal.confirm({
                  title: '一键重试所有失败任务？',
                  content: `当前共有 ${stats?.failed ?? 0} 个处于 FAILED 状态的任务将被重新排队执行。`,
                  okText: '确认重试',
                  cancelText: '取消',
                  onOk: () => void handleRetryAllFailed(),
                })
              }}
            >
              一键重试所有失败 ({stats?.failed})
            </Button>
          )}
        </Space>
      }
    >
      <div style={{ display: 'grid', gap: 20, gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))' }}>
        <StatCard title="任务总数" value={stats?.total ?? 0} icon={<RobotOutlined />} gradient={['#38d0a3', '#4ea7ff']} loading={loading} />
        <StatCard title="运行中" value={stats?.running ?? 0} icon={<SyncOutlined spin={(stats?.running ?? 0) > 0} />} gradient={['#55c98d', '#38d0a3']} loading={loading} />
        <StatCard title="失败数" value={stats?.failed ?? 0} icon={<RobotOutlined />} gradient={['#f27362', '#f3a45c']} loading={loading} />
        <StatCard title="平均成本" value={`¥${(stats?.averageCost ?? 0).toFixed(2)}`} icon={<RobotOutlined />} gradient={['#b28cff', '#4ea7ff']} loading={loading} />
      </div>

      <InfoCard
        title="队列摘要"
        description="快速识别任务执行稳定性和重试压力。"
        icon={<ReloadOutlined />}
        iconGradient={designTokens.gradients.warning}
        extra={
          <Space>
            <span style={{ color: designTokens.text.tertiary, fontSize: 13 }}>自动刷新：</span>
            <Radio.Group
              size="small"
              value={refreshInterval}
              onChange={(e) => setRefreshInterval(e.target.value)}
              buttonStyle="solid"
            >
              <Radio.Button value={0}>关</Radio.Button>
              <Radio.Button value={5}>5s</Radio.Button>
              <Radio.Button value={10}>10s</Radio.Button>
              <Radio.Button value={30}>30s</Radio.Button>
            </Radio.Group>
            {refreshInterval > 0 && <SyncOutlined spin style={{ color: '#1677ff' }} />}
          </Space>
        }
      >
        <div style={{ display: 'grid', gap: 14, gridTemplateColumns: 'repeat(auto-fit, minmax(180px, 1fr))' }}>
          <MetricTile label="完成率" value={`${completionRate}%`} accent={designTokens.colors.primary} />
          <MetricTile label="等待中" value={`${stats?.pending ?? 0}`} accent={designTokens.colors.secondary} />
          <MetricTile label="取消数" value={`${stats?.cancelled ?? 0}`} accent={designTokens.colors.neutral} />
          <MetricTile label="平均重试" value={`${(stats?.averageRetry ?? 0).toFixed(1)} 次`} accent={designTokens.colors.info} />
        </div>
      </InfoCard>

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
              已选中 <span style={{ color: '#1677ff' }}>{selectedRowKeys.length}</span> 个任务
            </Text>
            <Button size="small" onClick={() => setSelectedRowKeys([])}>
              取消选择
            </Button>
          </Space>
          <Space wrap>
            <Button
              size="small"
              icon={<RedoOutlined />}
              style={{ color: '#fa8c16', borderColor: '#fa8c16' }}
              onClick={() => void handleBatchRetry()}
            >
              批量重试
            </Button>
            <Popconfirm
              title={`确认批量删除选中的 ${selectedRowKeys.length} 个任务？`}
              description="删除后历史日志与输入输出记录将无法恢复！"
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
        title="任务列表"
        description={`当前共 ${total} 条任务记录`}
        columns={[
          {
            title: '任务',
            dataIndex: 'name',
            key: 'name',
            render: (_value, record: AITaskItem) => (
              <Space direction="vertical" size={2}>
                <Text
                  style={{ color: designTokens.text.primary, fontWeight: 700, cursor: 'pointer' }}
                  onClick={() => void handleView(record.id)}
                >
                  {record.name}
                </Text>
                <Text style={{ color: designTokens.text.tertiary, fontSize: 12 }}>
                  {record.novelTitle || '未绑定作品'} · {record.username || '系统'}
                </Text>
              </Space>
            ),
          },
          {
            title: '类型',
            dataIndex: 'type',
            key: 'type',
            width: 160,
            render: (type: string) => <Tag color="geekblue">{type}</Tag>,
          },
          {
            title: '状态',
            dataIndex: 'status',
            key: 'status',
            width: 120,
            render: (value: string) => <StatusTag status={value} />,
          },
          {
            title: '进度',
            dataIndex: 'progressPercentage',
            key: 'progressPercentage',
            width: 180,
            render: (value: number, record: AITaskItem) => (
              <Progress percent={value} size="small" status={record.status === 'FAILED' ? 'exception' : undefined} strokeColor="#38d0a3" />
            ),
          },
          {
            title: '成本',
            key: 'cost',
            width: 150,
            render: (_value, record: AITaskItem) => (
              <Space direction="vertical" size={0}>
                <Text style={{ color: designTokens.text.primary }}>实际 ¥{record.actualCost.toFixed(2)}</Text>
                <Text style={{ color: designTokens.text.tertiary, fontSize: 12 }}>预计 ¥{record.costEstimate.toFixed(2)}</Text>
              </Space>
            ),
          },
          {
            title: '重试',
            key: 'retry',
            width: 100,
            render: (_value, record: AITaskItem) => `${record.retryCount}/${record.maxRetries}`,
          },
          {
            title: '创建时间',
            dataIndex: 'createdAt',
            key: 'createdAt',
            width: 180,
            render: (value: string) => (value ? new Date(value).toLocaleString('zh-CN') : '-'),
          },
          {
            title: '操作',
            key: 'action',
            width: 210,
            render: (_value, record: AITaskItem) => (
              <Space size={8}>
                <ActionButton variant="primary" icon={<EyeOutlined />} onClick={() => void handleView(record.id)}>
                  详情
                </ActionButton>
                {record.status === 'FAILED' && (
                  <ActionButton variant="warning" icon={<ReloadOutlined />} onClick={() => void handleRetry(record.id)}>
                    重试
                  </ActionButton>
                )}
                <ActionButton
                  variant="danger"
                  icon={<DeleteOutlined />}
                  confirmTitle="确认删除该任务？"
                  confirmDescription="删除后不会恢复历史输入输出记录。"
                  onConfirm={() => {
                    void handleDelete(record.id)
                  }}
                >
                  删除
                </ActionButton>
              </Space>
            ),
          },
        ]}
        dataSource={tasks}
        rowKey="id"
        loading={loading}
        showSearch={false}
        onRefresh={loadData}
        pagination={{ total }}
        rowSelection={{
          selectedRowKeys,
          onChange: setSelectedRowKeys,
        }}
        toolbar={
          <Space wrap>
            <Select
              allowClear
              placeholder="状态筛选"
              style={{ width: 150 }}
              value={status}
              onChange={(value) => setStatus(value)}
              options={[
                { label: '等待中 (PENDING)', value: 'PENDING' },
                { label: '运行中 (RUNNING)', value: 'RUNNING' },
                { label: '已完成 (COMPLETED)', value: 'COMPLETED' },
                { label: '失败 (FAILED)', value: 'FAILED' },
                { label: '已取消 (CANCELLED)', value: 'CANCELLED' },
              ]}
            />
            <Input
              allowClear
              placeholder="搜索任务、用户或作品"
              value={keyword}
              onChange={(event) => setKeyword(event.target.value)}
              onPressEnter={() => void loadData()}
              style={{ width: 260 }}
            />
          </Space>
        }
      />

      <Drawer
        title={
          <Space>
            <RobotOutlined />
            <span>{selectedTask?.name || '任务详情'}</span>
          </Space>
        }
        open={!!selectedTask}
        onClose={() => setSelectedTask(null)}
        width={960}
        extra={
          selectedTask?.status === 'FAILED' && (
            <Button
              type="primary"
              icon={<ReloadOutlined />}
              onClick={async () => {
                if (!selectedTask) return
                await handleRetry(selectedTask.id)
                setSelectedTask(null)
              }}
            >
              重试此任务
            </Button>
          )
        }
      >
        {selectedTask && (
          <div style={{ display: 'grid', gap: 20 }}>
            <Descriptions bordered column={2} size="small">
              <Descriptions.Item label="任务 ID">#{selectedTask.id}</Descriptions.Item>
              <Descriptions.Item label="任务类型">{selectedTask.type}</Descriptions.Item>
              <Descriptions.Item label="状态">
                <StatusTag status={selectedTask.status} />
              </Descriptions.Item>
              <Descriptions.Item label="进度">{selectedTask.progressPercentage}%</Descriptions.Item>
              <Descriptions.Item label="执行用户">{selectedTask.username || '-'}</Descriptions.Item>
              <Descriptions.Item label="关联作品">{selectedTask.novelTitle || '-'}</Descriptions.Item>
              <Descriptions.Item label="实际成本">¥{selectedTask.actualCost.toFixed(2)}</Descriptions.Item>
              <Descriptions.Item label="重试次数">
                {selectedTask.retryCount}/{selectedTask.maxRetries}
              </Descriptions.Item>
              <Descriptions.Item label="创建时间">
                {selectedTask.createdAt ? new Date(selectedTask.createdAt).toLocaleString('zh-CN') : '-'}
              </Descriptions.Item>
              <Descriptions.Item label="完成时间">
                {selectedTask.completedAt ? new Date(selectedTask.completedAt).toLocaleString('zh-CN') : '-'}
              </Descriptions.Item>
            </Descriptions>

            <Tabs
              items={[
                {
                  key: 'input',
                  label: '输入内容 (Input)',
                  children: (
                    <div>
                      <div style={{ marginBottom: 8, display: 'flex', justifyContent: 'flex-end' }}>
                        <Button
                          size="small"
                          icon={<CopyOutlined />}
                          onClick={() => handleCopy(selectedTask.input, '输入内容')}
                        >
                          复制输入
                        </Button>
                      </div>
                      <pre style={codeStyle}>{tryFormatJSON(selectedTask.input) || '暂无输入内容'}</pre>
                    </div>
                  ),
                },
                {
                  key: 'output',
                  label: '输出结果 (Output)',
                  children: (
                    <div>
                      <div style={{ marginBottom: 8, display: 'flex', justifyContent: 'flex-end' }}>
                        <Button
                          size="small"
                          icon={<CopyOutlined />}
                          onClick={() => handleCopy(selectedTask.output, '输出结果')}
                        >
                          复制输出
                        </Button>
                      </div>
                      <pre style={codeStyle}>{tryFormatJSON(selectedTask.output) || '暂无输出内容'}</pre>
                    </div>
                  ),
                },
                {
                  key: 'parameters',
                  label: '调用参数 (Parameters)',
                  children: (
                    <div>
                      <div style={{ marginBottom: 8, display: 'flex', justifyContent: 'flex-end' }}>
                        <Button
                          size="small"
                          icon={<CopyOutlined />}
                          onClick={() => handleCopy(selectedTask.parameters, '调用参数')}
                        >
                          复制参数
                        </Button>
                      </div>
                      <pre style={codeStyle}>{tryFormatJSON(selectedTask.parameters) || '暂无参数'}</pre>
                    </div>
                  ),
                },
                {
                  key: 'error',
                  label: '异常堆栈 (Error)',
                  children: <pre style={{ ...codeStyle, color: '#ff4d4f' }}>{selectedTask.error || '无错误信息（任务正常）'}</pre>,
                },
              ]}
            />
          </div>
        )}
      </Drawer>
    </PageContainer>
  )
}

const MetricTile = ({ label, value, accent }: { label: string; value: string; accent: string }) => (
  <div
    style={{
      padding: 14,
      borderRadius: 18,
      background: designTokens.surfaces.panelMuted,
      border: `1px solid ${designTokens.surfaces.borderSubtle}`,
    }}
  >
    <Text style={{ display: 'block', color: designTokens.text.tertiary, marginBottom: 6 }}>{label}</Text>
    <Text style={{ color: accent, fontSize: 22, fontWeight: 800 }}>{value}</Text>
  </div>
)

const codeStyle: CSSProperties = {
  margin: 0,
  padding: 18,
  borderRadius: 18,
  background: designTokens.surfaces.panelMuted,
  border: `1px solid ${designTokens.surfaces.borderSubtle}`,
  color: designTokens.text.primary,
  whiteSpace: 'pre-wrap',
  wordBreak: 'break-word',
  maxHeight: 420,
  overflow: 'auto',
  fontFamily: '"IBM Plex Mono", "SFMono-Regular", Consolas, monospace',
  lineHeight: 1.7,
}

export default AITaskList
