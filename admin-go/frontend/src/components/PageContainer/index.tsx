import { type FC, type ReactNode } from 'react'
import PageHeader from '@/components/PageHeader'
interface BreadcrumbItem { title: string; path?: string }
interface PageContainerProps { title: string; description?: string; icon?: ReactNode; extra?: ReactNode; breadcrumb?: BreadcrumbItem[]; children: ReactNode }
const PageContainer: FC<PageContainerProps> = ({ title, description, extra, children }) => <div style={{ display: 'grid', gridTemplateColumns: 'minmax(0, 1fr)', minWidth: 0, gap: 16 }}><PageHeader title={title} description={description} extra={extra} /><div style={{ display: 'grid', gridTemplateColumns: 'minmax(0, 1fr)', minWidth: 0, gap: 16 }}>{children}</div></div>
export default PageContainer
