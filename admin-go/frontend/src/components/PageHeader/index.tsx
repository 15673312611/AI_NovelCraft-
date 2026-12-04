import { ReactNode } from 'react'
interface PageHeaderProps { title: string; description?: string; extra?: ReactNode; icon?: ReactNode }
const PageHeader = ({ title, description, extra }: PageHeaderProps) => (
  <div style={{ minHeight: 56, marginBottom: 16, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 16 }}>
    <div style={{ minWidth: 0 }}><h1 style={{ margin: 0, color: 'var(--text-primary)', fontSize: 20, lineHeight: 1.3, fontWeight: 600 }}>{title}</h1>{description && <p style={{ margin: '4px 0 0', color: 'var(--text-secondary)', fontSize: 13, whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>{description}</p>}</div>
    {extra && <div style={{ flexShrink: 0, display: 'flex', alignItems: 'center', gap: 8 }}>{extra}</div>}
  </div>
)
export default PageHeader
