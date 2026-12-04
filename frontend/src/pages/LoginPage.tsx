import React, { useEffect, useRef, useState } from 'react'
import { App, Modal } from 'antd'
import { useLocation, useNavigate } from 'react-router-dom'
import { useDispatch, useSelector } from 'react-redux'
import { BookOpenIcon, SparklesIcon, UserGroupIcon } from '@heroicons/react/24/outline'
import { AppDispatch, RootState } from '@/store'
import { clearError, login, setCredentials } from '@/store/slices/authSlice'
import { authService } from '@/services/authService'
import api from '@/services/api'
import SliderCaptcha from '@/components/SliderCaptcha'
import WechatLoginButton from '@/components/WechatLoginButton'
import { isAllowedRegistrationEmail, registrationEmailMessage } from '@/utils/registrationEmail'
import './LoginPage.css'

type Mode = 'login' | 'register'
type Values = Record<string, string>
const storyLines = [
  '北风卷地，雁门关外的雪下了整整三日。陈锋握紧手中残刀，望向远处黑压压的敌阵。',
  '城墙上的烽火燃了一夜。他忽然感觉丹田一热，一股陌生的力量顺着血脉涌向四肢。',
  '“杀一人，修为便涨一分？”陈锋低声自语，眼中燃起久违的战意。',
]

const Icon: React.FC<{ name: string; className?: string }> = ({ name, className = '' }) => {
  const paths: Record<string, React.ReactNode> = {
    spark: <><path d="M12 3l1.8 4.7 4.7 1.8-4.7 1.8L12 16l-1.8-4.7L5.5 9.5l4.7-1.8z" /><path d="M19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8z" /></>,
    close: <path d="M18 6 6 18M6 6l12 12" />,
    mail: <><rect x="3" y="5" width="18" height="14" rx="3" /><path d="m3.5 7 8.5 6 8.5-6" /></>,
    user: <><circle cx="12" cy="8" r="4" /><path d="M4 21v-2a8 8 0 0 1 16 0v2" /></>,
    lock: <><rect x="4" y="11" width="16" height="10" rx="2.5" /><path d="M8 11V7a4 4 0 0 1 8 0v4" /></>,
    code: <><rect x="3" y="4" width="18" height="16" rx="3" /><path d="M7 9.5h.01M11 9.5h.01M15 9.5h.01M7 14.5h10" /></>,
    eye: <><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z" /><circle cx="12" cy="12" r="3" /></>,
    eyeoff: <><path d="m3 3 18 18M10.6 5.1A10 10 0 0 1 12 5c6.5 0 10 7 10 7a17 17 0 0 1-3.2 4.2M6.6 6.6C3.8 8.4 2 12 2 12s3.5 7 10 7a9.7 9.7 0 0 0 5.4-1.6" /><path d="M9.9 9.9a3 3 0 0 0 4.2 4.2" /></>,
    right: <path d="M5 12h14M13 6l6 6-6 6" />,
    left: <path d="M19 12H5M11 18l-6-6 6-6" />,
  }
  return <svg className={`i ${className}`} viewBox="0 0 24 24" aria-hidden="true">{paths[name]}</svg>
}

const Field: React.FC<{
  name: string; label: string; value: string; onChange: (value: string) => void
  icon: string; error?: string; type?: string; autoComplete?: string; maxLength?: number
  hint?: string; disabled?: boolean; children?: React.ReactNode
}> = ({ name, label, value, onChange, icon, error, type = 'text', autoComplete, maxLength, hint, disabled, children }) => {
  const [visible, setVisible] = useState(false)
  return (
    <div className={`field ${children ? 'code' : ''} ${error ? 'error' : ''}`}>
      <input id={`auth-${name}`} name={name} type={type === 'password' && visible ? 'text' : type}
        value={value} onChange={event => onChange(event.target.value)} placeholder=" "
        autoComplete={autoComplete} maxLength={maxLength} disabled={disabled}
        inputMode={name === 'code' ? 'numeric' : undefined} aria-invalid={!!error}
        aria-describedby={error ? `auth-${name}-error` : hint ? `auth-${name}-hint` : undefined} />
      <Icon name={icon} className="ico" />
      <label htmlFor={`auth-${name}`}>{label}</label>
      {type === 'password' && <button type="button" className="eye" onClick={() => setVisible(!visible)} aria-label={visible ? '隐藏密码' : '显示密码'}><Icon name={visible ? 'eyeoff' : 'eye'} /></button>}
      {children}
      {error && <div className="err" id={`auth-${name}-error`} role="alert">{error}</div>}
      {hint && <div className="field-hint" id={`auth-${name}-hint`}>{hint}</div>}
    </div>
  )
}

