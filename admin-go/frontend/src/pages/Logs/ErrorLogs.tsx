import { useEffect, useRef, useState } from 'react'
import { Alert, Button, DatePicker, Descriptions, Drawer, Input, InputNumber, Select, Space, Spin, Tag, Typography } from 'antd'
import { BugOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import type { Dayjs } from 'dayjs'
import { DataTable, PageContainer, StatCard } from '@/components'
import { adminErrorLogService, type ErrorFilters, type ErrorLog, type ErrorStats } from '@/services/adminErrorLogService'

const modules = [
  { value: 'ledger', label: '账本' }, { value: 'inspiration', label: '灵感' },
  ...['http', 'agentic', 'chapters', 'volumes', 'inspirations', 'memory', 'ai'].map(value => ({ value, label: value })),
]
const statuses: Record<string, { label: string; color: string }> = {
  FAILED: { label: '失败', color: 'error' }, RETRYING: { label: '重试中', color: 'processing' },
  RECOVERED: { label: '已恢复', color: 'success' },
  WARNING: { label: '提醒', color: 'warning' },
}
const time = (value?: string) => value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '—'
const statusTag = (value: string) => <Tag color={statuses[value]?.color}>{statuses[value]?.label || value}</Tag>

export default function ErrorLogs() {
  const [draft, setDraft] = useState<ErrorFilters>({})
  const [dates, setDates] = useState<[Dayjs | null, Dayjs | null] | null>(null)
  const [query, setQuery] = useState({ filters: {} as ErrorFilters, page: 1, size: 20, refresh: 0 })
  const [rows, setRows] = useState<ErrorLog[]>([])
  const [total, setTotal] = useState(0)
  const [stats, setStats] = useState<ErrorStats>({ total: 0, failed: 0, recovered: 0, retrying: 0, warning: 0 })
  const [loading, setLoading] = useState(false)
  const [loadError, setLoadError] = useState(false)
  const [detailId, setDetailId] = useState<number | null>(null)
  const [detail, setDetail] = useState<ErrorLog | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)
  const detailSequence = useRef(0)
  useEffect(() => {
    let active = true
    setLoading(true)
    setLoadError(false)
    Promise.all([adminErrorLogService.list({ ...query.filters, page: query.page, size: query.size }), adminErrorLogService.stats(query.filters)])
      .then(([list, counts]) => { if (active) { setRows(list.records); setTotal(list.total); setStats(counts) } })
      .catch(() => { if (active) { setRows([]); setTotal(0); setLoadError(true) } })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [query])
  const openDetail = async (id: number) => {
    const sequence = ++detailSequence.current
    setDetailId(id); setDetail(null); setDetailLoading(true)
    try { const result = await adminErrorLogService.detail(id); if (sequence === detailSequence.current) setDetail(result) }
    catch { /* Request service reports the error. */ }
    finally { if (sequence === detailSequence.current) setDetailLoading(false) }
  }
  const search = () => setQuery(prev => ({ ...prev, filters: { ...draft, keyword: draft.keyword?.trim() || undefined }, page: 1, refresh: prev.refresh + 1 }))
  const columns: ColumnsType<ErrorLog> = [
    { title: '时间', dataIndex: 'createdAt', width: 175, render: time },
    { title: '模块 / 环节', width: 210, render: (_, row) => <><div>{modules.find(item => item.value === row.module)?.label || row.module}</div><Typography.Text type="secondary">{row.operation}</Typography.Text></> },
    { title: '小说 / 章节', width: 200, render: (_, row) => row.novelId ? <><div>{row.novelTitle || '小说'} #{row.novelId}</div>{row.chapterNumber > 0 && <div>第 {row.chapterNumber} 章</div>}</> : '—' },
    { title: '用户', width: 130, render: (_, row) => row.userId ? (row.username || '用户') + ' #' + row.userId : '—' },
    { title: '模型', dataIndex: 'model', width: 150, ellipsis: true, render: value => value || '—' },
    { title: '错误信息', dataIndex: 'message', width: 320, ellipsis: true },
    { title: '状态', dataIndex: 'status', width: 100, render: statusTag },
    { title: '操作', width: 80, fixed: 'right', render: (_, row) => <Button type="link" onClick={() => void openDetail(row.id)}>详情</Button> },
  ]
  return <PageContainer title="错误日志" description="查看写作、账本和灵感处理中的失败原因与恢复情况" icon={<BugOutlined />} breadcrumb={[{ title: '错误日志' }]}>
    <div style={{ display: 'grid', gridTemplateColumns: 'minmax(0, 1fr)', gap: 20, minWidth: 0 }}>
      <Alert type="info" showIcon message="自动纠正和重试成功后，错误记录仍保留，并标记为已恢复。" description="统计按错误记录条数计算，同一次任务可能有多次失败记录。日志从功能启用后开始记录，历史错误不会补录。" />
      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(160px, 1fr))', gap: 16 }}>
        {([['total', '筛选结果'], ['failed', '失败记录'], ['retrying', '重试中'], ['recovered', '已恢复'], ['warning', '流程提醒']] as const).map(([key, title]) => <StatCard key={key} title={title} icon={<BugOutlined />} value={loadError ? '—' : stats[key]} loading={loading} />)}
      </div>
      <Space wrap>
        <Input aria-label="错误关键词" placeholder="错误信息 / 错误码 / 跟踪编号" style={{ width: 260 }} allowClear value={draft.keyword} onChange={e => setDraft(prev => ({ ...prev, keyword: e.target.value }))} onPressEnter={search} />
        <Select aria-label="模块" placeholder="模块" style={{ width: 130 }} allowClear options={modules} value={draft.module} onChange={module => setDraft(prev => ({ ...prev, module }))} />
        <Select aria-label="状态" placeholder="状态" style={{ width: 130 }} allowClear options={Object.entries(statuses).map(([value, item]) => ({ value, label: item.label }))} value={draft.status} onChange={status => setDraft(prev => ({ ...prev, status }))} />
        {(['novelId', 'chapterNumber', 'userId'] as const).map((field, index) => <InputNumber key={field} aria-label={['小说编号', '章号', '用户编号'][index]} placeholder={['小说编号', '章号', '用户编号'][index]} min={1} precision={0} style={{ width: 120 }} value={draft[field]} onChange={value => setDraft(prev => ({ ...prev, [field]: value ?? undefined }))} />)}
        <DatePicker.RangePicker value={dates} onChange={value => { setDates(value); setDraft(prev => ({ ...prev, startDate: value?.[0]?.format('YYYY-MM-DD'), endDate: value?.[1]?.format('YYYY-MM-DD') })) }} />
        <Button type="primary" onClick={search}>查询</Button>
        <Button onClick={() => { setDraft({}); setDates(null); setQuery(prev => ({ ...prev, filters: {}, page: 1, refresh: prev.refresh + 1 })) }}>重置</Button>
      </Space>
      {loadError && <Alert type="error" message="日志加载失败，请刷新重试。" />}
      <DataTable title="错误记录" rowKey="id" columns={columns} dataSource={rows} loading={loading} showSearch={false} scroll={{ x: 1465 }} onRefresh={() => setQuery(prev => ({ ...prev, refresh: prev.refresh + 1 }))} pagination={{ current: query.page, pageSize: query.size, total, onChange: (page, size) => setQuery(prev => ({ ...prev, page, size })) }} />
    </div>
    <Drawer title={'错误详情 #' + (detailId ?? '')} open={detailId !== null} width={760} onClose={() => { ++detailSequence.current; setDetailId(null) }}>
      {detailLoading ? <Spin /> : detail ? <>
        <Descriptions bordered column={1} size="small" items={[
          { key: 'status', label: '状态', children: statusTag(detail.status) },
          { key: 'time', label: '发生时间', children: time(detail.createdAt) },
          { key: 'resolved', label: '恢复时间', children: time(detail.resolvedAt) },
          { key: 'operation', label: '模块 / 环节', children: detail.module + ' / ' + detail.operation },
          { key: 'novel', label: '小说 / 章节', children: detail.novelId ? (detail.novelTitle || '小说') + ' #' + detail.novelId + ' / 第 ' + detail.chapterNumber + ' 章' : '—' },
          { key: 'user', label: '用户', children: detail.userId ? (detail.username || '用户') + ' #' + detail.userId : '—' },
          { key: 'model', label: '模型', children: detail.model || '—' },
          { key: 'attempt', label: '提取尝试序号', children: detail.attempt || '—' },
          { key: 'code', label: '错误码', children: detail.errorCode },
          { key: 'trace', label: '跟踪编号', children: <Typography.Text copyable style={{ wordBreak: 'break-all' }}>{detail.traceId}</Typography.Text> },
          { key: 'hash', label: '正文 / 记忆版本', children: <Typography.Text style={{ wordBreak: 'break-all' }}>{detail.sourceHash || '—'}</Typography.Text> },
        ]} />
        <Typography.Title level={5}>错误原因</Typography.Title>
        <Typography.Paragraph copyable style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{detail.message}</Typography.Paragraph>
        <Typography.Title level={5}>诊断内容 / 被拒绝的模型输出</Typography.Title>
        <Typography.Paragraph copyable={Boolean(detail.details)} style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{detail.details || '此记录没有额外诊断内容。'}</Typography.Paragraph>
      </> : <Alert type="error" message="详情加载失败，请关闭后重试。" />}
    </Drawer>
  </PageContainer>
}
