import { type FC, type ReactNode } from 'react'
import { Card, Skeleton } from 'antd'
import { ArrowDownOutlined, ArrowUpOutlined } from '@ant-design/icons'
interface StatCardProps { title: string; value: string | number; icon: ReactNode; trend?: 'up' | 'down'; trendValue?: number; gradient?: string[]; suffix?: string; loading?: boolean }
const StatCard: FC<StatCardProps> = ({ title, value, icon, trend, trendValue, suffix, loading = false }) => (
  <Card styles={{ body: { padding: 16 } }}>{loading ? <Skeleton active paragraph={{ rows: 2 }} title={false} /> : <div style={{ display: 'grid', gap: 10 }}>
    <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}><span style={{ color: 'var(--text-secondary)', fontSize: 13 }}>{title}</span><span style={{ width: 32, height: 32, display: 'inline-flex', alignItems: 'center', justifyContent: 'center', borderRadius: 8, background: 'var(--primary-soft)', color: 'var(--primary)' }}>{icon}</span></div>
    <div style={{ display: 'flex', alignItems: 'baseline', gap: 6 }}><strong className="tabular-nums" style={{ color: 'var(--text-primary)', fontSize: 28, lineHeight: 1, fontWeight: 600 }}>{value}</strong>{suffix && <span style={{ color: 'var(--text-secondary)', fontSize: 14 }}>{suffix}</span>}</div>
    {trend && trendValue !== undefined && <span style={{ color: trend === 'up' ? 'var(--success)' : 'var(--danger)', fontSize: 12 }}>{trend === 'up' ? <ArrowUpOutlined /> : <ArrowDownOutlined />} 较昨日 {trendValue}%</span>}
  </div>}</Card>
)
export default StatCard
