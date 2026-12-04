import React, { useEffect, useRef, useState } from 'react'
import {
  Alert,
  Button,
  Form,
  Input,
  InputNumber,
  List,
  Modal,
  Tag,
  Typography,
  Upload,
  message,
} from 'antd'
import {
  ArrowLeftOutlined,
  ThunderboltOutlined,
  BulbOutlined,
  CompassOutlined,
  FireOutlined,
  ReloadOutlined,
  InboxOutlined,
  UploadOutlined,
  FileTextOutlined,
  CheckCircleOutlined,
  PartitionOutlined,
} from '@ant-design/icons'
import { useLocation, useNavigate } from 'react-router-dom'
import { useDispatch } from 'react-redux'
import { AppDispatch } from '@/store'
import { createNovel } from '@/store/slices/novelSlice'
import { novelCreationAssistantService, NovelCreationGenerateField } from '@/services/novelCreationAssistantService'
import {
  ChapterImportPreviewChapter,
  ChapterImportPreviewResponse,
  importChaptersFromPreview,
} from '@/services/chapterServiceForStudio'
import { prepareImportedNovel, previewNovelImport } from '@/services/novelImportService'
import { novelService } from '@/services/novelService'

import './NovelCreateWizard.new.css'

const { TextArea } = Input
const { Title, Text } = Typography
const { Dragger } = Upload

interface CreateNovelForm {
  title: string
  description: string
  targetTotalChapters: number
  plannedVolumeCount: number
  wordsPerChapter: number
}

type CreateMode = 'original' | 'import'

interface CreateWizardLocationState {
  prefillTitle?: string
  prefillDescription?: string
  targetTotalChapters?: number
  plannedVolumeCount?: number
  wordsPerChapter?: number
  fromDissectionTitle?: string
}

const FILE_ACCEPT = '.txt,.md,.markdown,.json,.html,.htm,.doc,.docx,.docm,.pdf,.rtf'

const inferNovelTitleFromFileName = (fileName: string) => {
  const baseName = fileName
    .replace(/\.[^.]+$/, '')
    .replace(/[\[\]【】()（）《》]/g, ' ')
    .replace(/(精校版|校对版|完本|全本|全集|下载|txt|TXT|正文)/g, '')
    .trim()

  return baseName.replace(/\s+/g, ' ')
}

