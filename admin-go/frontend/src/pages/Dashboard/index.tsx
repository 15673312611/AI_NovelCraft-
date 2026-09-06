import { useEffect, useMemo, useState } from 'react'
import { Progress, Space, Typography } from 'antd'
import {
  BookOutlined,
  FireOutlined,
  RadarChartOutlined,
  RobotOutlined,
  TeamOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons'
import styled from '@emotion/styled'
import ReactECharts from 'echarts-for-react'
import { adminDashboardService } from '@/services/adminDashboardService'
import { DataTable, InfoCard, PageContainer, StatCard, StatusTag } from '@/components'
import { designTokens } from '@/theme'

const { Text } = Typography

interface DashboardStats {
  totalUsers: number
  activeUsers: number
  totalNovels: number
  draftNovels: number
  totalChapters: number
  totalVolumes: number
  totalWords: number
  totalAITasks: number
  runningAITasks: number
  failedAITasks: number
  completedAITasks: number
  totalCost: number
  todayNewUsers: number
  todayNewNovels: number
}

interface TrendPoint {
  date: string
  count: number
}

interface TaskTypeStat {
  type: string
  count: number
}

interface RecentTask {
  id: number
  name: string
  type: string
  status: string
  progressPercentage: number
  actualCost: number
  username: string
  novelTitle: string
  retryCount: number
  createdAt: string
  completedAt?: string
}

const StatGrid = styled.div`
  display: grid;
  gap: 20px;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
`

const MainGrid = styled.div`
  display: grid;
  gap: 20px;
  grid-template-columns: minmax(0, 1.45fr) minmax(320px, 0.85fr);

  @media (max-width: 1180px) {
    grid-template-columns: 1fr;
  }
`

const SecondaryGrid = styled.div`
  display: grid;
  gap: 20px;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
`

const HighlightRow = styled.div`
  display: flex;
  justify-content: space-between;
  margin-bottom: 18px;
  flex-wrap: wrap;
  gap: 12px;
`

const MetricTile = styled.div`
  padding: 16px;
  border-radius: 18px;
  border: 1px solid ${designTokens.surfaces.borderSubtle};
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.96) 0%, rgba(248, 250, 252, 0.92) 100%);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.88);
`

const MetricTileGrid = styled.div`
  display: grid;
  gap: 14px;
  grid-template-columns: repeat(2, minmax(0, 1fr));

  @media (max-width: 640px) {
    grid-template-columns: 1fr;
  }
`

const ProgressStack = styled.div`
  display: grid;
  gap: 20px;
`

const ProgressHeader = styled.div`
  display: flex;
  justify-content: space-between;
  margin-bottom: 8px;
  gap: 12px;
`

const SummaryStack = styled.div`
  display: grid;
  gap: 14px;
`

const SummaryItem = styled.div`
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  padding-bottom: 10px;
  border-bottom: 1px dashed ${designTokens.surfaces.borderSubtle};
`

const StatusSurface = styled.div`
  padding: 16px;
  border-radius: 18px;
  background: ${designTokens.surfaces.panelMuted};
  border: 1px solid ${designTokens.surfaces.borderSubtle};
`

const Dashboard = () => {
  const [loading, setLoading] = useState(true)
  const [stats, setStats] = useState<DashboardStats | null>(null)
  const [userTrend, setUserTrend] = useState<TrendPoint[]>([])
  const [taskTypeStats, setTaskTypeStats] = useState<TaskTypeStat[]>([])
  const [recentTasks, setRecentTasks] = useState<RecentTask[]>([])

  useEffect(() => {
    void loadDashboard()
  }, [])

  const loadDashboard = async () => {
    setLoading(true)
    try {
      const [statsData, trendData, typeData, taskData] = await Promise.all([
        adminDashboardService.getStats(),
        adminDashboardService.getUserTrend(14),
        adminDashboardService.getAITaskStats(),
        adminDashboardService.getRecentTasks(8),
      ])

      setStats(statsData)
      setUserTrend(Array.isArray(trendData) ? trendData : [])
      setTaskTypeStats(Array.isArray(typeData) ? typeData : [])
      setRecentTasks(Array.isArray(taskData) ? taskData : [])
    } finally {
      setLoading(false)
    }
  }

  const completionRate = useMemo(() => {
    if (!stats?.totalAITasks) {
      return 0
    }

    return Math.round(((stats.completedAITasks ?? 0) / stats.totalAITasks) * 100)
  }, [stats])

  const activeRate = useMemo(() => {
    if (!stats?.totalUsers) {
      return 0
    }

    return Math.round(((stats.activeUsers ?? 0) / stats.totalUsers) * 100)
  }, [stats])

  const draftRate = useMemo(() => {
    if (!stats?.totalNovels) {
      return 0
    }

    return Math.round(((stats.draftNovels ?? 0) / stats.totalNovels) * 100)
  }, [stats])

  const userTrendOption = useMemo(
    () => ({
      backgroundColor: 'transparent',
      grid: { left: 8, right: 8, top: 18, bottom: 8, containLabel: true },
      tooltip: {
        trigger: 'axis',
        backgroundColor: '#ffffff',
        borderColor: '#dbe3ef',
        textStyle: { color: designTokens.text.primary },
        boxShadow: '0 12px 24px rgba(15, 23, 42, 0.08)',
      },
      xAxis: {
        type: 'category',
        data: userTrend.map((item) => item.date.slice(5)),
        axisLine: { lineStyle: { color: '#d7e2f0' } },
        axisLabel: { color: designTokens.text.tertiary },
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: '#eef3f8' } },
        axisLabel: { color: designTokens.text.tertiary },
      },
      series: [
        {
          data: userTrend.map((item) => item.count),
          type: 'line',
          smooth: true,
          symbolSize: 8,
          showSymbol: true,
          lineStyle: { color: '#38d0a3', width: 3 },
          itemStyle: { color: '#4ea7ff' },
          areaStyle: {
            color: {
              type: 'linear',
              x: 0,
              y: 0,
              x2: 0,
              y2: 1,
              colorStops: [
                { offset: 0, color: 'rgba(56, 208, 163, 0.32)' },
                { offset: 1, color: 'rgba(56, 208, 163, 0.02)' },
              ],
            },
          },
        },
      ],
    }),
    [userTrend],
  )

  const taskTypeOption = useMemo(
    () => ({
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'item',
        backgroundColor: '#ffffff',
        borderColor: '#dbe3ef',
        textStyle: { color: designTokens.text.primary },
        boxShadow: '0 12px 24px rgba(15, 23, 42, 0.08)',
      },
      series: [
        {
          type: 'pie',
          radius: ['54%', '76%'],
          avoidLabelOverlap: true,
          label: {
            color: designTokens.text.secondary,
            formatter: '{b}\n{d}%',
          },
          labelLine: {
            lineStyle: { color: '#dbe3ef' },
          },
          data: taskTypeStats.map((item, index) => ({
            name: item.type,
            value: item.count,
            itemStyle: {
              color: ['#38d0a3', '#4ea7ff', '#f3a45c', '#b28cff', '#f27362'][index % 5],
            },
          })),
        },
      ],
    }),
    [taskTypeStats],
  )

  return (
    <PageContainer
      title="总览仪表盘"
      description="从用户增长、内容产能、AI 任务和成本结构四个维度统一查看当前平台状态。"
      icon={<RadarChartOutlined />}
      breadcrumb={[{ title: '仪表盘' }]}
    >
      <StatGrid>
        <StatCard title="成员规模" value={stats?.totalUsers ?? 0} icon={<TeamOutlined />} gradient={['#38d0a3', '#4ea7ff']} loading={loading} />
        <StatCard title="作品库存" value={stats?.totalNovels ?? 0} icon={<BookOutlined />} gradient={['#55c98d', '#38d0a3']} loading={loading} />
        <StatCard title="AI 队列" value={stats?.totalAITasks ?? 0} icon={<RobotOutlined />} gradient={['#f3a45c', '#f27362']} loading={loading} />
        <StatCard
          title="累计字数"
          value={((stats?.totalWords ?? 0) / 10000).toFixed(1)}
          suffix="万"
          icon={<FireOutlined />}
          gradient={['#b28cff', '#4ea7ff']}
          loading={loading}
        />
      </StatGrid>

      <MainGrid>
        <InfoCard
          title="近 14 天新增用户"
          description="观察最近两周的新增节奏，用于判断投放和活动效果。"
          icon={<TeamOutlined />}
          iconGradient={designTokens.gradients.primary}
        >
          <HighlightRow>
            <div>
              <Text style={{ display: 'block', color: designTokens.text.tertiary }}>今日新增</Text>
              <Text style={{ color: designTokens.text.primary, fontSize: 28, fontWeight: 800 }}>{stats?.todayNewUsers ?? 0}</Text>
            </div>
            <div>
              <Text style={{ display: 'block', color: designTokens.text.tertiary }}>活跃率</Text>
              <Text style={{ color: designTokens.colors.primary, fontSize: 28, fontWeight: 800 }}>{activeRate}%</Text>
            </div>
          </HighlightRow>
          <ReactECharts option={userTrendOption} style={{ height: 320 }} />
        </InfoCard>

        <InfoCard
          title="任务结构与健康度"
          description="查看当前任务类型构成与执行完成率。"
          icon={<RobotOutlined />}
          iconGradient={designTokens.gradients.warning}
        >
          <div style={{ display: 'grid', gap: 16 }}>
            <MetricTileGrid>
              <QuickMetric label="完成率" value={`${completionRate}%`} accent={designTokens.colors.primary} />
              <QuickMetric label="失败任务" value={String(stats?.failedAITasks ?? 0)} accent={designTokens.colors.error} />
              <QuickMetric label="运行中" value={String(stats?.runningAITasks ?? 0)} accent={designTokens.colors.info} />
              <QuickMetric label="平均成本" value={`¥${(stats?.totalCost ?? 0).toFixed(2)}`} accent={designTokens.colors.secondary} />
            </MetricTileGrid>
            <ReactECharts option={taskTypeOption} style={{ height: 270 }} />
          </div>
        </InfoCard>
      </MainGrid>

      <SecondaryGrid>
        <InfoCard
          title="内容生产进度"
          description="从章节、分卷和草稿占比判断当前创作阶段。"
          icon={<BookOutlined />}
          iconGradient={designTokens.gradients.success}
        >
          <ProgressStack>
            <MetricProgress
              label="章节沉淀"
              value={`${stats?.totalChapters ?? 0} 章`}
              percent={Math.min(100, ((stats?.totalVolumes ?? 0) / Math.max(stats?.totalNovels ?? 1, 1)) * 100)}
              color="#38d0a3"
            />
            <MetricProgress
              label="分卷结构"
              value={`${stats?.totalVolumes ?? 0} 卷`}
              percent={Math.min(100, ((stats?.totalChapters ?? 0) / Math.max((stats?.totalVolumes ?? 0) * 10, 1)) * 100)}
              color="#4ea7ff"
            />
            <MetricProgress
              label="草稿占比"
              value={`${stats?.draftNovels ?? 0} 部`}
              percent={draftRate}
              color="#f3a45c"
            />
          </ProgressStack>
        </InfoCard>

        <InfoCard
          title="运营摘要"
          description="把最重要的管理信号聚合到一张面板中。"
          icon={<ThunderboltOutlined />}
          iconGradient={designTokens.gradients.blue}
        >
          <SummaryStack>
            <SummaryRow label="今日新增作品" value={`${stats?.todayNewNovels ?? 0} 部`} />
            <SummaryRow label="活跃成员" value={`${stats?.activeUsers ?? 0} 人`} />
            <SummaryRow label="已完成任务" value={`${stats?.completedAITasks ?? 0} 个`} />
            <SummaryRow label="累计成本" value={`¥${(stats?.totalCost ?? 0).toFixed(2)}`} />
            <StatusSurface>
              <Text style={{ display: 'block', color: designTokens.text.tertiary, marginBottom: 8 }}>任务健康提示</Text>
              <StatusTag
                status={stats && (stats.failedAITasks ?? 0) > (stats.runningAITasks ?? 0) ? 'warning' : 'success'}
                text={stats && (stats.failedAITasks ?? 0) > (stats.runningAITasks ?? 0) ? '失败任务偏多，建议检查重试链路' : '任务队列稳定，当前风险较低'}
              />
            </StatusSurface>
          </SummaryStack>
        </InfoCard>
      </SecondaryGrid>

      <DataTable
        title="最近任务流"
        description="直接从仪表盘查看最新 AI 任务、成本和执行结果。"
        dataSource={recentTasks}
        rowKey="id"
        loading={loading}
        showSearch={false}
        onRefresh={loadDashboard}
        pagination={false}
        columns={[
          {
            title: '任务',
            dataIndex: 'name',
            key: 'name',
            render: (_value, record) => (
              <Space direction="vertical" size={2}>
                <Text style={{ color: designTokens.text.primary, fontWeight: 700 }}>{record.name}</Text>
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
            width: 180,
          },
          {
            title: '状态',
            dataIndex: 'status',
            key: 'status',
            width: 120,
            render: (status: string) => <StatusTag status={status} />,
          },
          {
            title: '进度',
            dataIndex: 'progressPercentage',
            key: 'progressPercentage',
            width: 180,
            render: (value: number, record: RecentTask) => (
              <Progress percent={value} size="small" status={record.status === 'FAILED' ? 'exception' : undefined} strokeColor="#38d0a3" />
            ),
          },
          {
            title: '成本',
            dataIndex: 'actualCost',
            key: 'actualCost',
            width: 120,
            render: (value: number) => `¥${value.toFixed(2)}`,
          },
          {
            title: '创建时间',
            dataIndex: 'createdAt',
            key: 'createdAt',
            width: 180,
            render: (value: string) => (value ? new Date(value).toLocaleString('zh-CN') : '-'),
          },
        ]}
      />
    </PageContainer>
  )
}

const QuickMetric = ({ label, value, accent }: { label: string; value: string; accent: string }) => (
  <MetricTile>
    <Text style={{ display: 'block', color: designTokens.text.tertiary, marginBottom: 6 }}>{label}</Text>
    <Text style={{ color: accent, fontSize: 22, fontWeight: 800 }}>{value}</Text>
  </MetricTile>
)

const MetricProgress = ({
  label,
  value,
  percent,
  color,
}: {
  label: string
  value: string
  percent: number
  color: string
}) => (
  <div>
    <ProgressHeader>
      <Text style={{ color: designTokens.text.secondary }}>{label}</Text>
      <Text style={{ color: designTokens.text.primary, fontWeight: 700 }}>{value}</Text>
    </ProgressHeader>
    <Progress percent={Math.min(percent, 100)} showInfo={false} strokeColor={color} />
  </div>
)

const SummaryRow = ({ label, value }: { label: string; value: string }) => (
  <SummaryItem>
    <Text style={{ color: designTokens.text.secondary }}>{label}</Text>
    <Text style={{ color: designTokens.text.primary, fontWeight: 700 }}>{value}</Text>
  </SummaryItem>
)

export default Dashboard
