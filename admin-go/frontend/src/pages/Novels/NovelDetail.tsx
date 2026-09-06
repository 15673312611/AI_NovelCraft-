import { useEffect, useMemo, useState, type CSSProperties } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import {
  Alert,
  Button,
  Card,
  Col,
  Descriptions,
  Empty,
  Form,
  Input,
  Modal,
  Row,
  Select,
  Space,
  Switch,
  Tabs,
  Tag,
  Typography,
  message,
} from 'antd'
import {
  ArrowLeftOutlined,
  EditOutlined,
  FileTextOutlined,
  FolderOpenOutlined,
  NodeIndexOutlined,
} from '@ant-design/icons'
import {
  adminNovelService,
  type ChapterDetail,
  type CharacterDetail,
  type CharacterProfileDetail,
  type ChronicleDetail,
  type ForeshadowingDetail,
  type NovelDetailPayload,
  type NovelOutlineDetail,
  type NovelOverview,
  type NovelVolumeDetail,
  type WorldDictionaryDetail,
} from '@/services/adminNovelService'
import { DataTable, PageContainer, StatCard, StatusTag } from '@/components'

const { Paragraph } = Typography

type EditorType =
  | 'novel'
  | 'outline'
  | 'volume'
  | 'chapter'
  | 'characterProfile'
  | 'foreshadowing'
  | 'chronicle'
  | 'worldDictionary'

interface EditorState {
  type: EditorType
  record: Record<string, any>
}

