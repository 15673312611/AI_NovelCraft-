import { type ReactNode } from 'react'
import { Button, Card, Empty, Input, Table, Typography } from 'antd'
import { ReloadOutlined, SearchOutlined } from '@ant-design/icons'
import type { TablePaginationConfig, TableProps } from 'antd'
import styled from '@emotion/styled'
import { designTokens } from '@/theme'

const { Text } = Typography

interface DataTableProps<T> extends Omit<TableProps<T>, 'title'> {
  title?: string
  description?: string
  searchPlaceholder?: string
  searchValue?: string
  onSearchChange?: (value: string) => void
  onSearch?: () => void
  onRefresh?: () => void
  extra?: ReactNode
  toolbar?: ReactNode
  showSearch?: boolean
}

const TableShell = styled(Card)`
  overflow: hidden;
  border-radius: 26px;
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.98) 0%, rgba(249, 251, 253, 0.96) 100%);

  .ant-card-body {
    padding: 0;
  }
`

const HeaderSection = styled.div`
  padding: 24px 26px 22px;
  border-bottom: 1px solid ${designTokens.surfaces.borderSubtle};
  background:
    radial-gradient(circle at top right, rgba(37, 99, 235, 0.08), transparent 22%),
    linear-gradient(180deg, rgba(255, 255, 255, 0.96) 0%, rgba(247, 250, 253, 0.94) 100%);

  @media (max-width: 768px) {
    padding: 22px 20px 20px;
  }
`

const HeaderTop = styled.div`
  display: grid;
  gap: 16px;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: start;

  @media (max-width: 960px) {
    grid-template-columns: 1fr;
  }
`

const TitleWrap = styled.div`
  display: grid;
  gap: 6px;
  min-width: 0;
`

const Overline = styled(Text)`
  display: inline-flex;
  width: fit-content;
  color: ${designTokens.text.quaternary};
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.12em;
  text-transform: uppercase;
`

const ToolsWrap = styled.div`
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  flex-wrap: wrap;

  @media (max-width: 960px) {
    justify-content: flex-start;
  }
`

const SearchField = styled(Input.Search)`
  width: 320px;

  @media (max-width: 768px) {
    width: 100%;
  }
`

const TableStage = styled.div`
  display: grid;
`

const PaginationSummary = styled.span`
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 6px 10px;
  border-radius: ${designTokens.radii.pill};
  background: ${designTokens.surfaces.panelMuted};
  color: ${designTokens.text.tertiary};
  font-size: 12px;

  strong {
    color: ${designTokens.text.primary};
    font-weight: 700;
  }
`

function DataTable<T extends object>({
  title,
  description,
  searchPlaceholder = '\u641c\u7d22\u5185\u5bb9',
  searchValue,
  onSearchChange,
  onSearch,
  onRefresh,
  extra,
  toolbar,
  showSearch = true,
  loading,
  dataSource,
  pagination,
  ...tableProps
}: DataTableProps<T>) {
  const defaultPagination: TablePaginationConfig = {
    showSizeChanger: true,
    showQuickJumper: true,
    pageSizeOptions: ['10', '20', '50', '100'],
    showTotal: (total) => (
      <PaginationSummary>
        {'\u5171 '}<strong>{total}</strong>{' \u6761\u8bb0\u5f55'}
      </PaginationSummary>
    ),
    ...pagination,
  }

  const hasHeader = Boolean(title || description || showSearch || toolbar || onRefresh || extra)
  const shouldShowPagination =
    pagination !== false &&
    ((typeof defaultPagination.total === 'number' && defaultPagination.total > 0) ||
      (Array.isArray(dataSource) && dataSource.length > 0))

  return (
    <TableShell>
      {hasHeader && (
        <HeaderSection>
          <HeaderTop>
            <TitleWrap>
              <Overline>Data View</Overline>
              {title && <Text style={{ color: designTokens.text.primary, fontSize: 20, fontWeight: 700 }}>{title}</Text>}
              {description && <Text style={{ color: designTokens.text.tertiary, fontSize: 13, lineHeight: 1.7 }}>{description}</Text>}
            </TitleWrap>

            <ToolsWrap>
              {showSearch && (
                <SearchField
                  allowClear
                  placeholder={searchPlaceholder}
                  prefix={<SearchOutlined style={{ color: designTokens.text.tertiary }} />}
                  value={searchValue}
                  onChange={(event) => onSearchChange?.(event.target.value)}
                  onSearch={onSearch}
                />
              )}
              {toolbar}
              {onRefresh && (
                <Button icon={<ReloadOutlined />} onClick={onRefresh}>
                  {'\u5237\u65b0'}
                </Button>
              )}
              {extra}
            </ToolsWrap>
          </HeaderTop>
        </HeaderSection>
      )}

      <TableStage>
        <Table<T>
          loading={loading}
          dataSource={dataSource}
          pagination={shouldShowPagination ? defaultPagination : false}
          size="middle"
          locale={{
            emptyText: (
              <Empty
                image={Empty.PRESENTED_IMAGE_SIMPLE}
                description={<span style={{ color: designTokens.text.tertiary }}>{'\u6682\u65e0\u6570\u636e'}</span>}
                style={{ padding: '58px 0' }}
              />
            ),
          }}
          {...tableProps}
        />
      </TableStage>
    </TableShell>
  )
}

export default DataTable
