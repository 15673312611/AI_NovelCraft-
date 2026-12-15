import React from 'react'
import { ConfigProvider } from 'antd'
import { Navigate, Route, Routes } from 'react-router-dom'
import { zpAntdTheme } from './theme/antdLocalTheme'
import './theme/tokens.css'
import { ShelfPage } from './pages/ShelfPage'
import { WorkspaceLayout } from './pages/WorkspaceLayout'
import { OverviewPage } from './pages/OverviewPage'
import { StructurePage } from './pages/StructurePage'
import { ReaderPage } from './pages/ReaderPage'
import { CastPage, ThreadsPage } from './pages/CastAndThreadsPages'
import { ReportsPage } from './pages/ReportsPage'
import { TakePage, TemplateLibraryPage } from './pages/TakeAndTemplatesPages'
import { ForkPage } from './pages/ForkPage'

export const BookDissectionRoutes: React.FC = () => {
  return (
    <ConfigProvider theme={zpAntdTheme}>
      <div className="zp-root">
        <Routes>
          <Route index element={<ShelfPage />} />
          <Route path="templates" element={<TemplateLibraryPage />} />
          <Route path=":bookId" element={<WorkspaceLayout />}>
            <Route index element={<Navigate to="overview" replace />} />
            <Route path="overview" element={<OverviewPage />} />
            <Route path="structure" element={<StructurePage />} />
            <Route path="read" element={<ReaderPage />} />
            <Route path="read/:chapterNo" element={<ReaderPage />} />
            <Route path="cast" element={<CastPage />} />
            <Route path="threads" element={<ThreadsPage />} />
            <Route path="reports" element={<ReportsPage />} />
            <Route path="reports/:reportId" element={<ReportsPage />} />
            <Route path="take" element={<TakePage />} />
            <Route path="fork" element={<ForkPage />} />
            {/* 兼容旧路由 */}
            <Route path="documents" element={<Navigate to="../reports" replace />} />
            <Route path="brainstorm" element={<Navigate to="../fork" replace />} />
          </Route>
          <Route path="*" element={<Navigate to="/book-dissection" replace />} />
        </Routes>
      </div>
    </ConfigProvider>
  )
}

export default BookDissectionRoutes
