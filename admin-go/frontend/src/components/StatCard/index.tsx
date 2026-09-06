import { type FC, type ReactNode } from 'react'
import { Card, Skeleton, Typography } from 'antd'
import { ArrowDownOutlined, ArrowUpOutlined } from '@ant-design/icons'
import { motion } from 'framer-motion'
import styled from '@emotion/styled'
import { designTokens } from '@/theme'

const { Text } = Typography

interface StatCardProps {
  title: string
  value: string | number
  icon: ReactNode
  trend?: 'up' | 'down'
  trendValue?: number
  gradient?: string[]
  suffix?: string
  loading?: boolean
}

const Shell = styled(Card)`
  position: relative;
  height: 100%;
  overflow: hidden;
  border-radius: 24px;
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.98) 0%, rgba(249, 251, 253, 0.96) 100%);

  &::before {
    content: '';
    position: absolute;
    inset: 0 auto 0 0;
    width: 4px;
    background: linear-gradient(180deg, rgba(37, 99, 235, 0.9) 0%, rgba(59, 130, 246, 0.24) 100%);
  }

  &::after {
    content: '';
    position: absolute;
    inset: auto -18px -26px auto;
    width: 120px;
    height: 120px;
    border-radius: 50%;
    background: radial-gradient(circle, rgba(37, 99, 235, 0.08), transparent 72%);
    pointer-events: none;
  }
`

const CardInner = styled.div`
  position: relative;
  z-index: 1;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 22px;
  min-height: 156px;
`

const HeaderRow = styled.div`
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
`

const IconShell = styled.div<{ $gradient: string }>`
  width: 44px;
  height: 44px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 16px;
  background: ${({ $gradient }) => $gradient};
  color: #fff;
  font-size: 18px;
  box-shadow: 0 14px 24px rgba(15, 23, 42, 0.14);
  flex-shrink: 0;
`

const ValueRow = styled.div`
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex-wrap: wrap;
`

const TrendBadge = styled.span<{ $positive: boolean }>`
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 5px 9px;
  border-radius: 999px;
  background: ${({ $positive }) => ($positive ? designTokens.colors.successLight : designTokens.colors.errorLight)};
  color: ${({ $positive }) => ($positive ? designTokens.colors.success : designTokens.colors.error)};
  font-size: 12px;
  font-weight: 700;
`

const StatCard: FC<StatCardProps> = ({
  title,
  value,
  icon,
  trend,
  trendValue,
  gradient = ['#2563eb', '#3b82f6'],
  suffix,
  loading = false,
}) => {
  const gradientStyle = `linear-gradient(135deg, ${gradient[0]} 0%, ${gradient[1]} 100%)`

  return (
    <motion.div initial={{ opacity: 0, y: 10 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.24 }}>
      <Shell styles={{ body: { padding: 22 } }}>
        {loading ? (
          <Skeleton active paragraph={{ rows: 2 }} title={false} />
        ) : (
          <CardInner>
            <HeaderRow>
              <div>
                <Text style={{ display: 'block', color: designTokens.text.quaternary, fontSize: 11, fontWeight: 700, letterSpacing: '0.12em', textTransform: 'uppercase' }}>
                  Metric
                </Text>
                <Text style={{ display: 'block', marginTop: 8, color: designTokens.text.secondary, fontSize: 14, fontWeight: 600 }}>
                  {title}
                </Text>
              </div>
              <IconShell $gradient={gradientStyle}>{icon}</IconShell>
            </HeaderRow>

            <div>
              <ValueRow>
                <Text style={{ color: designTokens.text.primary, fontSize: 34, fontWeight: 800, lineHeight: 1 }}>
                  {value}
                </Text>
                {suffix && <Text style={{ color: designTokens.text.tertiary, fontSize: 15 }}>{suffix}</Text>}
              </ValueRow>

              {trend && trendValue !== undefined && (
                <div style={{ marginTop: 14 }}>
                  <TrendBadge $positive={trend === 'up'}>
                    {trend === 'up' ? <ArrowUpOutlined /> : <ArrowDownOutlined />}
                    {trendValue}%
                  </TrendBadge>
                </div>
              )}
            </div>
          </CardInner>
        )}
      </Shell>
    </motion.div>
  )
}

export default StatCard