const NovelCreateWizard: React.FC = () => {
  const navigate = useNavigate()
  const location = useLocation()
  const locationState = (location.state as CreateWizardLocationState | null) ?? null
  const dispatch = useDispatch<AppDispatch>()
  const [mode, setMode] = useState<CreateMode>('original')
  const [fromDissectionTitle, setFromDissectionTitle] = useState<string | null>(
    locationState?.fromDissectionTitle ?? null,
  )
  const [loading, setLoading] = useState(false)
  const [previewLoading, setPreviewLoading] = useState(false)
  const [generatingField, setGeneratingField] = useState<NovelCreationGenerateField | null>(null)
  const [importPreview, setImportPreview] = useState<ChapterImportPreviewResponse | null>(null)
  const [selectedImportFile, setSelectedImportFile] = useState('')
  const [form] = Form.useForm<CreateNovelForm>()
  const planningEditedRef = useRef(new Set<string>())
  const createdImportNovelRef = useRef<{ id: number; chapterIds?: number[]; importedCount?: number } | null>(null)
  const targetTotalChapters = Form.useWatch('targetTotalChapters', form) || 300
  const plannedVolumeCount = Form.useWatch('plannedVolumeCount', form) || 3
  const wordsPerChapter = Form.useWatch('wordsPerChapter', form) || 2200

  useEffect(() => {
    if (!locationState) return
    const patch: Partial<CreateNovelForm> = {}
    if (locationState.prefillTitle) patch.title = locationState.prefillTitle
    if (locationState.prefillDescription) patch.description = locationState.prefillDescription
    if (locationState.targetTotalChapters) patch.targetTotalChapters = locationState.targetTotalChapters
    if (locationState.plannedVolumeCount) patch.plannedVolumeCount = locationState.plannedVolumeCount
    if (locationState.wordsPerChapter) patch.wordsPerChapter = locationState.wordsPerChapter

    if (Object.keys(patch).length > 0) {
      setMode('original')
      form.setFieldsValue(patch)
    }
    if (locationState.fromDissectionTitle) {
      setFromDissectionTitle(locationState.fromDissectionTitle)
    }
  }, [form, locationState])

  const estimateImportConfig = (preview: ChapterImportPreviewResponse | null) => {
    const importedCount = preview?.projectedChapterCount || preview?.detectedChapterCount || 0
    const averageWords = importedCount > 0
      ? Math.max(800, Math.round((preview?.totalWordCount || 0) / importedCount))
      : 2200
    const continuationChapters = Math.max(40, Math.min(120, Math.ceil(importedCount * 0.2)))
    const targetTotalChapters = Math.max(importedCount + continuationChapters, 60)
    const plannedVolumeCount = Math.max(2, Math.ceil(targetTotalChapters / 45))

    return {
      targetTotalChapters,
      wordsPerChapter: averageWords,
      plannedVolumeCount,
      totalWordTarget: targetTotalChapters * averageWords,
    }
  }

  const createOriginalNovel = async (values: CreateNovelForm) => {
    if (values.description && values.description.length > 20000) {
      message.error('核心构思字数不能超过20000字')
      return
    }
    const result = await dispatch(createNovel({
      title: values.title,
      description: values.description,
      targetTotalChapters: values.targetTotalChapters,
      wordsPerChapter: values.wordsPerChapter,
      plannedVolumeCount: values.plannedVolumeCount,
      totalWordTarget: values.targetTotalChapters * values.wordsPerChapter,
    })).unwrap()

    message.success('创作空间已初始化')

    navigate(`/novels/${result.id}/volumes`, {
      state: { initialIdea: values.description, autoGenerate: true },
    })
  }

  const confirmLongChapterSplit = async () => {
    if (!importPreview?.requiresSplitConfirmation) {
      return true
    }

    return await new Promise<boolean>((resolve) => {
      Modal.confirm({
        title: '检测到超长章节',
        okText: '拆分并导入',
        cancelText: '返回检查',
        content: (
          <Alert
            type="warning"
            showIcon
            message={`有 ${importPreview.oversizedCount} 章超过 ${importPreview.maxChapterLength} 字`}
            description="继续后会按段落和句子自动拆分，避免单章正文过长影响后续编辑和AI处理。"
          />
        ),
        onOk: () => resolve(true),
        onCancel: () => resolve(false),
      })
    })
  }

  const createImportedNovel = async (values: CreateNovelForm) => {
    if (values.description && values.description.length > 20000) {
      message.error('小说简介字数不能超过20000字')
      return
    }
    if (!importPreview) {
      message.warning('请先上传小说文件并完成预解析')
      return
    }
    if (importPreview.detectedChapterCount <= 0) {
      message.warning('没有识别到可导入章节')
      return
    }

    const shouldContinue = createdImportNovelRef.current?.chapterIds ? true : await confirmLongChapterSplit()
    if (!shouldContinue) {
      return
    }

    const importConfig = {
      targetTotalChapters: values.targetTotalChapters,
      plannedVolumeCount: values.plannedVolumeCount,
      wordsPerChapter: values.wordsPerChapter,
      totalWordTarget: values.targetTotalChapters * values.wordsPerChapter,
    }
    // A failed analysis can retry the same imported book, without duplicating
    // the novel or its already persisted chapter bodies.
    const existingImport = createdImportNovelRef.current
    if (existingImport) await novelService.updateNovel(existingImport.id, { title: values.title, description: values.description, ...importConfig })
    const result: { id: number; chapterIds?: number[]; importedCount?: number } = existingImport || await dispatch(createNovel({
      title: values.title,
      description: values.description,
      ...importConfig,
    })).unwrap()
    createdImportNovelRef.current = result

    message.loading({
      key: 'import-novel-flow',
      content: '正在导入章节...',
      duration: 0,
    })

    const importResult = result.chapterIds ? {
      importedChapterIds: result.chapterIds, importedCount: result.importedCount || 0,
    } : await importChaptersFromPreview(
      result.id,
      importPreview.chapters,
      importPreview.requiresSplitConfirmation
    )
    createdImportNovelRef.current = { id: result.id, chapterIds: importResult.importedChapterIds, importedCount: importResult.importedCount }

    message.loading({
      key: 'import-novel-flow',
      content: '正在建立导入章节与卷范围...',
      duration: 0,
    })

    const prepareResult = await prepareImportedNovel(result.id)

    message.success({
      key: 'import-novel-flow',
      content: `已导入 ${importResult.importedCount} 章，已按 ${prepareResult.plannedVolumeCount} 卷目标建立当前卷范围`,
      duration: 3,
    })

    navigate(`/novels/${result.id}/volumes`, {
      state: {
        importedNovel: true,
        activeVolumeId: prepareResult.activeVolumeId,
        nextChapterNumber: prepareResult.nextChapterNumber,
      },
    })
  }

  const onFinish = async (values: CreateNovelForm) => {
    try {
      setLoading(true)
      if (mode === 'import') {
        await createImportedNovel(values)
      } else {
        await createOriginalNovel(values)
      }
    } catch (error: any) {
      console.error('创建小说失败:', error)
      message.destroy('import-novel-flow')
      message.error(error?.message || error?.response?.data?.message || '创建失败，请重试')
    } finally {
      setLoading(false)
    }
  }

  const handlePreviewImport = async (file: File) => {
    setPreviewLoading(true)
    try {
      const preview = await previewNovelImport(file)
      const detectedTitle = (preview.detectedNovelTitle || inferNovelTitleFromFileName(file.name)).trim()
      const currentTitle = (form.getFieldValue('title') || '').trim()
      const previousDetectedTitle = (importPreview?.detectedNovelTitle || inferNovelTitleFromFileName(selectedImportFile || '')).trim()
      if (detectedTitle && (!currentTitle || currentTitle === previousDetectedTitle)) {
        form.setFieldsValue({ title: detectedTitle })
      }
      setImportPreview(preview)
      setSelectedImportFile(file.name)
      const suggestions = estimateImportConfig(preview)
      form.setFieldsValue(Object.fromEntries(
        Object.entries(suggestions).filter(([key]) => key !== 'totalWordTarget' && !planningEditedRef.current.has(key))
      ))
      createdImportNovelRef.current = null
      message.success(`已识别 ${preview.detectedChapterCount} 章`)
    } catch (error: any) {
      console.error('导入预解析失败:', error)
      message.error(error?.message || '导入预解析失败')
    } finally {
      setPreviewLoading(false)
    }
  }

  const handleGenerateField = async (field: NovelCreationGenerateField) => {
    try {
      setGeneratingField(field)

      const values = form.getFieldsValue()

      const response = await novelCreationAssistantService.generateField({
        field,
        currentTitle: values.title,
        currentDescription: values.description,
      })

      const generatedValue = response?.data?.value?.trim()
      if (!generatedValue) {
        throw new Error('未生成有效内容')
      }

      form.setFieldsValue({ [field]: generatedValue })
      if (field === 'title') {
        message.success('已生成作品名称')
      } else {
        message.success('已生成作品构思')
      }
    } catch (error: any) {
      message.error(error?.message || '生成失败，请稍后重试')
    } finally {
      setGeneratingField(null)
    }
  }

  const renderImportPreviewItem = (chapter: ChapterImportPreviewChapter, index: number) => (
    <List.Item
      key={`${chapter.title}-${index}`}
      className="zen-import-preview-item"
      extra={
        <div className="zen-import-tags">
          <Tag color={chapter.tooLong ? 'volcano' : 'blue'}>{chapter.wordCount} 字</Tag>
          {chapter.tooLong ? <Tag color="red">超长</Tag> : null}
          {chapter.detectedChapterNumber ? <Tag>识别章号 {chapter.detectedChapterNumber}</Tag> : null}
        </div>
      }
    >
      <List.Item.Meta
        title={<span>{chapter.title || `导入章节 ${index + 1}`}</span>}
        description={
          <div className="zen-import-excerpt">
            {(chapter.content || '').slice(0, 160)}
            {(chapter.content || '').length > 160 ? '...' : ''}
          </div>
        }
      />
    </List.Item>
  )

  const renderImportPanel = () => (
    <div className="zen-import-panel">
      <Alert
        type="info"
        showIcon
        message="保留导入正文，接着规划与创作"
        description="导入后进入大纲规划页面，可选择模型并填写续写要求。系统会结合已有正文、总章数和计划卷数，从导入结尾继续规划。"
      />

      <Dragger
        accept={FILE_ACCEPT}
        multiple={false}
        showUploadList={false}
        disabled={previewLoading || loading}
        beforeUpload={(file) => {
          void handlePreviewImport(file as File)
          return false
        }}
      >
        <p className="ant-upload-drag-icon">
          <InboxOutlined />
        </p>
        <p className="ant-upload-text">点击或拖拽小说文件到这里</p>
        <p className="ant-upload-hint">支持 txt / md / json / html / doc / docx / pdf / rtf，会先预解析不落库</p>
      </Dragger>

      <div className="zen-import-summary">
        <div>
          <Text type="secondary">当前文件</Text>
          <div className="zen-import-file">{selectedImportFile || '未选择文件'}</div>
          {importPreview?.detectedNovelTitle ? (
            <div className="zen-import-detected-title">
              识别作品名：{importPreview.detectedNovelTitle}
            </div>
          ) : null}
        </div>
        <div className="zen-import-stat-grid">
          <div className="zen-import-stat">
            <span>章节</span>
            <strong>{importPreview?.detectedChapterCount || 0}</strong>
          </div>
          <div className="zen-import-stat">
            <span>字数</span>
            <strong>{importPreview?.totalWordCount || 0}</strong>
          </div>
          <div className="zen-import-stat">
            <span>超长</span>
            <strong>{importPreview?.oversizedCount || 0}</strong>
          </div>
        </div>
      </div>

      {importPreview?.warnings?.length ? (
        <Alert
          type="warning"
          showIcon
          message="预解析提示"
          description={
            <List
              size="small"
              dataSource={importPreview.warnings}
              renderItem={item => <List.Item>{item}</List.Item>}
            />
          }
        />
      ) : null}

      {importPreview ? (
        <div className="zen-import-preview">
          <div className="zen-import-preview-head">
            <Text strong>导入预览</Text>
            <div className="zen-import-head-tags">
              <Tag icon={<PartitionOutlined />} color="blue">预解析</Tag>
              <Tag icon={<UploadOutlined />} color="processing">待导入 {importPreview.detectedChapterCount} 章</Tag>
            </div>
          </div>
          <List
            dataSource={importPreview.chapters.slice(0, 12)}
            renderItem={renderImportPreviewItem}
            split
          />
          {importPreview.chapters.length > 12 ? (
            <div className="zen-import-more">仅展示前12章，提交时会导入全部章节。</div>
          ) : null}
        </div>
      ) : null}
    </div>
  )

  return (
    <div className="novel-create-zen">
      <div className="zen-container">
        <div className="zen-header">
          <button className="zen-back-btn" onClick={() => navigate('/novels')}>
            <ArrowLeftOutlined /> 返回列表
          </button>
          <Title level={1} className="zen-title">开启新的创作之旅</Title>
          <div className="zen-subtitle">
            可以从一个构思开始，也可以导入已经写好的正文，再规划续写大纲和分卷。
          </div>
        </div>

        <div className="zen-form-card">
          <div className="zen-mode-switch" role="tablist" aria-label="创建方式">
            <button
              type="button"
              className={mode === 'original' ? 'active' : ''}
              onClick={() => setMode('original')}
            >
              <FileTextOutlined />
              原创新建
            </button>
            <button
              type="button"
              className={mode === 'import' ? 'active' : ''}
              onClick={() => setMode('import')}
            >
              <UploadOutlined />
              导入小说
            </button>
          </div>

          {fromDissectionTitle && mode === 'original' ? (
            <Alert
              type="info"
              showIcon
              closable
              onClose={() => setFromDissectionTitle(null)}
              style={{ marginBottom: 20 }}
              message={`已从拆书《${fromDissectionTitle}》载入对标书名与脑洞构思`}
              description="你可以继续自由修改书名、核心构思或创作计划，确认后点击下方「开始创作」即可自动生成大纲与分卷。"
            />
          ) : null}

          <Form
            form={form}
            layout="vertical"
            onFinish={onFinish}
            className="zen-form"
            initialValues={{ targetTotalChapters: 300, plannedVolumeCount: 3, wordsPerChapter: 2200 }}
            onValuesChange={changed => Object.keys(changed).forEach(key => planningEditedRef.current.add(key))}
          >
            <div className="zen-form-item">
              <div className="zen-label-row">
                <label className="zen-label">作品名称</label>
                {mode === 'original' ? (
                  <Button
                    className="zen-generate-btn"
                    icon={<ReloadOutlined />}
                    loading={generatingField === 'title'}
                    onClick={() => void handleGenerateField('title')}
                  >
                    随机生成
                  </Button>
                ) : null}
              </div>

              <Form.Item
                name="title"
                rules={[{ required: true, message: '请输入作品名称' }]}
                style={{ marginBottom: 0 }}
              >
                <Input
                  placeholder="给你的故事起一个有记忆点的名字..."
                  className="zen-input"
                  autoComplete="off"
                />
              </Form.Item>
            </div>

            <div className="zen-form-item">
              <div className="zen-label-row">
                <label className="zen-label">{mode === 'import' ? '小说简介（选填）' : '核心构思'}</label>
                {mode === 'original' ? (
                  <Button
                    className="zen-generate-btn"
                    icon={<ReloadOutlined />}
                    loading={generatingField === 'description'}
                    onClick={() => void handleGenerateField('description')}
                  >
                    随机生成
                  </Button>
                ) : null}
              </div>

              <Form.Item
                name="description"
                rules={[
                  ...(mode === 'original' ? [
                    { required: true, message: '请输入作品构思' },
                    { min: 50, message: '请至少输入 50 个字，方便后续生成有效卷纲' },
                  ] : []),
                  {
                    validator: (_, value) => {
                      if (value && value.length > 20000) {
                        return Promise.reject(new Error(`${mode === 'import' ? '小说简介' : '核心构思'}字数不能超过20000字（当前 ${value.length} 字）`))
                      }
                      return Promise.resolve()
                    },
                  },
                ]}
                style={{ marginBottom: 0 }}
              >
                <TextArea
                  placeholder={mode === 'import'
                    ? '可补充小说简介或后续想保持的方向；不填写时，系统会根据导入正文整理。'
                    : '描述你的世界观、主角处境、核心冲突、题材钩子或最想写的那股劲...'}
                  className="zen-textarea"
                  autoSize={{ minRows: 6, maxRows: 12 }}
                  showCount={{
                    formatter: ({ count }) => {
                      if (count > 20000) {
                        return <span className="zen-count zen-count-error">已超过20000字限制（当前 {count} 字）</span>
                      }
                      return null
                    },
                  }}
                />
              </Form.Item>
            </div>

            {mode === 'import' ? renderImportPanel() : null}

            <div className="zen-creation-plan">
              <div className="zen-label-row"><span className="zen-label">创作计划</span><Text type="secondary">后续分卷按此计划安排</Text></div>
              <div className="zen-plan-fields">
                <Form.Item name="targetTotalChapters" label="目标总章数" rules={[
                  { required: true, type: 'integer', min: 1, message: '请输入正整数章数' },
                  { validator: (_, value) => {
                    const count = importPreview?.projectedChapterCount || importPreview?.detectedChapterCount || 0
                    return mode === 'import' && value < count
                      ? Promise.reject(new Error(`总章数不能少于导入后的 ${count} 章`)) : Promise.resolve()
                  } },
                ]}>
                  <InputNumber aria-label="目标总章数" min={1} precision={0} addonAfter="章" disabled={loading} />
                </Form.Item>
                <Form.Item name="plannedVolumeCount" label="计划卷数" dependencies={['targetTotalChapters']} rules={[
                  { required: true, type: 'integer', min: 1, message: '请输入正整数卷数' },
                  { validator: (_, value) => value > targetTotalChapters ? Promise.reject(new Error('卷数不能超过总章数')) : Promise.resolve() },
                ]}>
                  <InputNumber aria-label="计划卷数" min={1} max={targetTotalChapters} precision={0} addonAfter="卷" disabled={loading} />
                </Form.Item>
                <Form.Item name="wordsPerChapter" label="单章预计字数" rules={[{ required: true, type: 'integer', min: 1, message: '请输入正整数每章字数' }]}>
                  <InputNumber aria-label="单章预计字数" min={1} precision={0} step={100} addonAfter="字" disabled={loading} />
                </Form.Item>
              </div>
              <Text type="secondary">{mode === 'import' ? `总章数包含已导入章节。${importPreview?.requiresSplitConfirmation ? `超长章节拆分后共 ${importPreview.projectedChapterCount || importPreview.detectedChapterCount} 章。` : ''}` : ''}预计全书 {(targetTotalChapters * wordsPerChapter).toLocaleString()} 字，每卷约 {Math.floor(targetTotalChapters / plannedVolumeCount)}{targetTotalChapters % plannedVolumeCount ? `～${Math.ceil(targetTotalChapters / plannedVolumeCount)}` : ''} 章；后续卷在创作推进时逐卷完善。</Text>
            </div>

            <Button
              type="primary"
              htmlType="submit"
              loading={loading}
              className="zen-submit-btn"
              icon={!loading && (mode === 'import' ? <CheckCircleOutlined /> : <ThunderboltOutlined />)}
            >
              {loading
                ? (mode === 'import' ? '正在导入并规划...' : '正在构建世界...')
                : (mode === 'import' ? '导入并初始化' : '开始创作')}
            </Button>
          </Form>
        </div>

        <div className="zen-hints">
          <div className="zen-hint-item">
            <div className="zen-hint-icon"><BulbOutlined /></div>
            <span>世界观设定</span>
          </div>
          <div className="zen-hint-item">
            <div className="zen-hint-icon"><CompassOutlined /></div>
            <span>剧情结构</span>
          </div>
          <div className="zen-hint-item">
            <div className="zen-hint-icon"><FireOutlined /></div>
            <span>核心冲突</span>
          </div>
        </div>
      </div>
    </div>
  )
}

export default NovelCreateWizard
