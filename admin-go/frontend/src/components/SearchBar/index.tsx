import { Button, Input, Space } from 'antd'
import { FilterOutlined, SearchOutlined } from '@ant-design/icons'
import { designTokens } from '@/theme'

interface SearchBarProps {
  placeholder?: string
  value?: string
  onChange?: (value: string) => void
  onSearch?: () => void
  showFilter?: boolean
  onFilterClick?: () => void
  loading?: boolean
}

const SearchBar = ({
  placeholder = '搜索内容',
  value,
  onChange,
  onSearch,
  showFilter = false,
  onFilterClick,
  loading = false,
}: SearchBarProps) => {
  return (
    <Space size={12} style={{ width: '100%', maxWidth: 560 }} wrap>
      <Input
        allowClear
        placeholder={placeholder}
        prefix={<SearchOutlined style={{ color: designTokens.text.tertiary }} />}
        value={value}
        onChange={(event) => onChange?.(event.target.value)}
        onPressEnter={onSearch}
        style={{ flex: 1, minWidth: 220 }}
      />
      <Button type="primary" icon={<SearchOutlined />} onClick={onSearch} loading={loading}>
        搜索
      </Button>
      {showFilter && (
        <Button icon={<FilterOutlined />} onClick={onFilterClick}>
          筛选
        </Button>
      )}
    </Space>
  )
}

export default SearchBar
