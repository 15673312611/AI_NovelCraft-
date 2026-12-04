import { useEffect, useState } from 'react'
import {
  Alert,
  Button,
  Col,
  Empty,
  Form,
  Input,
  InputNumber,
  Modal,
  Row,
  Select,
  Slider,
  Space,
  Switch,
  Tabs,
  Tag,
  Tooltip,
  Typography,
  message,
} from 'antd'
import {
  ApiOutlined,
  CheckCircleOutlined,
  DeleteOutlined,
  DeploymentUnitOutlined,
  EditOutlined,
  GiftOutlined,
  LoadingOutlined,
  PictureOutlined,
  PlusOutlined,
  ReloadOutlined,
  SaveOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons'
import {
  adminAIModelService,
  type AIModel,
  type AIModelFailureLog,
  type AIModelHealthOverview,
  type AIModelHealthSegment,
  type AIModelHealthSeries,
  type TestConnectivityResult,
} from '@/services/adminAIModelService'
import {
  adminAIImageModelService,
  type AIImageModel,
  type TestImageConnectivityResult,
} from '@/services/adminAIImageModelService'
import { ActionButton, DataTable, InfoCard, PageContainer } from '@/components'

const { Text } = Typography

const ROUTES = [
  ['chapter_summary', '章节摘要', 'ai_route.chapter_summary.primary_model', 'ai_route.chapter_summary.fallback_model', 'ai_route.chapter_summary.model'],
  ['narrative_ledger_roll', '账本提取（含导入正文整理）', 'ai_route.narrative_ledger_roll.primary_model', 'ai_route.narrative_ledger_roll.fallback_model', 'ai_route.narrative_ledger_roll.model'],
  ['ledger_consolidate', '账本整合', 'ai_route.ledger_consolidate.primary_model', 'ai_route.ledger_consolidate.fallback_model', 'ai_route.ledger_consolidate.model'],
  ['inspiration_read', '灵感提取（单章重读）', 'ai_route.inspiration_read.primary_model', 'ai_route.inspiration_read.fallback_model', 'ai_route.inspiration_read.model'],
  ['inspiration_consolidate', '灵感整合（去重与兑现）', 'ai_route.inspiration_consolidate.primary_model', 'ai_route.inspiration_consolidate.fallback_model', 'ai_route.inspiration_consolidate.model'],
  ['trace_removal_strong', '强力消痕', 'ai_route.trace_removal_strong.primary_model', 'ai_route.trace_removal_strong.fallback_model', 'ai_route.trace_removal_strong.model'],
] as const

const DEFAULT_COVER_PROMPT_OUTPUT_FORMAT = `==================================================
【输出格式要求】：
1. 只输出一个合法的 JSON 对象，不要输出 Markdown、解释或其他文字。
2. prompts 数组中每个元素对应一张图片，格式必须为：
{
  "prompts": [
    {"index": 1, "imagePrompt": "可直接用于文生图模型的封面提示词"}
  ]
}`

type RouteKey = (typeof ROUTES)[number][0]
type RouteState = Record<RouteKey, { primary: string; fallback: string }>

const createRoutes = (): RouteState => ({
  chapter_summary: { primary: '', fallback: '' },
  narrative_ledger_roll: { primary: '', fallback: '' },
  ledger_consolidate: { primary: '', fallback: '' },
  inspiration_read: { primary: '', fallback: '' },
  inspiration_consolidate: { primary: '', fallback: '' },
  trace_removal_strong: { primary: '', fallback: '' },
})

const getHealthColor = (segment: AIModelHealthSegment) => {
  if (!segment.failureCount) return 'rgba(148,163,184,.18)'
  if (segment.failureCount >= 10) return '#dc2626'
  if (segment.failureCount >= 3) return '#f97316'
  return '#f59e0b'
}

const AIModelsPage = () => {
  const [activeTab, setActiveTab] = useState('text-models')

  // Text Models State
  const [loading, setLoading] = useState(false)
  const [models, setModels] = useState<AIModel[]>([])
  const [modelModalVisible, setModelModalVisible] = useState(false)
  const [editingModel, setEditingModel] = useState<AIModel | null>(null)
  const [modelForm] = Form.useForm()

  const [apiConfig, setApiConfig] = useState({ api_base_url: '', api_key: '' })
  const [globalFallbackModel, setGlobalFallbackModel] = useState('')
  const [dailyFreeEnabled, setDailyFreeEnabled] = useState(true)
  const [dailyFreeAmount, setDailyFreeAmount] = useState(50000)
  const [routes, setRoutes] = useState<RouteState>(createRoutes())
  const [savingApi, setSavingApi] = useState(false)
  const [savingFree, setSavingFree] = useState(false)
  const [savingRoutes, setSavingRoutes] = useState(false)
  const [coverPromptTemplate, setCoverPromptTemplate] = useState('')
  const [coverPromptOutputFormat, setCoverPromptOutputFormat] = useState(DEFAULT_COVER_PROMPT_OUTPUT_FORMAT)
  const [savingCoverPromptTemplate, setSavingCoverPromptTemplate] = useState(false)

  // Connectivity Test State
  const [testingApi, setTestingApi] = useState(false)
  const [testResult, setTestResult] = useState<TestConnectivityResult | null>(null)
  const [testingModelId, setTestingModelId] = useState<number | null>(null)

  const [health, setHealth] = useState<AIModelHealthOverview | null>(null)
  const [healthLoading, setHealthLoading] = useState(false)
  const [healthHours, setHealthHours] = useState(24)
  const [healthBucketMinutes, setHealthBucketMinutes] = useState(60)

  // Image Models State
  const [imageModelsLoading, setImageModelsLoading] = useState(false)
  const [imageModels, setImageModels] = useState<AIImageModel[]>([])
  const [imageModelModalVisible, setImageModelModalVisible] = useState(false)
  const [editingImageModel, setEditingImageModel] = useState<AIImageModel | null>(null)
  const [imageModelForm] = Form.useForm()
  const [testingImageModelId, setTestingImageModelId] = useState<number | null>(null)
  const [imageTestResult, setImageTestResult] = useState<TestImageConnectivityResult | null>(null)

  useEffect(() => {
    void loadModels()
    void loadSettings()
    void loadImageModels()
  }, [])

  useEffect(() => {
    if (activeTab === 'text-models') {
      void loadHealth(healthHours, healthBucketMinutes)
    }
  }, [healthHours, healthBucketMinutes, activeTab])

  const loadModels = async () => {
    setLoading(true)
    try {
      setModels((await adminAIModelService.getAllModels()) || [])
    } catch {
      message.error('加载模型列表失败')
    } finally {
      setLoading(false)
    }
  }

  const loadImageModels = async () => {
    setImageModelsLoading(true)
    try {
      setImageModels((await adminAIImageModelService.getAllModels()) || [])
    } catch {
      message.error('加载图片模型列表失败')
    } finally {
      setImageModelsLoading(false)
    }
  }

  const loadSettings = async () => {
    try {
      const data = await adminAIModelService.getSystemSettings()
      setApiConfig({ api_base_url: data.ai_api_base_url || '', api_key: data.ai_api_key || '' })
      setGlobalFallbackModel(data.ai_fallback_model || '')
      setDailyFreeEnabled(data.daily_free_credits_enabled === 'true')
      setDailyFreeAmount(parseInt(data.daily_free_credits_amount || '50000', 10))
      setCoverPromptTemplate(data.cover_prompt_enhancement_template || '')
      setCoverPromptOutputFormat(data.cover_prompt_output_format || DEFAULT_COVER_PROMPT_OUTPUT_FORMAT)
      const next = createRoutes()
      ROUTES.forEach(([sceneKey, , primaryKey, fallbackKey, legacyKey]) => {
        next[sceneKey] = {
          primary: data[primaryKey] || data[legacyKey] || '',
          fallback: data[fallbackKey] || '',
        }
      })
      setRoutes(next)
    } catch {
      message.error('加载 AI 配置失败')
    }
  }

  const loadHealth = async (hours: number, bucketMinutes: number) => {
    setHealthLoading(true)
    try {
      setHealth(await adminAIModelService.getHealthOverview({ hours, bucketMinutes }))
    } catch {
      message.error('加载健康日志失败')
    } finally {
      setHealthLoading(false)
    }
  }

  const saveApi = async () => {
    if (!apiConfig.api_base_url.trim()) return message.warning('请填写 API 地址')
    const settings: Record<string, string> = { ai_api_base_url: apiConfig.api_base_url.trim() }
    if (apiConfig.api_key.trim() && !apiConfig.api_key.includes('***')) settings.ai_api_key = apiConfig.api_key.trim()
    setSavingApi(true)
    try {
      await adminAIModelService.updateSystemSettings(settings)
      message.success('API 配置已保存')
      await loadSettings()
    } catch {
      message.error('保存失败')
    } finally {
      setSavingApi(false)
    }
  }

  const handleTestApiConnectivity = async () => {
    setTestingApi(true)
    setTestResult(null)
    try {
      const result = await adminAIModelService.testConnectivity(1)
      setTestResult(result)
      if (result.success) {
        message.success(`连接测试成功！耗时: ${result.latencyMs}ms, 状态码: ${result.statusCode}`)
      } else {
        message.error(`连接测试失败: ${result.message || '网络无法连通'}`)
      }
    } catch (err: any) {
      message.error(err?.message || '测试失败')
    } finally {
      setTestingApi(false)
    }
  }

  const handleTestModel = async (model: AIModel) => {
    setTestingModelId(model.id)
    try {
      const result = await adminAIModelService.testConnectivity(model.id)
      if (result.success) {
        message.success(`模型【${model.displayName}】连通正常！响应耗时: ${result.latencyMs}ms`)
      } else {
        message.warning(`模型【${model.displayName}】响应异常 (${result.statusCode || '超时'}): ${result.message}`)
      }
    } catch (err: any) {
      message.error(`测试失败: ${err?.message || '未知错误'}`)
    } finally {
      setTestingModelId(null)
    }
  }

  const handleTestImageModel = async (m: AIImageModel) => {
    setTestingImageModelId(m.id)
    setImageTestResult(null)
    try {
      const res = await adminAIImageModelService.testConnection(m.id)
      setImageTestResult(res)
      if (res.success) {
        message.success(`图片模型【${m.displayName}】测试成功！耗时: ${res.latencyMs || 0}ms`)
      } else {
        message.error(`图片模型【${m.displayName}】测试失败: ${res.message}`)
      }
    } catch (err: any) {
      message.error(`测试失败: ${err?.message || '未知错误'}`)
    } finally {
      setTestingImageModelId(null)
    }
  }

  const saveFree = async () => {
    setSavingFree(true)
    try {
      await adminAIModelService.updateSystemSettings({
        daily_free_credits_enabled: dailyFreeEnabled ? 'true' : 'false',
        daily_free_credits_amount: String(dailyFreeAmount),
      })
      message.success('每日免费字数已保存')
    } catch {
      message.error('保存失败')
    } finally {
      setSavingFree(false)
    }
  }

  const saveRouteSettings = async () => {
    const settings: Record<string, string> = {}
    ROUTES.forEach(([sceneKey, , primaryKey, fallbackKey]) => {
      settings[primaryKey] = routes[sceneKey].primary.trim()
      settings[fallbackKey] = routes[sceneKey].fallback.trim()
    })
    settings.ai_fallback_model = globalFallbackModel.trim()
    setSavingRoutes(true)
    try {
      await adminAIModelService.updateSystemSettings(settings)
      message.success('链路主备模型已保存')
      await loadSettings()
      await loadHealth(healthHours, healthBucketMinutes)
    } catch {
      message.error('保存失败')
    } finally {
      setSavingRoutes(false)
    }
  }

  const saveCoverPromptTemplate = async () => {
    setSavingCoverPromptTemplate(true)
    try {
      await adminAIModelService.updateSystemSettings({
        cover_prompt_enhancement_template: coverPromptTemplate.trim(),
        cover_prompt_output_format: coverPromptOutputFormat.trim(),
      })
      message.success('封面提示词优化指令已保存')
      await loadSettings()
    } catch {
      message.error('保存失败')
    } finally {
      setSavingCoverPromptTemplate(false)
    }
  }

  const changeRoute = (sceneKey: RouteKey, field: 'primary' | 'fallback', value: string) => {
    setRoutes(current => ({ ...current, [sceneKey]: { ...current[sceneKey], [field]: value } }))
  }

  const submitModel = async () => {
    let values: {
      modelId: string
      displayName: string
      costMultiplier?: number
      temperature?: number
      sortOrder?: number
      description?: string
    }

    try {
      values = await modelForm.validateFields()
    } catch {
      return
    }

    const payload = {
      modelId: values.modelId.trim(),
      displayName: values.displayName.trim(),
      costMultiplier: values.costMultiplier ?? 1,
      temperature: values.temperature ?? 1,
      sortOrder: values.sortOrder ?? 0,
      description: values.description?.trim() || '',
      provider: 'OpenAI-Compatible',
      available: true,
    }
    try {
      if (editingModel) {
        await adminAIModelService.updateModel(editingModel.id, payload)
      } else {
        await adminAIModelService.createModel(payload)
      }
      message.success(editingModel ? '模型已更新' : '模型已添加')
      setModelModalVisible(false)
      await loadModels()
    } catch {
      message.error('操作失败')
    }
  }

  const setDefaultModel = async (id: number) => {
    try {
      await adminAIModelService.setDefaultModel(id)
      message.success('默认模型已更新')
      await loadModels()
    } catch {
      message.error('设置失败')
    }
  }

  const removeModel = async (id: number) => {
    try {
      await adminAIModelService.deleteModel(id)
      message.success('删除成功')
      await loadModels()
    } catch {
      message.error('删除失败')
    }
  }

  const openCreate = () => {
    setEditingModel(null)
    modelForm.resetFields()
    setModelModalVisible(true)
  }

  const openEdit = (model: AIModel) => {
    setEditingModel(model)
    modelForm.setFieldsValue({
      modelId: model.modelId,
      displayName: model.displayName,
      costMultiplier: model.costMultiplier || 1,
      temperature: model.temperature || 1,
      sortOrder: model.sortOrder || 0,
      description: model.description || '',
    })
    setModelModalVisible(true)
  }

  // Image Models Actions
  const openCreateImageModel = () => {
    setEditingImageModel(null)
    imageModelForm.resetFields()
    imageModelForm.setFieldsValue({
      provider: 'OpenAI-Compatible',
      costCredits: 3000,
      defaultSize: '768x1024',
      sortOrder: 0,
      promptTemplate: '商业小说精美封面插画，高清杰作：',
    })
    setImageModelModalVisible(true)
  }

  const openEditImageModel = (m: AIImageModel) => {
    setEditingImageModel(m)
    imageModelForm.setFieldsValue({
      modelId: m.modelId,
      displayName: m.displayName,
      provider: m.provider || 'OpenAI-Compatible',
      costCredits: m.costCredits || 5000,
      defaultSize: m.defaultSize || '768x1024',
      apiBaseUrl: m.apiBaseUrl || '',
      apiKey: m.apiKey || '',
      promptTemplate: m.promptTemplate || '',
      sortOrder: m.sortOrder || 0,
      description: m.description || '',
    })
    setImageModelModalVisible(true)
  }

  const submitImageModel = async () => {
    let values: any
    try {
      values = await imageModelForm.validateFields()
    } catch {
      return
    }

    const payload = {
      modelId: values.modelId.trim(),
      displayName: values.displayName.trim(),
      provider: values.provider || 'OpenAI-Compatible',
      costCredits: values.costCredits || 5000,
      defaultSize: values.defaultSize || '768x1024',
      apiBaseUrl: values.apiBaseUrl?.trim() || '',
      apiKey: values.apiKey?.trim() || '',
      promptTemplate: values.promptTemplate?.trim() || '',
      sortOrder: values.sortOrder ?? 0,
      description: values.description?.trim() || '',
      available: true,
    }

    try {
      if (editingImageModel) {
        await adminAIImageModelService.updateModel(editingImageModel.id, payload)
      } else {
        await adminAIImageModelService.createModel(payload)
      }
      message.success(editingImageModel ? '图片模型已更新' : '图片模型已添加')
      setImageModelModalVisible(false)
      await loadImageModels()
    } catch {
      message.error('操作失败')
    }
  }

  const setDefaultImageModel = async (id: number) => {
    try {
      await adminAIImageModelService.setDefaultModel(id)
      message.success('默认图片模型已更新')
      await loadImageModels()
    } catch {
      message.error('设置失败')
    }
  }

  const toggleAvailableImageModel = async (id: number) => {
    try {
      await adminAIImageModelService.toggleAvailable(id)
      message.success('状态已更新')
      await loadImageModels()
    } catch {
      message.error('操作失败')
    }
  }

  const removeImageModel = async (id: number) => {
    try {
      await adminAIImageModelService.deleteModel(id)
      message.success('删除成功')
      await loadImageModels()
    } catch {
      message.error('删除失败')
    }
  }

  const modelColumns = [
    { title: '排序', dataIndex: 'sortOrder', key: 'sortOrder', width: 80 },
    { title: '模型 ID', dataIndex: 'modelId', key: 'modelId', render: (value: string) => <code>{value}</code> },
    {
      title: '显示名称',
      dataIndex: 'displayName',
      key: 'displayName',
      render: (value: string, record: AIModel) => (
        <Space>
          <span style={{ fontWeight: 600 }}>{value}</span>
          {record.isDefault && <Tag color="green">默认模型</Tag>}
        </Space>
      ),
    },
    { title: '倍率', dataIndex: 'costMultiplier', key: 'costMultiplier', width: 100, render: (value: number) => `${value || 1}x` },
    {
      title: '操作',
      key: 'action',
      width: 240,
      render: (_: unknown, record: AIModel) => (
        <Space size={6}>
          <ActionButton
            variant="default"
            icon={testingModelId === record.id ? <LoadingOutlined /> : <ThunderboltOutlined />}
            tooltip="连通性测速"
            onClick={() => void handleTestModel(record)}
          />
          {!record.isDefault && (
            <ActionButton
              variant="success"
              icon={<CheckCircleOutlined />}
              tooltip="设为默认"
              onClick={() => void setDefaultModel(record.id)}
            />
          )}
          <ActionButton variant="default" icon={<EditOutlined />} tooltip="编辑" onClick={() => openEdit(record)} />
          <ActionButton
            variant="danger"
            icon={<DeleteOutlined />}
            tooltip="删除"
            confirmTitle="确认删除"
            confirmDescription="确定删除这个模型吗？"
            onConfirm={() => void removeModel(record.id)}
          />
        </Space>
      ),
    },
  ]

  const imageModelColumns = [
    { title: '排序', dataIndex: 'sortOrder', key: 'sortOrder', width: 70 },
    { title: '模型 ID', dataIndex: 'modelId', key: 'modelId', render: (value: string) => <code>{value}</code> },
    {
      title: '显示名称',
      dataIndex: 'displayName',
      key: 'displayName',
      render: (value: string, record: AIImageModel) => (
        <Space>
          <span style={{ fontWeight: 600 }}>{value}</span>
          {record.isDefault && <Tag color="green">默认模型</Tag>}
        </Space>
      ),
    },
    {
      title: '供应商',
      dataIndex: 'provider',
      key: 'provider',
      width: 120,
      render: (v: string) => {
        const map: Record<string, { color: string; label: string }> = {
          siliconflow: { color: 'blue', label: '硅基流动' },
          openai: { color: 'green', label: 'OpenAI' },
          dashscope: { color: 'orange', label: '通义万相' },
          midjourney: { color: 'purple', label: 'Midjourney' },
          custom: { color: 'default', label: '自定义' },
        }
        const cfg = map[v?.toLowerCase()] || { color: 'default', label: v || '未知' }
        return <Tag color={cfg.color}>{cfg.label}</Tag>
      },
    },
    {
      title: '单张字数消耗',
      dataIndex: 'costCredits',
      key: 'costCredits',
      width: 130,
      render: (value: number) => (
        <Tag color="magenta" style={{ fontWeight: 600 }}>
          {value ? Number(value).toLocaleString() : 0} 点/张
        </Tag>
      ),
    },
    {
      title: '默认尺寸',
      dataIndex: 'defaultSize',
      key: 'defaultSize',
      width: 110,
      render: (v: string) => <code>{v || '768x1024'}</code>,
    },
    {
      title: '状态',
      dataIndex: 'available',
      key: 'available',
      width: 90,
      render: (available: boolean, record: AIImageModel) => (
        <Switch
          checked={available}
          size="small"
          onChange={() => void toggleAvailableImageModel(record.id)}
          checkedChildren="启用"
          unCheckedChildren="停用"
        />
      ),
    },
    {
      title: '操作',
      key: 'action',
      width: 240,
      render: (_: unknown, record: AIImageModel) => (
        <Space size={6}>
          <ActionButton
            variant="default"
            icon={testingImageModelId === record.id ? <LoadingOutlined /> : <ThunderboltOutlined />}
            tooltip="连通性测速"
            onClick={() => void handleTestImageModel(record)}
          />
          {!record.isDefault && (
            <ActionButton
              variant="success"
              icon={<CheckCircleOutlined />}
              tooltip="设为默认"
              onClick={() => void setDefaultImageModel(record.id)}
            />
          )}
          <ActionButton variant="default" icon={<EditOutlined />} tooltip="编辑" onClick={() => openEditImageModel(record)} />
          <ActionButton
            variant="danger"
            icon={<DeleteOutlined />}
            tooltip="删除"
            confirmTitle="确认删除"
            confirmDescription="确定删除这个图片生成模型吗？"
            onConfirm={() => void removeImageModel(record.id)}
          />
        </Space>
      ),
    },
  ]

  return (
    <PageContainer
      title="AI 模型管理"
      description="统一管理文本大模型、图片生成模型、API 密钥与字数点消耗。"
      icon={<ApiOutlined />}
      breadcrumb={[{ title: 'AI 模型' }]}
    >
      <Tabs
        activeKey={activeTab}
        onChange={setActiveTab}
        type="card"
        items={[
          {
            key: 'text-models',
            label: (
              <span>
                <ApiOutlined /> 语言文本模型
              </span>
            ),
            children: (
              <>
                <InfoCard
                  title="API 配置"
                  description="全站统一的 OpenAI Compatible 配置。"
                  icon={<ApiOutlined />}
                  iconGradient="linear-gradient(135deg,#0ea5e9,#06b6d4)"
                  extra={
                    <Button
                      icon={<ThunderboltOutlined />}
                      loading={testingApi}
                      onClick={() => void handleTestApiConnectivity()}
                    >
                      连通性测速
                    </Button>
                  }
                >
                  <Alert
                    type="info"
                    showIcon
                    style={{ marginBottom: 16 }}
                    message={apiConfig.api_base_url && apiConfig.api_key ? 'API 配置完整' : '请先完成 API 配置，链路主备模型才会生效'}
                  />

                  {testResult && (
                    <Alert
                      type={testResult.success ? 'success' : 'error'}
                      showIcon
                      style={{ marginBottom: 16 }}
                      message={
                        <Space>
                          <span>{testResult.message}</span>
                          <Tag color={testResult.success ? 'green' : 'red'}>HTTP {testResult.statusCode}</Tag>
                          <Tag color="blue">{testResult.latencyMs} ms</Tag>
                        </Space>
                      }
                      description={testResult.responseSnippet ? <Text code>{testResult.responseSnippet}</Text> : undefined}
                      closable
                      onClose={() => setTestResult(null)}
                    />
                  )}

                  <Row gutter={16} align="bottom">
                    <Col flex="1">
                      <Form.Item label="API 地址" style={{ marginBottom: 0 }}>
                        <Input
                          value={apiConfig.api_base_url}
                          onChange={(e) => setApiConfig({ ...apiConfig, api_base_url: e.target.value })}
                          placeholder="https://api.openai.com/v1"
                        />
                      </Form.Item>
                    </Col>
                    <Col flex="1">
                      <Form.Item label="API Key" style={{ marginBottom: 0 }}>
                        <Input.Password
                          value={apiConfig.api_key}
                          onChange={(e) => setApiConfig({ ...apiConfig, api_key: e.target.value })}
                          onFocus={() => apiConfig.api_key.includes('***') && setApiConfig({ ...apiConfig, api_key: '' })}
                          placeholder="sk-..."
                        />
                      </Form.Item>
                    </Col>
                    <Col>
                      <Button type="primary" loading={savingApi} onClick={() => void saveApi()}>
                        保存 API
                      </Button>
                    </Col>
                  </Row>
                </InfoCard>

                <div style={{ marginTop: 20 }} />
                <InfoCard
                  title="链路私有模型"
                  description="直接填写内部链路的主模型和备用模型，不需要加入用户可见模型列表。"
                  icon={<DeploymentUnitOutlined />}
                  iconGradient="linear-gradient(135deg,#7c98ff,#55d5ff)"
                >
                  <Alert
                    type="info"
                    showIcon
                    style={{ marginBottom: 16 }}
                    message="这些模型只走后台链路。账本、灵感主模型留空时使用基础模型；配置专用备用模型后，调用失败时自动切换。账本、灵感不使用通用备用模型。"
                  />
                  <div style={{ display: 'grid', gap: 14 }}>
                    {ROUTES.map(([sceneKey, label]) => (
                      <div key={sceneKey} style={{ border: '1px solid rgba(124,152,255,.16)', borderRadius: 14, padding: 16 }}>
                        <Text style={{ display: 'block', fontWeight: 700, marginBottom: 12 }}>{label}</Text>
                        <Row gutter={16}>
                          <Col xs={24} md={12}>
                            <Form.Item label="主模型" style={{ marginBottom: 0 }}>
                              <Input
                                value={routes[sceneKey].primary}
                                onChange={(e) => changeRoute(sceneKey, 'primary', e.target.value)}
                                placeholder="填写模型 ID；账本、灵感留空使用基础模型"
                              />
                            </Form.Item>
                          </Col>
                          <Col xs={24} md={12}>
                            <Form.Item label="备用模型" style={{ marginBottom: 0 }}>
                              <Input
                                value={routes[sceneKey].fallback}
                                onChange={(e) => changeRoute(sceneKey, 'fallback', e.target.value)}
                                placeholder="主模型失败时自动切换"
                              />
                            </Form.Item>
                          </Col>
                        </Row>
                      </div>
                    ))}
                  </div>
                  <div style={{ marginTop: 16 }}>
                    <Form.Item label="通用备用模型" style={{ marginBottom: 12 }}>
                      <Input
                        value={globalFallbackModel}
                        onChange={(e) => setGlobalFallbackModel(e.target.value)}
                        placeholder="写作等请求失败时切换，账本和灵感除外"
                      />
                    </Form.Item>
                    <Button type="primary" icon={<SaveOutlined />} loading={savingRoutes} onClick={() => void saveRouteSettings()}>
                      保存链路主备
                    </Button>
                  </div>
                </InfoCard>

                <div style={{ marginTop: 20 }} />
                <InfoCard
                  title="每日免费字数"
                  description="配置用户每天免费可用额度。"
                  icon={<GiftOutlined />}
                  iconGradient="linear-gradient(135deg,#f97316,#ea580c)"
                >
                  <Row gutter={16} align="middle">
                    <Col>
                      <Form.Item label="开关" style={{ marginBottom: 0 }}>
                        <Switch checked={dailyFreeEnabled} onChange={setDailyFreeEnabled} checkedChildren="开启" unCheckedChildren="关闭" />
                      </Form.Item>
                    </Col>
                    <Col flex="1">
                      <Form.Item label="每日免费字数" style={{ marginBottom: 0 }}>
                        <InputNumber
                          value={dailyFreeAmount}
                          onChange={(value) => setDailyFreeAmount(value || 0)}
                          min={0}
                          max={10000000}
                          style={{ width: '100%' }}
                          addonAfter="字"
                        />
                      </Form.Item>
                    </Col>
                    <Col>
                      <Button type="primary" loading={savingFree} onClick={() => void saveFree()}>
                        保存额度
                      </Button>
                    </Col>
                  </Row>
                </InfoCard>

                <div style={{ marginTop: 20 }} />
                <InfoCard
                  title="模型调用错误"
                  description="仅保存失败记录，按时间查看错误数量。"
                  icon={<ThunderboltOutlined />}
                  iconGradient="linear-gradient(135deg,#10b981,#14b8a6)"
                >
                  <Space style={{ marginBottom: 16 }} wrap>
                    <Select
                      value={healthHours}
                      onChange={setHealthHours}
                      style={{ width: 140 }}
                      options={[
                        { value: 6, label: '近 6 小时' },
                        { value: 24, label: '近 24 小时' },
                        { value: 72, label: '近 72 小时' },
                      ]}
                    />
                    <Select
                      value={healthBucketMinutes}
                      onChange={setHealthBucketMinutes}
                      style={{ width: 140 }}
                      options={[
                        { value: 15, label: '15 分钟桶' },
                        { value: 60, label: '1 小时桶' },
                        { value: 180, label: '3 小时桶' },
                      ]}
                    />
                    <Button icon={<ReloadOutlined />} loading={healthLoading} onClick={() => void loadHealth(healthHours, healthBucketMinutes)}>
                      刷新
                    </Button>
                    <Text type="danger">总失败 {health?.totalFailures ?? 0}</Text>
                  </Space>
                  {!health?.models?.length ? (
                    <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="当前窗口内没有模型调用错误" />
                  ) : (
                    <div style={{ display: 'grid', gap: 14 }}>
                      {health.models.map((series: AIModelHealthSeries) => (
                        <div key={series.modelId} style={{ border: '1px solid rgba(16,185,129,.14)', borderRadius: 14, padding: 16 }}>
                          <Space style={{ width: '100%', justifyContent: 'space-between' }} wrap>
                            <Space>
                              <code>{series.displayName || series.modelId}</code>
                            </Space>
                            <Text type="secondary">
                              失败 {series.failureCount} 次
                            </Text>
                          </Space>
                          <div
                            style={{
                              display: 'grid',
                              gridTemplateColumns: `repeat(${Math.max(series.segments.length, 1)}, minmax(0,1fr))`,
                              gap: 4,
                              marginTop: 12,
                            }}
                          >
                            {series.segments.map((segment: AIModelHealthSegment) => (
                              <Tooltip
                                key={`${series.modelId}-${segment.bucketStart}`}
                                title={`${segment.bucketStart} 失败 ${segment.failureCount} 次`}
                              >
                                <div style={{ height: 18, borderRadius: 4, background: getHealthColor(segment) }} />
                              </Tooltip>
                            ))}
                          </div>
                        </div>
                      ))}
                    </div>
                  )}
                  <div style={{ marginTop: 16 }}>
                    <Text style={{ display: 'block', fontWeight: 700, marginBottom: 10 }}>最近失败</Text>
                    {!health?.recentFailures?.length ? (
                      <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="当前窗口内没有失败记录" />
                    ) : (
                      <div style={{ display: 'grid', gap: 10 }}>
                        {health.recentFailures.map((item: AIModelFailureLog) => (
                          <div
                            key={`${item.modelId}-${item.createdAt}-${item.errorMessage}`}
                            style={{
                              border: '1px solid rgba(248,113,113,.16)',
                              borderRadius: 12,
                              padding: 14,
                              background: 'rgba(248,113,113,.06)',
                            }}
                          >
                            <Space wrap>
                              <code>{item.displayName || item.modelId}</code>
                              <Text strong>{item.sceneLabel || item.taskType || '通用链路'}</Text>
                              <Text type="secondary">{item.createdAt}</Text>
                            </Space>
                            <div style={{ marginTop: 6 }}>
                              <Text>
                                {item.attemptType}
                                {item.errorType ? ` / ${item.errorType}` : ''}
                                {item.durationMs ? ` / ${item.durationMs}ms` : ''}
                              </Text>
                            </div>
                            <div style={{ marginTop: 6 }}>
                              <Text type="danger">{item.errorMessage || '未知错误'}</Text>
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                </InfoCard>

                <div style={{ marginTop: 20 }} />
                <DataTable
                  title="用户可见文本模型"
                  description="这里只维护前台可选模型。链路私有模型不需要加到这里。"
                  columns={modelColumns}
                  dataSource={models}
                  rowKey="id"
                  loading={loading}
                  showSearch={false}
                  onRefresh={() => void loadModels()}
                  extra={
                    <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
                      添加文本模型
                    </Button>
                  }
                  pagination={false}
                  locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无模型" /> }}
                />
              </>
            ),
          },
          {
            key: 'image-models',
            label: (
              <span>
                <PictureOutlined /> 图片生成模型
              </span>
            ),
            children: (
              <>
                <InfoCard
                  title="图片模型配置与计费"
                  description="配置小说封面生成等视觉创作模型，可独立设置每张图片消耗的字数点。"
                  icon={<PictureOutlined />}
                  iconGradient="linear-gradient(135deg,#ec4899,#8b5cf6)"
                >
                  <Alert
                    type="info"
                    showIcon
                    style={{ marginBottom: 16 }}
                    message="图片模型支持 SiliconFlow (FLUX / SD)、OpenAI DALL-E 3、阿里通义万相及任意 OpenAI 兼容图片接口 (/v1/images/generations)。若未填写独立 Key，将自动使用系统全局 API Key。"
                  />

                  {imageTestResult && (
                    <Alert
                      type={imageTestResult.success ? 'success' : 'error'}
                      showIcon
                      style={{ marginBottom: 16 }}
                      message={
                        <Space>
                          <span>{imageTestResult.message}</span>
                          {imageTestResult.statusCode && <Tag color={imageTestResult.success ? 'green' : 'red'}>HTTP {imageTestResult.statusCode}</Tag>}
                          {imageTestResult.latencyMs && <Tag color="blue">{imageTestResult.latencyMs} ms</Tag>}
                        </Space>
                      }
                      description={imageTestResult.responseSnippet ? <Text code>{imageTestResult.responseSnippet}</Text> : undefined}
                      closable
                      onClose={() => setImageTestResult(null)}
                    />
                  )}
                </InfoCard>

                <div style={{ marginTop: 20 }} />
                <InfoCard
                  title="封面提示词优化"
                  description="前台生成封面时，系统会将此指令与用户填写的书名、简介、画面描述和比例拼接，交给“基础模型”生成文生图提示词；结尾格式可在下方配置。"
                  icon={<ThunderboltOutlined />}
                  iconGradient="linear-gradient(135deg,#0ea5e9,#14b8a6)"
                >
                  <Form.Item label="优化指令" style={{ marginBottom: 12 }}>
                    <Input.TextArea
                      value={coverPromptTemplate}
                      onChange={(event) => setCoverPromptTemplate(event.target.value)}
                      rows={10}
                      maxLength={8000}
                      showCount
                      placeholder="留空时使用系统内置的小说封面提示词优化指令"
                    />
                  </Form.Item>
                  <Form.Item
                    label="结尾输出格式"
                    tooltip="会拼接在优化指令和用户参数之后，留空则使用系统默认 JSON 格式"
                    style={{ marginBottom: 12 }}
                  >
                    <Input.TextArea
                      value={coverPromptOutputFormat}
                      onChange={(event) => setCoverPromptOutputFormat(event.target.value)}
                      rows={7}
                      maxLength={4000}
                      showCount
                      placeholder="请输入基础模型最终返回的 JSON 格式"
                    />
                  </Form.Item>
                  <Button type="primary" icon={<SaveOutlined />} loading={savingCoverPromptTemplate} onClick={() => void saveCoverPromptTemplate()}>
                    保存优化指令
                  </Button>
                </InfoCard>

                <div style={{ marginTop: 20 }} />
                <DataTable
                  title="图片模型列表"
                  description="用户在前台 AI 小说封面工坊中可选择的生图模型。"
                  columns={imageModelColumns}
                  dataSource={imageModels}
                  rowKey="id"
                  loading={imageModelsLoading}
                  showSearch={false}
                  onRefresh={() => void loadImageModels()}
                  extra={
                    <Button type="primary" icon={<PlusOutlined />} onClick={openCreateImageModel}>
                      添加图片模型
                    </Button>
                  }
                  pagination={false}
                  locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无图片模型" /> }}
                />
              </>
            ),
          },
        ]}
      />

      {/* 文本模型弹窗 */}
      <Modal
        open={modelModalVisible}
        title={editingModel ? '编辑文本模型' : '添加文本模型'}
        onOk={() => void submitModel()}
        onCancel={() => setModelModalVisible(false)}
        okText={editingModel ? '保存' : '添加'}
        cancelText="取消"
      >
        <Form form={modelForm} layout="vertical" style={{ marginTop: 16 }}>
          <Row gutter={16}>
            <Col span={12}>
              <Form.Item name="modelId" label="模型 ID" rules={[{ required: true, message: '请输入模型 ID' }]}>
                <Input placeholder="gpt-4.1" />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="displayName" label="显示名称" rules={[{ required: true, message: '请输入显示名称' }]}>
                <Input placeholder="GPT-4.1" />
              </Form.Item>
            </Col>
          </Row>
          <Row gutter={16}>
            <Col span={12}>
              <Form.Item name="costMultiplier" label="倍率" initialValue={1}>
                <InputNumber min={0.1} max={100} step={0.1} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="sortOrder" label="排序" initialValue={0}>
                <InputNumber min={0} max={999} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>
          <Form.Item name="temperature" label="默认温度" initialValue={1}>
            <Slider min={0} max={2} step={0.1} />
          </Form.Item>
          <Form.Item name="description" label="模型说明">
            <Input.TextArea rows={4} maxLength={500} showCount />
          </Form.Item>
        </Form>
      </Modal>

      {/* 图片模型弹窗 */}
      <Modal
        open={imageModelModalVisible}
        title={editingImageModel ? '编辑图片模型' : '添加图片模型'}
        onOk={() => void submitImageModel()}
        onCancel={() => setImageModelModalVisible(false)}
        okText={editingImageModel ? '保存' : '添加'}
        cancelText="取消"
        width={640}
      >
        <Form form={imageModelForm} layout="vertical" style={{ marginTop: 16 }}>
          <Row gutter={16}>
            <Col span={14}>
              <Form.Item name="modelId" label="模型 ID" rules={[{ required: true, message: '请输入模型 ID' }]}>
                <Input placeholder="例如：black-forest-labs/FLUX.1-schnell 或 dall-e-3" />
              </Form.Item>
            </Col>
            <Col span={10}>
              <Form.Item name="displayName" label="显示名称" rules={[{ required: true, message: '请输入显示名称' }]}>
                <Input placeholder="例如：FLUX.1 极速版" />
              </Form.Item>
            </Col>
          </Row>

          <Row gutter={16}>
            <Col span={8}>
              <Form.Item name="provider" label="接口格式" rules={[{ required: true }]}>
                <Select
                  options={[
                    { value: 'OpenAI-Compatible', label: 'OpenAI 兼容接口 (推荐标准)' },
                    { value: 'openai', label: 'OpenAI 官方 (DALL-E)' },
                    { value: 'siliconflow', label: '硅基流动 (SiliconFlow)' },
                    { value: 'custom', label: '自定义兼容接口' },
                  ]}
                />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item
                name="costCredits"
                label="单张字数点消耗"
                tooltip="每生成一张图片扣除的用户字数点数"
                rules={[{ required: true, message: '请输入单张字数消耗' }]}
              >
                <InputNumber min={0} max={1000000} step={500} style={{ width: '100%' }} addonAfter="点" />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="defaultSize" label="默认生成尺寸">
                <Select
                  options={[
                    { value: '768x1024', label: '768x1024 (3:4 小说封面)' },
                    { value: '1024x1024', label: '1024x1024 (1:1 方图)' },
                    { value: '720x1280', label: '720x1280 (9:16 短剧竖版)' },
                    { value: '1280x720', label: '1280x720 (16:9 横版)' },
                  ]}
                />
              </Form.Item>
            </Col>
          </Row>

          <Row gutter={16}>
            <Col span={12}>
              <Form.Item name="apiBaseUrl" label="专属 API 地址 (选填)" tooltip="留空则自动继承系统全局 API 地址">
                <Input placeholder="https://api.siliconflow.cn/v1" />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="apiKey" label="专属 API Key (选填)" tooltip="留空则自动使用系统全局 API Key">
                <Input.Password placeholder="sk-..." />
              </Form.Item>
            </Col>
          </Row>

          <Form.Item
            name="promptTemplate"
            label="生图提示词前缀 (选填)"
            tooltip="这是图片模型收到最终提示词时追加的前缀，不是用于指导基础模型改写提示词的指令；改写指令请在上方“封面提示词优化”中配置。"
          >
            <Input placeholder="例如：商业小说精美封面插画，高清杰作：" />
          </Form.Item>

          <Row gutter={16}>
            <Col span={8}>
              <Form.Item name="sortOrder" label="排序权重" initialValue={0}>
                <InputNumber min={0} max={999} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={16}>
              <Form.Item name="description" label="模型亮点说明">
                <Input placeholder="例如：新一代 FLUX 架构，极速 4-step 生成，构图大气精美" />
              </Form.Item>
            </Col>
          </Row>
        </Form>
      </Modal>
    </PageContainer>
  )
}

export default AIModelsPage
