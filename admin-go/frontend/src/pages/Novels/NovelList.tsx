import { useEffect, useMemo, useState } from 'react'
import { Button, Dropdown, Modal, Popconfirm, Select, Space, Typography, message } from 'antd'
import {
  BookOutlined,
  CheckCircleOutlined,
  DeleteOutlined,
  DownloadOutlined,
  EyeOutlined,
  FileTextOutlined,
  FolderOpenOutlined,
  MoreOutlined,
  StopOutlined,
} from '@ant-design/icons'
import { useNavigate } from 'react-router-dom'
import { adminNovelService, type NovelListItem } from '@/services/adminNovelService'
import { ActionButton, DataTable, PageContainer, StatCard, StatusTag } from '@/components'
import { designTokens } from '@/theme'

const { Text } = Typography

const NOVEL_STATUS_LABELS: Record<string, string> = {
  DRAFT: '草稿',
  WRITING: '创作中',
  COMPLETED: '已完结',
  REVIEWING: '审核中',
  PUBLISHED: '已发布',
  ARCHIVED: '已归档',
}

const CREATION_STAGE_LABELS: Record<string, string> = {
  OUTLINE_PENDING: '待确认大纲',
  OUTLINE_CONFIRMED: '大纲已确认',
  VOLUMES_GENERATED: '已生成分卷',
  WRITING_IN_PROGRESS: '写作推进中',
  WRITING_COMPLETED: '写作已完成',
}

const OUTLINE_STATUS_LABELS: Record<string, string> = {
  DRAFT: '草稿',
  PENDING: '待处理',
  CONFIRMED: '已确认',
  COMPLETED: '已完成',
}

const SORT_OPTIONS = [
  { label: '最新写作优先', value: 'latestWriting' as const },
  { label: '最近更新优先', value: 'updatedAt' as const },
  { label: '创建时间最新', value: 'createdAt' as const },
  { label: '字数最多', value: 'wordCount' as const },
  { label: '章节最多', value: 'chapterCount' as const },
]

const formatWordCount = (value?: number) => {
  const count = Number(value ?? 0)
  if (count <= 0) {
    return '0 字'
  }
  if (count >= 10000) {
    return `${(count / 10000).toFixed(1)} 万字`
  }
  return `${count.toLocaleString('zh-CN')} 字`
}

const formatDateTime = (value?: string) => {
  if (!value) {
    return '-'
  }
  return new Date(value).toLocaleString('zh-CN', { hour12: false })
}

