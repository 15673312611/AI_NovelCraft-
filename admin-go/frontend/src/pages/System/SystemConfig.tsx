import { useEffect, useState } from 'react'
import { Alert, Button, Col, Form, InputNumber, Row, Space, Switch, Table, Tag, Typography, message } from 'antd'
import {
  CloudUploadOutlined,
  DashboardOutlined,
  DatabaseOutlined,
  DownloadOutlined,
  ReloadOutlined,
  SaveOutlined,
  SettingOutlined,
} from '@ant-design/icons'
import { adminSystemService, type AdminSystemConfig, type SystemHealthData } from '@/services/adminSystemService'
import { InfoCard, PageContainer, StatCard } from '@/components'

const { Text } = Typography

const SystemConfig = () => {
  const [form] = Form.useForm<AdminSystemConfig>()
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)

  // System Health state
  const [healthData, setHealthData] = useState<SystemHealthData | null>(null)
  const [healthLoading, setHealthLoading] = useState(false)

  useEffect(() => {
    void loadConfig()
    void loadHealth()
  }, [])

  const loadConfig = async () => {
    setLoading(true)
    try {
      const config = await adminSystemService.getConfig()
      form.setFieldsValue({
        qimaoEnabled: Boolean(config?.qimaoEnabled ?? false),
        qimaoInterval: Number(config?.qimaoInterval ?? 60),
        qimaoMaxRetry: Number(config?.qimaoMaxRetry ?? 3),
        maxUploadSize: Number(config?.maxUploadSize ?? 10),
        sessionTimeout: Number(config?.sessionTimeout ?? 30),
      })
    } catch (error: unknown) {
      const messageText = error instanceof Error ? error.message : '加载系统配置失败'
      message.error(messageText)
    } finally {
      setLoading(false)
    }
  }

  const loadHealth = async () => {
    setHealthLoading(true)
    try {
      const data = await adminSystemService.getSystemHealth()
      setHealthData(data)
    } catch (error) {
      console.error('加载系统健康指标失败:', error)
    } finally {
      setHealthLoading(false)
    }
  }

  const handleSave = async () => {
    try {
      const values = await form.validateFields()
      setSaving(true)
      await adminSystemService.saveConfig(values)
      message.success('系统配置已保存')
      await loadConfig()
    } catch (error: unknown) {
      if (typeof error === 'object' && error && 'errorFields' in error) {
        return
      }
      const messageText = error instanceof Error ? error.message : '保存失败'
      message.error(messageText)
    } finally {
      setSaving(false)
    }
  }

  const handleExportConfig = () => {
    const values = form.getFieldsValue()
    const jsonString = JSON.stringify(values, null, 2)
    const blob = new Blob([jsonString], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.setAttribute('href', url)
    link.setAttribute('download', `system_config_${new Date().toISOString().slice(0, 10)}.json`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
    message.success('已导出系统配置为 JSON')
  }

  const watchedUploadSize = Form.useWatch('maxUploadSize', form)
  const watchedSessionTimeout = Form.useWatch('sessionTimeout', form)
  const watchedQimaoEnabled = Form.useWatch('qimaoEnabled', form)

  return (
    <PageContainer
      title="系统配置与健康"
      description="管理平台运行参数、采集策略与底层数据库表容量健康看板。"
      icon={<SettingOutlined />}
      breadcrumb={[{ title: '系统配置' }]}
      extra={
        <Space>
          <Button icon={<DownloadOutlined />} onClick={handleExportConfig}>
            导出配置 JSON
          </Button>
          <Button type="primary" size="middle" icon={<SaveOutlined />} onClick={() => void handleSave()} loading={saving}>
            保存配置
          </Button>
        </Space>
      }
    >
      <div style={{ display: 'grid', gap: 20, gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))' }}>
        <StatCard
          title="上传上限"
          value={watchedUploadSize ?? 0}
          suffix="MB"
          icon={<CloudUploadOutlined />}
          gradient={['#38d0a3', '#4ea7ff']}
          loading={loading}
        />
        <StatCard
          title="会话时长"
          value={watchedSessionTimeout ?? 0}
          suffix="分钟"
          icon={<SettingOutlined />}
          gradient={['#f3a45c', '#f27362']}
          loading={loading}
        />
        <StatCard
          title="七猫采集"
          value={watchedQimaoEnabled ? '已启用' : '已关闭'}
          icon={<DatabaseOutlined />}
          gradient={['#7c98ff', '#55d5ff']}
          loading={loading}
        />
        <StatCard
          title="数据库容量"
          value={healthData?.dbSizeMb ? `${healthData.dbSizeMb.toFixed(1)}` : '-'}
          suffix="MB"
          icon={<DashboardOutlined />}
          gradient={['#b28cff', '#4ea7ff']}
          loading={healthLoading}
        />
      </div>

      <Form form={form} layout="vertical" disabled={loading} requiredMark={false}>
        <Space direction="vertical" size={20} style={{ display: 'flex' }}>
          <Alert
            type="info"
            showIcon
            message="配置说明"
            description="AI 相关的基础参数、链路主备模型和模型可用性视图，已经统一移动到“AI 模型”页面，保持系统配置页面专注清晰。"
          />

          <InfoCard
            title="七猫采集策略"
            description="调整采集开关、执行间隔和失败重试次数。"
            icon={<DatabaseOutlined />}
            iconGradient="linear-gradient(135deg, #55c98d 0%, #38d0a3 100%)"
            loading={loading}
          >
            <Row gutter={20}>
              <Col xs={24} md={8}>
                <Form.Item name="qimaoEnabled" label="启用采集" valuePropName="checked">
                  <Switch checkedChildren="开启" unCheckedChildren="关闭" />
                </Form.Item>
              </Col>
              <Col xs={24} md={8}>
                <Form.Item
                  name="qimaoInterval"
                  label="采集间隔（秒）"
                  rules={[{ required: true, message: '请输入采集间隔' }]}
                >
                  <InputNumber min={10} max={86400} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={24} md={8}>
                <Form.Item
                  name="qimaoMaxRetry"
                  label="最大重试次数"
                  rules={[{ required: true, message: '请输入最大重试次数' }]}
                >
                  <InputNumber min={0} max={20} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
            </Row>
          </InfoCard>

          <InfoCard
            title="平台运行限制"
            description="管理上传大小和后台管理会话时长。"
            icon={<SettingOutlined />}
            iconGradient="linear-gradient(135deg, #f3a45c 0%, #f27362 100%)"
            loading={loading}
          >
            <Row gutter={20}>
              <Col xs={24} md={12}>
                <Form.Item
                  name="maxUploadSize"
                  label="最大上传大小（MB）"
                  rules={[{ required: true, message: '请输入上传大小限制' }]}
                >
                  <InputNumber min={1} max={1024} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={24} md={12}>
                <Form.Item
                  name="sessionTimeout"
                  label="管理员会话时长（分钟）"
                  rules={[{ required: true, message: '请输入会话时长' }]}
                >
                  <InputNumber min={5} max={1440} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
            </Row>
          </InfoCard>

          {/* System Health & Table Space Usage */}
          <InfoCard
            title="数据库表容量与健康看板"
            description="实时监测 MySQL 数据表记录数与物理磁盘占用。"
            icon={<DashboardOutlined />}
            iconGradient="linear-gradient(135deg, #10b981 0%, #06b6d4 100%)"
            extra={
              <Button icon={<ReloadOutlined />} loading={healthLoading} onClick={() => void loadHealth()}>
                刷新指标
              </Button>
            }
          >
            {healthData && (
              <div style={{ display: 'grid', gap: 16 }}>
                <Row gutter={16}>
                  <Col xs={12} sm={6}>
                    <div style={{ padding: 12, background: 'rgba(78, 167, 255, 0.06)', borderRadius: 12 }}>
                      <Text type="secondary" style={{ fontSize: 12 }}>总用户数</Text>
                      <div style={{ fontSize: 20, fontWeight: 700, color: '#1677ff', marginTop: 4 }}>
                        {healthData.counts?.users ?? 0}
                      </div>
                    </div>
                  </Col>
                  <Col xs={12} sm={6}>
                    <div style={{ padding: 12, background: 'rgba(56, 208, 163, 0.06)', borderRadius: 12 }}>
                      <Text type="secondary" style={{ fontSize: 12 }}>小说作品数</Text>
                      <div style={{ fontSize: 20, fontWeight: 700, color: '#52c41a', marginTop: 4 }}>
                        {healthData.counts?.novels ?? 0}
                      </div>
                    </div>
                  </Col>
                  <Col xs={12} sm={6}>
                    <div style={{ padding: 12, background: 'rgba(250, 140, 22, 0.06)', borderRadius: 12 }}>
                      <Text type="secondary" style={{ fontSize: 12 }}>章节总数</Text>
                      <div style={{ fontSize: 20, fontWeight: 700, color: '#fa8c16', marginTop: 4 }}>
                        {healthData.counts?.chapters ?? 0}
                      </div>
                    </div>
                  </Col>
                  <Col xs={12} sm={6}>
                    <div style={{ padding: 12, background: 'rgba(114, 46, 209, 0.06)', borderRadius: 12 }}>
                      <Text type="secondary" style={{ fontSize: 12 }}>AI 任务数</Text>
                      <div style={{ fontSize: 20, fontWeight: 700, color: '#722ed1', marginTop: 4 }}>
                        {healthData.counts?.ai_tasks ?? 0}
                      </div>
                    </div>
                  </Col>
                </Row>

                <Table
                  size="small"
                  rowKey="table_name"
                  loading={healthLoading}
                  dataSource={healthData.tables || []}
                  pagination={{ pageSize: 8 }}
                  columns={[
                    {
                      title: '数据表名',
                      dataIndex: 'table_name',
                      key: 'table_name',
                      render: (name: string) => <Text code>{name}</Text>,
                    },
                    {
                      title: '估计行数',
                      dataIndex: 'table_rows',
                      key: 'table_rows',
                      render: (rows: number) => <strong>{(rows || 0).toLocaleString()}</strong>,
                    },
                    {
                      title: '数据容量',
                      dataIndex: 'data_length_mb',
                      key: 'data_length_mb',
                      render: (val: number) => `${(val || 0).toFixed(2)} MB`,
                    },
                    {
                      title: '索引容量',
                      dataIndex: 'index_length_mb',
                      key: 'index_length_mb',
                      render: (val: number) => `${(val || 0).toFixed(2)} MB`,
                    },
                    {
                      title: '存储引擎',
                      dataIndex: 'engine',
                      key: 'engine',
                      render: (engine: string) => <Tag color="cyan">{engine || 'InnoDB'}</Tag>,
                    },
                  ]}
                />
              </div>
            )}
          </InfoCard>
        </Space>
      </Form>
    </PageContainer>
  )
}

export default SystemConfig
