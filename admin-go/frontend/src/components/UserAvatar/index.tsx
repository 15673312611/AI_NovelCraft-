import { type FC } from 'react'
import { Avatar, Space, Typography } from 'antd'
import styled from '@emotion/styled'
import { designTokens } from '@/theme'

const { Text } = Typography

interface UserAvatarProps {
  name: string
  subtitle?: string
  size?: 'small' | 'default' | 'large'
  showName?: boolean
  gradient?: string
}

const avatarSizes = {
  small: 28,
  default: 34,
  large: 42,
}

const gradients = [
  designTokens.gradients.primary,
  designTokens.gradients.blue,
  designTokens.gradients.success,
  designTokens.gradients.warning,
  designTokens.gradients.purple,
]

const StyledAvatar = styled(Avatar)<{ $gradient: string }>`
  background: ${({ $gradient }) => $gradient};
  color: #fff;
  font-weight: 700;
  flex-shrink: 0;
`

const NameWrapper = styled.div`
  display: grid;
  gap: 2px;
  min-width: 0;
`

const getGradientByName = (name: string) => gradients[name.charCodeAt(0) % gradients.length]

const UserAvatar: FC<UserAvatarProps> = ({
  name,
  subtitle,
  size = 'default',
  showName = true,
  gradient,
}) => {
  const avatarSize = avatarSizes[size]
  const avatarGradient = gradient || getGradientByName(name || 'A')
  const initial = (name || 'A').slice(0, 1).toUpperCase()

  if (!showName) {
    return (
      <StyledAvatar $gradient={avatarGradient} size={avatarSize}>
        {initial}
      </StyledAvatar>
    )
  }

  return (
    <Space size={10} align="center">
      <StyledAvatar $gradient={avatarGradient} size={avatarSize}>
        {initial}
      </StyledAvatar>
      <NameWrapper>
        <Text style={{ color: designTokens.text.primary, fontWeight: 600 }} ellipsis>
          {name}
        </Text>
        {subtitle && (
          <Text style={{ color: designTokens.text.tertiary, fontSize: 12 }} ellipsis>
            {subtitle}
          </Text>
        )}
      </NameWrapper>
    </Space>
  )
}

export default UserAvatar
