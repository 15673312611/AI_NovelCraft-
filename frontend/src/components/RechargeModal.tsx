import React, { useEffect, useRef, useState } from 'react'
import { Modal, Button, message, Spin, Alert } from 'antd'
import { AlipayCircleOutlined, ArrowRightOutlined, CheckOutlined, CloseOutlined, EditOutlined, SafetyCertificateOutlined, WalletOutlined, WechatOutlined } from '@ant-design/icons'
import { creditService, CreditPackage, RechargeConfig, RechargeOrder, RechargePayType } from '@/services/creditService'
import './RechargeModal.css'

interface RechargeModalProps {
  visible: boolean
  onCancel: () => void
  onSuccess?: () => void
}

const payTypeLabel: Record<RechargePayType, string> = {
  alipay: '支付宝',
  wxpay: '微信支付',
  qqpay: 'QQ钱包',
  cashier: '收银台',
}

const RechargeModal: React.FC<RechargeModalProps> = ({ visible, onCancel, onSuccess }) => {
  const [packages, setPackages] = useState<CreditPackage[]>([])
  const [config, setConfig] = useState<RechargeConfig | null>(null)
  const [loading, setLoading] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [checking, setChecking] = useState(false)
  const [selectedPackageId, setSelectedPackageId] = useState<number | null>(null)
  const [payType, setPayType] = useState<RechargePayType>('alipay')
  const [currentOrder, setCurrentOrder] = useState<RechargeOrder | null>(null)
  const pollTimerRef = useRef<ReturnType<typeof setInterval> | null>(null)

  useEffect(() => {
    if (visible) {
      loadData()
    } else {
      clearPolling()
      setCurrentOrder(null)
      setSubmitting(false)
      setChecking(false)
    }
    return () => clearPolling()
  }, [visible])

  const clearPolling = () => {
    if (pollTimerRef.current) {
      clearInterval(pollTimerRef.current)
      pollTimerRef.current = null
    }
  }

  const loadData = async () => {
    setLoading(true)
    try {
      const [list, rechargeConfig] = await Promise.all([
        creditService.getPackages(),
        creditService.getRechargeConfig(),
      ])
      setPackages(list)
      setConfig(rechargeConfig)

      if (list.length > 0) {
        setSelectedPackageId(prev => prev ?? list[0].id)
      }

      const availableTypes = rechargeConfig?.supportedPayTypes || []
      if (availableTypes.length > 0) {
        if (!availableTypes.includes(payType)) {
          setPayType(rechargeConfig.defaultPayType || availableTypes[0])
        }
      }
    } catch (error: any) {
      message.error(error?.message || '加载充值信息失败')
    } finally {
      setLoading(false)
    }
  }

  const getStatusText = (status?: RechargeOrder['status']) => {
    if (status === 'PAID') return '已支付'
    if (status === 'CLOSED') return '已关闭'
    if (status === 'FAILED') return '失败'
    return '待支付'
  }

  const checkOrderStatus = async (orderNo: string, silent = false) => {
    try {
      if (!silent) setChecking(true)
      const latest = await creditService.getRechargeOrder(orderNo)
      setCurrentOrder(latest)

      if (latest.status === 'PAID') {
        clearPolling()
        message.success('充值成功，字数包已到账')
        onSuccess?.()
        onCancel()
        return
      }

      if (latest.status === 'CLOSED' || latest.status === 'FAILED') {
        clearPolling()
        message.warning('订单已失效，请重新下单')
      }
    } catch (error: any) {
      if (!silent) {
        message.error(error?.message || '查询订单状态失败')
      }
    } finally {
      if (!silent) setChecking(false)
    }
  }

  const startPolling = (orderNo: string) => {
    clearPolling()
    pollTimerRef.current = setInterval(() => {
      checkOrderStatus(orderNo, true)
    }, 3000)
  }

  const submitPayForm = (order: RechargeOrder, target: string) => {
    if (!order.payAction || !order.payParams || Object.keys(order.payParams).length === 0) {
      return false
    }

    const form = document.createElement('form')
    form.method = (order.payMethod || 'POST').toUpperCase()
    form.action = order.payAction
    form.target = target
    form.style.display = 'none'

    Object.entries(order.payParams).forEach(([key, value]) => {
      const input = document.createElement('input')
      input.type = 'hidden'
      input.name = key
      input.value = value ?? ''
      form.appendChild(input)
    })

    document.body.appendChild(form)
    form.submit()
    document.body.removeChild(form)
    return true
  }

  const openPaymentWindow = (order: RechargeOrder, popup: Window, target: string) => {
    if (submitPayForm(order, target)) {
      return true
    }

    if (order.payUrl) {
      popup.location.href = order.payUrl
      return true
    }

    popup.close()
    return false
  }

  const handleRecharge = async () => {
    if (!config?.enabled) {
      message.warning(config?.reason || '充值功能未开启')
      return
    }

    if (!selectedPackageId) {
      message.warning('请选择套餐')
      return
    }

    const availableTypes = config.supportedPayTypes || []
    if (availableTypes.length === 0) {
      message.warning('当前暂无可用支付方式，请联系管理员')
      return
    }

    if (!availableTypes.includes(payType)) {
      message.warning('请选择可用支付方式')
      return
    }

    const paymentTarget = `yipay_${Date.now()}`
    const popup = window.open('', paymentTarget)
    if (!popup) {
      message.warning('支付页面被浏览器拦截，请允许弹窗后重试')
      return
    }

    try {
      setSubmitting(true)
      const redirectPath = `${window.location.pathname}${window.location.search}`
      const order = await creditService.createRechargeOrder(selectedPackageId, payType, redirectPath)
      setCurrentOrder(order)

      if (!openPaymentWindow(order, popup, paymentTarget)) {
        popup.close()
        message.error('支付参数异常，请重试')
        return
      }

      message.info('已打开支付页面，请完成支付后返回本页')
      startPolling(order.orderNo)
    } catch (error: any) {
      popup.close()
      message.error(error?.message || '创建充值订单失败')
    } finally {
      setSubmitting(false)
    }
  }

  const availablePayTypes = config?.supportedPayTypes || []
  const selectedPackage = packages.find(item => item.id === selectedPackageId) || null

  const formatCredits = (credits?: number) => {
    const value = Number(credits || 0)
    if (value >= 10000) return `${(value / 10000).toFixed(value % 10000 === 0 ? 0 : 1)}万`
    return value.toLocaleString()
  }

  const getPaymentIcon = (type: RechargePayType) => {
    if (type === 'alipay') return <AlipayCircleOutlined />
    if (type === 'wxpay') return <WechatOutlined />
    return <WalletOutlined />
  }

  return (
    <Modal
      title={null}
      open={visible}
      onCancel={onCancel}
      footer={null}
      width={1080}
      centered
      className="pro-recharge-modal"
      closeIcon={<CloseOutlined />}
    >
      <div className="recharge-shell">
        <div className="recharge-accent-bar" aria-hidden="true"><span /><span /><span /></div>
        <div className="recharge-layout">
          <aside className="recharge-aside">
            <div className="recharge-aside-mark"><EditOutlined /></div>
            <h2>给下一章，<br />留出更多<em>可能</em></h2>
            <p>每一个字数包，都是你笔下世界继续生长的空间。</p>
            <div className="recharge-paper-stack" aria-hidden="true">
              <div className="recharge-paper recharge-paper-one" />
              <div className="recharge-paper recharge-paper-two"><span>NC.</span></div>
            </div>
            <div className="recharge-aside-footer"><SafetyCertificateOutlined /><span>支付加密保护 · 字数实时到账</span></div>
          </aside>

          <main className="recharge-main">
            <header className="recharge-heading">
              <div className="recharge-eyebrow">充值中心</div>
              <h1>选择你的创作字数</h1>
              <p>一次购买，永久有效。未使用字数不会过期。</p>
            </header>

            {loading ? (
              <div className="recharge-loading-state"><Spin size="large" /></div>
            ) : (
              <>
                {!config?.enabled && <Alert type="warning" showIcon message={config?.reason || '在线充值未开启'} className="recharge-alert" />}

                <div className="recharge-plan-list" role="radiogroup" aria-label="充值套餐">
                  {packages.map((pkg, index) => {
                    const selected = selectedPackageId === pkg.id
                    return (
                      <button
                        key={pkg.id}
                        type="button"
                        role="radio"
                        aria-checked={selected}
                        className={`recharge-plan ${selected ? 'selected' : ''}`}
                        onClick={() => setSelectedPackageId(pkg.id)}
                      >
                        <span className="recharge-plan-topline">
                          <span className="recharge-plan-name">{pkg.name}</span>
                          {index > 0 && <span className="recharge-plan-badge">{index === packages.length - 1 ? '最划算' : '推荐'}</span>}
                          <span className="recharge-plan-check"><CheckOutlined /></span>
                        </span>
                        <span className="recharge-word-count">{formatCredits(pkg.credits)}<small>字</small></span>
                        <span className="recharge-plan-price"><sup>¥</sup>{pkg.price}</span>
                        <span className="recharge-plan-desc">{pkg.description || '官方字数包套餐'}</span>
                      </button>
                    )
                  })}
                </div>

                <section className="recharge-purchase-panel">
                  <div className="recharge-payment-row">
                    <div className="recharge-payment-label"><strong>支付方式</strong><span>选择后将打开安全支付页面</span></div>
                    <div className="recharge-payment-options" role="radiogroup" aria-label="支付方式">
                      {availablePayTypes.map(type => (
                        <button key={type} type="button" role="radio" aria-checked={payType === type} className={`recharge-payment-option ${payType === type ? 'active' : ''}`} onClick={() => setPayType(type)}>
                          {getPaymentIcon(type)}<span>{payTypeLabel[type] || type}</span>
                        </button>
                      ))}
                    </div>
                  </div>

                  {currentOrder && (
                    <div className="recharge-order-status">
                      <div><strong>当前订单: {currentOrder.orderNo}</strong><span>状态: {getStatusText(currentOrder.status)}{currentOrder.expiredAt ? `，过期时间: ${new Date(currentOrder.expiredAt).toLocaleString('zh-CN')}` : ''}</span></div>
                      <Button loading={checking} onClick={() => checkOrderStatus(currentOrder.orderNo)}>我已支付，立即检查</Button>
                    </div>
                  )}

                  <div className="recharge-checkout-row">
                    <div className="recharge-summary"><div><span>本次购买</span><strong>¥{selectedPackage?.price || '0.00'}</strong></div><p><SafetyCertificateOutlined />{selectedPackage ? `${selectedPackage.name} · 支付成功后立即到账` : '请选择字数套餐'}</p></div>
                    <Button className="recharge-submit-button" type="primary" onClick={handleRecharge} disabled={!selectedPackageId || !config?.enabled} loading={submitting}><span>确认并去支付</span><i><ArrowRightOutlined /></i></Button>
                  </div>
                </section>
              </>
            )}
          </main>
        </div>
      </div>
    </Modal>
  )
}

export default RechargeModal