const NovelDetail = () => {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const [form] = Form.useForm()
  const [loading, setLoading] = useState(false)
  const [detail, setDetail] = useState<NovelDetailPayload | null>(null)
  const [editor, setEditor] = useState<EditorState | null>(null)
  const [saving, setSaving] = useState(false)
  const [previewChapter, setPreviewChapter] = useState<ChapterDetail | null>(null)

  useEffect(() => {
    if (id) {
      void loadDetail()
    }
  }, [id])

  const loadDetail = async () => {
    if (!id) return
    setLoading(true)
    try {
      const payload = await adminNovelService.getNovelDetail(Number(id))
      setDetail(payload)
    } finally {
      setLoading(false)
    }
  }

  const missingModules = useMemo(() => {
    if (!detail) return []
    return Object.entries(detail.availableModules)
      .filter(([, enabled]) => !enabled)
      .map(([key]) => key)
  }, [detail])

  const openEditor = async (type: EditorType, record: Record<string, any>) => {
    if (!id) return
    if (type === 'chapter' && record.id) {
      const fullChapter = await adminNovelService.getChapter(Number(id), record.id)
      setEditor({ type, record: fullChapter })
      form.setFieldsValue(fullChapter)
      return
    }
    setEditor({ type, record })
    form.setFieldsValue(record)
  }

  const closeEditor = () => {
    setEditor(null)
    form.resetFields()
  }

  const handleSave = async () => {
    if (!editor || !id) return
    const values = await form.validateFields()
    setSaving(true)
    try {
      switch (editor.type) {
        case 'novel':
          await adminNovelService.updateNovel(Number(id), values as Partial<NovelOverview>)
          break
        case 'outline':
          await adminNovelService.updateOutline(Number(id), {
            ...(editor.record.id ? { id: editor.record.id } : {}),
            ...values,
          } as Partial<NovelOutlineDetail>)
          break
        case 'volume':
          await adminNovelService.updateVolume(Number(id), editor.record.id, values as Partial<NovelVolumeDetail>)
          break
        case 'chapter':
          await adminNovelService.updateChapter(Number(id), editor.record.id, values as Partial<ChapterDetail>)
          break
        case 'characterProfile':
          await adminNovelService.updateCharacterProfile(Number(id), editor.record.id, values as Partial<CharacterProfileDetail>)
          break
        case 'foreshadowing':
          await adminNovelService.updateForeshadowing(Number(id), editor.record.id, values as Partial<ForeshadowingDetail>)
          break
        case 'chronicle':
          await adminNovelService.updateChronicle(Number(id), editor.record.id, values as Partial<ChronicleDetail>)
          break
        case 'worldDictionary':
          await adminNovelService.updateWorldDictionary(Number(id), editor.record.id, values as Partial<WorldDictionaryDetail>)
          break
      }
      message.success('保存成功')
      closeEditor()
      await loadDetail()
    } finally {
      setSaving(false)
    }
  }

  if (!detail) {
    return (
      <PageContainer title="小说详情" description="加载中">
        <Card loading />
      </PageContainer>
    )
  }

  const { novel, outline, volumes, chapters, characters, characterProfiles, foreshadowing, chronicles, worldDictionary, statistics } = detail

  return (
    <PageContainer
      title={novel.title}
      description="按真实业务结构查看并维护作品内容。"
      icon={<FileTextOutlined />}
      breadcrumb={[
        { title: '小说管理', path: '/novels' },
        { title: novel.title },
      ]}
      extra={
        <Space>
          <Button icon={<ArrowLeftOutlined />} onClick={() => navigate('/novels')}>
            返回
          </Button>
          <Button type="primary" icon={<EditOutlined />} onClick={() => void openEditor('novel', novel)}>
            编辑作品
          </Button>
        </Space>
      }
    >
      <div style={{ display: 'grid', gap: 24 }}>
        {missingModules.length > 0 && (
          <Alert
            type="warning"
            showIcon
            message="部分模块未启用"
            description={`当前库缺少这些表: ${missingModules.join(', ')}`}
          />
        )}

        <div style={{ display: 'grid', gap: 20, gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))' }}>
          <StatCard title="总字数" value={(statistics.totalWords / 10000).toFixed(1)} suffix="万" icon={<FileTextOutlined />} gradient={['#0ea5e9', '#06b6d4']} loading={loading} />
          <StatCard title="章节数" value={statistics.totalChapters} icon={<FileTextOutlined />} gradient={['#22c55e', '#16a34a']} loading={loading} />
          <StatCard title="分卷数" value={statistics.totalVolumes} icon={<FolderOpenOutlined />} gradient={['#f97316', '#ea580c']} loading={loading} />
          <StatCard title="开放伏笔" value={statistics.openForeshadowingCount} icon={<NodeIndexOutlined />} gradient={['#a855f7', '#9333ea']} loading={loading} />
        </div>

        <Card>
          <Descriptions bordered column={2} size="small">
            <Descriptions.Item label="作者">{novel.authorName || '-'}</Descriptions.Item>
            <Descriptions.Item label="类型">{novel.genre || '-'}</Descriptions.Item>
            <Descriptions.Item label="状态">
              <StatusTag status={novel.status} text={novel.status || 'UNKNOWN'} />
            </Descriptions.Item>
            <Descriptions.Item label="创作阶段">{novel.creationStage || '-'}</Descriptions.Item>
            <Descriptions.Item label="公开">
              <Switch checked={novel.isPublic} disabled />
            </Descriptions.Item>
            <Descriptions.Item label="目标章节">{novel.targetTotalChapters || '-'}</Descriptions.Item>
            <Descriptions.Item label="每章字数">{novel.wordsPerChapter || '-'}</Descriptions.Item>
            <Descriptions.Item label="目标总字数">{novel.totalWordTarget || '-'}</Descriptions.Item>
            <Descriptions.Item label="标签" span={2}>{novel.tags || '-'}</Descriptions.Item>
            <Descriptions.Item label="简介" span={2}>{novel.description || '-'}</Descriptions.Item>
          </Descriptions>
        </Card>

        <Tabs
          items={[
            {
              key: 'outline',
              label: '大纲',
              children: (
                <Card
                  title="最新大纲"
                  extra={<Button onClick={() => void openEditor('outline', outline || { title: novel.title, genre: novel.genre, targetChapterCount: novel.targetTotalChapters })}>编辑大纲</Button>}
                >
                  {outline ? (
                    <Descriptions bordered column={2}>
                      <Descriptions.Item label="标题">{outline.title || '-'}</Descriptions.Item>
                      <Descriptions.Item label="状态">{outline.status || '-'}</Descriptions.Item>
                      <Descriptions.Item label="目标章节">{outline.targetChapterCount || '-'}</Descriptions.Item>
                      <Descriptions.Item label="AI 生成">{outline.isAiGenerated ? '是' : '否'}</Descriptions.Item>
                      <Descriptions.Item label="核心主题" span={2}>{outline.coreTheme || '-'}</Descriptions.Item>
                      <Descriptions.Item label="基本想法" span={2}>{outline.basicIdea || '-'}</Descriptions.Item>
                      <Descriptions.Item label="主角设定" span={2}>{outline.mainCharacters || '-'}</Descriptions.Item>
                      <Descriptions.Item label="剧情结构" span={2}>{outline.plotStructure || '-'}</Descriptions.Item>
                      <Descriptions.Item label="世界设定" span={2}>{outline.worldSetting || '-'}</Descriptions.Item>
                    </Descriptions>
                  ) : (
                    <Empty description="当前没有大纲记录" />
                  )}
                </Card>
              ),
            },
            {
              key: 'volumes',
              label: '分卷',
              children: (
                <DataTable
                  title="分卷规划"
                  dataSource={volumes}
                  rowKey="id"
                  showSearch={false}
                  pagination={false}
                  columns={[
                    { title: '卷序', dataIndex: 'volumeNumber', key: 'volumeNumber', width: 90 },
                    { title: '卷名', dataIndex: 'title', key: 'title' },
                    { title: '主题', dataIndex: 'theme', key: 'theme', width: 160 },
                    { title: '章节范围', key: 'range', width: 140, render: (_value, record: NovelVolumeDetail) => `${record.chapterStart}-${record.chapterEnd}` },
                    { title: '状态', dataIndex: 'status', key: 'status', width: 140, render: (value: string) => <StatusTag status={value} text={value} /> },
                    { title: '字数', key: 'words', width: 150, render: (_value, record: NovelVolumeDetail) => `${record.actualWordCount}/${record.estimatedWordCount}` },
                    {
                      title: '操作',
                      key: 'action',
                      width: 120,
                      render: (_value, record: NovelVolumeDetail) => (
                        <Button type="text" icon={<EditOutlined />} onClick={() => void openEditor('volume', record)}>编辑</Button>
                      ),
                    },
                  ]}
                />
              ),
            },
            {
              key: 'chapters',
              label: '章节',
              children: (
                <DataTable
                  title="章节管理"
                  dataSource={chapters}
                  rowKey="id"
                  showSearch={false}
                  pagination={{ pageSize: 12 }}
                  columns={[
                    { title: '章节', key: 'title', render: (_value, record: ChapterDetail) => `第 ${record.chapterNumber || record.orderNum} 章 · ${record.title}` },
                    { title: '状态', dataIndex: 'status', key: 'status', width: 120, render: (value: string) => <StatusTag status={value} text={value} /> },
                    { title: '字数', dataIndex: 'wordCount', key: 'wordCount', width: 100 },
                    { title: '公开', dataIndex: 'isPublic', key: 'isPublic', width: 80, render: (value: boolean) => <Switch checked={value} disabled /> },
                    { title: '摘要', dataIndex: 'summary', key: 'summary', ellipsis: true },
                    {
                      title: '操作',
                      key: 'action',
                      width: 160,
                      render: (_value, record: ChapterDetail) => (
                        <Space>
                          <Button type="text" onClick={() => setPreviewChapter(record)}>预览</Button>
                          <Button type="text" icon={<EditOutlined />} onClick={() => void openEditor('chapter', record)}>编辑</Button>
                        </Space>
                      ),
                    },
                  ]}
                />
              ),
            },
            {
              key: 'characters',
              label: '角色',
              children: (
                <div style={{ display: 'grid', gap: 20 }}>
                  <Card title="角色总表">
                    <DataTable
                      dataSource={characters}
                      rowKey="id"
                      showSearch={false}
                      pagination={{ pageSize: 8 }}
                      columns={[
                        { title: '角色名', dataIndex: 'name', key: 'name' },
                        { title: '类型', dataIndex: 'characterType', key: 'characterType', width: 120 },
                        { title: '状态', dataIndex: 'status', key: 'status', width: 120, render: (value: string) => <StatusTag status="processing" text={value || '-'} showIcon={false} /> },
                        { title: '重要度', dataIndex: 'importanceScore', key: 'importanceScore', width: 100 },
                        { title: '出场统计', key: 'appearanceCount', width: 140, render: (_value, record: CharacterDetail) => `${record.appearanceCount} 次` },
                      ]}
                    />
                  </Card>
                  <Card title="角色档案">
                    <DataTable
                      dataSource={characterProfiles}
                      rowKey="id"
                      showSearch={false}
                      pagination={{ pageSize: 8 }}
                      columns={[
                        { title: '角色名', dataIndex: 'name', key: 'name' },
                        { title: '状态', dataIndex: 'status', key: 'status', width: 140, render: (value: string) => <StatusTag status="processing" text={value || '-'} showIcon={false} /> },
                        { title: '首末出场', key: 'range', width: 140, render: (_value, record: CharacterProfileDetail) => `${record.firstAppearance}-${record.lastAppearance}` },
                        { title: '重要度', dataIndex: 'importanceScore', key: 'importanceScore', width: 100 },
                        {
                          title: '操作',
                          key: 'action',
                          width: 120,
                          render: (_value, record: CharacterProfileDetail) => (
                            <Button type="text" icon={<EditOutlined />} onClick={() => void openEditor('characterProfile', record)}>编辑</Button>
                          ),
                        },
                      ]}
                    />
                  </Card>
                </div>
              ),
            },
            {
              key: 'assets',
              label: '伏笔 / 时间线 / 世界词典',
              children: (
                <div style={{ display: 'grid', gap: 20 }}>
                  <Card title="伏笔">
                    <DataTable
                      dataSource={foreshadowing}
                      rowKey="id"
                      showSearch={false}
                      pagination={{ pageSize: 6 }}
                      columns={[
                        { title: '内容', dataIndex: 'content', key: 'content' },
                        { title: '类型', dataIndex: 'type', key: 'type', width: 120 },
                        { title: '状态', dataIndex: 'status', key: 'status', width: 120, render: (value: string) => <StatusTag status="processing" text={value || '-'} showIcon={false} /> },
                        { title: '章节', key: 'chapter', width: 150, render: (_value, record: ForeshadowingDetail) => `${record.plantedChapter} -> ${record.resolvedChapter || '-'}` },
                        { title: '优先级', dataIndex: 'priority', key: 'priority', width: 100 },
                        { title: '操作', key: 'action', width: 100, render: (_value, record: ForeshadowingDetail) => <Button type="text" onClick={() => void openEditor('foreshadowing', record)}>编辑</Button> },
                      ]}
                    />
                  </Card>
                  <Card title="时间线">
                    <DataTable
                      dataSource={chronicles}
                      rowKey="id"
                      showSearch={false}
                      pagination={{ pageSize: 6 }}
                      columns={[
                        { title: '章节', dataIndex: 'chapterNumber', key: 'chapterNumber', width: 100 },
                        { title: '事件类型', dataIndex: 'eventType', key: 'eventType', width: 140 },
                        { title: '时间信息', dataIndex: 'timelineInfo', key: 'timelineInfo', width: 180 },
                        { title: '重要度', dataIndex: 'importanceLevel', key: 'importanceLevel', width: 100 },
                        { title: '事件', dataIndex: 'events', key: 'events', ellipsis: true },
                        { title: '操作', key: 'action', width: 100, render: (_value, record: ChronicleDetail) => <Button type="text" onClick={() => void openEditor('chronicle', record)}>编辑</Button> },
                      ]}
                    />
                  </Card>
                  <Card title="世界词典">
                    <DataTable
                      dataSource={worldDictionary}
                      rowKey="id"
                      showSearch={false}
                      pagination={{ pageSize: 8 }}
                      columns={[
                        { title: '词条', dataIndex: 'term', key: 'term' },
                        { title: '类型', dataIndex: 'type', key: 'type', width: 140 },
                        { title: '首次出现', dataIndex: 'firstMention', key: 'firstMention', width: 120 },
                        { title: '重要', dataIndex: 'isImportant', key: 'isImportant', width: 90, render: (value: boolean) => value ? <Tag color="success">重要</Tag> : <Tag>普通</Tag> },
                        { title: '描述', dataIndex: 'description', key: 'description', ellipsis: true },
                        { title: '操作', key: 'action', width: 100, render: (_value, record: WorldDictionaryDetail) => <Button type="text" onClick={() => void openEditor('worldDictionary', record)}>编辑</Button> },
                      ]}
                    />
                  </Card>
                </div>
              ),
            },
          ]}
        />
      </div>

      <Modal
        open={!!editor}
        onCancel={closeEditor}
        onOk={() => void handleSave()}
        confirmLoading={saving}
        width={920}
        title={getEditorTitle(editor?.type)}
      >
        <Form form={form} layout="vertical" preserve={false}>
          {renderEditorForm(editor?.type)}
        </Form>
      </Modal>

      <Modal
        open={!!previewChapter}
        onCancel={() => setPreviewChapter(null)}
        footer={null}
        width={920}
        title={previewChapter?.title}
      >
        {previewChapter && (
          <div style={{ display: 'grid', gap: 16 }}>
            <Descriptions bordered column={2} size="small">
              <Descriptions.Item label="章节">{previewChapter.chapterNumber || previewChapter.orderNum}</Descriptions.Item>
              <Descriptions.Item label="状态">{previewChapter.status}</Descriptions.Item>
              <Descriptions.Item label="字数">{previewChapter.wordCount}</Descriptions.Item>
              <Descriptions.Item label="阅读时长">{previewChapter.readingTimeMinutes} 分钟</Descriptions.Item>
              <Descriptions.Item label="摘要" span={2}>{previewChapter.summary || '-'}</Descriptions.Item>
            </Descriptions>
            <Paragraph style={contentStyle}>{previewChapter.content || '暂无正文'}</Paragraph>
          </div>
        )}
      </Modal>
    </PageContainer>
  )
}

