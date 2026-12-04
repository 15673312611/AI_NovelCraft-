import { type ReactNode } from 'react'
import { Button, Card, Empty, Input, Table } from 'antd'
import { ReloadOutlined, SearchOutlined } from '@ant-design/icons'
import type { TablePaginationConfig, TableProps } from 'antd'
interface DataTableProps<T> extends Omit<TableProps<T>, 'title'> { title?: string; description?: string; searchPlaceholder?: string; searchValue?: string; onSearchChange?: (value: string) => void; onSearch?: () => void; onRefresh?: () => void; extra?: ReactNode; toolbar?: ReactNode; showSearch?: boolean }
function DataTable<T extends object>({ title: _title, description: _description, searchPlaceholder = '搜索内容', searchValue, onSearchChange, onSearch, onRefresh, extra, toolbar, showSearch = true, loading, dataSource, pagination, ...tableProps }: DataTableProps<T>) {
  const defaultPagination: TablePaginationConfig = { showSizeChanger: true, showQuickJumper: true, pageSizeOptions: ['10', '20', '50', '100'], showTotal: (total) => `共 ${total} 条`, ...pagination }
  const shouldShowPagination = pagination !== false && ((typeof defaultPagination.total === 'number' && defaultPagination.total > 0) || (Array.isArray(dataSource) && dataSource.length > 0))
  const hasTools = showSearch || toolbar || onRefresh || extra
  return <Card styles={{ body: { padding: 0 } }}>{hasTools && <div style={{ minHeight: 56, padding: '0 16px', display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, borderBottom: '1px solid var(--border)' }}><div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>{showSearch && <Input prefix={<SearchOutlined style={{ color: 'var(--text-tertiary)' }} />} allowClear placeholder={searchPlaceholder} value={searchValue} onChange={(e) => onSearchChange?.(e.target.value)} onPressEnter={onSearch} style={{ width: 240 }} />}{toolbar}</div><div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>{onRefresh && <Button type="text" aria-label="刷新" icon={<ReloadOutlined />} onClick={onRefresh} />}{extra}</div></div>}<Table<T> loading={loading} dataSource={dataSource} pagination={shouldShowPagination ? defaultPagination : false} size="middle" locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无数据" style={{ padding: '48px 0' }} /> }} {...tableProps} /></Card>
}
export default DataTable
