import React, { useCallback, useEffect, useState } from 'react'
import { Empty, Pagination, Spin, message } from 'antd'
import {
  CheckCircleFilled,
  CopyOutlined,
  GiftOutlined,
  InfoCircleOutlined,
  LinkOutlined,
  ReloadOutlined,
  SendOutlined,
  TeamOutlined,
  ThunderboltFilled,
  ThunderboltOutlined,
  TrophyFilled,
  UserAddOutlined,
} from '@ant-design/icons'
import inviteService, { InviteInfo, InviteRecord } from '@/services/inviteService'
import './InvitePage.css'

const formatNumber = (value?: number) => Number(value || 0).toLocaleString('zh-CN')
const formatCredits = (value?: number) => `${formatNumber(value)} 字`

const modeText: Record<string, string> = {
  REGISTER_ONLY: '注册奖励',
  RECHARGE_ONLY: '充值返字数',
  BOTH: '注册奖励 + 充值返字数',
}

const getInitial = (name?: string) => {
  if (!name) return '友'
  const trimmed = name.trim()
  return trimmed ? trimmed.charAt(0).toUpperCase() : '友'
}

const InvitePage: React.FC = () => {
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [recordsLoading, setRecordsLoading] = useState(false)
  const [copiedType, setCopiedType] = useState<'code' | 'link' | null>(null)
  const [info, setInfo] = useState<InviteInfo | null>(null)
  const [records, setRecords] = useState<InviteRecord[]>([])
  const [pagination, setPagination] = useState({ current: 1, pageSize: 10, total: 0 })

  const loadInfo = useCallback(async () => {
    try {
      const data = await inviteService.getInviteInfo()
      setInfo(data)
    } catch (e: any) {
      message.error(e.message || '获取邀请信息失败')
    } finally {
      setLoading(false)
    }
  }, [])

  const loadRecords = useCallback(async (page = 1, pageSize = 10) => {
    setRecordsLoading(true)
    try {
      const data = await inviteService.getInviteRecords(page - 1, pageSize)
      setRecords(data.content || [])
      setPagination(prev => ({ ...prev, current: page, pageSize, total: data.totalElements || 0 }))
    } catch (e: any) {
      message.error(e.message || '获取邀请记录失败')
    } finally {
      setRecordsLoading(false)
    }
  }, [])

  useEffect(() => {
    loadInfo()
    loadRecords()
  }, [loadInfo, loadRecords])

  const handleRefresh = async () => {
    setRefreshing(true)
    await Promise.all([
      loadInfo(),
      loadRecords(pagination.current, pagination.pageSize),
    ])
    setRefreshing(false)
    message.success('数据已更新')
  }

  const inviteLink = info?.inviteCode
    ? `${window.location.origin}/register?invite=${info.inviteCode}`
    : ''

  const copyText = async (text: string, tip: string, type: 'code' | 'link') => {
    if (!text) return
    try {
      await navigator.clipboard.writeText(text)
      setCopiedType(type)
      message.success(tip)
      window.setTimeout(() => {
        setCopiedType(prev => (prev === type ? null : prev))
      }, 2000)
    } catch {
      message.error('复制失败，请手动复制')
    }
  }

  const rules = info?.rules
  const inviteEnabled = rules?.enabled === true
  const registerRewardVal = rules?.mode === 'RECHARGE_ONLY' ? 0 : Number(rules?.registerInviterCredits || 0)
  const rebatePercentVal = rules?.mode === 'REGISTER_ONLY' ? 0 : Number(rules?.rebatePercent || 0)
  const exampleRebate =
    rules?.mode === 'REGISTER_ONLY'
      ? 0
      : Math.min(
          (1000000 * rebatePercentVal) / 100,
          Number(rules?.rebateMaxPerOrder) || Infinity
        )

  return (
    <div className="invite-page">
      {loading ? (
        <div className="invite-loading">
          <Spin size="large" tip="正在加载邀请信息..." />
        </div>
      ) : !inviteEnabled ? (
        <div className="invite-disabled-card">
          <Empty description="邀请功能暂未开放，敬请期待" />
        </div>
      ) : (
        <div className="invite-container">
          {/* 简洁清爽的顶部栏 + 权益卡片 */}
          <header className="invite-header">
            <div className="invite-header__main">
              <div>
                <h1 className="invite-header__title">邀请好友</h1>
                <p className="invite-header__subtitle">
                  与好友一起开启创作，邀请奖励均为平台创作字数，实时计入可用余额（不支持提现，仅直接邀请关系参与）
                </p>
              </div>
              <button
                type="button"
                className="invite-refresh-btn"
                onClick={handleRefresh}
                disabled={refreshing || recordsLoading}
              >
                <ReloadOutlined spin={refreshing} />
                <span>刷新数据</span>
              </button>
            </div>

            <div className="invite-benefits">
              <div className="invite-benefit-card">
                <div className="invite-benefit-card__icon invite-benefit-card__icon--indigo">
                  <GiftOutlined />
                </div>
                <div className="invite-benefit-card__body">
                  <div className="invite-benefit-card__label">每成功邀请一位好友注册</div>
                  <div className="invite-benefit-card__value">
                    <span className="invite-benefit-card__number">{formatNumber(registerRewardVal)}</span>
                    <span className="invite-benefit-card__unit">字</span>
                  </div>
                  <div className="invite-benefit-card__desc">
                    好友完成注册并通过邀请校验后自动到账
                    {Number(rules?.registerInviteeCredits) > 0 && (
                      <span>（好友同步获赠 {formatCredits(rules?.registerInviteeCredits)}）</span>
                    )}
                  </div>
                </div>
              </div>

              <div className="invite-benefit-card">
                <div className="invite-benefit-card__icon invite-benefit-card__icon--amber">
                  <ThunderboltOutlined />
                </div>
                <div className="invite-benefit-card__body">
                  <div className="invite-benefit-card__label">好友每次购买字数包</div>
                  <div className="invite-benefit-card__value">
                    <span className="invite-benefit-card__number invite-benefit-card__number--amber">
                      返 {rebatePercentVal}%
                    </span>
                    <span className="invite-benefit-card__unit">字数</span>
                  </div>
                  <div className="invite-benefit-card__desc">
                    例如购买 {formatCredits(1000000)} 套餐可返 <strong>{formatCredits(exampleRebate)}</strong>，受奖励上限约束
                  </div>
                </div>
              </div>
            </div>
          </header>

          {/* 核心操作工作台 + 累计收益看板 */}
          <div className="invite-workbench-grid">
            {/* 左侧：我的专属邀请凭证 */}
            <section className="invite-panel invite-share-panel">
              <div className="invite-panel__header">
                <div className="invite-panel__title-group">
                  <div className="invite-panel__icon invite-panel__icon--indigo">
                    <SendOutlined />
                  </div>
                  <div>
                    <h2 className="invite-panel__title">我的邀请凭证</h2>
                    <p className="invite-panel__subtitle">复制下方邀请码或专属链接发送给好友</p>
                  </div>
                </div>
              </div>

              <div className="invite-credentials">
                {/* 专属邀请码票券 */}
                <div className="invite-code-ticket">
                  <div className="invite-code-ticket__info">
                    <span className="invite-code-ticket__label">专属邀请码</span>
                    <div className="invite-code-ticket__code" aria-label="邀请码">
                      {info?.inviteCode || '--------'}
                    </div>
                  </div>
                  <button
                    type="button"
                    className={`invite-action-btn invite-action-btn--ghost ${copiedType === 'code' ? 'is-copied' : ''}`}
                    onClick={() => copyText(info?.inviteCode || '', '邀请码已复制', 'code')}
                  >
                    {copiedType === 'code' ? <CheckCircleFilled /> : <CopyOutlined />}
                    <span>{copiedType === 'code' ? '已复制' : '复制邀请码'}</span>
                  </button>
                </div>

                {/* 专属邀请链接 */}
                <div className="invite-link-box">
                  <div className="invite-link-box__label">
                    <LinkOutlined />
                    <span>专属注册链接（点开自动填入邀请码）</span>
                  </div>
                  <div className="invite-link-box__control">
                    <div className="invite-link-text" title={inviteLink}>
                      {inviteLink || '正在生成邀请链接...'}
                    </div>
                    <button
                      type="button"
                      className={`invite-action-btn invite-action-btn--primary ${copiedType === 'link' ? 'is-copied' : ''}`}
                      onClick={() => copyText(inviteLink, '邀请链接已复制', 'link')}
                    >
                      {copiedType === 'link' ? <CheckCircleFilled /> : <CopyOutlined />}
                      <span>{copiedType === 'link' ? '已复制链接' : '复制链接'}</span>
                    </button>
                  </div>
                </div>
              </div>

              {/* 三步流程引导 */}
              <div className="invite-steps">
                <div className="invite-step-item">
                  <div className="invite-step-item__num">1</div>
                  <div className="invite-step-item__content">
                    <div className="invite-step-item__title">分享专属链接</div>
                    <div className="invite-step-item__desc">发送给写作好友</div>
                  </div>
                </div>
                <div className="invite-step-divider" />
                <div className="invite-step-item">
                  <div className="invite-step-item__num">2</div>
                  <div className="invite-step-item__content">
                    <div className="invite-step-item__title">好友注册/充值</div>
                    <div className="invite-step-item__desc">自动绑定邀请关系</div>
                  </div>
                </div>
                <div className="invite-step-divider" />
                <div className="invite-step-item">
                  <div className="invite-step-item__num">3</div>
                  <div className="invite-step-item__content">
                    <div className="invite-step-item__title">字数自动到账</div>
                    <div className="invite-step-item__desc">计入您的创作账户</div>
                  </div>
                </div>
              </div>
            </section>

            {/* 右侧：收益数据总览 */}
            <section className="invite-panel invite-stats-panel">
              <div className="invite-panel__header">
                <div className="invite-panel__title-group">
                  <div className="invite-panel__icon invite-panel__icon--amber">
                    <TrophyFilled />
                  </div>
                  <div>
                    <h2 className="invite-panel__title">邀请收益统计</h2>
                    <p className="invite-panel__subtitle">实时统计您的邀请人数与累计字数收益</p>
                  </div>
                </div>
              </div>

              {/* 核心双指标高光卡 */}
              <div className="invite-primary-metrics">
                <div className="invite-metric-hero invite-metric-hero--friends">
                  <div className="invite-metric-hero__top">
                    <span className="invite-metric-hero__label">已邀请好友</span>
                    <span className="invite-metric-hero__icon">
                      <TeamOutlined />
                    </span>
                  </div>
                  <div className="invite-metric-hero__value">
                    <span className="invite-metric-hero__num">{formatNumber(info?.inviteCount)}</span>
                    <span className="invite-metric-hero__unit">人</span>
                  </div>
                </div>

                <div className="invite-metric-hero invite-metric-hero--earned">
                  <div className="invite-metric-hero__top">
                    <span className="invite-metric-hero__label">累计获得奖励</span>
                    <span className="invite-metric-hero__icon">
                      <ThunderboltFilled />
                    </span>
                  </div>
                  <div className="invite-metric-hero__value">
                    <span className="invite-metric-hero__num">{formatNumber(info?.totalEarned)}</span>
                    <span className="invite-metric-hero__unit">字</span>
                  </div>
                </div>
              </div>

              {/* 细分三项数据 */}
              <div className="invite-secondary-metrics">
                <div className="invite-sub-metric">
                  <div className="invite-sub-metric__label">
                    <span className="invite-sub-metric__dot invite-sub-metric__dot--indigo" />
                    注册奖励累计
                  </div>
                  <div className="invite-sub-metric__val">
                    {formatNumber(info?.registerEarned)} <span>字</span>
                  </div>
                </div>

                <div className="invite-sub-metric">
                  <div className="invite-sub-metric__label">
                    <span className="invite-sub-metric__dot invite-sub-metric__dot--violet" />
                    充值返字数累计
                  </div>
                  <div className="invite-sub-metric__val">
                    {formatNumber(info?.rechargeEarned)} <span>字</span>
                  </div>
                </div>

                <div className="invite-sub-metric">
                  <div className="invite-sub-metric__label">
                    <span className="invite-sub-metric__dot invite-sub-metric__dot--emerald" />
                    今日获得
                  </div>
                  <div className="invite-sub-metric__val invite-sub-metric__val--highlight">
                    {formatNumber(info?.todayEarned)} <span>字</span>
                  </div>
                </div>
              </div>
            </section>
          </div>

          {/* 底部区域：邀请记录 + 奖励规则 */}
          <div className="invite-bottom-grid">
            {/* 邀请明细记录 */}
            <section className="invite-panel invite-records-panel">
              <div className="invite-panel__header">
                <div className="invite-panel__title-group">
                  <div className="invite-panel__icon invite-panel__icon--blue">
                    <UserAddOutlined />
                  </div>
                  <div>
                    <h2 className="invite-panel__title">邀请记录</h2>
                    <p className="invite-panel__subtitle">
                      共 {pagination.total} 位受邀好友
                    </p>
                  </div>
                </div>
              </div>

              {recordsLoading ? (
                <div className="invite-records-loading">
                  <Spin tip="加载邀请记录中..." />
                </div>
              ) : records.length === 0 ? (
                <div className="invite-records-empty">
                  <Empty
                    image={Empty.PRESENTED_IMAGE_SIMPLE}
                    description={
                      <div className="invite-empty-text">
                        <p>暂无邀请记录</p>
                        <span>复制上方专属链接分享给好友，开启邀请奖励</span>
                      </div>
                    }
                  />
                </div>
              ) : (
                <>
                  <div className="invite-table-wrapper">
                    <table className="invite-modern-table">
                      <thead>
                        <tr>
                          <th>被邀请人</th>
                          <th>注册时间</th>
                          <th>注册奖励（您获得）</th>
                          <th>充值返字数累计</th>
                          <th>状态</th>
                        </tr>
                      </thead>
                      <tbody>
                        {records.map(record => (
                          <tr key={record.inviteeId}>
                            <td>
                              <div className="invitee-cell">
                                <div className="invitee-avatar">{getInitial(record.inviteeName)}</div>
                                <span className="invitee-name">{record.inviteeName || '-'}</span>
                              </div>
                            </td>
                            <td className="invite-time-cell">
                              {record.createdAt ? new Date(record.createdAt).toLocaleString('zh-CN') : '-'}
                            </td>
                            <td>
                              <span className="invite-reward-badge invite-reward-badge--register">
                                {formatCredits(record.registerReward)}
                              </span>
                            </td>
                            <td>
                              <span className="invite-reward-badge invite-reward-badge--rebate">
                                {formatCredits(record.rebateTotal)}
                              </span>
                            </td>
                            <td>
                              {record.status === 'BLOCKED' ? (
                                <span className="invite-status-pill invite-status-pill--blocked">
                                  <span className="invite-status-dot" />
                                  已封禁
                                </span>
                              ) : (
                                <span className="invite-status-pill invite-status-pill--active">
                                  <span className="invite-status-dot" />
                                  正常
                                </span>
                              )}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>

                  {pagination.total > pagination.pageSize && (
                    <div className="invite-pagination">
                      <Pagination
                        current={pagination.current}
                        pageSize={pagination.pageSize}
                        total={pagination.total}
                        showSizeChanger={false}
                        onChange={(page, pageSize) => loadRecords(page, pageSize)}
                      />
                    </div>
                  )}
                </>
              )}
            </section>

            {/* 奖励规则细则 */}
            <section className="invite-panel invite-rules-panel">
              <div className="invite-panel__header">
                <div className="invite-panel__title-group">
                  <div className="invite-panel__icon invite-panel__icon--purple">
                    <InfoCircleOutlined />
                  </div>
                  <div>
                    <h2 className="invite-panel__title">奖励规则</h2>
                    <p className="invite-panel__subtitle">邀请字数发放与结算说明</p>
                  </div>
                </div>
              </div>

              <ul className="invite-rules-list">
                <li>
                  <span className="invite-rule-bullet" />
                  <div>
                    当前奖励模式：<strong>{modeText[rules?.mode || ''] || rules?.mode}</strong>
                  </div>
                </li>

                {(rules?.mode === 'REGISTER_ONLY' || rules?.mode === 'BOTH') && (
                  <>
                    {Number(rules?.registerInviterCredits) > 0 && (
                      <li>
                        <span className="invite-rule-bullet" />
                        <div>
                          好友完成注册后，您获得{' '}
                          <strong className="invite-rule-highlight">
                            {formatCredits(rules?.registerInviterCredits)}
                          </strong>
                        </div>
                      </li>
                    )}
                    {Number(rules?.registerInviteeCredits) > 0 && (
                      <li>
                        <span className="invite-rule-bullet" />
                        <div>
                          好友注册成功后，好友获得{' '}
                          <strong className="invite-rule-highlight">
                            {formatCredits(rules?.registerInviteeCredits)}
                          </strong>
                        </div>
                      </li>
                    )}
                    {Number(rules?.registerInviterCredits) <= 0 &&
                      Number(rules?.registerInviteeCredits) <= 0 && (
                        <li>
                          <span className="invite-rule-bullet" />
                          <div>当前未设置注册奖励字数</div>
                        </li>
                      )}
                  </>
                )}

                {(rules?.mode === 'RECHARGE_ONLY' || rules?.mode === 'BOTH') && (
                  <>
                    {Number(rules?.rebatePercent) > 0 && (
                      <li>
                        <span className="invite-rule-bullet" />
                        <div>
                          好友每笔充值到账后，您额外获得套餐字数的{' '}
                          <strong className="invite-rule-highlight">{rules?.rebatePercent}%</strong>
                          ，好友购买的字数不受影响；赠送、兑换码和邀请奖励不参与返奖
                        </div>
                      </li>
                    )}
                    {Number(rules?.inviteeBonusPercent) > 0 && (
                      <li>
                        <span className="invite-rule-bullet" />
                        <div>
                          好友自己充值可获得额外{' '}
                          <strong className="invite-rule-highlight">{rules?.inviteeBonusPercent}%</strong> 加成
                        </div>
                      </li>
                    )}
                    {Number(rules?.rechargeMinAmount) > 0 && (
                      <li>
                        <span className="invite-rule-bullet" />
                        <div>
                          单笔充值字数需不低于{' '}
                          <strong>{formatCredits(rules?.rechargeMinAmount)}</strong> 才参与返利
                        </div>
                      </li>
                    )}
                    {Number(rules?.rebateMaxPerOrder) > 0 && (
                      <li>
                        <span className="invite-rule-bullet" />
                        <div>
                          单笔订单返利上限 <strong>{formatCredits(rules?.rebateMaxPerOrder)}</strong>
                        </div>
                      </li>
                    )}
                  </>
                )}

                {Number(rules?.dailyRewardCap) > 0 && (
                  <li>
                    <span className="invite-rule-bullet" />
                    <div>
                      每日注册奖励与充值返字数合计上限：
                      <strong>{formatCredits(rules?.dailyRewardCap)}</strong>，超出部分不再补发
                    </div>
                  </li>
                )}

                {Number(rules?.maxRewardedInvitees) > 0 && (
                  <li>
                    <span className="invite-rule-bullet" />
                    <div>
                      注册奖励最多计奖 <strong>{rules?.maxRewardedInvitees}</strong> 位好友，超过后仍可建立邀请关系
                    </div>
                  </li>
                )}

                <li>
                  <span className="invite-rule-bullet" />
                  <div>
                    邀请关系仅在新用户注册时绑定，绑定后不可更改；同账号、同设备及异常邀请受防刷规则限制
                  </div>
                </li>
                <li>
                  <span className="invite-rule-bullet" />
                  <div>
                    奖励按触发时的规则计算，配置调整不影响已到账奖励；关系被停用后不再产生新奖励
                  </div>
                </li>
              </ul>
            </section>
          </div>
        </div>
      )}
    </div>
  )
}

export default InvitePage
