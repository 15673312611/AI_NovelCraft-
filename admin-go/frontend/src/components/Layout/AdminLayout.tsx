import { type ReactNode, useEffect, useMemo, useState } from 'react'
import { Outlet, useLocation, useNavigate } from 'react-router-dom'
import {
  App,
  Avatar,
  Badge,
  Breadcrumb,
  Button,
  Drawer,
  Dropdown,
  Grid,
  Input,
  Layout,
  Menu,
  Space,
  Typography,
  type MenuProps,
} from 'antd'
import {
  ApiOutlined,
  AppstoreOutlined,
  BellOutlined,
  BookOutlined,
  BulbOutlined,
  CodeOutlined,
  DashboardOutlined,
  FileSearchOutlined,
  FileTextOutlined,
  LogoutOutlined,
  MailOutlined,
  MenuOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  NotificationOutlined,
  ReloadOutlined,
  RobotOutlined,
  SearchOutlined,
  SettingOutlined,
  ThunderboltOutlined,
  UserOutlined,
  WechatOutlined,
} from '@ant-design/icons'
import styled from '@emotion/styled'
import { AnimatePresence, motion } from 'framer-motion'
import { adminAuthService } from '@/services/adminAuthService'
import { clearAdminToken, readAdminToken, unwrapPayload } from '@/services/adminSession'
import { designTokens } from '@/theme'

const { Header, Sider, Content } = Layout
const { Text, Title } = Typography

interface NavigationItem {
  key: string
  label: string
  blurb: string
  section: string
  icon: ReactNode
}

const navigationSections: Array<{ title: string; items: NavigationItem[] }> = [
  {
    title: '\u603b\u89c8',
    items: [
      { key: '/dashboard', label: '\u4eea\u8868\u76d8', blurb: '\u5e73\u53f0\u603b\u89c8\u4e0e\u5173\u952e\u6307\u6807', section: '\u603b\u89c8', icon: <DashboardOutlined /> },
      { key: '/users', label: '\u7528\u6237\u7ba1\u7406', blurb: '\u6210\u5458\u4e0e\u8d26\u53f7\u72b6\u6001', section: '\u7528\u6237', icon: <UserOutlined /> },
      { key: '/novels', label: '\u5c0f\u8bf4\u7ba1\u7406', blurb: '\u4f5c\u54c1\u4e0e\u521b\u4f5c\u7ed3\u6784', section: '\u5185\u5bb9', icon: <BookOutlined /> },
      { key: '/ai-tasks', label: 'AI \u4efb\u52a1', blurb: '\u4efb\u52a1\u961f\u5217\u4e0e\u6267\u884c\u7ed3\u679c', section: '\u4efb\u52a1', icon: <RobotOutlined /> },
      { key: '/credits', label: '\u5b57\u6570\u70b9', blurb: '\u652f\u4ed8\u4e0e\u989d\u5ea6\u4f53\u7cfb', section: '\u5546\u4e1a', icon: <ThunderboltOutlined /> },
    ],
  },
  {
    title: '\u7cfb\u7edf',
    items: [
      { key: '/ai-models', label: 'AI \u6a21\u578b', blurb: '\u6a21\u578b\u4e0e\u8c03\u7528\u914d\u7f6e', section: 'AI', icon: <ApiOutlined /> },
      { key: '/templates', label: '\u6a21\u677f\u7ba1\u7406', blurb: '\u6a21\u677f\u4e0e\u63d0\u793a\u8bcd\u5e93', section: '\u6a21\u677f', icon: <FileTextOutlined /> },
      { key: '/generators', label: '\u751f\u6210\u5668\u63d0\u793a\u8bcd', blurb: '\u5de5\u5177\u7bb1\u751f\u6210\u5668\u4e0e\u5b9e\u9645 Prompt', section: '\u6a21\u677f', icon: <RobotOutlined /> },
      { key: '/agent-skills', label: 'Agent Skills', blurb: 'Agent 可用 skills 与策略资产', section: 'AI', icon: <RobotOutlined /> },
      { key: '/error-logs', label: '错误日志', blurb: '写作、账本和灵感的失败与恢复记录', section: '日志', icon: <FileSearchOutlined /> },
      { key: '/prompt-optimizer', label: '\u63d0\u793a\u8bcd\u4f18\u5316', blurb: '\u63d0\u793a\u8bcd\u5b9e\u9a8c\u4e0e\u8ba8\u8bba', section: '\u5b9e\u9a8c\u5ba4', icon: <BulbOutlined /> },
      { key: '/system', label: '\u7cfb\u7edf\u914d\u7f6e', blurb: '\u5e73\u53f0\u8fd0\u884c\u53c2\u6570', section: '\u7cfb\u7edf', icon: <SettingOutlined /> },
      { key: '/logs', label: '\u64cd\u4f5c\u65e5\u5fd7', blurb: '\u540e\u53f0\u884c\u4e3a\u8bb0\u5f55', section: '\u65e5\u5fd7', icon: <FileSearchOutlined /> },
      { key: '/announcement', label: '\u901a\u77e5\u7ba1\u7406', blurb: '\u7528\u6237\u7aef\u901a\u77e5\u4e2d\u5fc3\u4e0e\u63a8\u9001', section: '\u901a\u77e5', icon: <NotificationOutlined /> },
      { key: '/qimao', label: '\u4e03\u732b\u6570\u636e', blurb: '\u91c7\u96c6\u4e0e\u540c\u6b65\u7ed3\u679c\u603b\u89c8', section: '\u91c7\u96c6', icon: <FileSearchOutlined /> },
      { key: '/qimao/script', label: '\u5267\u672c\u6570\u636e', blurb: '\u67e5\u770b\u5267\u672c\u5206\u7c7b\u91c7\u96c6\u7ed3\u679c', section: '\u91c7\u96c6', icon: <CodeOutlined /> },
      { key: '/qimao/short-story', label: '\u77ed\u7bc7\u6570\u636e', blurb: '\u67e5\u770b\u77ed\u7bc7\u5206\u7c7b\u91c7\u96c6\u7ed3\u679c', section: '\u91c7\u96c6', icon: <AppstoreOutlined /> },
      { key: '/wechat-config', label: '\u5fae\u4fe1\u767b\u5f55', blurb: '\u5fae\u4fe1\u63a5\u5165\u914d\u7f6e', section: '\u63a5\u5165', icon: <WechatOutlined /> },
      { key: '/email-config', label: '\u6ce8\u518c\u4e0e\u90ae\u7bb1', blurb: '\u6ce8\u518c\u5f00\u5173\u4e0e\u90ae\u7bb1\u9a8c\u8bc1\u7801', section: '\u63a5\u5165', icon: <MailOutlined /> },
      { key: '/email-verification-logs', label: '\u9a8c\u8bc1\u7801\u65e5\u5fd7', blurb: '\u90ae\u7bb1\u9a8c\u8bc1\u7801\u89e6\u53d1\u8bb0\u5f55', section: '\u63a5\u5165', icon: <FileSearchOutlined /> },
    ],
  },
]

