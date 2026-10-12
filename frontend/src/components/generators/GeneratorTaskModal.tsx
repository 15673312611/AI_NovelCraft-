import { useEffect, useState, useMemo } from 'react';
import { App as AntdApp, Button, Empty, Form, Input, Modal, Select, Spin, Tooltip, Popconfirm } from 'antd';
import {
  ThunderboltOutlined,
  HistoryOutlined,
  ArrowRightOutlined,
  CloseOutlined,
  DownOutlined,
  UpOutlined,
  SlidersOutlined,
  DeleteOutlined,
  CopyOutlined,
  CheckOutlined,
  CheckCircleFilled,
  FormOutlined
} from '@ant-design/icons';
import type { AiGenerator } from '@/services/aiGeneratorService';
import { creditService, type AIModel } from '@/services/creditService';
import {
  readWorkspaceSessions,
  sessionPreview,
  workspaceId,
  type GeneratorTask,
  type WorkspaceSession
} from '@/utils/generatorWorkspace';
import { buildTaskPrompt, getTaskProfile, type TaskField } from './taskProfiles';
import './GeneratorTaskModal.css';

interface Props {
  open: boolean;
  generator: AiGenerator | null;
  initialTask?: GeneratorTask;
  initialTab?: 'create' | 'history';
  busy?: boolean;
  defaultModel?: string;
  onCancel: () => void;
  onSubmit: (task: GeneratorTask) => void;
  onOpenHistory: (session: WorkspaceSession) => void;
  onDeleteHistory?: (sessionId: string) => void;
}

