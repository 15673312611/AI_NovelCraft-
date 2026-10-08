import React, { useCallback, useEffect, useState } from 'react'
import { Button, Card, Col, Empty, Row, Space, Spin, Statistic, Table, Tag, Typography, message } from 'antd'
import { CopyOutlined, ReloadOutlined, TeamOutlined, ThunderboltOutlined } from '@ant-design/icons'
import inviteService, { InviteInfo, InviteRecord } from '@/services/inviteService'
import './InvitePage.css'

const { Title, Text, Paragraph } = Typography

const formatCredits = (value?: number) => `${Number(value || 0).toLocaleString('zh-CN')} 字`

const modeText: Record<string, string> = {
  REGISTER_ONLY: '注册奖励',
  RECHARGE_ONLY: '充值返利',
  BOTH: '注册奖励 + 充值返利',
}

const InvitePage: React.FC = () => {
  const [loading, setLoading] = useState(true)
  const [recordsLoading, setRecordsLoading] = useState(false)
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

  const inviteLink = info?.inviteCode
    ? `${window.location.origin}/register?invite=${info.inviteCode}`
    : ''

  const copyText = async (text: string, tip: string) => {
    if (!text) return
    try {
      await navigator.clipboard.writeText(text)
      message.success(tip)
    } catch {
      message.error('复制失败，请手动复制')
    }
  }

  const rules = info?.rules
  const inviteEnabled = rules?.enabled === true

  const columns = [
    {
      title: '被邀请人',
      dataIndex: 'inviteeName',
      key: 'inviteeName',
      render: (value: string) => value || '-',
    },
    {
      title: '注册时间',
      dataIndex: 'createdAt',
      key: 'createdAt',
      render: (value: string) => (value ? new Date(value).toLocaleString('zh-CN') : '-'),
    },
    {
      title: '注册奖励（您获得）',
      dataIndex: 'registerReward',
      key: 'registerReward',
      render: (value: number) => <Text type="success">{formatCredits(value)}</Text>,
    },
    {
      title: '充值返利累计（您获得）',
      dataIndex: 'rebateTotal',
      key: 'rebateTotal',
      render: (value: number) => <Text type="success">{formatCredits(value)}</Text>,
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      render: (value: string) =>
        value === 'BLOCKED' ? <Tag color="red">已封禁</Tag> : <Tag color="green">正常</Tag>,
    },
  ]

  return (
    <div className="invite-page">
      <div className="page-header">
        <Title level={2}>邀请好友</Title>
        <Text type="secondary">邀请好友注册，获得字数奖励；好友充值您还能持续获得返利</Text>
      </div>

      {loading ? (
        <div className="invite-loading">
          <Spin size="large" tip="加载中..." />
        </div>
      ) : !inviteEnabled ? (
        <Card>
          <Empty description="邀请功能暂未开放，敬请期待" />
        </Card>
      ) : (
        <>
          <Card
            title={
              <Space>
                <TeamOutlined style={{ color: '#667eea' }} />
                <span>我的邀请</span>
              </Space>
            }
            style={{ marginBottom: 16 }}
            extra={<Button icon={<ReloadOutlined />} onClick={() => { loadInfo(); loadRecords(pagination.current, pagination.pageSize) }}>刷新</Button>}
          >
            <Row gutter={24} align="middle">
              <Col xs={24} md={12}>
                <Paragraph copyable={false} style={{ marginBottom: 8 }}>
                  <Text type="secondary">邀请码：</Text>
                  <Text strong copyable={{ text: info?.inviteCode, tooltips: ['复制邀请码', '已复制'] }} style={{ fontSize: 22, letterSpacing: 4, color: '#667eea' }}>
                    {info?.inviteCode || '-'}
                  </Text>
                </Paragraph>
                <Space.Compact style={{ width: '100%', maxWidth: 520 }}>
                  <Typography.Text
                    className="invite-link-text"
                    ellipsis
                  >
                    {inviteLink}
                  </Typography.Text>
                  <Button type="primary" icon={<CopyOutlined />} onClick={() => copyText(inviteLink, '邀请链接已复制')}>
                    复制链接
                  </Button>
                </Space.Compact>
                <div style={{ marginTop: 8 }}>
                  <Text type="secondary">好友通过链接注册并填写邀请码后，即可完成绑定</Text>
                </div>
              </Col>
              <Col xs={24} md={12}>
                <Row gutter={16}>
                  <Col span={12}>
                    <Statistic
                      title="已邀请好友"
                      value={info?.inviteCount || 0}
                      suffix="人"
                      valueStyle={{ color: '#667eea' }}
                    />
                  </Col>
                  <Col span={12}>
                    <Statistic
                      title="累计获得奖励"
                      value={info?.totalEarned || 0}
                      suffix="字"
                      valueStyle={{ color: '#faad14' }}
                      prefix={<ThunderboltOutlined />}
                    />
                  </Col>
                </Row>
              </Col>
            </Row>
          </Card>

          <Card
            title={
              <Space>
                <ThunderboltOutlined style={{ color: '#faad14' }} />
                <span>奖励规则</span>
              </Space>
            }
            style={{ marginBottom: 16 }}
          >
            <ul className="invite-rules-list">
              <li>当前奖励模式：<Text strong>{modeText[rules?.mode || ''] || rules?.mode}</Text></li>
              {(rules?.mode === 'REGISTER_ONLY' || rules?.mode === 'BOTH') && (
                <>
                  {Number(rules?.registerInviterCredits) > 0 && (
                    <li>好友完成注册后，您获得 <Text strong type="success">{formatCredits(rules?.registerInviterCredits)}</Text></li>
                  )}
                  {Number(rules?.registerInviteeCredits) > 0 && (
                    <li>好友注册成功后，好友获得 <Text strong type="success">{formatCredits(rules?.registerInviteeCredits)}</Text></li>
                  )}
                  {Number(rules?.registerInviterCredits) <= 0 && Number(rules?.registerInviteeCredits) <= 0 && (
                    <li>当前未设置注册奖励字数</li>
                  )}
                </>
              )}
              {(rules?.mode === 'RECHARGE_ONLY' || rules?.mode === 'BOTH') && (
                <>
                  {Number(rules?.rebatePercent) > 0 && (
                    <li>好友每笔充值到账后，您获得充值字数的 <Text strong type="success">{rules?.rebatePercent}%</Text> 返利</li>
                  )}
                  {Number(rules?.inviteeBonusPercent) > 0 && (
                    <li>好友自己充值可获得额外 <Text strong type="success">{rules?.inviteeBonusPercent}%</Text> 加成</li>
                  )}
                  {Number(rules?.rechargeMinAmount) > 0 && (
                    <li>单笔充值字数需不低于 {formatCredits(rules?.rechargeMinAmount)} 才参与返利</li>
                  )}
                  {Number(rules?.rebateMaxPerOrder) > 0 && (
                    <li>单笔订单返利上限 {formatCredits(rules?.rebateMaxPerOrder)}</li>
                  )}
                </>
              )}
              <li>邀请关系在好友注册时绑定，绑定后不可更改；同一网络环境下邀请好友次数有限制</li>
            </ul>
          </Card>

          <Card
            title={
              <Space>
                <TeamOutlined />
                <span>邀请记录</span>
              </Space>
            }
          >
            <Table
              columns={columns}
              dataSource={records}
              rowKey="inviteeId"
              loading={recordsLoading}
              locale={{ emptyText: <Empty description="暂无邀请记录" /> }}
              pagination={{
                ...pagination,
                showSizeChanger: false,
                onChange: (page, pageSize) => loadRecords(page, pageSize),
              }}
            />
          </Card>
        </>
      )}
    </div>
  )
}

export default InvitePage
