import { useEffect } from 'react'
import { BrowserRouter, Navigate, Route, Routes, useNavigate } from 'react-router-dom'
import AdminLayout from './components/Layout/AdminLayout'
import AIModelsPage from './pages/AIModels'
import AITaskList from './pages/AITasks/AITaskList'
import AnnouncementPage from './pages/Announcement'
import CreditsPage from './pages/Credits'
import Dashboard from './pages/Dashboard'
import EmailConfigPage from './pages/EmailConfig'
import EmailVerificationLogs from './pages/EmailVerificationLogs'
import Login from './pages/Login'
import OperationLogs from './pages/Logs/OperationLogs'
import ErrorLogs from './pages/Logs/ErrorLogs'
import NovelDetail from './pages/Novels/NovelDetail'
import NovelList from './pages/Novels/NovelList'
import PromptOptimizer from './pages/PromptOptimizer'
import AgentSkillList from './pages/AgentSkills/AgentSkillList'
import ChapterWritingMessageInjections from './pages/Templates/ChapterWritingMessageInjections'
import QimaoList from './pages/Qimao/QimaoList'
import SystemConfig from './pages/System/SystemConfig'
import TemplateList from './pages/Templates/TemplateList'
import Generators from './pages/Generators'
import UserList from './pages/Users/UserList'
import WechatConfigPage from './pages/WechatConfig'
import { subscribeAdminAuthRequired } from './services/adminAuthEvents'
import { readAdminToken } from './services/adminSession'

const hasToken = () => Boolean(readAdminToken())

const ProtectedLayout = () => {
  if (!hasToken()) {
    return <Navigate to="/login" replace />
  }

  return <AdminLayout />
}

const PublicOnlyRoute = () => {
  if (hasToken()) {
    return <Navigate to="/dashboard" replace />
  }

  return <Login />
}

const AuthRedirectHandler = () => {
  const navigate = useNavigate()

  useEffect(() => {
    return subscribeAdminAuthRequired((detail) => {
      navigate('/login', {
        replace: true,
        state: {
          authError: detail.message,
          authStatus: detail.status,
          authSource: detail.source,
        },
      })
    })
  }, [navigate])

  return null
}

function App() {
  return (
    <BrowserRouter>
      <AuthRedirectHandler />
      <Routes>
        <Route path="/login" element={<PublicOnlyRoute />} />
        <Route path="/" element={<ProtectedLayout />}>
          <Route index element={<Navigate to="/dashboard" replace />} />
          <Route path="dashboard" element={<Dashboard />} />
          <Route path="users" element={<UserList />} />
          <Route path="novels" element={<NovelList />} />
          <Route path="novels/:id" element={<NovelDetail />} />
          <Route path="ai-tasks" element={<AITaskList />} />
          <Route path="credits" element={<CreditsPage />} />
          <Route path="ai-models" element={<AIModelsPage />} />
          <Route path="wechat-config" element={<WechatConfigPage />} />
          <Route path="email-config" element={<EmailConfigPage />} />
          <Route path="email-verification-logs" element={<EmailVerificationLogs />} />
          <Route path="announcement" element={<AnnouncementPage />} />
          <Route path="templates" element={<TemplateList />} />
          <Route path="generators" element={<Generators />} />
          <Route path="agent-skills" element={<AgentSkillList />} />
          <Route path="templates/chapter-writing-message-injections" element={<ChapterWritingMessageInjections />} />
          <Route path="prompt-optimizer" element={<PromptOptimizer />} />
          <Route path="qimao" element={<QimaoList />} />
          <Route path="qimao/script" element={<QimaoList presetCategory="script" />} />
          <Route path="qimao/short-story" element={<QimaoList presetCategory="short_story" />} />
          <Route path="system" element={<SystemConfig />} />
          <Route path="logs" element={<OperationLogs />} />
          <Route path="error-logs" element={<ErrorLogs />} />
        </Route>
      </Routes>
    </BrowserRouter>
  )
}

export default App