export default function GeneratorTaskModal({
  open,
  generator,
  initialTask,
  initialTab = 'create',
  busy,
  defaultModel,
  onCancel,
  onSubmit,
  onOpenHistory,
  onDeleteHistory,
}: Props) {
  const { message } = AntdApp.useApp();
  const [form] = Form.useForm();
  const [tab, setTab] = useState<'create' | 'history'>('create');
  const [sessions, setSessions] = useState<WorkspaceSession[]>([]);
  const [models, setModels] = useState<AIModel[]>([]);
  const [loadingModels, setLoadingModels] = useState(false);
  const [model, setModel] = useState<string>();
  const [submitting, setSubmitting] = useState(false);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const profile = useMemo(() => getTaskProfile(generator?.name), [generator?.name]);
  const draftKey = `generator_task_draft_${generator?.id || 'general'}`;

  useEffect(() => {
    if (!open) return;
    setTab(initialTab);
    setSubmitting(false);
    setShowAdvanced(false);

    // 加载当前工具的历史会话
    const allSessions = readWorkspaceSessions();
    const toolSessions = allSessions.filter((session) =>
      generator ? session.generatorId === generator.id : !session.generatorId
    );
    setSessions(toolSessions);

    // 填充草稿与初始值
    let draft: Record<string, string> = {};
    try {
      draft = JSON.parse(localStorage.getItem(draftKey) || '{}');
    } catch {
      // 容错处理
    }
    const defaults = Object.fromEntries(
      profile.fields.filter((field) => field.initial).map((field) => [field.key, field.initial])
    );
    form.resetFields();
    form.setFieldsValue({ ...defaults, ...draft, ...initialTask?.values });

    // 加载可用模型
    let cancelled = false;
    setLoadingModels(true);
    creditService
      .getAvailableModels()
      .then((list) => {
        if (cancelled) return;
        setModels(list);
        const preferred = defaultModel || initialTask?.model || localStorage.getItem('ai_chat_model');
        const found = list.find((item) => String(item.id) === preferred);
        if (found) {
          setModel(String(found.id));
        } else {
          const fallback = list.find((item) => item.isDefault) || list[0];
          setModel(fallback ? String(fallback.id) : undefined);
        }
      })
      .catch(() => {
        if (!cancelled) {
          setModels([]);
          setModel(undefined);
        }
      })
      .finally(() => {
        if (!cancelled) setLoadingModels(false);
      });

    return () => {
      cancelled = true;
    };
  }, [open, generator, initialTask, initialTab, draftKey, profile, defaultModel, form]);

  const saveDraft = (values: Record<string, string>) => {
    try {
      localStorage.setItem(draftKey, JSON.stringify(values));
    } catch {
      // 存储满容错
    }
  };

  const handleFieldOptionClick = (fieldKey: string, optValue: string) => {
    form.setFieldsValue({ [fieldKey]: optValue });
    saveDraft(form.getFieldsValue());
  };

  const submit = async () => {
    if (busy || submitting || !model) return;
    const values = await form.validateFields().catch(() => null);
    if (!values) return;
    setSubmitting(true);
    saveDraft(values);
    try {
      localStorage.setItem('ai_chat_model', model);
    } catch {
      // 存储满容错
    }
    const title = (
      values.idea ||
      values.reference ||
      values.titles ||
      generator?.name ||
      '创作任务'
    )
      .trim()
      .split('\n')[0]
      .slice(0, 34);

    onSubmit({
      id: workspaceId(),
      generatorId: generator?.id,
      generatorName: generator?.name,
      title,
      values,
      model,
      prompt: buildTaskPrompt(generator?.name || '创作助手', values),
    });
  };

  const handleDeleteHistory = (sessionId: string, e?: React.MouseEvent) => {
    e?.stopPropagation();
    if (onDeleteHistory) {
      onDeleteHistory(sessionId);
      setSessions((previous) => previous.filter((item) => item.id !== sessionId));
      return;
    }
    try {
      const all = readWorkspaceSessions().filter((s) => s.id !== sessionId);
      localStorage.setItem('ai_chat_sessions', JSON.stringify(all));
      setSessions((prev) => prev.filter((s) => s.id !== sessionId));
      message.success({ content: '历史记录已删除', icon: <CheckCircleFilled style={{ color: '#2563eb' }} /> });
    } catch {
      message.error('删除失败');
    }
  };

  const handleCopyHistory = async (text: string, id: string, e: React.MouseEvent) => {
    e.stopPropagation();
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(id);
      message.success({ content: '已复制内容', icon: <CheckCircleFilled style={{ color: '#2563eb' }} /> });
      setTimeout(() => setCopiedId(null), 2000);
    } catch {
      message.error('复制失败');
    }
  };

  const normalFields = profile.fields.filter((field) => field.key !== 'extra');
  const extraField = profile.fields.find((field) => field.key === 'extra');

  return (
    <Modal
      open={open}
      onCancel={onCancel}
      width={760}
      footer={null}
      closeIcon={<CloseOutlined className="gt-close-icon" />}
      className="generator-task-modal-v2"
      destroyOnHidden={false}
      centered
    >
      <div className="gt-modal-container">
        {/* Header */}
        <div className="gt-modal-header-v2">
          <div className="gt-header-brand">
            <span className="gt-modal-symbol-v2">
              <ThunderboltOutlined />
            </span>
            <div className="gt-header-info">
              <div className="gt-eyebrow-v2">
                <span className="gt-live-dot" />
                <span>AI CREATIVE WORKSHOP</span>
                {generator?.category && (
                  <span className="gt-category-chip">{generator.category}</span>
                )}
              </div>
              <h2 className="gt-title-v2">{generator?.name || '创作助手'}</h2>
              <p className="gt-lead-v2">{profile.lead}</p>
            </div>
          </div>
        </div>

        {/* Segmented Tab Controls */}
        <div className="gt-tabs-segmented" role="tablist" aria-label="创作任务">
          <button
            type="button"
            role="tab"
            aria-selected={tab === 'create'}
            className={`gt-segmented-tab ${tab === 'create' ? 'is-active' : ''}`}
            onClick={() => setTab('create')}
          >
            <FormOutlined />
            <span>需求配置</span>
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={tab === 'history'}
            className={`gt-segmented-tab ${tab === 'history' ? 'is-active' : ''}`}
            onClick={() => setTab('history')}
          >
            <HistoryOutlined />
            <span>历史结果</span>
            <span className="gt-tab-badge">{sessions.length}</span>
          </button>
        </div>

        {/* Tab Content */}
        {tab === 'history' ? (
          <div className="gt-modal-history-v2">
            <div className="gt-history-banner">
                  <span className="gt-banner-text">当前工具的创作记录，点击即可继续打磨。</span>
            </div>
            {sessions.length ? (
              <div className="gt-history-list-v2">
                {sessions.map((item) => (
                  <div
                    key={item.id}
                    className="gt-history-card-v2"
                    onClick={() => onOpenHistory(item)}
                  >
                    <div className="gt-history-card-top">
                      <strong className="gt-history-card-title">{item.title}</strong>
                      <span className="gt-history-card-time">
                        {new Date(item.updatedAt).toLocaleDateString('zh-CN', {
                          month: 'short',
                          day: 'numeric',
                          hour: '2-digit',
                          minute: '2-digit',
                        })}
                      </span>
                    </div>
                    <p className="gt-history-card-snippet">{sessionPreview(item)}</p>
                    <div className="gt-history-card-footer">
                      <span className="gt-action-link">
                        进入工作区编辑 <ArrowRightOutlined />
                      </span>
                      <div className="gt-history-actions-mini" onClick={(e) => e.stopPropagation()}>
                        <Tooltip title="复制结果">
                          <button
                            type="button"
                            className="gt-mini-btn"
                            onClick={(e) =>
                              handleCopyHistory(
                                item.messages.find((m) => m.role === 'assistant')?.content ||
                                  sessionPreview(item),
                                item.id,
                                e
                              )
                            }
                          >
                            {copiedId === item.id ? <CheckOutlined style={{ color: '#2563eb' }} /> : <CopyOutlined />}
                          </button>
                        </Tooltip>
                        <Popconfirm
                          title="确认删除该历史结果？"
                          onConfirm={(e) => handleDeleteHistory(item.id, e)}
                          okText="删除"
                          cancelText="取消"
                          placement="topRight"
                        >
                          <button type="button" className="gt-mini-btn gt-mini-delete" aria-label="删除历史记录">
                            <DeleteOutlined />
                          </button>
                        </Popconfirm>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            ) : (
              <div className="gt-empty-state">
                <Empty
                  image={Empty.PRESENTED_IMAGE_SIMPLE}
                  description="暂无该工具的历史结果"
                >
                  <Button
                    type="primary"
                    icon={<FormOutlined />}
                    className="gt-empty-action-btn"
                    onClick={() => setTab('create')}
                  >
                    立即填写需求开始生成
                  </Button>
                </Empty>
              </div>
            )}
          </div>
        ) : (
          <div className="gt-form-wrap">
            <Form
              form={form}
              layout="vertical"
              className="gt-task-form-v2"
              onValuesChange={(_, values) => saveDraft(values)}
            >
              <div className="gt-field-grid-v2">
                {normalFields.map((field: TaskField) => {
                  return (
                    <Form.Item
                      key={field.key}
                      label={
                        <div className="gt-form-label-line">
                          <span className="gt-label-text">{field.label}</span>
                          {field.required ? (
                            <span className="gt-badge-required">必填</span>
                          ) : (
                            <span className="gt-badge-optional">选填</span>
                          )}
                        </div>
                      }
                      className={field.multiline ? 'gt-col-span-full' : 'gt-col-span-half'}
                    >
                      {field.multiline ? (
                        <div className="gt-textarea-container">
                          <Form.Item name={field.key} noStyle rules={field.required ? [{ required: true, whitespace: true, message: `请填写${field.label}` }] : []}>
                          <Input.TextArea
                            autoSize={{
                              minRows: field.key === 'idea' || field.key === 'reference' ? 4 : 2,
                              maxRows: 8,
                            }}
                            placeholder={field.placeholder}
                            className="gt-modern-textarea"
                            aria-label={field.label}
                          />
                          </Form.Item>
                        </div>
                      ) : (
                        <div className="gt-input-with-options">
                          <Form.Item name={field.key} noStyle rules={field.required ? [{ required: true, whitespace: true, message: `请填写${field.label}` }] : []}>
                          <Input
                            placeholder={field.placeholder || `请输入${field.label}`}
                            className="gt-modern-input"
                            aria-label={field.label}
                          />
                          </Form.Item>
                          {field.options && field.options.length > 0 && (
                            <div className="gt-chip-selector">
                              <span className="gt-chip-hint">快捷推荐:</span>
                              {field.options.map((opt) => (
                                <button
                                  key={opt}
                                  type="button"
                                  className="gt-chip-btn"
                                  onClick={() => handleFieldOptionClick(field.key, opt)}
                                >
                                  {opt}
                                </button>
                              ))}
                            </div>
                          )}
                        </div>
                      )}
                    </Form.Item>
                  );
                })}
              </div>

              {/* Advanced / Extra Preferences Collapsible */}
              {extraField && (
                <div className="gt-advanced-card">
                  <button
                    type="button"
                    className="gt-advanced-toggle"
                    onClick={() => setShowAdvanced((prev) => !prev)}
                    aria-expanded={showAdvanced}
                    aria-controls="gt-advanced-body"
                  >
                    <span className="gt-advanced-title">
                      <SlidersOutlined style={{ color: '#2563eb' }} />
                      <span>补充偏好与创作要求</span>
                    </span>
                    <span className="gt-advanced-arrow">
                      {showAdvanced ? <UpOutlined /> : <DownOutlined />}
                    </span>
                  </button>
                    <div className="gt-advanced-body" id="gt-advanced-body" hidden={!showAdvanced}>
                      <Form.Item name="extra" style={{ marginBottom: 0 }}>
                        <Input.TextArea
                          autoSize={{ minRows: 2, maxRows: 5 }}
                          placeholder={extraField.placeholder || '可填写特定风格基调、需规避的套路情节等'}
                          className="gt-modern-textarea"
                          aria-label="补充要求"
                        />
                      </Form.Item>
                    </div>
                </div>
              )}
            </Form>

            {/* Footer Toolbar */}
            <div className="gt-modal-footer-v2">
              <div className="gt-model-picker">
                <span className="gt-model-label">
                  <ThunderboltOutlined style={{ color: '#2563eb' }} />
                  <span>创作模型</span>
                </span>
                {loadingModels ? (
                  <Spin size="small" />
                ) : (
                  <Select
                    value={model}
                    onChange={setModel}
                    options={models.map((item) => ({
                      label: item.displayName,
                      value: String(item.id),
                    }))}
                    placeholder="请选择可用模型"
                    aria-label="创作模型"
                    className="gt-model-select"
                    classNames={{ popup: { root: 'gt-model-popup' } }}
                  />
                )}
              </div>

              <div className="gt-footer-cta">
                <Button
                  type="primary"
                  size="large"
                  icon={<ThunderboltOutlined />}
                  loading={submitting}
                  disabled={busy || !model || loadingModels}
                  onClick={() => void submit()}
                  className="gt-submit-btn"
                >
                  {busy ? '正在生成中，请稍候...' : profile.action || '开始生成'}
                </Button>
              </div>
            </div>

            <div className="gt-footer-subtext">
              {!loadingModels && !models.length ? (
                <span className="gt-subtext-warn">暂无可用模型，请联系管理员或前往模型管理配置。</span>
              ) : (
                <span className="gt-subtext-tip">
                  草稿自动保存 · 生成后可继续对话打磨
                </span>
              )}
            </div>
          </div>
        )}
      </div>
    </Modal>
  );
}