const chapterWritingInjectionNavigationItem: NavigationItem = {
  key: '/templates/chapter-writing-message-injections',
  label: '\u7ae0\u8282\u6d88\u606f\u63d2\u5165',
  blurb: '\u7ae0\u8282\u5199\u4f5c\u94fe\u8def\u4e2d\u7684\u63d2\u5165\u89c4\u5219',
  section: '\u6a21\u677f',
  icon: <SettingOutlined />,
}

const allNavigationItems = [
  ...navigationSections.flatMap((section) => section.items),
  chapterWritingInjectionNavigationItem,
]

const getActiveItem = (pathname: string) => {
  const sorted = [...allNavigationItems].sort((left, right) => right.key.length - left.key.length)
  return sorted.find((item) => pathname === item.key || pathname.startsWith(`${item.key}/`)) ?? allNavigationItems[0]
}

const RootLayout = styled(Layout)`
  min-height: 100vh;
  background: transparent;
`

const DesktopSider = styled(Sider, { shouldForwardProp: (prop) => prop !== '$collapsed' })<{ $collapsed?: boolean }>`
  position: fixed !important;
  inset: 0 auto 0 0;
  z-index: 100;
  width: ${({ $collapsed }) => ($collapsed ? '64px' : '220px')} !important;
  max-width: ${({ $collapsed }) => ($collapsed ? '64px' : '220px')} !important;
  min-width: ${({ $collapsed }) => ($collapsed ? '64px' : '220px')} !important;
  background: transparent !important;

  .ant-layout-sider-children {
    padding: 0;
  }
`

const SiderInner = styled.div`
  display: flex;
  flex-direction: column;
  height: 100%;
  border-right: 0;
  background: ${designTokens.surfaces.panel};
  overflow: hidden;
`

const BrandArea = styled.div`
  height: 56px;
  padding: 0 16px;
  display: flex;
  align-items: center;
  border-bottom: 1px solid ${designTokens.surfaces.borderSubtle};
`

const BrandMark = styled.div`
  width: 24px;
  height: 24px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 6px;
  background: ${designTokens.colors.primary};
  color: #fff;
  font-size: 16px;
  font-weight: 600;
`

const MenuArea = styled.div`
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 12px 0;
`

const SectionLabel = styled.div`
  padding: 0 16px 8px;
  color: ${designTokens.text.quaternary};
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.12em;
  text-transform: uppercase;
`

const SiderFooter = styled.div`
  display: none;
`

