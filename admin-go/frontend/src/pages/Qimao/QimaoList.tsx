import { useEffect, useMemo, useState } from 'react'
import { Alert, Button, Input, Select, Space, Typography, message } from 'antd'
import { DatabaseOutlined, FileTextOutlined, SearchOutlined, SyncOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { qimaoAPI, type QimaoNovel, type QimaoStats } from '@/services/qimao'
import { DataTable, PageContainer, StatCard, StatusTag } from '@/components'

const { Text } = Typography

type QimaoCategory = 'script' | 'short_story'

interface QimaoListProps {
  presetCategory?: QimaoCategory
}

const statusMap: Record<string, string> = {
  COMPLETED: 'success',
  ONGOING: 'processing',
  PENDING: 'default',
}

const statusTextMap: Record<string, string> = {
  COMPLETED: '\u5df2\u5b8c\u7ed3',
  ONGOING: '\u8fde\u8f7d\u4e2d',
  PENDING: '\u5f85\u540c\u6b65',
}

const categoryMeta: Record<string, { label: string; description: string }> = {
  all: {
    label: '\u4e03\u732b\u6570\u636e',
    description: '\u67e5\u770b\u5f53\u524d\u6570\u636e\u5e93\u5185\u5df2\u540c\u6b65\u5230\u7ba1\u7406\u540e\u53f0\u7684\u4e03\u732b\u5185\u5bb9\u6570\u636e\u3002',
  },
  script: {
    label: '\u5267\u672c\u6570\u636e',
    description: '\u805a\u5408\u67e5\u770b\u4e03\u732b\u91c7\u96c6\u7ed3\u679c\u91cc\u7684\u5267\u672c\u5206\u7c7b\u6570\u636e\uff0c\u4fbf\u4e8e\u5355\u72ec\u6392\u67e5\u548c\u6bd4\u5bf9\u3002',
  },
  short_story: {
    label: '\u77ed\u7bc7\u6570\u636e',
    description: '\u805a\u5408\u67e5\u770b\u4e03\u732b\u91c7\u96c6\u7ed3\u679c\u91cc\u7684\u77ed\u7bc7\u5206\u7c7b\u6570\u636e\uff0c\u4fbf\u4e8e\u5355\u72ec\u6392\u67e5\u548c\u6bd4\u5bf9\u3002',
  },
}

const formatWordCount = (value?: number) => {
  const count = Number(value ?? 0)
  if (count <= 0) {
    return '-'
  }
  if (count >= 10000) {
    return `${(count / 10000).toFixed(1)} \u4e07\u5b57`
  }
  return `${count.toLocaleString('zh-CN')} \u5b57`
}

const formatDateTime = (value?: string) => {
  if (!value) {
    return '-'
  }
  return new Date(value).toLocaleString('zh-CN', { hour12: false })
}

const QimaoList = ({ presetCategory }: QimaoListProps) => {
  const [loading, setLoading] = useState(false)
  const [keyword, setKeyword] = useState('')
  const [category, setCategory] = useState<QimaoCategory | undefined>()
  const [stats, setStats] = useState<QimaoStats>({
    totalCount: 0,
    totalChapterCount: 0,
    totalWordCount: 0,
    todayCount: 0,
  })
  const [records, setRecords] = useState<QimaoNovel[]>([])
  const [pagination, setPagination] = useState({ current: 1, pageSize: 10, total: 0 })

  const activeCategory = presetCategory || category
  const pageMeta = categoryMeta[activeCategory || 'all']

  const loadStats = async () => {
    try {
      const response = await qimaoAPI.getQimaoStats({ category: activeCategory })
      const nextStats = (response as any)?.data || response
      setStats({
        totalCount: Number(nextStats?.totalCount ?? 0),
        totalChapterCount: Number(nextStats?.totalChapterCount ?? 0),
        totalWordCount: Number(nextStats?.totalWordCount ?? 0),
        todayCount: Number(nextStats?.todayCount ?? 0),
      })
    } catch (error: any) {
      message.error(error?.message || '\u52a0\u8f7d\u4e03\u732b\u7edf\u8ba1\u5931\u8d25')
    }
  }

  const loadList = async (page = pagination.current, pageSize = pagination.pageSize) => {
    setLoading(true)
    try {
      const response = await qimaoAPI.getQimaoNovels({
        keyword: keyword || undefined,
        category: activeCategory,
        page,
        size: pageSize,
      })

      const list = Array.isArray((response as any)?.records)
        ? (response as any).records
        : Array.isArray((response as any)?.content)
          ? (response as any).content
          : Array.isArray(response)
            ? response
            : []

      setRecords(list)
      setPagination((prev) => ({
        ...prev,
        current: Number((response as any)?.current ?? page),
        pageSize: Number((response as any)?.size ?? pageSize),
        total: Number((response as any)?.total ?? (response as any)?.totalElements ?? list.length),
      }))
    } catch (error: any) {
      message.error(error?.message || '\u52a0\u8f7d\u4e03\u732b\u5217\u8868\u5931\u8d25')
      setRecords([])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void loadStats()
  }, [activeCategory])

  useEffect(() => {
    void loadList()
  }, [activeCategory, pagination.current, pagination.pageSize])

  const handleSearch = async () => {
    if (pagination.current !== 1) {
      setPagination((prev) => ({ ...prev, current: 1 }))
      return
    }

    await Promise.all([loadList(1, pagination.pageSize), loadStats()])
  }

  const columns: ColumnsType<QimaoNovel> = useMemo(
    () => [
      {
        title: 'ID',
        dataIndex: 'id',
        key: 'id',
        width: 80,
        render: (value: number) => <span style={{ color: '#6b7280', fontFamily: 'monospace' }}>#{value}</span>,
      },
      {
        title: '\u4e66\u540d / \u4f5c\u8005',
        dataIndex: 'novelTitle',
        key: 'novelTitle',
        width: 260,
        render: (_value, record) => (
          <Space direction="vertical" size={2}>
            <Text strong>{record.novelTitle || '-'}</Text>
            <Text type="secondary">{record.author || '\u672a\u77e5\u4f5c\u8005'}</Text>
          </Space>
        ),
      },
      {
        title: '\u5206\u7c7b',
        dataIndex: 'category',
        key: 'category',
        width: 140,
        render: (value: string) => value || '-',
      },
      {
        title: '\u5b57\u6570',
        dataIndex: 'wordCount',
        key: 'wordCount',
        width: 110,
        render: (value?: number) => formatWordCount(value),
      },
      {
        title: '\u7ae0\u8282\u6570',
        dataIndex: 'chapterCount',
        key: 'chapterCount',
        width: 100,
      },
      {
        title: '\u72b6\u6001',
        dataIndex: 'status',
        key: 'status',
        width: 120,
        render: (value: string) => (
          <StatusTag status={statusMap[value] || 'default'} text={statusTextMap[value] || value || '-'} showIcon={false} />
        ),
      },
      {
        title: '\u7b80\u4ecb',
        dataIndex: 'description',
        key: 'description',
        ellipsis: true,
        render: (value?: string) => value || '-',
      },
      {
        title: '\u6293\u53d6\u65f6\u95f4',
        dataIndex: 'scrapedAt',
        key: 'scrapedAt',
        width: 180,
        render: (value?: string) => formatDateTime(value),
      },
    ],
    [],
  )

  const noData = stats.totalCount === 0 && records.length === 0

  return (
    <PageContainer
      title={pageMeta.label}
      description={pageMeta.description}
      icon={<DatabaseOutlined />}
      breadcrumb={[{ title: pageMeta.label }]}
    >
      <div style={{ display: 'grid', gap: 20 }}>
        {noData && (
          <Alert
            type="info"
            showIcon
            message={`\u5f53\u524d\u6ca1\u6709${pageMeta.label.replace('\u6570\u636e', '') || '\u4e03\u732b'}\u8bb0\u5f55`}
            description={'\u8fd9\u901a\u5e38\u610f\u5473\u7740 qimao_novels \u8fd8\u6ca1\u6709\u540c\u6b65\u7ed3\u679c\uff0c\u800c\u4e0d\u662f\u9875\u9762\u672c\u8eab\u5f02\u5e38\u3002'}
          />
        )}

        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: 20 }}>
          <StatCard title={'\u4f5c\u54c1\u603b\u6570'} value={stats.totalCount} icon={<DatabaseOutlined />} gradient={['#0ea5e9', '#06b6d4']} loading={loading} />
          <StatCard title={'\u7ae0\u8282\u603b\u6570'} value={stats.totalChapterCount} icon={<FileTextOutlined />} gradient={['#22c55e', '#16a34a']} loading={loading} />
          <StatCard title={'\u7d2f\u8ba1\u5b57\u6570'} value={(stats.totalWordCount / 10000).toFixed(1)} suffix={'\u4e07'} icon={<FileTextOutlined />} gradient={['#8b5cf6', '#6366f1']} loading={loading} />
          <StatCard title={'\u4eca\u65e5\u65b0\u589e'} value={stats.todayCount} icon={<SyncOutlined />} gradient={['#f97316', '#ea580c']} loading={loading} />
        </div>

        <DataTable
          title={`${pageMeta.label}\u5217\u8868`}
          columns={columns}
          dataSource={records}
          rowKey="id"
          loading={loading}
          showSearch={false}
          onRefresh={() => void Promise.all([loadList(pagination.current, pagination.pageSize), loadStats()])}
          toolbar={
            <Space size={12} wrap>
              {!presetCategory && (
                <Select
                  allowClear
                  placeholder={'\u7b5b\u9009\u5206\u7c7b'}
                  style={{ width: 150 }}
                  value={category}
                  onChange={(value) => {
                    setCategory(value)
                    setPagination((prev) => ({ ...prev, current: 1 }))
                  }}
                  options={[
                    { label: '\u5267\u672c', value: 'script' },
                    { label: '\u77ed\u7bc7', value: 'short_story' },
                  ]}
                />
              )}
              <Input
                placeholder={'\u6309\u6807\u9898\u3001\u4f5c\u8005\u6216\u7b80\u4ecb\u641c\u7d22'}
                prefix={<SearchOutlined style={{ color: '#9ca3af' }} />}
                value={keyword}
                onChange={(event) => setKeyword(event.target.value)}
                onPressEnter={() => void handleSearch()}
                style={{ width: 260 }}
                allowClear
              />
              <Button type="primary" onClick={() => void handleSearch()}>
                {'\u641c\u7d22'}
              </Button>
            </Space>
          }
          pagination={{
            ...pagination,
            onChange: (page, pageSize) =>
              setPagination((prev) => {
                const nextPageSize = pageSize ?? prev.pageSize

                return prev.current === page && prev.pageSize === nextPageSize
                  ? prev
                  : { ...prev, current: page, pageSize: nextPageSize }
              }),
          }}
        />
      </div>
    </PageContainer>
  )
}

export default QimaoList