const NovelList = () => {
  const navigate = useNavigate()
  const [loading, setLoading] = useState(false)
  const [novels, setNovels] = useState<NovelListItem[]>([])
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState<string | undefined>()
  const [creationStage, setCreationStage] = useState<string | undefined>()
  const [sortBy, setSortBy] = useState<(typeof SORT_OPTIONS)[number]['value']>('latestWriting')
  const [pagination, setPagination] = useState({ current: 1, pageSize: 10, total: 0 })
  const [selectedRowKeys, setSelectedRowKeys] = useState<React.Key[]>([])

  const loadNovels = async (page = pagination.current, pageSize = pagination.pageSize) => {
    setLoading(true)
    try {
      const response = await adminNovelService.getNovels({
        keyword: keyword || undefined,
        status,
        creationStage,
        sortBy,
        sortOrder: 'DESC',
        page,
        size: pageSize,
      })

      const records = Array.isArray((response as any)?.records)
        ? (response as any).records
        : Array.isArray((response as any)?.content)
          ? (response as any).content
          : []

      setNovels(records)
      setPagination((prev) => ({
        ...prev,
        current: Number((response as any)?.current ?? page),
        pageSize: Number((response as any)?.size ?? pageSize),
        total: Number((response as any)?.total ?? (response as any)?.totalElements ?? 0),
      }))
    } catch (error: any) {
      setNovels([])
      message.error(error?.message || '加载小说列表失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void loadNovels()
  }, [status, creationStage, sortBy, pagination.current, pagination.pageSize])

  const metrics = useMemo(
    () => ({
      totalWords: novels.reduce((sum, novel) => sum + Number(novel.wordCount || 0), 0),
      totalChapters: novels.reduce((sum, novel) => sum + Number(novel.chapterCount || 0), 0),
      totalVolumes: novels.reduce((sum, novel) => sum + Number(novel.volumeCount || 0), 0),
      publicCount: novels.filter((novel) => novel.isPublic).length,
    }),
    [novels],
  )

  const activeSortLabel = SORT_OPTIONS.find((option) => option.value === sortBy)?.label ?? '最新写作优先'

  const handleSearch = async () => {
    if (pagination.current !== 1) {
      setPagination((prev) => ({ ...prev, current: 1 }))
      return
    }
    await loadNovels(1, pagination.pageSize)
  }

  const handleRefresh = async () => {
    await loadNovels(pagination.current, pagination.pageSize)
  }

  const handleQuickStatusChange = async (novelId: number, nextStatus: string) => {
    try {
      await adminNovelService.quickUpdateStatus(novelId, nextStatus)
      message.success(`作品状态已更新为：${NOVEL_STATUS_LABELS[nextStatus] || nextStatus}`)
      await loadNovels()
    } catch (error: any) {
      message.error(error?.message || '更新作品状态失败')
    }
  }

  const handleBatchStatus = async (nextStatus: string) => {
    if (selectedRowKeys.length === 0) return
    try {
      const ids = selectedRowKeys.map(Number)
      await adminNovelService.batchUpdateStatus(ids, nextStatus)
      message.success(`已成功批量将 ${ids.length} 部作品状态设为 ${NOVEL_STATUS_LABELS[nextStatus] || nextStatus}`)
      setSelectedRowKeys([])
      await loadNovels()
    } catch {
      message.error('批量更新状态失败')
    }
  }

  const handleBatchDelete = async () => {
    if (selectedRowKeys.length === 0) return
    try {
      const ids = selectedRowKeys.map(Number)
      await adminNovelService.batchDeleteNovels(ids)
      message.success(`已成功删除 ${ids.length} 部作品`)
      setSelectedRowKeys([])
      await loadNovels()
    } catch {
      message.error('批量删除失败')
    }
  }

  const handleExportCSV = () => {
    if (novels.length === 0) {
      message.warning('当前列表无数据可导出')
      return
    }

    const headers = [
      '作品ID',
      '作品名称',
      '作者名称',
      '题材类型',
      '作品状态',
      '创作阶段',
      '总字数',
      '章节数',
      '分卷数',
      '角色数',
      '公开状态',
      '最后写作时间',
      '更新时间',
    ]

    const rows = novels.map((n) => [
      n.id,
      `"${(n.title || '').replace(/"/g, '""')}"`,
      `"${(n.authorName || '').replace(/"/g, '""')}"`,
      `"${(n.genre || '').replace(/"/g, '""')}"`,
      NOVEL_STATUS_LABELS[n.status] || n.status,
      CREATION_STAGE_LABELS[n.creationStage] || n.creationStage,
      n.wordCount || 0,
      n.chapterCount || 0,
      n.volumeCount || 0,
      n.characterProfileCount || n.characterCount || 0,
      n.isPublic ? '公开' : '私有',
      n.lastWritingAt || '-',
      n.updatedAt || '-',
    ])

    const csvContent =
      '\uFEFF' + [headers.join(','), ...rows.map((r) => r.join(','))].join('\n')
    const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.setAttribute('href', url)
    link.setAttribute('download', `novels_${new Date().toISOString().slice(0, 10)}.csv`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
    message.success('已导出作品数据为 CSV')
  }

  return (
    <PageContainer
      title="作品工作台"
      description="按内容生产视角管理作品状态、章节进度、结构资产和公开策略。"
      icon={<BookOutlined />}
      breadcrumb={[{ title: '小说管理' }]}
      extra={
        <Space>
          <Button icon={<DownloadOutlined />} onClick={handleExportCSV}>
            导出作品 CSV
          </Button>
        </Space>
      }
    >
      <div style={{ display: 'grid', gap: 20, gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))' }}>
        <StatCard title="作品数" value={pagination.total} icon={<BookOutlined />} gradient={['#38d0a3', '#4ea7ff']} loading={loading} />
        <StatCard title="章节数" value={metrics.totalChapters} icon={<FileTextOutlined />} gradient={['#55c98d', '#38d0a3']} loading={loading} />
        <StatCard title="分卷数" value={metrics.totalVolumes} icon={<FolderOpenOutlined />} gradient={['#f3a45c', '#f27362']} loading={loading} />
        <StatCard
          title="当前页字数"
          value={(metrics.totalWords / 10000).toFixed(1)}
          suffix="万"
          icon={<BookOutlined />}
          gradient={['#b28cff', '#4ea7ff']}
          loading={loading}
        />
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
              已选中 <span style={{ color: '#1677ff' }}>{selectedRowKeys.length}</span> 部作品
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
              onClick={() => void handleBatchStatus('PUBLISHED')}
            >
              设为已发布
            </Button>
            <Button
              size="small"
              icon={<StopOutlined />}
              style={{ color: '#fa8c16', borderColor: '#fa8c16' }}
              onClick={() => void handleBatchStatus('DRAFT')}
            >
              设为草稿
            </Button>
            <Popconfirm
              title={`确认批量删除选中的 ${selectedRowKeys.length} 部作品？`}
              description="删除后相关章节与分卷关联将被级联清理！"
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
        title="作品列表"
        description={`公开作品 ${metrics.publicCount} 部，当前按「${activeSortLabel}」排序`}
        rowKey="id"
        dataSource={novels}
        loading={loading}
        searchValue={keyword}
        searchPlaceholder="搜索作品 / 作者"
        onSearchChange={setKeyword}
        onSearch={() => void handleSearch()}
        onRefresh={() => void handleRefresh()}
        rowSelection={{
          selectedRowKeys,
          onChange: setSelectedRowKeys,
        }}
        pagination={pagination}
        onChange={(nextPagination) => {
          const nextCurrent = nextPagination.current ?? 1
          const nextPageSize = nextPagination.pageSize ?? 10
          setPagination((prev) =>
            prev.current === nextCurrent && prev.pageSize === nextPageSize
              ? prev
              : { ...prev, current: nextCurrent, pageSize: nextPageSize },
          )
        }}
        toolbar={
          <Space wrap>
            <Select
              allowClear
              placeholder="作品状态"
              style={{ width: 150 }}
              value={status}
              onChange={(value) => {
                setStatus(value)
                setPagination((prev) => ({ ...prev, current: 1 }))
              }}
              options={[
                { label: '草稿', value: 'DRAFT' },
                { label: '创作中', value: 'WRITING' },
                { label: '已完结', value: 'COMPLETED' },
                { label: '已发布', value: 'PUBLISHED' },
                { label: '审核中', value: 'REVIEWING' },
                { label: '已归档', value: 'ARCHIVED' },
              ]}
            />
            <Select
              allowClear
              placeholder="创作阶段"
              style={{ width: 190 }}
              value={creationStage}
              onChange={(value) => {
                setCreationStage(value)
                setPagination((prev) => ({ ...prev, current: 1 }))
              }}
              options={[
                { label: '待确认大纲', value: 'OUTLINE_PENDING' },
                { label: '大纲已确认', value: 'OUTLINE_CONFIRMED' },
                { label: '已生成分卷', value: 'VOLUMES_GENERATED' },
                { label: '写作推进中', value: 'WRITING_IN_PROGRESS' },
                { label: '写作已完成', value: 'WRITING_COMPLETED' },
              ]}
            />
            <Select
              style={{ width: 170 }}
              value={sortBy}
              onChange={(value) => {
                setSortBy(value)
                setPagination((prev) => ({ ...prev, current: 1 }))
              }}
              options={SORT_OPTIONS}
            />
          </Space>
        }
        columns={[
          {
            title: '作品',
            dataIndex: 'title',
            key: 'title',
            render: (_value, record: NovelListItem) => (
              <Space direction="vertical" size={2}>
                <Text
                  style={{ color: designTokens.text.primary, fontWeight: 700, cursor: 'pointer' }}
                  onClick={() => navigate(`/novels/${record.id}`)}
                >
                  {record.title}
                </Text>
                <Text style={{ color: designTokens.text.tertiary, fontSize: 12 }}>
                  {record.authorName || '未知作者'} · {record.genre || '未分类'}
                </Text>
              </Space>
            ),
          },
          {
            title: '状态 / 阶段',
            key: 'status',
            width: 170,
            render: (_value, record: NovelListItem) => (
              <Space direction="vertical" size={4}>
                <Select
                  size="small"
                  value={record.status}
                  style={{ width: 105 }}
                  onChange={(nextStatus) => void handleQuickStatusChange(record.id, nextStatus)}
                  options={[
                    { label: '草稿', value: 'DRAFT' },
                    { label: '创作中', value: 'WRITING' },
                    { label: '已完结', value: 'COMPLETED' },
                    { label: '已发布', value: 'PUBLISHED' },
                    { label: '审核中', value: 'REVIEWING' },
                    { label: '已归档', value: 'ARCHIVED' },
                  ]}
                />
                <Text style={{ color: designTokens.text.tertiary, fontSize: 11 }}>
                  {CREATION_STAGE_LABELS[record.creationStage] || record.creationStage || '-'}
                </Text>
              </Space>
            ),
          },
          {
            title: '结构进度',
            key: 'progress',
            width: 170,
            render: (_value, record: NovelListItem) => (
              <Space direction="vertical" size={2}>
                <Text style={{ color: designTokens.text.primary }}>
                  {record.chapterCount} / {record.targetTotalChapters || '-'} 章
                </Text>
                <Text style={{ color: designTokens.text.tertiary, fontSize: 12 }}>
                  大纲：{OUTLINE_STATUS_LABELS[record.outlineStatus] || record.outlineStatus || '未生成'}
                </Text>
              </Space>
            ),
          },
          {
            title: '内容资产',
            key: 'assets',
            width: 200,
            render: (_value, record: NovelListItem) => {
              const characterCount = record.characterProfileCount || record.characterCount

              return (
                <Space direction="vertical" size={2}>
                  <Text style={{ color: designTokens.text.primary }}>
                    分卷 {record.volumeCount} · 细纲 {record.chapterOutlineCount}
                  </Text>
                  <Text style={{ color: designTokens.text.tertiary, fontSize: 12 }}>
                    角色 {characterCount} · 伏笔 {record.foreshadowingCount} · 词条 {record.worldTermCount}
                  </Text>
                </Space>
              )
            },
          },
          {
            title: '可见性',
            dataIndex: 'isPublic',
            key: 'isPublic',
            width: 100,
            render: (value: boolean) => (
              <StatusTag status={value ? 'ACTIVE' : 'INACTIVE'} text={value ? '公开' : '私有'} showIcon={false} />
            ),
          },
          {
            title: '字数',
            dataIndex: 'wordCount',
            key: 'wordCount',
            width: 120,
            render: (value: number) => formatWordCount(value),
          },
          {
            title: '最近写作',
            dataIndex: 'lastWritingAt',
            key: 'lastWritingAt',
            width: 180,
            render: (_value, record: NovelListItem) => (
              <Space direction="vertical" size={2}>
                <Text style={{ color: designTokens.text.primary }}>
                  {formatDateTime(record.lastWritingAt)}
                </Text>
                <Text style={{ color: designTokens.text.tertiary, fontSize: 11 }}>
                  更新：{formatDateTime(record.updatedAt)}
                </Text>
              </Space>
            ),
          },
          {
            title: '操作',
            key: 'action',
            width: 150,
            fixed: 'right',
            render: (_value, record: NovelListItem) => (
              <Space size={6}>
                <ActionButton variant="primary" icon={<EyeOutlined />} onClick={() => navigate(`/novels/${record.id}`)}>
                  工作台
                </ActionButton>
                <Dropdown
                  menu={{
                    items: [
                      {
                        key: 'delete',
                        icon: <DeleteOutlined style={{ color: '#ff4d4f' }} />,
                        label: <span style={{ color: '#ff4d4f' }}>删除作品</span>,
                        onClick: () => {
                          Modal.confirm({
                            title: '确认删除作品？',
                            content: `确认删除作品《${record.title}》？此操作不可恢复。`,
                            okText: '确认删除',
                            okType: 'danger',
                            cancelText: '取消',
                            onOk: async () => {
                              try {
                                await adminNovelService.batchDeleteNovels([record.id])
                                message.success('作品已删除')
                                await loadNovels()
                              } catch {
                                message.error('删除失败')
                              }
                            },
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
            ),
          },
        ]}
      />
    </PageContainer>
  )
}

export default NovelList