const MainLayout = styled(Layout)<{ $mobile: boolean; $collapsed?: boolean }>`
  margin-left: ${({ $mobile, $collapsed }) => ($mobile ? '0' : $collapsed ? '64px' : '220px')};
  background: transparent;
`

const TopBar = styled(Header)`
  position: sticky;
  top: 0;
  z-index: 90;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  height: 56px !important;
  padding: 0 24px !important;
  background: #fff !important;
  border-bottom: 1px solid ${designTokens.surfaces.borderSubtle};
  box-shadow: none;
`

const HeaderCluster = styled.div`
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
`

const HeaderButton = styled(Button)`
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  padding: 0;
  border-radius: 12px;
`

const ContentShell = styled(Content)`
  padding: 24px;

  @media (max-width: 768px) {
    padding: 16px;
  }
`

const SearchBox = styled(Input)`
  width: min(360px, 36vw);

  @media (max-width: 992px) {
    width: 100%;
  }
`

const UserButton = styled.button`
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 5px 8px 5px 5px;
  border: 1px solid ${designTokens.surfaces.border};
  border-radius: 6px;
  border-color: transparent;
  background: transparent;
  color: inherit;
  cursor: pointer;
  transition:
    border-color ${designTokens.transitions.fast},
    box-shadow ${designTokens.transitions.fast},
    transform ${designTokens.transitions.fast};

  &:hover {
    background: ${designTokens.surfaces.panelMuted};
  }
`

const buildMenuItems = (): MenuProps['items'] => [
  ...navigationSections.map((section) => ({
    type: 'group' as const,
    label: <SectionLabel>{section.title}</SectionLabel>,
    children: section.items.map((item) => ({
      key: item.key,
      icon: item.icon,
      label: item.label,
    })),
  })),
  {
    type: 'group' as const,
    label: <SectionLabel>{'\u6a21\u677f\u6269\u5c55'}</SectionLabel>,
    children: [
      {
        key: chapterWritingInjectionNavigationItem.key,
        icon: chapterWritingInjectionNavigationItem.icon,
        label: chapterWritingInjectionNavigationItem.label,
      },
    ],
  },
]

