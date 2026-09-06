import { type FC } from 'react'
import { Button, Popconfirm, Tooltip } from 'antd'
import type { ButtonProps } from 'antd'
import styled from '@emotion/styled'
import { designTokens } from '@/theme'

interface ActionButtonProps extends Omit<ButtonProps, 'type' | 'variant'> {
  tooltip?: string
  variant?: 'primary' | 'success' | 'warning' | 'danger' | 'default' | 'ghost'
  confirmTitle?: string
  confirmDescription?: string
  onConfirm?: () => void
}

const variantStyles = {
  primary: { color: designTokens.colors.primary, background: designTokens.colors.primaryLight },
  success: { color: designTokens.colors.success, background: designTokens.colors.successLight },
  warning: { color: designTokens.colors.warning, background: designTokens.colors.warningLight },
  danger: { color: designTokens.colors.error, background: designTokens.colors.errorLight },
  default: { color: designTokens.text.secondary, background: designTokens.surfaces.panelMuted },
  ghost: { color: designTokens.text.tertiary, background: 'transparent' },
} as const

const StyledButton = styled(Button)<{ $variant: keyof typeof variantStyles }>`
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 32px;
  padding-inline: 12px;
  border: 1px solid rgba(15, 23, 42, 0.04);
  border-radius: 10px;
  color: ${({ $variant }) => variantStyles[$variant].color} !important;
  background: ${({ $variant }) => variantStyles[$variant].background} !important;
  box-shadow: 0 1px 0 rgba(255, 255, 255, 0.9) inset !important;

  &:hover,
  &:focus {
    color: ${({ $variant }) => variantStyles[$variant].color} !important;
    background: ${({ $variant }) => variantStyles[$variant].background} !important;
    border-color: ${designTokens.surfaces.border} !important;
    box-shadow: 0 8px 16px rgba(15, 23, 42, 0.06) !important;
  }
`

const ActionButton: FC<ActionButtonProps> = ({
  tooltip,
  variant = 'default',
  confirmTitle,
  confirmDescription,
  onConfirm,
  children,
  onClick,
  ...props
}) => {
  const button = (
    <StyledButton type="text" $variant={variant} onClick={confirmTitle ? undefined : onClick} {...props}>
      {children}
    </StyledButton>
  )

  const wrappedButton = tooltip ? <Tooltip title={tooltip}>{button}</Tooltip> : button

  if (confirmTitle) {
    return (
      <Popconfirm
        title={confirmTitle}
        description={confirmDescription}
        onConfirm={onConfirm || (onClick as (() => void) | undefined)}
        okText="确认"
        cancelText="取消"
        okButtonProps={{ danger: variant === 'danger' }}
      >
        {wrappedButton}
      </Popconfirm>
    )
  }

  return wrappedButton
}

export default ActionButton