const getEditorTitle = (type?: EditorType | null) => {
  switch (type) {
    case 'novel': return '编辑作品'
    case 'outline': return '编辑大纲'
    case 'volume': return '编辑分卷'
    case 'chapter': return '编辑章节'
    case 'characterProfile': return '编辑角色档案'
    case 'foreshadowing': return '编辑伏笔'
    case 'chronicle': return '编辑时间线'
    case 'worldDictionary': return '编辑世界词典'
    default: return '编辑'
  }
}

const renderEditorForm = (type?: EditorType | null) => {
  switch (type) {
    case 'novel':
      return (
        <>
          <Form.Item name="title" label="标题" rules={[{ required: true, message: '请输入标题' }]}><Input /></Form.Item>
          <Form.Item name="subtitle" label="副标题"><Input /></Form.Item>
          <Row gutter={16}>
            <Col span={8}><Form.Item name="genre" label="类型"><Input /></Form.Item></Col>
            <Col span={8}><Form.Item name="status" label="状态"><Select options={textOptions(['DRAFT', 'WRITING', 'COMPLETED'])} /></Form.Item></Col>
            <Col span={8}><Form.Item name="creationStage" label="创作阶段"><Select options={textOptions(['OUTLINE_PENDING', 'OUTLINE_CONFIRMED', 'VOLUMES_GENERATED', 'WRITING_IN_PROGRESS', 'WRITING_COMPLETED'])} /></Form.Item></Col>
          </Row>
          <Row gutter={16}>
            <Col span={8}><Form.Item name="targetTotalChapters" label="目标章节"><Input type="number" /></Form.Item></Col>
            <Col span={8}><Form.Item name="wordsPerChapter" label="每章字数"><Input type="number" /></Form.Item></Col>
            <Col span={8}><Form.Item name="totalWordTarget" label="目标总字数"><Input type="number" /></Form.Item></Col>
          </Row>
          <Form.Item name="isPublic" label="公开" valuePropName="checked"><Switch /></Form.Item>
          <Form.Item name="tags" label="标签"><Input /></Form.Item>
          <Form.Item name="description" label="简介"><Input.TextArea rows={4} /></Form.Item>
        </>
      )
    case 'outline':
      return (
        <>
          <Form.Item name="title" label="标题"><Input /></Form.Item>
          <Form.Item name="status" label="状态"><Select options={textOptions(['DRAFT', 'CONFIRMED', 'REVISED', 'REVISING'])} /></Form.Item>
          <Form.Item name="basicIdea" label="基本想法"><Input.TextArea rows={3} /></Form.Item>
          <Form.Item name="coreTheme" label="核心主题"><Input.TextArea rows={2} /></Form.Item>
          <Form.Item name="mainCharacters" label="主角设定"><Input.TextArea rows={3} /></Form.Item>
          <Form.Item name="plotStructure" label="剧情结构"><Input.TextArea rows={4} /></Form.Item>
          <Form.Item name="worldSetting" label="世界设定"><Input.TextArea rows={4} /></Form.Item>
          <Form.Item name="keyElements" label="关键元素"><Input.TextArea rows={3} /></Form.Item>
        </>
      )
    case 'volume':
      return (
        <>
          <Row gutter={16}>
            <Col span={16}><Form.Item name="title" label="卷名"><Input /></Form.Item></Col>
            <Col span={8}><Form.Item name="volumeNumber" label="卷序"><Input type="number" /></Form.Item></Col>
          </Row>
          <Row gutter={16}>
            <Col span={8}><Form.Item name="status" label="状态"><Select options={textOptions(['PLANNED', 'IN_PROGRESS', 'COMPLETED', 'REVISED'])} /></Form.Item></Col>
            <Col span={8}><Form.Item name="chapterStart" label="起始章节"><Input type="number" /></Form.Item></Col>
            <Col span={8}><Form.Item name="chapterEnd" label="结束章节"><Input type="number" /></Form.Item></Col>
          </Row>
          <Form.Item name="theme" label="主题"><Input /></Form.Item>
          <Form.Item name="description" label="描述"><Input.TextArea rows={3} /></Form.Item>
          <Form.Item name="contentOutline" label="内容纲要"><Input.TextArea rows={5} /></Form.Item>
        </>
      )
    case 'chapter':
      return (
        <>
          <Row gutter={16}>
            <Col span={16}><Form.Item name="title" label="标题"><Input /></Form.Item></Col>
            <Col span={8}><Form.Item name="chapterNumber" label="章节号"><Input type="number" /></Form.Item></Col>
          </Row>
          <Row gutter={16}>
            <Col span={8}><Form.Item name="status" label="状态"><Select options={textOptions(['DRAFT', 'IN_PROGRESS', 'REVIEW', 'PUBLISHED', 'COMPLETED', 'ARCHIVED'])} /></Form.Item></Col>
            <Col span={8}><Form.Item name="wordCount" label="字数"><Input type="number" /></Form.Item></Col>
            <Col span={8}><Form.Item name="isPublic" label="公开" valuePropName="checked"><Switch /></Form.Item></Col>
          </Row>
          <Form.Item name="summary" label="摘要"><Input.TextArea rows={2} /></Form.Item>
          <Form.Item name="notes" label="备注"><Input.TextArea rows={2} /></Form.Item>
          <Form.Item name="content" label="正文"><Input.TextArea rows={14} /></Form.Item>
        </>
      )
    case 'characterProfile':
      return (
        <>
          <Row gutter={16}>
            <Col span={12}><Form.Item name="name" label="角色名"><Input /></Form.Item></Col>
            <Col span={12}><Form.Item name="status" label="状态"><Input /></Form.Item></Col>
          </Row>
          <Form.Item name="personalityTraits" label="性格特征"><Input.TextArea rows={3} /></Form.Item>
          <Form.Item name="relationships" label="关系"><Input.TextArea rows={3} /></Form.Item>
          <Form.Item name="keyEvents" label="关键事件"><Input.TextArea rows={4} /></Form.Item>
          <Form.Item name="actionsHistory" label="行动历史"><Input.TextArea rows={4} /></Form.Item>
        </>
      )
    case 'foreshadowing':
      return (
        <>
          <Row gutter={16}>
            <Col span={8}><Form.Item name="type" label="类型"><Input /></Form.Item></Col>
            <Col span={8}><Form.Item name="status" label="状态"><Input /></Form.Item></Col>
            <Col span={8}><Form.Item name="priority" label="优先级"><Input type="number" /></Form.Item></Col>
          </Row>
          <Form.Item name="content" label="内容"><Input.TextArea rows={3} /></Form.Item>
          <Form.Item name="contextInfo" label="上下文"><Input.TextArea rows={3} /></Form.Item>
        </>
      )
    case 'chronicle':
      return (
        <>
          <Row gutter={16}>
            <Col span={8}><Form.Item name="chapterNumber" label="章节"><Input type="number" /></Form.Item></Col>
            <Col span={8}><Form.Item name="eventType" label="事件类型"><Input /></Form.Item></Col>
            <Col span={8}><Form.Item name="importanceLevel" label="重要度"><Input type="number" /></Form.Item></Col>
          </Row>
          <Form.Item name="timelineInfo" label="时间信息"><Input /></Form.Item>
          <Form.Item name="events" label="事件内容"><Input.TextArea rows={6} /></Form.Item>
        </>
      )
    case 'worldDictionary':
      return (
        <>
          <Row gutter={16}>
            <Col span={12}><Form.Item name="term" label="词条"><Input /></Form.Item></Col>
            <Col span={12}><Form.Item name="type" label="类型"><Input /></Form.Item></Col>
          </Row>
          <Row gutter={16}>
            <Col span={8}><Form.Item name="firstMention" label="首次出现"><Input type="number" /></Form.Item></Col>
            <Col span={8}><Form.Item name="usageCount" label="使用次数"><Input type="number" /></Form.Item></Col>
            <Col span={8}><Form.Item name="isImportant" label="重要" valuePropName="checked"><Switch /></Form.Item></Col>
          </Row>
          <Form.Item name="description" label="描述"><Input.TextArea rows={3} /></Form.Item>
          <Form.Item name="contextInfo" label="上下文"><Input.TextArea rows={3} /></Form.Item>
        </>
      )
    default:
      return <Empty description="没有可编辑内容" />
  }
}

const textOptions = (values: string[]) => values.map((value) => ({ label: value, value }))

const contentStyle: CSSProperties = {
  margin: 0,
  padding: 20,
  borderRadius: 12,
  background: '#f8fafc',
  color: '#111827',
  whiteSpace: 'pre-wrap',
  maxHeight: 520,
  overflow: 'auto',
}

export default NovelDetail