const AdminLayout = () => {
  const { message } = App.useApp()
  const screens = Grid.useBreakpoint()
  const navigate = useNavigate()
  const location = useLocation()
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [userName, setUserName] = useState('\u7ba1\u7406\u5458')
  const [userRole, setUserRole] = useState('\u7cfb\u7edf\u63a7\u5236\u53f0')
  const [searchValue, setSearchValue] = useState('')
  const [collapsed, setCollapsed] = useState(() => window.localStorage.getItem('novel-admin-sider-collapsed') === '1')

  useEffect(() => {
    window.localStorage.setItem('novel-admin-sider-collapsed', collapsed ? '1' : '0')
  }, [collapsed])

  const isMobile = !screens.lg
  const activeItem = useMemo(() => getActiveItem(location.pathname), [location.pathname])
  const menuItems = useMemo(() => buildMenuItems(), [])

  useEffect(() => {
    let cancelled = false

    const loadCurrentUser = async () => {
      if (!readAdminToken()) {
        return
      }
      try {
        const response = await adminAuthService.getCurrentUser()
        const currentUser = unwrapPayload<Record<string, unknown>>(response)
        if (cancelled) {
          return
        }

        const resolvedName =
          String((currentUser as Record<string, unknown>)?.username ?? '') ||
          String((currentUser as Record<string, unknown>)?.name ?? '') ||
          '\u7ba1\u7406\u5458'

        const resolvedRole =
          String((currentUser as Record<string, unknown>)?.roles ?? '') ||
          String((currentUser as Record<string, unknown>)?.role ?? '') ||
          '\u7cfb\u7edf\u63a7\u5236\u53f0'

        setUserName(resolvedName)
        setUserRole(resolvedRole)
      } catch {
        if (!cancelled) {
          setUserName('\u7ba1\u7406\u5458')
          setUserRole('\u7cfb\u7edf\u63a7\u5236\u53f0')
        }
      }
    }

    void loadCurrentUser()

    return () => {
      cancelled = true
    }
  }, [])

  const handleNavigate = (path: string) => {
    navigate(path)
    setDrawerOpen(false)
  }

  const handleGlobalSearch = (value?: string) => {
    const query = (value ?? searchValue).trim().toLowerCase()
    if (!query) {
      return
    }

    const matched = allNavigationItems.find((item) =>
      `${item.label} ${item.blurb} ${item.section}`.toLowerCase().includes(query),
    )

    if (!matched) {
      message.info('\u6ca1\u6709\u5339\u914d\u7684\u9875\u9762')
      return
    }

    setSearchValue('')
    handleNavigate(matched.key)
  }

  const handleLogout = async () => {
    try {
      await adminAuthService.logout()
    } catch {
      // ignore
    } finally {
      clearAdminToken()
      navigate('/login', { replace: true })
    }
  }

  const userMenuItems: MenuProps['items'] = [
    { key: 'dashboard', icon: <DashboardOutlined />, label: '\u8fd4\u56de\u4eea\u8868\u76d8', onClick: () => navigate('/dashboard') },
    { type: 'divider' },
    {
      key: 'logout',
      icon: <LogoutOutlined />,
      label: '\u9000\u51fa\u767b\u5f55',
      danger: true,
      onClick: () => {
        void handleLogout()
      },
    },
  ]

  const siderContent = (
    <SiderInner>
      <BrandArea>
        <Space align="start" size={12}>
          <BrandMark>AI</BrandMark>
          <div>
            <Title level={5} style={{ margin: 0, color: designTokens.text.primary }}>
              Novel Admin
            </Title>
          </div>
        </Space>
      </BrandArea>

      <MenuArea>
        <Menu
          mode="inline"
          selectedKeys={[activeItem.key]}
          items={menuItems}
          onClick={(event) => handleNavigate(event.key)}
          style={{ border: 'none', background: 'transparent' }}
        />
      </MenuArea>

      <SiderFooter>
        <Text style={{ display: 'block', color: designTokens.text.secondary, fontWeight: 600 }}>{'\u5f53\u524d\u6a21\u5757'}</Text>
        <Text style={{ color: designTokens.text.tertiary, fontSize: 12 }}>{activeItem.label}</Text>
      </SiderFooter>
    </SiderInner>
  )

  return (
    <RootLayout>
      {!isMobile && (
        <DesktopSider $collapsed={collapsed} width={collapsed ? 64 : 220} collapsed={collapsed} collapsedWidth={64} trigger={null}>
          <Button type="text" aria-label={collapsed ? '展开侧边栏' : '折叠侧边栏'} icon={collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />} onClick={() => setCollapsed((value) => !value)} style={{ position: 'absolute', top: 16, right: -18, zIndex: 2, background: '#fff', border: '1px solid var(--border)' }} />
          {siderContent}
        </DesktopSider>
      )}

      <Drawer open={drawerOpen} onClose={() => setDrawerOpen(false)} placement="left" width={280} title={null} styles={{ body: { padding: 16 } }}>
        {siderContent}
      </Drawer>

      <MainLayout $mobile={isMobile} $collapsed={collapsed}>
        <TopBar>
          <HeaderCluster>
            <HeaderButton icon={isMobile ? <MenuOutlined /> : <MenuFoldOutlined />} aria-label="切换导航" onClick={() => (isMobile ? setDrawerOpen(true) : setCollapsed((value) => !value))} />
            <Breadcrumb items={[{ title: '首页' }, { title: activeItem.label }]} />
          </HeaderCluster>

          <HeaderCluster style={{ flex: 1, justifyContent: 'flex-end' }}>
            {!isMobile && (
              <SearchBox
                allowClear
                placeholder="搜索页面  ⌘K"
                prefix={<SearchOutlined style={{ color: designTokens.text.tertiary }} />}
                value={searchValue}
                onChange={(event) => setSearchValue(event.target.value)}
                onPressEnter={(event) => handleGlobalSearch(event.currentTarget.value)}
              />
            )}
            <Badge dot>
              <HeaderButton icon={<BellOutlined />} />
            </Badge>
            <HeaderButton icon={<ReloadOutlined />} onClick={() => window.location.reload()} />
            <Dropdown menu={{ items: userMenuItems }} placement="bottomRight" trigger={['click']}>
              <UserButton type="button">
                <Avatar
                  size={32}
                  style={{
                    background: designTokens.gradients.primary,
                    color: '#fff',
                    fontWeight: 700,
                  }}
                >
                  {(userName || 'A').slice(0, 1).toUpperCase()}
                </Avatar>
                {!isMobile && (
                  <div style={{ minWidth: 0 }}>
                    <Text style={{ display: 'block', color: designTokens.text.primary, fontWeight: 600 }} ellipsis>
                      {userName}
                    </Text>
                    <Text style={{ display: 'block', color: designTokens.text.tertiary, fontSize: 12 }} ellipsis>
                      {userRole}
                    </Text>
                  </div>
                )}
              </UserButton>
            </Dropdown>
          </HeaderCluster>
        </TopBar>

        <ContentShell>
          <AnimatePresence mode="wait">
            <motion.div
              key={location.pathname}
              initial={{ opacity: 0, y: 10 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -4 }}
              transition={{ duration: 0.24 }}
            >
              <Outlet />
            </motion.div>
          </AnimatePresence>
        </ContentShell>
      </MainLayout>
    </RootLayout>
  )
}

export default AdminLayout