const LoginPage: React.FC<{ initialMode?: Mode }> = ({ initialMode = 'login' }) => {
  const location = useLocation()
  const navigate = useNavigate()
  const dispatch = useDispatch<AppDispatch>()
  const { message } = App.useApp()
  const { isAuthenticated, loading } = useSelector((state: RootState) => state.auth)
  const [open, setOpen] = useState(true)
  const [mode, setMode] = useState<Mode>(initialMode)
  const [forgot, setForgot] = useState(false)
  const [values, setValues] = useState<Values>({ account: '', loginPassword: '', username: '', email: '', code: '', password: '', inviteCode: new URLSearchParams(location.search).get('invite')?.trim().toUpperCase() || '' })
  const [errors, setErrors] = useState<Values>({})
  const [formError, setFormError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [remember, setRemember] = useState(true)
  const [agreed, setAgreed] = useState(false)
  const [showCaptcha, setShowCaptcha] = useState(false)
  const [sendingCode, setSendingCode] = useState(false)
  const [countdown, setCountdown] = useState(0)
  const [typed, setTyped] = useState('')
  const [showInvite, setShowInvite] = useState(() => !!new URLSearchParams(location.search).get('invite'))
  const captchaEmail = useRef('')
  const busy = submitting || loading

  useEffect(() => {
    if (!open || busy || showCaptcha) return
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false)
    }
    document.addEventListener('keydown', closeOnEscape)
    return () => document.removeEventListener('keydown', closeOnEscape)
  }, [open, busy, showCaptcha])

  const finishLogin = () => {
    const from = (location.state as { from?: { pathname?: string; search?: string; hash?: string } } | null)?.from
    const target = from?.pathname && !['/login', '/register'].includes(from.pathname)
      ? `${from.pathname}${from.search || ''}${from.hash || ''}`
      : ['/login', '/register'].includes(location.pathname) ? '/' : `${location.pathname}${location.search}${location.hash}`
    navigate(target.startsWith('/') && !target.startsWith('//') ? target : '/', { replace: true })
  }

  useEffect(() => { if (isAuthenticated) finishLogin() }, [isAuthenticated])
  useEffect(() => {
    setOpen(true); setMode(initialMode); setForgot(false); setFormError(''); setErrors({})
    const invite = new URLSearchParams(location.search).get('invite')
    if (invite) {
      setValues(previous => ({ ...previous, inviteCode: invite.trim().toUpperCase() }))
      setShowInvite(true)
    }
  }, [location.key, initialMode])
  useEffect(() => {
    if (countdown <= 0) return
    const timer = window.setTimeout(() => setCountdown(countdown - 1), 1000)
    return () => window.clearTimeout(timer)
  }, [countdown])
  useEffect(() => {
    if (!open || forgot || showCaptcha) return
    const timer = window.setTimeout(() => document.getElementById(mode === 'login' ? 'auth-account' : 'auth-username')?.focus(), 100)
    return () => window.clearTimeout(timer)
  }, [open, mode, forgot, showCaptcha])
  useEffect(() => {
    if (!open) return
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) { setTyped(storyLines[0]); return }
    let line = 0, character = 0, deleting = false, pause = 0
    const timer = window.setInterval(() => {
      if (pause > 0) { pause--; return }
      character += deleting ? -1 : 1
      setTyped(storyLines[line].slice(0, character))
      if (character === storyLines[line].length) { deleting = true; pause = 22 }
      if (character === 0) { deleting = false; line = (line + 1) % storyLines.length; pause = 4 }
    }, 90)
    return () => window.clearInterval(timer)
  }, [open])

  const changeMode = (next: Mode) => {
    setMode(next); setForgot(false); setErrors({}); setFormError(''); dispatch(clearError())
  }
  const update = (name: string, value: string) => {
    setValues(previous => ({ ...previous, [name]: value }))
    setErrors(previous => ({ ...previous, [name]: '' })); setFormError('')
  }
  const sendCode = () => {
    if (countdown || sendingCode) return
    if (!isAllowedRegistrationEmail(values.email)) { setErrors(previous => ({ ...previous, email: registrationEmailMessage })); return }
    captchaEmail.current = values.email.trim(); setShowCaptcha(true)
  }
  const onCaptchaSuccess = async (captchaToken: string) => {
    setShowCaptcha(false); setSendingCode(true)
    try {
      const response = await api.post('/auth/email/send-code', { email: captchaEmail.current, type: 'REGISTER', captchaToken })
      if (response?.success === false) throw new Error(response.message || '发送失败')
      setCountdown(60); message.success('验证码已发送，请查看邮箱')
    } catch (error: any) { message.error(error.message || '发送失败，请重试') }
    finally { setSendingCode(false) }
  }
  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (busy) return
    const nextErrors: Values = {}
    if (mode === 'login') {
      if (!values.account.trim()) nextErrors.account = '请输入用户名或邮箱'
      if (!values.loginPassword) nextErrors.loginPassword = '请输入密码'
    } else {
      if (!/^[a-zA-Z0-9_]{3,20}$/.test(values.username)) nextErrors.username = '用户名需为 3–20 位字母、数字或下划线'
      if (!isAllowedRegistrationEmail(values.email)) nextErrors.email = registrationEmailMessage
      if (!/^[0-9]{6}$/.test(values.code.trim())) nextErrors.code = '请输入 6 位数字验证码'
      if (values.password.length < 6 || values.password.length > 20) nextErrors.password = '密码需为 6–20 个字符'
      if (values.inviteCode && !/^[A-Za-z0-9]{1,16}$/.test(values.inviteCode.trim())) nextErrors.inviteCode = '邀请码格式不正确'
      if (!agreed) nextErrors.agreed = '请先同意平台使用规则'
    }
    setErrors(nextErrors)
    if (Object.keys(nextErrors).length) { document.getElementById(`auth-${Object.keys(nextErrors)[0]}`)?.focus(); return }
    setSubmitting(true); setFormError('')
    try {
      if (mode === 'login') {
        await dispatch(login({ usernameOrEmail: values.account.trim(), password: values.loginPassword, rememberMe: remember })).unwrap()
      } else {
        const result = await authService.register({ username: values.username, email: values.email.trim(), code: values.code.trim(), password: values.password, inviteCode: values.inviteCode.trim().toUpperCase() || undefined })
        dispatch(setCredentials(result))
      }
      message.success(mode === 'login' ? '登录成功，欢迎回来' : '注册成功，欢迎加入妙笔写作')
      finishLogin()
    } catch (error: any) { setFormError(error.message || '操作失败，请稍后重试'); dispatch(clearError()) }
    finally { setSubmitting(false) }
  }
  const field = (name: string, label: string, icon: string, extra: Partial<React.ComponentProps<typeof Field>> = {}) => (
    <Field key={name} name={name} label={label} icon={icon} value={values[name]} onChange={value => update(name, value)} error={errors[name]} disabled={busy} {...extra} />
  )
  const strength = Math.max(1, Math.min(4, (values.password.length >= 8 ? 1 : 0) + (/[a-z]/.test(values.password) && /[A-Z]/.test(values.password) ? 1 : 0) + (/[0-9]/.test(values.password) ? 1 : 0) + (/[^A-Za-z0-9]/.test(values.password) ? 1 : 0)))
  const strengthColors = ['#ef4444', '#f59e0b', '#3b82f6', '#10b981']

  return (
    <>
      <div className="auth-welcome">
        <span className="auth-welcome-kicker">妙笔写作 · 你的 AI 创作伙伴</span>
        <h1>让每一个灵感，<br />都成为故事。</h1>
        <p>从一个想法到一部作品，在这里构建世界、打磨角色、写下属于你的每一章。</p>
        <div className="auth-welcome-actions">
          <button onClick={() => { changeMode('login'); setOpen(true) }}>登录，继续创作</button>
          <button onClick={() => { changeMode('register'); setOpen(true) }}>免费注册</button>
        </div>
        <div className="auth-welcome-features">
          <article><BookOpenIcon /><h2>从灵感到大纲</h2><p>梳理故事脉络，让每一次创作都有清晰的方向。</p></article>
          <article><SparklesIcon /><h2>AI 陪你写每一章</h2><p>续写、润色与灵感碰撞，让故事自然生长。</p></article>
          <article><UserGroupIcon /><h2>构建鲜活的世界</h2><p>管理人物与设定，让故事中的每个细节彼此呼应。</p></article>
        </div>
      </div>
      <Modal open={open && !isAuthenticated} onCancel={() => { if (!busy && !showCaptcha) setOpen(false) }} footer={null}
        closable={false} centered width={960} className="auth-ui" rootClassName="auth-overlay"
        maskClosable={!busy && !showCaptcha} keyboard={!busy && !showCaptcha} title={<span className="auth-dialog-title">妙笔写作 · {forgot ? '找回密码' : mode === 'login' ? '登录' : '注册'}</span>}>
        <div className="modal">
          <aside className="showcase" aria-hidden="true">
            <div className="blob b1" /><div className="blob b2" /><div className="blob b3" />
            <div className="grid-bg" /><div className="grain" />
            <div className="brand"><span className="brand-mark"><Icon name="spark" /></span>妙笔写作</div>
            <div className="headline"><h3>让每一个灵感<br />都<em>成为故事</em></h3><p>AI 驱动的小说创作平台，从大纲到正文，陪你写完每一章。</p></div>
            <div className="doc"><div className="doc-head"><div className="dots"><span /><span /><span /></div><div className="doc-title">第一章 · 雁门关外</div><div className="live"><i />AI 续写中</div></div>
              <div className="typed"><span>{typed}</span><span className="caret" /></div><div className="skeleton"><span /><span /></div>
            </div>
            <div className="chips"><span>AI 续写</span><span>大纲生成</span><span>角色设定</span><span>拆书分析</span></div>
          </aside>
          <section className="panel">
            <button className="close" aria-label="关闭登录弹窗" onClick={() => setOpen(false)} disabled={busy || showCaptcha}><Icon name="close" /></button>
            {forgot ? <div className="view auth-recovery-view">
              <button className="back" onClick={() => setForgot(false)}><Icon name="left" />返回登录</button>
              <div className="head"><h2>找回密码</h2><p>联系客服，协助找回你的创作账号。</p></div>
              <div className="support-card">客服微信<strong>soe303</strong>添加时请提供注册邮箱或用户名，方便核实账号信息。</div>
              <button className="btn-primary" onClick={async () => { try { await navigator.clipboard.writeText('soe303'); message.success('客服微信已复制') } catch { message.info('请手动复制客服微信：soe303') } }}>复制客服微信<Icon name="right" /></button>
            </div> : <div className={`view auth-view auth-view-${mode}`}>
              <div className="head"><h2>{mode === 'login' ? '欢迎回来' : '创建账号'}</h2><p>{mode === 'login' ? '登录妙笔写作，继续你的故事' : '即刻加入妙笔写作，开始你的创作旅程'}</p></div>
              <div className="tabs" data-mode={mode} role="tablist" aria-label="账号登录与注册">
                <span className="pill" />
                <button type="button" role="tab" aria-selected={mode === 'login'} className={mode === 'login' ? 'on' : ''} onClick={() => changeMode('login')} disabled={busy}>登录</button>
                <button type="button" role="tab" aria-selected={mode === 'register'} className={mode === 'register' ? 'on' : ''} onClick={() => changeMode('register')} disabled={busy}>注册</button>
              </div>
              <div className="auth-form-content" key={mode}>
              <form className="form active" onSubmit={submit} noValidate aria-label={mode === 'login' ? '登录表单' : '注册表单'}>
                {mode === 'login' ? <>
                  {field('account', '用户名或邮箱', 'mail', { autoComplete: 'username' })}
                  {field('loginPassword', '密码', 'lock', { type: 'password', autoComplete: 'current-password' })}
                  <div className="row"><label className="check"><input type="checkbox" checked={remember} onChange={event => setRemember(event.target.checked)} /><span className="box" />保持登录</label><button type="button" className="link" onClick={() => setForgot(true)} disabled={busy}>忘记密码？</button></div>
                </> : <>
                  {field('username', '用户名（3–20 位）', 'user', { autoComplete: 'username', maxLength: 20 })}
                  {field('email', '邮箱地址', 'mail', { type: 'email', autoComplete: 'email', hint: '支持 QQ、163、126 等常用国内邮箱' })}
                  {field('code', '邮箱验证码', 'code', { maxLength: 6, autoComplete: 'one-time-code', children: <button type="button" className="code-btn" onClick={sendCode} disabled={busy || sendingCode || countdown > 0}>{sendingCode ? '发送中…' : countdown > 0 ? `${countdown}s 后重发` : '获取验证码'}</button> })}
                  {field('password', '设置密码（6–20 位）', 'lock', { type: 'password', autoComplete: 'new-password', maxLength: 20 })}
                  <div className={`strength ${values.password ? 'show' : ''}`} aria-label={`密码强度：${['弱', '一般', '良好', '很强'][strength - 1]}`}><div className="bars">{[0, 1, 2, 3].map(index => <span key={index} style={{ background: index < strength ? strengthColors[strength - 1] : undefined }} />)}</div><small style={{ color: strengthColors[strength - 1] }}>{['弱', '一般', '良好', '很强'][strength - 1]}</small></div>
                  <div className="auth-invite">
                    <button type="button" className="auth-invite-toggle" aria-expanded={showInvite} aria-controls="auth-invite-field" onClick={() => setShowInvite(!showInvite)} disabled={busy}>
                      <span>{values.inviteCode ? '已填写邀请码' : '有邀请码？'}</span><Icon name="right" />
                    </button>
                    {showInvite && <div id="auth-invite-field">{field('inviteCode', '邀请码（选填）', 'code', { maxLength: 16 })}</div>}
                  </div>
                  <div className="row"><label className="check"><input id="auth-agreed" type="checkbox" checked={agreed} onChange={event => { setAgreed(event.target.checked); setErrors(previous => ({ ...previous, agreed: '' })) }} /><span className="box" />我同意创建账号并遵守平台使用规则</label></div>
                  {errors.agreed && <div className="form-error" role="alert">{errors.agreed}</div>}
                </>}
                {formError && <div className="form-error" role="alert">{formError}</div>}
                <button className={`btn-primary ${busy ? 'loading' : ''}`} type="submit" disabled={busy} aria-busy={busy}><span className="txt">{mode === 'login' ? '登录' : '创建账号'}</span><Icon name="right" /><span className="spinner" /></button>
              </form>
              {mode === 'login' && <div className="social-login"><WechatLoginButton block onSuccess={finishLogin} /></div>}
              <div className="switch">{mode === 'login' ? '还没有账号？' : '已有账号？'}<button type="button" className="link" onClick={() => changeMode(mode === 'login' ? 'register' : 'login')} disabled={busy}>{mode === 'login' ? '免费注册' : '直接登录'}</button></div>
              </div>
            </div>}
          </section>
        </div>
        {showCaptcha && <SliderCaptcha onSuccess={onCaptchaSuccess} onClose={() => setShowCaptcha(false)} />}
      </Modal>
    </>
  )
}

export default LoginPage
