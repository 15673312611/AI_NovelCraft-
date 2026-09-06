import type { FC, ReactNode } from 'react'
import {
  CheckCircleOutlined,
  ClockCircleOutlined,
  CloseCircleOutlined,
  ExclamationCircleOutlined,
  MinusCircleOutlined,
  SyncOutlined,
  UserOutlined,
} from '@ant-design/icons'
import styled from '@emotion/styled'
import { designTokens } from '@/theme'

interface StatusTagProps {
  status: string
  text?: string
  showIcon?: boolean
  size?: 'small' | 'default'
}

interface StatusConfig {
  color: string
  background: string
  text: string
  icon: ReactNode
}

const statusConfig: Record<string, StatusConfig> = {
  success: { color: designTokens.colors.success, background: designTokens.colors.successLight, text: '\u6b63\u5e38', icon: <CheckCircleOutlined /> },
  processing: { color: designTokens.colors.info, background: designTokens.colors.infoLight, text: '\u5904\u7406\u4e2d', icon: <SyncOutlined spin /> },
  pending: { color: designTokens.colors.warning, background: designTokens.colors.warningLight, text: '\u5f85\u5904\u7406', icon: <ClockCircleOutlined /> },
  error: { color: designTokens.colors.error, background: designTokens.colors.errorLight, text: '\u5f02\u5e38', icon: <CloseCircleOutlined /> },
  warning: { color: designTokens.colors.warning, background: designTokens.colors.warningLight, text: '\u8b66\u544a', icon: <ExclamationCircleOutlined /> },
  default: { color: designTokens.text.secondary, background: designTokens.surfaces.panelMuted, text: '\u672a\u5b9a\u4e49', icon: <MinusCircleOutlined /> },
  COMPLETED: { color: designTokens.colors.success, background: designTokens.colors.successLight, text: '\u5df2\u5b8c\u6210', icon: <CheckCircleOutlined /> },
  RUNNING: { color: designTokens.colors.info, background: designTokens.colors.infoLight, text: '\u8fd0\u884c\u4e2d', icon: <SyncOutlined spin /> },
  PENDING: { color: designTokens.colors.warning, background: designTokens.colors.warningLight, text: '\u7b49\u5f85\u4e2d', icon: <ClockCircleOutlined /> },
  FAILED: { color: designTokens.colors.error, background: designTokens.colors.errorLight, text: '\u5931\u8d25', icon: <CloseCircleOutlined /> },
  CANCELLED: { color: designTokens.text.secondary, background: designTokens.surfaces.panelMuted, text: '\u5df2\u53d6\u6d88', icon: <MinusCircleOutlined /> },
  ACTIVE: { color: designTokens.colors.success, background: designTokens.colors.successLight, text: '\u542f\u7528', icon: <CheckCircleOutlined /> },
  INACTIVE: { color: designTokens.text.secondary, background: designTokens.surfaces.panelMuted, text: '\u505c\u7528', icon: <MinusCircleOutlined /> },
  DISABLED: { color: designTokens.text.secondary, background: designTokens.surfaces.panelMuted, text: '\u505c\u7528', icon: <MinusCircleOutlined /> },
  DRAFT: { color: designTokens.text.secondary, background: designTokens.surfaces.panelMuted, text: '\u8349\u7a3f', icon: <MinusCircleOutlined /> },
  WRITING: { color: designTokens.colors.info, background: designTokens.colors.infoLight, text: '\u521b\u4f5c\u4e2d', icon: <SyncOutlined spin /> },
  REVIEW: { color: designTokens.colors.warning, background: designTokens.colors.warningLight, text: '\u5ba1\u6838\u4e2d', icon: <ExclamationCircleOutlined /> },
  REVIEWING: { color: designTokens.colors.warning, background: designTokens.colors.warningLight, text: '\u5ba1\u6838\u4e2d', icon: <ExclamationCircleOutlined /> },
  PUBLISHED: { color: designTokens.colors.success, background: designTokens.colors.successLight, text: '\u5df2\u53d1\u5e03', icon: <CheckCircleOutlined /> },
  ARCHIVED: { color: designTokens.text.secondary, background: designTokens.surfaces.panelMuted, text: '\u5df2\u5f52\u6863', icon: <MinusCircleOutlined /> },
  PLANNED: { color: designTokens.colors.warning, background: designTokens.colors.warningLight, text: '\u89c4\u5212\u4e2d', icon: <ClockCircleOutlined /> },
  IN_PROGRESS: { color: designTokens.colors.info, background: designTokens.colors.infoLight, text: '\u8fdb\u884c\u4e2d', icon: <SyncOutlined spin /> },
  REVISED: { color: designTokens.colors.purple, background: designTokens.colors.purpleLight, text: '\u5df2\u4fee\u8ba2', icon: <ExclamationCircleOutlined /> },
  USER: { color: designTokens.colors.info, background: designTokens.colors.infoLight, text: '\u666e\u901a\u7528\u6237', icon: <UserOutlined /> },
  ADMIN: { color: designTokens.colors.primary, background: designTokens.colors.primaryLight, text: '\u7ba1\u7406\u5458', icon: <UserOutlined /> },
}

const StyledTag = styled.span<{ $config: StatusConfig; $size: 'small' | 'default' }>`
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: ${({ $size }) => ($size === 'small' ? '3px 8px' : '5px 10px')};
  border-radius: 999px;
  background: ${({ $config }) => $config.background};
  color: ${({ $config }) => $config.color};
  font-size: ${({ $size }) => ($size === 'small' ? '11px' : '12px')};
  font-weight: 600;
  line-height: 1;
  white-space: nowrap;
`

const StatusTag: FC<StatusTagProps> = ({ status, text, showIcon = true, size = 'default' }) => {
  const config = statusConfig[status] ?? statusConfig.default

  return (
    <StyledTag $config={config} $size={size}>
      {showIcon && config.icon}
      {text || config.text}
    </StyledTag>
  )
}

export default StatusTag
