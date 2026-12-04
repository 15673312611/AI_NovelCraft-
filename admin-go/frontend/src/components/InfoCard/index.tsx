import { type FC, type ReactNode } from 'react'
import { Card, Skeleton } from 'antd'
interface InfoCardProps { title: string; description?: string; icon?: ReactNode; iconGradient?: string; extra?: ReactNode; children: ReactNode; loading?: boolean; hoverable?: boolean }
const InfoCard: FC<InfoCardProps> = ({ title, description, extra, children, loading = false }) => <Card styles={{ body: { padding: 16 } }} title={<div><div style={{ fontSize: 16, fontWeight: 600 }}>{title}</div>{description && <div style={{ marginTop: 2, color: 'var(--text-secondary)', fontSize: 13, fontWeight: 400 }}>{description}</div>}</div>} extra={extra}>{loading ? <Skeleton active paragraph={{ rows: 4 }} title={false} /> : children}</Card>
export default InfoCard
