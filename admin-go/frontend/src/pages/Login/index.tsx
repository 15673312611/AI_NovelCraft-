import { useEffect, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { Alert, Button, Form, Input, Space, Typography, message } from 'antd'
import { ArrowRightOutlined, LockOutlined, SafetyOutlined, UserOutlined } from '@ant-design/icons'
import { motion } from 'framer-motion'
import styled from '@emotion/styled'
import { adminAuthService } from '@/services/adminAuthService'
import { consumeAdminAuthNotice } from '@/services/adminAuthEvents'
import { extractAuthToken, writeAdminToken } from '@/services/adminSession'
import { designTokens } from '@/theme'

const { Text, Title } = Typography

const PageRoot = styled.div`
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
`

const Shell = styled.div`
  display: grid;
  grid-template-columns: 1.05fr 0.95fr;
  width: min(1120px, 100%);
  min-height: 680px;
  border: 1px solid ${designTokens.surfaces.border};
  border-radius: 20px;
  overflow: hidden;
  background: #ffffff;
  box-shadow: ${designTokens.shadows.lg};

  @media (max-width: 960px) {
    grid-template-columns: 1fr;
    min-height: auto;
  }
`

const IntroPanel = styled.div`
  padding: 48px;
  background: linear-gradient(180deg, #f8fbff 0%, #eff6ff 100%);
  border-right: 1px solid ${designTokens.surfaces.borderSubtle};

  @media (max-width: 960px) {
    padding: 28px 24px 18px;
    border-right: none;
    border-bottom: 1px solid ${designTokens.surfaces.borderSubtle};
  }
`

const FormPanel = styled.div`
  padding: 48px;

  @media (max-width: 960px) {
    padding: 24px;
  }
`

const Mark = styled.div`
  width: 44px;
  height: 44px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 12px;
  background: ${designTokens.gradients.primary};
  color: #fff;
  font-size: 18px;
  font-weight: 800;
`

const FeatureList = styled.div`
  display: grid;
  gap: 14px;
  margin-top: 28px;
`

const FeatureItem = styled.div`
  display: flex;
  gap: 12px;
  padding: 16px;
  border: 1px solid #dbeafe;
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.7);
`

const FeatureIcon = styled.div`
  width: 34px;
  height: 34px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 10px;
  background: #dbeafe;
  color: ${designTokens.colors.primary};
  flex-shrink: 0;
`

const FormCard = styled.div`
  max-width: 420px;
`

interface LoginLocationState {
  authError?: string
  authStatus?: number
  authSource?: string
}

type RequestErrorLike = Error & {
  status?: number
  url?: string
  method?: string
}

const Login = () => {
  const [loading, setLoading] = useState(false)
  const [submitError, setSubmitError] = useState('')
  const navigate = useNavigate()
  const location = useLocation()

  useEffect(() => {
    const state = (location.state ?? {}) as LoginLocationState
    if (state.authError) {
      setSubmitError(formatAuthError(state.authError, state.authStatus, state.authSource))
      return
    }

    const notice = consumeAdminAuthNotice()
    if (notice?.message) {
      setSubmitError(formatAuthError(notice.message, notice.status, notice.source))
    }
  }, [location.key, location.state])

  const onFinish = async (values: { username: string; password: string }) => {
    setLoading(true)
    setSubmitError('')

    try {
      const response = await adminAuthService.login(values.username, values.password)
      const token = extractAuthToken(response)

      if (!token) {
        throw new Error('登录成功，但没有拿到有效 token')
      }

      writeAdminToken(token)
      message.success('登录成功')
      navigate('/dashboard', { replace: true })
    } catch (error: unknown) {
      const messageText = formatSubmitError(error)
      setSubmitError(messageText)
      message.error(messageText)
    } finally {
      setLoading(false)
    }
  }

  return (
    <PageRoot>
      <Shell>
        <IntroPanel>
          <motion.div initial={{ opacity: 0, y: 10 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.24 }}>
            <Mark>AI</Mark>
            <Title
              level={1}
              style={{ margin: '20px 0 10px', color: designTokens.text.primary, fontSize: 42, lineHeight: 1.08 }}
            >
              简洁清晰的后台工作台
            </Title>
            <Text style={{ display: 'block', color: designTokens.text.secondary, fontSize: 16, maxWidth: 480 }}>
              使用统一的后台布局管理作品、任务、系统配置和提示词模板，避免登录态与权限状态出现不一致。
            </Text>

            <FeatureList>
              <FeatureItem>
                <FeatureIcon>
                  <SafetyOutlined />
                </FeatureIcon>
                <div>
                  <Text style={{ display: 'block', color: designTokens.text.primary, fontWeight: 700 }}>
                    稳定的登录链路
                  </Text>
                  <Text style={{ color: designTokens.text.tertiary }}>
                    登录成功后统一写入 token，并由请求层自动带上鉴权头。
                  </Text>
                </div>
              </FeatureItem>
              <FeatureItem>
                <FeatureIcon>
                  <UserOutlined />
                </FeatureIcon>
                <div>
                  <Text style={{ display: 'block', color: designTokens.text.primary, fontWeight: 700 }}>
                    统一权限入口
                  </Text>
                  <Text style={{ color: designTokens.text.tertiary }}>
                    登录后直接进入后台，未授权访问会被路由守卫拦截并跳转回登录页。
                  </Text>
                </div>
              </FeatureItem>
            </FeatureList>
          </motion.div>
        </IntroPanel>

        <FormPanel>
          <motion.div
            initial={{ opacity: 0, y: 10 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.24, delay: 0.04 }}
          >
            <FormCard>
              <Text
                style={{
                  color: designTokens.colors.primary,
                  fontSize: 12,
                  fontWeight: 700,
                  letterSpacing: '0.12em',
                  textTransform: 'uppercase',
                }}
              >
                Admin Login
              </Text>
              <Title level={2} style={{ margin: '10px 0 6px', color: designTokens.text.primary }}>
                登录后台
              </Title>
              <Text style={{ color: designTokens.text.tertiary }}>
                输入管理员账号和密码，进入系统管理界面。
              </Text>

              {submitError ? (
                <Alert
                  type="error"
                  showIcon
                  message="登录失败"
                  description={submitError}
                  style={{ marginTop: 18 }}
                />
              ) : null}

              <Form
                name="login"
                layout="vertical"
                onFinish={onFinish}
                autoComplete="off"
                requiredMark={false}
                style={{ marginTop: 28 }}
              >
                <Form.Item name="username" label="账号" rules={[{ required: true, message: '请输入账号' }]}>
                  <Input
                    size="large"
                    prefix={<UserOutlined style={{ color: designTokens.text.quaternary }} />}
                    placeholder="请输入管理员账号"
                  />
                </Form.Item>
                <Form.Item name="password" label="密码" rules={[{ required: true, message: '请输入密码' }]}>
                  <Input.Password
                    size="large"
                    prefix={<LockOutlined style={{ color: designTokens.text.quaternary }} />}
                    placeholder="请输入登录密码"
                  />
                </Form.Item>
                <Form.Item style={{ marginBottom: 0, marginTop: 8 }}>
                  <Button
                    type="primary"
                    htmlType="submit"
                    block
                    size="large"
                    loading={loading}
                    icon={!loading ? <ArrowRightOutlined /> : undefined}
                    iconPosition="end"
                  >
                    {loading ? '登录中...' : '进入后台'}
                  </Button>
                </Form.Item>
              </Form>

              <Space direction="vertical" size={8} style={{ marginTop: 20 }}>
                <Text style={{ color: designTokens.text.tertiary, fontSize: 12 }}>
                  建议使用管理员账号登录，避免普通用户权限不足导致页面请求失败。
                </Text>
                <Text style={{ color: designTokens.text.tertiary, fontSize: 12 }}>
                  当前页面已切换到统一的白色系后台登录风格。
                </Text>
              </Space>
            </FormCard>
          </motion.div>
        </FormPanel>
      </Shell>
    </PageRoot>
  )
}

function formatSubmitError(error: unknown): string {
  if (!(error instanceof Error)) {
    return '登录失败，请稍后重试'
  }

  const requestError = error as RequestErrorLike
  return formatAuthError(error.message, requestError.status, requestError.url, requestError.method)
}

function formatAuthError(messageText: string, status?: number, source?: string, method?: string): string {
  const prefix = [status ? String(status) : '', method ?? '', source ?? ''].filter(Boolean).join(' ')
  if (!prefix) {
    return messageText
  }
  return `[${prefix}] ${messageText}`
}

export default Login
