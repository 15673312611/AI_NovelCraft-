import { type FC, type ReactNode } from 'react'
import { Card, Skeleton, Space, Typography } from 'antd'
import styled from '@emotion/styled'
import { motion } from 'framer-motion'
import { designTokens } from '@/theme'

const { Text } = Typography

interface InfoCardProps {
  title: string
  description?: string
  icon?: ReactNode
  iconGradient?: string
  extra?: ReactNode
  children: ReactNode
  loading?: boolean
  hoverable?: boolean
}

const shouldForwardProp = (prop: string) => !prop.startsWith('$')

const Shell = styled(Card, { shouldForwardProp })<{ $hoverable?: boolean }>`
  position: relative;
  overflow: hidden;
  border-radius: 24px;
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.98) 0%, rgba(249, 251, 253, 0.96) 100%);
  transition:
    transform ${designTokens.transitions.fast},
    border-color ${designTokens.transitions.fast},
    box-shadow ${designTokens.transitions.fast};

  &::before {
    content: '';
    position: absolute;
    inset: 0 auto auto 0;
    width: 72px;
    height: 3px;
    background: ${designTokens.gradients.primary};
    border-radius: 999px;
  }

  ${({ $hoverable }) =>
    $hoverable &&
    `
      &:hover {
        transform: translateY(-2px);
        border-color: #dbe3ef;
        box-shadow: ${designTokens.shadows.lg};
      }
    `}
`

const Header = styled.div`
  display: grid;
  gap: 16px;
  padding: 24px 26px 20px;
  border-bottom: 1px solid ${designTokens.surfaces.borderSubtle};

  @media (max-width: 768px) {
    padding: 22px 20px 18px;
  }
`

const HeaderRow = styled.div`
  display: grid;
  gap: 16px;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: start;

  @media (max-width: 768px) {
    grid-template-columns: 1fr;
  }
`

const TitleWrap = styled.div`
  display: flex;
  align-items: flex-start;
  gap: 14px;
  min-width: 0;
`

const IconStamp = styled('div', { shouldForwardProp })<{ $gradient: string }>`
  width: 42px;
  height: 42px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 14px;
  background: ${({ $gradient }) => $gradient};
  color: #fff;
  font-size: 18px;
  box-shadow: 0 12px 22px rgba(15, 23, 42, 0.14);
  flex-shrink: 0;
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

const ExtraSlot = styled.div`
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 8px;

  @media (max-width: 768px) {
    justify-content: flex-start;
  }
`

const Body = styled.div`
  display: grid;
  gap: 18px;
  padding: 24px 26px 26px;

  @media (max-width: 768px) {
    padding: 20px;
  }
`

const InfoCard: FC<InfoCardProps> = ({
  title,
  description,
  icon,
  iconGradient = designTokens.gradients.primary,
  extra,
  children,
  loading = false,
  hoverable = false,
}) => {
  return (
    <motion.div initial={{ opacity: 0, y: 10 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.24 }}>
      <Shell $hoverable={hoverable} styles={{ body: { padding: 0 } }}>
        <Header>
          <HeaderRow>
            <TitleWrap>
              {icon && <IconStamp $gradient={iconGradient}>{icon}</IconStamp>}
              <div style={{ minWidth: 0 }}>
                <Overline>Section</Overline>
                <Text style={{ display: 'block', marginTop: 6, color: designTokens.text.primary, fontSize: 18, fontWeight: 700 }}>
                  {title}
                </Text>
                {description && (
                  <Text style={{ display: 'block', marginTop: 6, color: designTokens.text.tertiary, fontSize: 13, lineHeight: 1.7 }}>
                    {description}
                  </Text>
                )}
              </div>
            </TitleWrap>

            {extra && (
              <ExtraSlot>
                <Space size={8} wrap>
                  {extra}
                </Space>
              </ExtraSlot>
            )}
          </HeaderRow>
        </Header>

        <Body>{loading ? <Skeleton active paragraph={{ rows: 4 }} title={false} /> : children}</Body>
      </Shell>
    </motion.div>
  )
}

export default InfoCard
