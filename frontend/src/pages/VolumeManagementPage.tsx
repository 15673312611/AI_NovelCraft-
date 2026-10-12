import React, { useState, useEffect, useRef } from 'react';
import { createPortal } from 'react-dom';
import {
  Card, Button, Form, Input, InputNumber, Typography, Space,
  Modal, Tag, Progress,
  Alert, Row, Col,
  FloatButton, notification, App as AntdApp, Tooltip
} from 'antd';
import {
  BookOutlined, PlusOutlined, EditOutlined,
  RobotOutlined,
  BarChartOutlined, BulbOutlined, SettingOutlined, ArrowRightOutlined,
  CheckCircleOutlined, ClockCircleOutlined,
  ReloadOutlined, PlayCircleOutlined, EyeOutlined, InfoCircleOutlined, DownOutlined, StarFilled
} from '@ant-design/icons';
import ReactMarkdown from 'react-markdown';
import remarkBreaks from 'remark-breaks';
import remarkGfm from 'remark-gfm';
import { useParams, useNavigate, useLocation } from 'react-router-dom';
import novelVolumeService, { NovelVolume } from '../services/novelVolumeService';
import novelService, { Novel as NovelModel } from '../services/novelService';
import novelOutlineService, { NovelOutline as OutlineModel } from '../services/novelOutlineService';
import { aiTaskService } from '../services/aiTaskService';
import api from '../services/api';
import creditService, { type AIModel } from '../services/creditService';
import { getPromptTemplateByKey, getWritingStyleTemplates } from '../services/promptTemplateService';
import { checkAIConfig, withAIConfig, AI_CONFIG_ERROR_MESSAGE } from '../utils/aiRequest';
import { formatAIErrorMessage } from '../utils/errorHandler';
import { extractSseEvents } from '../utils/sse';
import NovelOutlineSetup, { type OutlineGenerationInput } from '../components/NovelOutlineSetup';
import './VolumeManagementPage.css';
import './VolumeManagementPage.apple.css';

const { Title, Text } = Typography;
const { TextArea } = Input;
const CURRENT_VOLUME_BLUEPRINT_PROMPT_KEY = 'volume.current_blueprint.v2';
interface LocationState {
  initialIdea?: string;
  autoGenerate?: boolean;
}

interface OutlineStreamMeta {
  outlineId: number;
  basicIdea: string;
  targetChapterCount: number;
  targetWordCount: number;
  createdAt: string;
}

const assertSSEStreamResponse = async (response: Response, action: string) => {
  if (!response.ok) {
    const errorText = await response.text();
    throw new Error(`${action}失败 (${response.status}): ${errorText}`);
  }
  const contentType = response.headers.get('content-type') || '';
  if (!contentType.toLowerCase().includes('text/event-stream')) {
    const body = await response.text();
    const detail = body.replace(/\s+/g, ' ').slice(0, 160);
    throw new Error(`${action}未连接到小说生成服务：服务未返回流式响应。请确认小说后端已启动在 localhost:8080。${detail ? ` 返回内容：${detail}` : ''}`);
  }
  if (!response.body) {
    throw new Error(`${action}失败：浏览器未收到流式响应内容`);
  }
};

type AppleSelectPlacement = 'top' | 'bottom';

interface AppleSelectDropdownPosition {
  top: number;
  left: number;
  width: number;
  maxHeight: number;
  placement: AppleSelectPlacement;
}

const APPLE_SELECT_GAP = 8;
const APPLE_SELECT_MAX_HEIGHT = 280;
const APPLE_SELECT_MIN_HEIGHT = 160;
const APPLE_SELECT_VIEWPORT_PADDING = 16;

const DEFAULT_APPLE_SELECT_POSITION: AppleSelectDropdownPosition = {
  top: 0,
  left: 0,
  width: 0,
  maxHeight: APPLE_SELECT_MAX_HEIGHT,
  placement: 'bottom'
};

const getAppleSelectDropdownPosition = (
  triggerElement: HTMLDivElement | null,
  dropdownElement?: HTMLDivElement | null
): AppleSelectDropdownPosition => {
  if (!triggerElement) {
    return DEFAULT_APPLE_SELECT_POSITION;
  }

  const rect = triggerElement.getBoundingClientRect();
  const viewportWidth = window.innerWidth;
  const viewportHeight = window.innerHeight;
  const dropdownHeight = dropdownElement?.offsetHeight || APPLE_SELECT_MAX_HEIGHT;
  const availableBelow = Math.max(
    viewportHeight - rect.bottom - APPLE_SELECT_GAP - APPLE_SELECT_VIEWPORT_PADDING,
    0
  );
  const availableAbove = Math.max(
    rect.top - APPLE_SELECT_GAP - APPLE_SELECT_VIEWPORT_PADDING,
    0
  );
  const shouldOpenTop =
    availableBelow < Math.min(dropdownHeight, APPLE_SELECT_MIN_HEIGHT) &&
    availableAbove > availableBelow;
  const preferredSpace = shouldOpenTop ? availableAbove : availableBelow;
  const maxHeight = Math.min(
    APPLE_SELECT_MAX_HEIGHT,
    Math.max(preferredSpace, Math.min(dropdownHeight, APPLE_SELECT_MIN_HEIGHT))
  );
  const visibleHeight = Math.min(dropdownHeight, maxHeight);
  const width = Math.min(rect.width, viewportWidth - APPLE_SELECT_VIEWPORT_PADDING * 2);
  const left = Math.min(
    Math.max(rect.left, APPLE_SELECT_VIEWPORT_PADDING),
    viewportWidth - APPLE_SELECT_VIEWPORT_PADDING - width
  );
  let top = shouldOpenTop
    ? rect.top - APPLE_SELECT_GAP - visibleHeight
    : rect.bottom + APPLE_SELECT_GAP;

  top = Math.min(
    Math.max(top, APPLE_SELECT_VIEWPORT_PADDING),
    viewportHeight - APPLE_SELECT_VIEWPORT_PADDING - visibleHeight
  );

  return {
    top,
    left,
    width,
    maxHeight,
    placement: shouldOpenTop ? 'top' : 'bottom'
  };
};

interface OutlineTemplateSelectProps {
  value?: number;
  onChange: (value: number | undefined) => void;
  options: any[];
  loading?: boolean;
  placeholder?: string;
  defaultOptionLabel?: string;
  showDefaultOption?: boolean;
}

const OutlineTemplateSelect: React.FC<OutlineTemplateSelectProps> = ({
  value,
  onChange,
  options,
  loading,
  placeholder = '默认使用系统模板',
  defaultOptionLabel = '默认使用系统模板',
  showDefaultOption = true,
}) => {
  const [isOpen, setIsOpen] = useState(false);
  const [position, setPosition] = useState<AppleSelectDropdownPosition>(DEFAULT_APPLE_SELECT_POSITION);
  const triggerRef = useRef<HTMLDivElement>(null);
  const dropdownRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!isOpen) {
      return;
    }

    let rafId = 0;

    const updatePosition = () => {
      setPosition(getAppleSelectDropdownPosition(triggerRef.current, dropdownRef.current));
    };

    const scheduleUpdate = () => {
      window.cancelAnimationFrame(rafId);
      rafId = window.requestAnimationFrame(updatePosition);
    };

    scheduleUpdate();
    window.addEventListener('resize', scheduleUpdate);
    window.addEventListener('scroll', scheduleUpdate, true);

    const handleClickOutside = (e: MouseEvent) => {
      if (
        triggerRef.current && 
        !triggerRef.current.contains(e.target as Node) &&
        dropdownRef.current &&
        !dropdownRef.current.contains(e.target as Node)
      ) {
        setIsOpen(false);
      }
    };

    document.addEventListener('mousedown', handleClickOutside);

    return () => {
      window.cancelAnimationFrame(rafId);
      window.removeEventListener('resize', scheduleUpdate);
      window.removeEventListener('scroll', scheduleUpdate, true);
      document.removeEventListener('mousedown', handleClickOutside);
    };
  }, [isOpen]);

  const handleToggle = () => {
    if (!loading) {
      if (!isOpen) {
        setPosition(getAppleSelectDropdownPosition(triggerRef.current, dropdownRef.current));
      }
      setIsOpen(!isOpen);
    }
  };

  const selectedOption = options.find(o => o.id === value);

  return (
    <div className="apple-select">
      <div 
        ref={triggerRef}
        className={`apple-select-trigger ${isOpen ? 'open' : ''}`}
        onClick={handleToggle}
      >
        {selectedOption ? (
          <span className="apple-select-value">{selectedOption.name}</span>
        ) : (
          <span className="apple-select-placeholder">
            {loading ? '加载中...' : placeholder}
          </span>
        )}
        <DownOutlined className="apple-select-arrow" />
      </div>

      {isOpen && createPortal(
        <div 
          ref={dropdownRef}
          className="apple-select-dropdown-portal"
          style={{ 
            top: position.top, 
            left: position.left, 
            width: position.width,
            maxHeight: position.maxHeight,
            transformOrigin: position.placement === 'top' ? 'bottom center' : 'top center'
          }}
        >
          {showDefaultOption && <div
              className={`apple-select-option ${!value ? 'selected' : ''}`}
              onClick={() => {
                onChange(undefined);
                setIsOpen(false);
              }}
            >
               <span className="apple-select-option-name">{defaultOptionLabel}</span>
            </div>}
          {options.map((option) => (
            <div
              key={option.id}
              className={`apple-select-option ${value === option.id ? 'selected' : ''}`}
              onClick={() => {
                onChange(option.id);
                setIsOpen(false);
              }}
            >
              {option.isDefault && <StarFilled className="apple-select-option-star" />}
              <span className="apple-select-option-name">{option.name}</span>
              {option.description && (
                <span className="apple-select-option-desc">{option.description}</span>
              )}
            </div>
          ))}
        </div>,
        document.body
      )}
    </div>
  );
};

interface AIModelSelectProps {
  value?: string;
  onChange: (value: string) => void;
  options: AIModel[];
  loading?: boolean;
}

const AIModelSelect: React.FC<AIModelSelectProps> = ({ value, onChange, options, loading }) => {
  const [isOpen, setIsOpen] = useState(false);
  const [position, setPosition] = useState<AppleSelectDropdownPosition>(DEFAULT_APPLE_SELECT_POSITION);
  const triggerRef = useRef<HTMLDivElement>(null);
  const dropdownRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!isOpen) {
      return;
    }

    let rafId = 0;

    const updatePosition = () => {
      setPosition(getAppleSelectDropdownPosition(triggerRef.current, dropdownRef.current));
    };

    const scheduleUpdate = () => {
      window.cancelAnimationFrame(rafId);
      rafId = window.requestAnimationFrame(updatePosition);
    };

    scheduleUpdate();
    window.addEventListener('resize', scheduleUpdate);
    window.addEventListener('scroll', scheduleUpdate, true);

    const handleClickOutside = (e: MouseEvent) => {
      if (
        triggerRef.current &&
        !triggerRef.current.contains(e.target as Node) &&
        dropdownRef.current &&
        !dropdownRef.current.contains(e.target as Node)
      ) {
        setIsOpen(false);
      }
    };

    document.addEventListener('mousedown', handleClickOutside);

    return () => {
      window.cancelAnimationFrame(rafId);
      window.removeEventListener('resize', scheduleUpdate);
      window.removeEventListener('scroll', scheduleUpdate, true);
      document.removeEventListener('mousedown', handleClickOutside);
    };
  }, [isOpen]);

  const handleToggle = () => {
    if (loading || options.length === 0) {
      return;
    }

    if (!isOpen) {
      setPosition(getAppleSelectDropdownPosition(triggerRef.current, dropdownRef.current));
    }

    setIsOpen(!isOpen);
  };

  const selectedOption = options.find((option) => String(option.id) === value);

  return (
    <div className="apple-select">
      <div
        ref={triggerRef}
        className={`apple-select-trigger ${isOpen ? 'open' : ''}`}
        onClick={handleToggle}
      >
        {selectedOption ? (
          <span className="apple-select-value">{selectedOption.displayName}</span>
        ) : (
          <span className="apple-select-placeholder">
            {loading ? '加载中...' : options.length > 0 ? '请选择模型' : '暂无可用模型'}
          </span>
        )}
        <DownOutlined className="apple-select-arrow" />
      </div>

      {isOpen && createPortal(
        <div
          ref={dropdownRef}
          className="apple-select-dropdown-portal"
          style={{
            top: position.top,
            left: position.left,
            width: position.width,
            maxHeight: position.maxHeight,
            transformOrigin: position.placement === 'top' ? 'bottom center' : 'top center'
          }}
        >
          {options.map((option) => (
            <div
              key={option.id}
              className={`apple-select-option ${value === String(option.id) ? 'selected' : ''}`}
              onClick={() => {
                onChange(String(option.id));
                setIsOpen(false);
              }}
            >
              {option.isDefault && <StarFilled className="apple-select-option-star" />}
              <span className="apple-select-option-name">{option.displayName}</span>
              {option.description && (
                <span className="apple-select-option-desc">
                  {option.description}
                </span>
              )}
            </div>
          ))}
        </div>,
        document.body
      )}
    </div>
  );
};

const VolumeManagementPage: React.FC = () => {
  const { message } = AntdApp.useApp();
  const [novel, setNovel] = useState<NovelModel | null>(null);
  const [volumes, setVolumes] = useState<NovelVolume[]>([]);
  const [loading, setLoading] = useState(false);
  const [currentStep, setCurrentStep] = useState(0);

  // 大纲状态
  const [confirmedSuperOutline, setConfirmedSuperOutline] = useState<OutlineModel | null>(null);
  const [hasSuperOutline, setHasSuperOutline] = useState(false);
  const [currentSuperOutline, setCurrentSuperOutline] = useState<OutlineModel | null>(null);

  // 任务状态管理
  const [taskProgress, setTaskProgress] = useState<{percentage: number, message: string} | null>(null);
  const [currentTaskId, setCurrentTaskId] = useState<number | null>(null);
  const [stopPolling, setStopPolling] = useState<(() => void) | null>(null);
  const [isGenerating, setIsGenerating] = useState(false);

  // 大纲操作状态
  const [outlineForm] = Form.useForm();
  const [isGeneratingOutline, setIsGeneratingOutline] = useState(false);
  const [isConfirmingOutline, setIsConfirmingOutline] = useState(false);
  const [isEditingOutline, setIsEditingOutline] = useState(false);
  const [editedOutlineContent, setEditedOutlineContent] = useState('');
  const [currentVolumePreview, setCurrentVolumePreview] = useState('');
  const [currentVolumeRequirement, setCurrentVolumeRequirement] = useState('');
  const [isGeneratingCurrentVolumePreview, setIsGeneratingCurrentVolumePreview] = useState(false);
  const [isConfirmingCurrentVolumePreview, setIsConfirmingCurrentVolumePreview] = useState(false);
  const [confirmedBlueprintVolumeId, setConfirmedBlueprintVolumeId] = useState<number | null>(null);

  // 卷操作状态
  const [taskStops] = useState<Record<string, () => void>>({});
  
  // 重新生成卷状态
  const [isRegeneratingVolumes, setIsRegeneratingVolumes] = useState(false);
  const [regenerateProgress, setRegenerateProgress] = useState<{ percentage: number, message: string } | null>(null);
  const [fakeProgress, setFakeProgress] = useState(0); // 假进度条

  // 弹窗状态
  const [generateModalVisible, setGenerateModalVisible] = useState(false);
  const [detailModalVisible, setDetailModalVisible] = useState(false);
  const [selectedVolume, setSelectedVolume] = useState<NovelVolume | null>(null);
  const [volumeEditModalVisible, setVolumeEditModalVisible] = useState(false);
  const [isSavingVolume, setIsSavingVolume] = useState(false);
  const [quickStartVisible, setQuickStartVisible] = useState(false);
  const [settingsOnly, setSettingsOnly] = useState(false);
  const [outlineGenerationVisible, setOutlineGenerationVisible] = useState(false);
  const [generateForm] = Form.useForm();
  const [volumeEditForm] = Form.useForm();
  const [hasShownQuickStart, setHasShownQuickStart] = useState(false); // 标记是否已显示过弹窗

  // 总字数动态计算状态
  const [totalWords, setTotalWords] = useState(600000); // 默认 300章 × 2000字 (快速开始弹窗)
  const [totalWordsGenerate, setTotalWordsGenerate] = useState(600000); // 默认 300章 × 2000字 (生成大纲弹窗)

  // 模板选择状态
  const [outlineTemplates, setOutlineTemplates] = useState<any[]>([]);
  const [loadingTemplates, setLoadingTemplates] = useState(false);
  const [selectedTemplateId, setSelectedTemplateId] = useState<number | undefined>(undefined);
  const [volumeTemplates, setVolumeTemplates] = useState<any[]>([]);
  const [loadingVolumeTemplates, setLoadingVolumeTemplates] = useState(false);
  const [selectedVolumeTemplateId, setSelectedVolumeTemplateId] = useState<number | undefined>(undefined);
  const [selectedVolumeId, setSelectedVolumeId] = useState(0);
  const [selectedVolumeNumber, setSelectedVolumeNumber] = useState(1);
  const [availableModels, setAvailableModels] = useState<AIModel[]>([]);
  const [loadingModels, setLoadingModels] = useState(false);
  const [selectedOutlineModel, setSelectedOutlineModel] = useState('');

  const { novelId } = useParams<{ novelId: string }>();
  const navigate = useNavigate();
  const location = useLocation();
  const currentTaskIdRef = useRef<number | null>(null);
  const outlineStreamTextRef = useRef('');
  const outlineStreamFrameRef = useRef<number | null>(null);
  const outlineStreamMetaRef = useRef<OutlineStreamMeta | null>(null);
  const isRegeneratingRef = useRef(false); // 重新生成卷的真实状态（供 setTimeout 闭包读取，避免过期闭包恒为 false）
  const fakeProgressRef = useRef(0); // 假进度条（供闭包读取真实值）
  const isMountedRef = useRef(true); // 组件是否仍挂载（轮询完成后的导航/ setState 守卫）
  const volumePollIntervalRef = useRef<ReturnType<typeof setInterval> | null>(null); // 蓝图轮询 interval，卸载时兜底清理
  const outlineGenerateAbortRef = useRef<AbortController | null>(null); // 大纲生成流的中止控制器

  // 组件卸载时：标记已卸载、清理轮询 interval、中止进行中的大纲生成流
  useEffect(() => {
    isMountedRef.current = true;
    return () => {
      isMountedRef.current = false;
      if (volumePollIntervalRef.current) {
        clearInterval(volumePollIntervalRef.current);
        volumePollIntervalRef.current = null;
      }
      outlineGenerateAbortRef.current?.abort();
    };
  }, []);

  const cancelOutlineStreamFrame = React.useCallback(() => {
    if (outlineStreamFrameRef.current !== null) {
      window.cancelAnimationFrame(outlineStreamFrameRef.current);
      outlineStreamFrameRef.current = null;
    }
  }, []);

  const flushOutlineStreamState = React.useCallback(() => {
    outlineStreamFrameRef.current = null;
    const meta = outlineStreamMetaRef.current;
    if (!meta) {
      return;
    }

    const streamedText = outlineStreamTextRef.current;
    setCurrentSuperOutline((previous) => ({
      ...(previous as any),
      id: meta.outlineId || (previous as any)?.id || 0,
      novelId: novelId as any,
      basicIdea: meta.basicIdea || (previous as any)?.basicIdea || '',
      coreTheme: (previous as any)?.coreTheme || '',
      mainCharacters: (previous as any)?.mainCharacters || '',
      plotStructure: streamedText,
      worldSetting: (previous as any)?.worldSetting || '',
      keyElements: (previous as any)?.keyElements || '',
      conflictTypes: (previous as any)?.conflictTypes || '',
      targetChapterCount: meta.targetChapterCount,
      targetWordCount: meta.targetWordCount,
      status: 'DRAFT',
      feedbackHistory: (previous as any)?.feedbackHistory || '',
      revisionCount: (previous as any)?.revisionCount || 0,
      createdAt: (previous as any)?.createdAt || meta.createdAt,
      updatedAt: new Date().toISOString(),
    } as any));
  }, [novelId]);

  const scheduleOutlineStreamFlush = React.useCallback(() => {
    if (outlineStreamFrameRef.current !== null) {
      return;
    }

    outlineStreamFrameRef.current = window.requestAnimationFrame(() => {
      flushOutlineStreamState();
    });
  }, [flushOutlineStreamState]);

  const prepareOutlineStream = React.useCallback((meta: OutlineStreamMeta) => {
    cancelOutlineStreamFrame();
    outlineStreamTextRef.current = '';
    outlineStreamMetaRef.current = meta;
  }, [cancelOutlineStreamFrame]);

  const updateOutlineStreamMeta = React.useCallback((patch: Partial<OutlineStreamMeta>) => {
    if (!outlineStreamMetaRef.current) {
      return;
    }

    outlineStreamMetaRef.current = {
      ...outlineStreamMetaRef.current,
      ...patch,
    };
  }, []);

  const appendOutlineStreamChunk = React.useCallback((chunk: string) => {
    outlineStreamTextRef.current += chunk;
    scheduleOutlineStreamFlush();
  }, [scheduleOutlineStreamFlush]);

  const finalizeOutlineStream = React.useCallback(() => {
    cancelOutlineStreamFrame();
    flushOutlineStreamState();
  }, [cancelOutlineStreamFrame, flushOutlineStreamState]);

  const readGenerationParams = () => {
    if (!novelId) {
      return {};
    }

    try {
      const paramsStr = localStorage.getItem(`novel_${novelId}_generation_params`);
      return paramsStr ? JSON.parse(paramsStr) : {};
    } catch (error) {
      console.warn('读取生成参数失败，使用默认值', error);
      return {};
    }
  };

  const saveGenerationParams = (patch: Record<string, any>) => {
    if (!novelId) {
      return;
    }

    try {
      const current = readGenerationParams();
      const next = { ...current, ...patch };
      localStorage.setItem(`novel_${novelId}_generation_params`, JSON.stringify(next));
    } catch (error) {
      console.warn('保存生成参数失败', error);
    }
  };

  const getBlueprintVolumeSelection = (params: any = readGenerationParams()) => {
    const savedVolumeId = Number(params?.currentVolumeId || 0);
    const savedVolumeNumber = Number(params?.currentVolumeNumber || 0);
    const formVolumeId = Number(outlineForm.getFieldValue('currentVolumeId') || 0);
    const preferredVolumeId = formVolumeId || selectedVolumeId || savedVolumeId;
    const volume = volumes.find((item) => Number(item.id) === preferredVolumeId)
      || volumes.find((item) => Number(item.volumeNumber) === selectedVolumeNumber)
      || volumes.find((item) => Number(item.volumeNumber) === savedVolumeNumber)
      || volumes.find((item) => Number(item.volumeNumber) === 1)
      || volumes[0];
    const volumeNumber = Number(volume?.volumeNumber || Number(outlineForm.getFieldValue('currentVolumeNumber')) || savedVolumeNumber || selectedVolumeNumber || 1);

    return {
      id: Number(volume?.id || 0),
      number: Number.isFinite(volumeNumber) && volumeNumber > 0 ? volumeNumber : 1,
      volume,
    };
  };

  const volumeSelectionOptions = volumes.length > 0
    ? [...volumes]
        .sort((a, b) => {
          const numberDiff = Number(a.volumeNumber || 0) - Number(b.volumeNumber || 0);
          if (numberDiff !== 0) return numberDiff;
          return Number(a.chapterStart || 0) - Number(b.chapterStart || 0);
        })
        .map((volume) => ({
          id: Number(volume.id),
          name: `第${volume.volumeNumber || 1}卷${volume.title ? `：${volume.title}` : ''}`,
          description: volume.chapterStart > 0 && volume.chapterEnd >= volume.chapterStart
            ? `第${volume.chapterStart}-${volume.chapterEnd}章`
            : '卷蓝图待完善',
        }))
    : [{
        id: 0,
        name: '第1卷（首卷）',
        description: '尚未生成卷蓝图',
      }];

  const streamCurrentVolumeBlueprint = async (requirement = '', options?: {
    model?: string;
    promptTemplateId?: number;
    regenerationMode?: 'fresh' | 'refine';
    currentVolumeId?: number;
    currentVolumeNumber?: number;
  }) => {
    if (!novelId) return;
    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE);
      return false;
    }

    setIsGeneratingCurrentVolumePreview(true);
    setConfirmedBlueprintVolumeId(null);
    setCurrentVolumePreview('');
    try {
      const response = await fetch(`/api/volumes/${novelId}/current-blueprint-stream`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Accept: 'text/event-stream',
          'Cache-Control': 'no-cache',
          ...(localStorage.getItem('token') ? { Authorization: `Bearer ${localStorage.getItem('token')}` } : {})
        },
        body: JSON.stringify(withAIConfig({
          userRequirement: requirement,
          promptTemplateId: options?.promptTemplateId,
          regenerationMode: options?.regenerationMode || 'fresh',
          currentVolumeId: options?.currentVolumeId,
          currentVolumeNumber: options?.currentVolumeNumber,
        }, { model: options?.model || selectedOutlineModel }))
      });
      await assertSSEStreamResponse(response, '生成当前卷蓝图');

      const responseBody = response.body;
      if (!responseBody) {
        throw new Error('生成当前卷蓝图失败：浏览器未收到流式响应内容');
      }
      const reader = responseBody.getReader();
      const decoder = new TextDecoder('utf-8');
      let buffer = '';
      let generatedBlueprint = '';
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        const parsed = extractSseEvents(buffer);
        buffer = parsed.remaining;
        for (const event of parsed.events) {
          if (event.event === 'chunk') {
            generatedBlueprint += event.data;
            setCurrentVolumePreview(generatedBlueprint);
          } else if (event.event === 'error') {
            throw new Error(event.data || '生成当前卷蓝图失败');
          }
        }
      }
      if (!generatedBlueprint.trim()) {
        throw new Error(`生成的第${options?.currentVolumeNumber || 1}卷蓝图为空`);
      }
      return await persistCurrentVolumeBlueprint(generatedBlueprint, options?.model, options);
    } catch (error: any) {
      message.error(formatAIErrorMessage(error));
      return false;
    } finally {
      setIsGeneratingCurrentVolumePreview(false);
    }
  };

  const persistCurrentVolumeBlueprint = async (
    blueprint: string,
    model?: string,
    options?: { currentVolumeId?: number; currentVolumeNumber?: number }
  ) => {
    if (!novelId || !blueprint.trim()) {
      message.warning(`请先生成第${options?.currentVolumeNumber || 1}卷蓝图`);
      return false;
    }

    setIsConfirmingCurrentVolumePreview(true);
    try {
      const volume: any = await api.post(
        `/volumes/${novelId}/confirm-current-blueprint`,
        withAIConfig({
          blueprint,
          currentVolumeId: options?.currentVolumeId,
          currentVolumeNumber: options?.currentVolumeNumber,
        }, { model: model || selectedOutlineModel })
      );
      const volumeId = Number(volume?.id ?? volume?.data?.id);
      if (!Number.isFinite(volumeId) || volumeId <= 0) {
        throw new Error(`第${options?.currentVolumeNumber || 1}卷保存成功，但未返回卷ID`);
      }
      setConfirmedBlueprintVolumeId(volumeId);
      void loadVolumes();
      message.success(`第${options?.currentVolumeNumber || 1}卷蓝图已保存，可以开始创作`);
      return true;
    } catch (error: any) {
      message.error(formatAIErrorMessage(error));
      return false;
    } finally {
      setIsConfirmingCurrentVolumePreview(false);
    }
  };

  useEffect(() => {
    return () => {
      cancelOutlineStreamFrame();
    };
  }, [cancelOutlineStreamFrame]);

  const pickOutlineModel = (models: AIModel[], preferredModel?: string) => {
    if (!Array.isArray(models) || models.length === 0) {
      return '';
    }

    if (preferredModel && models.some((model) => String(model.id) === preferredModel)) {
      return preferredModel;
    }

    const savedParams: any = readGenerationParams();
    const savedModel = savedParams.model || savedParams.modelId;
    if (savedModel && models.some((model) => String(model.id) === savedModel)) {
      return savedModel;
    }

    const defaultModel = models.find((model) => model.isDefault);
    return defaultModel ? String(defaultModel.id) : String(models[0].id);
  };

  const selectedOutlineModelInfo = availableModels.find((model) => String(model.id) === selectedOutlineModel);
  const selectedVolumeTemplate = volumeTemplates.find((template: any) => template?.id === selectedVolumeTemplateId);

  const getSelectedVolumeTemplateId = () => {
    const savedParams: any = readGenerationParams();
    const selectedId = [
      selectedVolumeTemplateId,
      outlineForm.getFieldValue('volumeTemplateId'),
      savedParams.volumeTemplateId
    ]
      .map((id) => {
        const parsedId = Number(id);
        return Number.isFinite(parsedId) && parsedId > 0 ? parsedId : undefined;
      })
      .find((id) => id !== undefined && volumeTemplates.some((template: any) => Number(template.id) === id));

    return selectedId;
  };




  useEffect(() => {
    if (novelId) {
      // 初始化状态恢复
      const initializeState = async () => {
        console.log('[初始化] 开始恢复状态...');

        // 先加载数据
        await Promise.all([
          loadNovelInfo(),
          loadVolumes(),
          checkSuperOutline()
        ]);

        console.log('[初始化] 数据加载完成，开始恢复步骤状态');

        // 优先从后端获取状态
        const backendStep = await fetchCreationStageFromBackend();
        if (backendStep !== null) {
          console.log('[初始化] 使用后端状态:', backendStep);
          setCurrentStep(backendStep);
          saveCreationState(backendStep);
        } else {
          // 后端获取失败时，尝试从本地存储恢复
          const restoredStep = restoreCreationState();
          console.log('[初始化] 使用本地存储状态:', restoredStep);
          if (restoredStep !== currentStep) {
            setCurrentStep(restoredStep);
          }
        }

        // 检查是否正在生成当前卷蓝图（用于刷新后恢复轮询）
        const generatingMark = localStorage.getItem(`novel_${novelId}_generating_volumes`);
        const hasStoredVolumeTask = aiTaskService.getStoredTasks().some(task =>
          task.novelId === Number(novelId) && task.type === 'VOLUME_GENERATION'
        );
        if (generatingMark) {
          const startTime = parseInt(generatingMark);
          const elapsedMinutes = (Date.now() - startTime) / 1000 / 60;

          if (elapsedMinutes < 5) {
            if (hasStoredVolumeTask) {
              console.log('[恢复轮询] 检测到已存储的当前卷蓝图任务，交由任务恢复逻辑处理');
            } else {
              // 5分钟内，认为还在生成，恢复轮询
              console.log('[恢复轮询] 检测到正在生成当前卷蓝图，恢复轮询...');
              setTimeout(() => {
                pollForVolumeGeneration().catch(err => {
                  console.error('[恢复轮询] 轮询失败:', err);
                });
              }, 1000);
            }
          } else {
            // 超过5分钟，可能已经失败或完成，清除标记
            console.log('[恢复轮询] 生成时间过长，清除标记');
            localStorage.removeItem(`novel_${novelId}_generating_volumes`);
          }
        }

        // 恢复任务
        recoverTasks();
      };

      initializeState();
    }
  }, [novelId]);

  useEffect(() => {
    const loadAvailableModels = async () => {
      setLoadingModels(true);
      try {
        const models = await creditService.getAvailableModels();
        setAvailableModels(models);
        setSelectedOutlineModel((currentModel) => pickOutlineModel(models, currentModel));
      } catch (error) {
        console.error('加载模型列表失败:', error);
      } finally {
        setLoadingModels(false);
      }
    };

    loadAvailableModels();
  }, [novelId]);

  // 处理弹出配置弹窗：只在特定情况下弹出
  useEffect(() => {
    const state = location.state as LocationState;
    
    // 核心判断：只有从创建页面跳转来的才弹窗
    // 且必须没有大纲、没有正在生成、还没显示过弹窗
    const isFromCreate = !!state?.initialIdea;
    const shouldShowModal = isFromCreate && 
                           novel && 
                           !confirmedSuperOutline && 
                           !hasSuperOutline &&
                           !isGeneratingOutline && 
                           !hasShownQuickStart;
    
    console.log('[弹窗检查]', {
      isFromCreate,
      hasNovel: !!novel,
      hasConfirmedOutline: !!confirmedSuperOutline,
      hasSuperOutline,
      isGeneratingOutline,
      hasShownQuickStart,
      shouldShowModal
    });
    
    if (shouldShowModal) {
      console.log('[自动弹窗] 从创建页面跳转，弹出配置弹窗');
      
      // 填充表单
      outlineForm.setFieldsValue({
        basicIdea: state.initialIdea,
        targetChapters: 300,
        wordsPerChapter: 2000,
        targetWords: 300 * 2000, // 自动计算：300章 × 2000字/章 = 600000字
        volumeCount: 1,
        currentVolumeId: 0,
        currentVolumeNumber: 1
      });
      
      // 标记已显示过弹窗（本次会话）
      setHasShownQuickStart(true);
      
      // 清除 location.state
      window.history.replaceState({}, document.title);
    }
  }, [novel, confirmedSuperOutline, hasSuperOutline, isGeneratingOutline, hasShownQuickStart, location, selectedOutlineModel]);

  // 组件卸载时停止轮询
  useEffect(() => {
    return () => {
      if (stopPolling) {
        stopPolling();
      }
    };
  }, [stopPolling]);

  // 多任务清理
  useEffect(() => {
    return () => {
      Object.values(taskStops).forEach(stop => {
        try { stop && stop(); } catch {}
      });
    };
  }, [taskStops]);

  const loadNovelInfo = async () => {
    if (!novelId) return;

    try {
      console.log('开始加载小说信息, novelId:', novelId);
      const novelData = await novelService.getById(novelId);
      console.log('小说信息加载成功:', novelData);
      setNovel(novelData);
    } catch (error: any) {
      console.error('加载小说信息失败:', error);
      message.error(error?.message || '加载小说信息失败');
    }
  };

  const loadVolumes = async () => {
    if (!novelId) return;

    setLoading(true);
    try {
      const volumesList = await novelVolumeService.getVolumesByNovelId(novelId);
      console.log('[loadVolumes] 成功加载卷列表，数量:', volumesList.length);
      setVolumes(volumesList);
      const savedParams: any = readGenerationParams();
      const savedVolumeId = Number(savedParams.currentVolumeId || 0);
      const savedVolumeNumber = Number(savedParams.currentVolumeNumber || 0);
      const firstVolume = volumesList.find((volume) => Number(volume.volumeNumber) === 1);
      const selectedVolume = volumesList.find((volume) => Number(volume.id) === savedVolumeId)
        || volumesList.find((volume) => Number(volume.volumeNumber) === savedVolumeNumber)
        || firstVolume
        || volumesList[0];
      const selectedId = Number(selectedVolume?.id || 0);
      const selectedNumber = Number(selectedVolume?.volumeNumber || 1);
      setSelectedVolumeId((currentId) => {
        const currentVolume = volumesList.find((volume) => Number(volume.id) === currentId);
        return currentVolume ? currentId : selectedId;
      });
      setSelectedVolumeNumber((currentNumber) => {
        const currentVolume = volumesList.find((volume) => Number(volume.volumeNumber) === currentNumber);
        return currentVolume ? currentNumber : selectedNumber;
      });
      if (selectedVolume?.id) {
        setConfirmedBlueprintVolumeId(Number(selectedVolume.id));
        setCurrentVolumePreview(selectedVolume.contentOutline || '');
      }

      // 改进的状态计算逻辑
      // 0 确认大纲 -> 1 生成卷和详细大纲 -> 2 开始写作
      const hasVolumes = volumesList.length > 0;
      const anyPlanned = volumesList.some(v => v.status === 'PLANNED');
      const anyInProgress = volumesList.some(v => v.status === 'IN_PROGRESS');
      const anyCompleted = volumesList.some(v => v.status === 'COMPLETED');
      const anyHasDetailedOutline = volumesList.some(v => v.contentOutline && v.contentOutline.length > 100);

      console.log('[loadVolumes] 卷状态分析:', {
        hasVolumes,
        anyPlanned,
        anyInProgress,
        anyCompleted,
        anyHasDetailedOutline,
        volumesCount: volumesList.length,
        volumes: volumesList.map(v => ({ id: v.id, status: v.status, hasOutline: !!(v.contentOutline && v.contentOutline.length > 100) }))
      });

      console.log('卷加载完成，等待小说数据和大纲数据后统一更新步骤');

      // 注意：不在这里自动切换步骤，由 updateProcessStep 统一处理
      // 避免与状态恢复逻辑冲突
    } catch (error: any) {
      console.error('加载卷列表失败:', error);
      message.error(error?.message || '加载卷列表失败');
    } finally {
      setLoading(false);
    }
  };

const checkSuperOutline = async () => {
    if (!novelId) return;

    console.log('checkSuperOutline 被调用，novelId:', novelId);

    try {
      const outline = await novelOutlineService.getOutlineByNovelId(novelId);
      console.log('获取到的大纲:', outline);

      // 检查大纲内容：优先检查 plotStructure，然后检查 outline 字段
      const outlineContent = (outline as any)?.plotStructure || (outline as any)?.outline;
      const hasOutline = !!(outline && outlineContent && outlineContent.trim());
      
      console.log('大纲内容检查:', {
        hasOutline,
        plotStructure: (outline as any)?.plotStructure?.substring(0, 100),
        outline: (outline as any)?.outline?.substring(0, 100)
      });
      
      if (hasOutline) {
        // 如果需要显示内容，将后端返回的大纲文本映射到 UI 期望的字段
        setHasSuperOutline(true);
        setCurrentSuperOutline({
          ...(outline as any),
          plotStructure: outlineContent
        } as any);

        // 重要：只有当status为CONFIRMED时，才设置为已确认状态
        const isConfirmed = (outline as any).status === 'CONFIRMED';
        if (isConfirmed) {
        setConfirmedSuperOutline({
          novelId: Number(novelId),
          outline: (outline as any).outline
        } as any);
          console.log('已检测到已确认的大纲');
        } else {
          setConfirmedSuperOutline(null);
          console.log('已检测到草稿大纲（未确认），用户可以查看、重新生成或确认');
        }
      } else {
        console.log('未找到大纲');
        setConfirmedSuperOutline(null);
        setHasSuperOutline(false);
        setCurrentSuperOutline(null);
      }
    } catch (error: any) {
      console.error('检查超级大纲状态失败:', error);
      setConfirmedSuperOutline(null);
      setHasSuperOutline(false);
      setCurrentSuperOutline(null);
    }
  };

  // 加载当前小说大纲
  const loadSuperOutlines = async () => {
    if (!novelId) return;

    try {
      const outline = await novelOutlineService.getOutlineByNovelId(novelId);
      const hasOutline = !!(outline && typeof (outline as any).outline === 'string' && (outline as any).outline.trim());
      if (hasOutline) {
        setCurrentSuperOutline({
          ...(outline as any),
          plotStructure: (outline as any).outline
        } as any);
      } else {
        setCurrentSuperOutline(null);
      }
    } catch (error: any) {
      console.warn('加载大纲失败');
      setCurrentSuperOutline(null);
    }
  };

  const isConfirmedOutlineVolumeTask = (task: any) => {
    const rawParams = task?.parameters;
    if (!rawParams || typeof rawParams !== 'string') {
      return false;
    }

    try {
      const parsed = JSON.parse(rawParams);
      return parsed?.operationType === 'GENERATE_VOLUMES_FROM_CONFIRMED_OUTLINE';
    } catch {
      return false;
    }
  };

  const extractTaskId = (response: any): number | null => {
    const candidate = response?.taskId ?? response?.data?.taskId ?? response?.data?.data?.taskId;
    const taskId = Number(candidate);
    return Number.isFinite(taskId) && taskId > 0 ? taskId : null;
  };

  const rememberVolumeGenerationTask = (taskId: number) => {
    if (!novelId) return;

    currentTaskIdRef.current = taskId;
    setCurrentTaskId(taskId);
    setIsGenerating(true);
    aiTaskService.storeTask(taskId, 'VOLUME_GENERATION', Number(novelId));
  };

  const clearVolumeGenerationTracking = (taskId?: number | null) => {
    const targetTaskId = taskId ?? currentTaskIdRef.current;

    if (novelId) {
      localStorage.removeItem(`novel_${novelId}_generating_volumes`);
    }

    if (targetTaskId) {
      aiTaskService.removeStoredTask(targetTaskId);
    }

    currentTaskIdRef.current = null;
    setCurrentTaskId(null);
    setIsGenerating(false);
    setIsConfirmingOutline(false);
  };

  const findLatestVolumeGenerationTaskId = async (): Promise<number | null> => {
    if (!novelId) return null;

    try {
      const tasksResponse = await aiTaskService.getAITasks(
        0,
        20,
        undefined,
        undefined,
        parseInt(novelId)
      );
      const tasks = tasksResponse?.content || [];
      const latestTask = tasks
        .filter((task: any) => isConfirmedOutlineVolumeTask(task))
        .sort((a: any, b: any) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime())[0];

      return extractTaskId(latestTask);
    } catch (error) {
      console.warn('[任务恢复] 查询最新当前卷蓝图任务失败:', error);
      return null;
    }
  };


  // 页面刷新后恢复任务
  const recoverTasks = async () => {
    const storedTasks = aiTaskService.getStoredTasks();
    const novelIdNum = parseInt(novelId!);

    // 查找当前小说的进行中任务（支持超级大纲生成、当前卷蓝图生成和卷大纲生成）
    const relevantTask = storedTasks.find(task =>
      task.novelId === novelIdNum &&
      (task.type === 'SUPER_OUTLINE_GENERATION' || task.type === 'VOLUME_GENERATION' || task.type === 'VOLUME_OUTLINE')
    );

    if (relevantTask) {
      try {
        const taskDetail = await aiTaskService.getAITaskById(relevantTask.taskId);

        if (taskDetail.status === 'RUNNING' || taskDetail.status === 'PENDING') {
          // 恢复任务轮询
          if (relevantTask.type === 'VOLUME_GENERATION') {
            currentTaskIdRef.current = relevantTask.taskId;
          }
          setCurrentTaskId(relevantTask.taskId);
          setIsGenerating(true);

          const taskTypeText = relevantTask.type === 'SUPER_OUTLINE_GENERATION' ? '超级大纲' :
                               (relevantTask.type === 'VOLUME_GENERATION' ? '当前卷蓝图' : '卷大纲');

          const stopPollingFn = aiTaskService.startPolling(
            relevantTask.taskId,
            (progress) => {
              setTaskProgress({
                percentage: progress.progressPercentage || 0,
                message: progress.message || '生成中...'
              });
            },
            () => {
              // 任务完成
              setTaskProgress({ percentage: 100, message: `${taskTypeText}生成完成！` });
              if (relevantTask.type === 'VOLUME_GENERATION') {
                clearVolumeGenerationTracking(relevantTask.taskId);
                setCurrentStep(2);
                saveCreationState(2);
              } else {
                setCurrentTaskId(null);
                setIsGenerating(false);
                aiTaskService.removeStoredTask(relevantTask.taskId);
              }
              setStopPolling(null);

              message.success(`${taskTypeText}生成成功！`);
              loadVolumes();
            },
            (error) => {
              // 任务失败
              setTaskProgress(null);
              if (relevantTask.type === 'VOLUME_GENERATION') {
                clearVolumeGenerationTracking(relevantTask.taskId);
              } else {
                setCurrentTaskId(null);
                setIsGenerating(false);
                aiTaskService.removeStoredTask(relevantTask.taskId);
              }
              setStopPolling(null);
              message.error(`生成${taskTypeText}失败: ` + error);
            }
          );

          setStopPolling(() => stopPollingFn);
          message.info(`检测到进行中的${taskTypeText}生成任务，已自动恢复`);
        } else {
          // 清理已完成或失败的任务
          aiTaskService.removeStoredTask(relevantTask.taskId);
        }
      } catch (error) {
        // 任务可能已被删除，清理存储的任务信息
        aiTaskService.removeStoredTask(relevantTask.taskId);
      }
    }
  };





  // 开始编辑大纲
  const startEditingOutline = () => {
    const outlineContent = (currentSuperOutline as any)?.plotStructure || (currentSuperOutline as any)?.outline || '';
    setEditedOutlineContent(outlineContent);
    setIsEditingOutline(true);
  };

  // 取消编辑大纲
  const cancelEditingOutline = () => {
    setIsEditingOutline(false);
    setEditedOutlineContent('');
  };

  // 保存编辑后的大纲
  const saveOutlineContent = async (content: string) => {
    if (!content || !content.trim()) {
      message.warning('大纲内容不能为空');
      return false;
    }

    try {
      setIsConfirmingOutline(true);
      
      // 保存到数据库
      await novelOutlineService.updateOutline(novelId!, content);
      
      // 更新当前大纲对象
      setCurrentSuperOutline({
        ...currentSuperOutline,
        plotStructure: content,
        outline: content
      } as any);
      
      setIsEditingOutline(false);
      setEditedOutlineContent('');
      message.success('大纲保存成功！');
      
      // 重新加载大纲
      await loadSuperOutlines();
      return true;
    } catch (error: any) {
      console.error('保存大纲失败:', error);
      message.error(error?.message || '保存大纲失败');
      return false;
    } finally {
      setIsConfirmingOutline(false);
    }
  };

  // 兼容保留的旧页面编辑入口。
  const saveEditedOutline = async () => saveOutlineContent(editedOutlineContent);

  const confirmSuperOutline = async (): Promise<boolean> => {
    if (!currentSuperOutline || !novelId) {
      message.warning('没有可确认的大纲，请先生成大纲');
      return false;
    }
    const outlineText = (currentSuperOutline as any).plotStructure || (currentSuperOutline as any).outline || '';
    if (!String(outlineText).trim()) {
      message.warning('大纲内容为空，请先生成或编辑大纲');
      return false;
    }

    setIsConfirmingOutline(true);
    try {
      const blueprintSelection = getBlueprintVolumeSelection();
      await novelOutlineService.updateOutline(novelId, outlineText);
      const outlineId = Number((currentSuperOutline as any).id || 0);
      if (outlineId > 0) {
        await api.put(`/outline/${outlineId}/confirm`, withAIConfig({
          skipVolumeGeneration: true,
          currentVolumeId: blueprintSelection.id || undefined,
          currentVolumeNumber: blueprintSelection.number,
        }, { model: selectedOutlineModel }));
      }
      setCurrentSuperOutline({ ...currentSuperOutline, status: 'CONFIRMED' } as any);
      setConfirmedSuperOutline({ ...currentSuperOutline, status: 'CONFIRMED' } as any);
      setHasSuperOutline(true);
      setCurrentStep(1);
      saveCreationState(1);
      return true;
    } catch (error: any) {
      message.error(formatAIErrorMessage(error));
      return false;
    } finally {
      setIsConfirmingOutline(false);
    }
  };

  // Legacy polling flow kept for compatibility with older entry points.
  const legacyConfirmSuperOutline = async () => {
    // 立即滚动到顶部
    window.scrollTo({ top: 0, behavior: 'smooth' });

    console.log('confirmSuperOutline 被调用');
    console.log('currentSuperOutline:', currentSuperOutline);
    console.log('novelId:', novelId);

    if (!currentSuperOutline) {
      console.error('currentSuperOutline 为 null，无法确认大纲');
      message.error('没有找到可确认的大纲，请先生成大纲');

      // 尝试重新加载大纲
      try {
        await checkSuperOutline();
        if (currentSuperOutline) {
          message.info('大纲已重新加载，请再次尝试确认');
        } else {
          message.error('仍然无法找到大纲，请检查页面状态');
        }
      } catch (error) {
        console.error('重新加载大纲失败:', error);
        message.error('重新加载大纲失败，请刷新页面重试');
      }
      return;
    }

    // 防止重复提交
    if (isConfirmingOutline) {
      message.warning('正在确认大纲，请勿重复提交');
      return;
    }

    setIsConfirmingOutline(true);
    // 立即显示进度条，让用户知道任务已开始
    setTaskProgress({ percentage: 0, message: '正在确认大纲...' });

    try {
      let volumeGenerationTaskId: number | null = null;
      const volumeTemplateId = getSelectedVolumeTemplateId();
      const blueprintSelection = getBlueprintVolumeSelection();

      // 1) 直接将当前大纲内容写入 novels.outline
      const outlineText = (currentSuperOutline as any).plotStructure || (currentSuperOutline as any).outline || '';
      if (!outlineText || !String(outlineText).trim()) {
        message.warning('大纲内容为空，请先生成或编辑大纲');
        // 清理状态后返回
        setTaskProgress(null);
        setIsConfirmingOutline(false);
        return;
      }
      console.log('[confirmSuperOutline] 保存大纲到 novels.outline');
      await novelOutlineService.updateOutline(novelId!, outlineText);

      // 2) 尝试触发卷生成（优先确认大纲记录，失败则兜底触发）
      // 检查 AI 配置
      if (!checkAIConfig()) {
        message.warning('未配置AI服务，当前卷蓝图生成可能使用简化模式');
      }
      
      let triggered = false;
      try {
        console.log('[confirmSuperOutline] 尝试获取大纲记录并确认');
        const outlineRes: any = await api.get(`/outline/novel/${novelId}`);
        const outlineId = outlineRes?.id || outlineRes?.data?.id;
        if (outlineId) {
          console.log('[confirmSuperOutline] 确认大纲记录，outlineId=', outlineId);
          // 传递 AI 配置
          await api.put(
            `/outline/${outlineId}/confirm`,
            withAIConfig(
              {
                currentVolumeOnly: true,
                generationMode: 'current_volume',
                volumeCount: 1,
                currentVolumeId: blueprintSelection.id || undefined,
                currentVolumeNumber: blueprintSelection.number,
                ...(volumeTemplateId ? { volumeTemplateId } : {})
              },
              { model: selectedOutlineModel }
            )
          );
          message.success('大纲确认成功，已触发当前卷蓝图生成！');
          triggered = true;
          volumeGenerationTaskId = await findLatestVolumeGenerationTaskId();
        }
      } catch (err) {
        console.warn('[confirmSuperOutline] 获取大纲记录失败，将走兜底触发', err);
      }

      // 3) 若未触发，直接调用当前卷蓝图生成接口作为兜底
      if (!triggered) {
        const response: any = await api.post(
          `/volumes/${novelId}/generate-from-outline`,
          withAIConfig(
            {
              currentVolumeOnly: true,
              generationMode: 'current_volume',
              volumeCount: 1,
              currentVolumeId: blueprintSelection.id || undefined,
              currentVolumeNumber: blueprintSelection.number,
              ...(volumeTemplateId ? { volumeTemplateId } : {})
            },
            { model: selectedOutlineModel }
          )
        );
        volumeGenerationTaskId = extractTaskId(response) || await findLatestVolumeGenerationTaskId();
        message.success('大纲确认成功，已触发当前卷蓝图生成！');
      }

      if (volumeGenerationTaskId) {
        rememberVolumeGenerationTask(volumeGenerationTaskId);
      } else {
        setIsGenerating(true);
      }

      setConfirmedSuperOutline({ novelId: Number(novelId), outline: outlineText } as any);
      setHasSuperOutline(true);

      // 立即切换到步骤1（生成卷中）
      setCurrentStep(1);
      saveCreationState(1);
      console.log('[confirmSuperOutline] 已切换到步骤1（生成卷中）');

      // 启动轮询等待卷生成完成
      pollForVolumeGeneration().catch(error => {
        console.error('[confirmSuperOutline] 轮询失败:', error);
        setIsConfirmingOutline(false);
        setTaskProgress(null);
      });

    } catch (error: any) {
      console.error('确认大纲失败:', error);
      message.error(error.message || '确认大纲失败');
      // 报错时清理所有进行中状态
      setTaskProgress(null);
      clearVolumeGenerationTracking();
    }
    // 注意：不在 finally 中设置 setIsConfirmingOutline(false)，
    // 因为成功时会启动轮询，轮询完成后才需要清理该状态
  };

  // 轮询等待当前卷蓝图生成完成（直接跳到步骤2）
  const pollForVolumeGeneration = async () => {
    if (stopPolling) {
      stopPolling();
      setStopPolling(null);
    }

    let attempts = 0;
    const maxAttempts = 120; // 最多轮询4分钟（120次 * 4秒 = 480秒）
    let consecutiveErrors = 0; // 连续错误计数
    const maxConsecutiveErrors = 3; // 最多允许3次连续错误

    // 标记正在生成卷（持久化到 localStorage）
    try {
      localStorage.setItem(`novel_${novelId}_generating_volumes`, Date.now().toString());
    } catch (error) {
      console.warn('写入卷生成标记失败', error);
    }
    console.log('[轮询] 开始轮询当前卷蓝图生成，已设置 localStorage 标记');
    setIsGenerating(true);

    return new Promise<void>((resolve, reject) => {
      let intervalId: ReturnType<typeof setInterval> | null = null;

      const cleanupPolling = () => {
        if (intervalId) {
          clearInterval(intervalId);
          intervalId = null;
        }
        if (volumePollIntervalRef.current !== null) {
          volumePollIntervalRef.current = null;
        }
        setStopPolling(null);
      };

      intervalId = setInterval(async () => {
        if (!isMountedRef.current) {
          cleanupPolling();
          return;
        }
        attempts++;
        try {
          // 更新进度 - 优化为3分钟模拟曲线，前期快后期慢，分段增长
          let progress = 0;
          if (attempts <= 8) { // 前32秒: 5% -> 30%
             progress = 5 + (attempts / 8) * 25; 
          } else if (attempts <= 25) { // 32-100秒: 30% -> 70%
             progress = 30 + ((attempts - 8) / 17) * 40;
          } else if (attempts <= 45) { // 100-180秒: 70% -> 95%
             progress = 70 + ((attempts - 25) / 20) * 25;
          } else { // >180秒: 95% -> 99%
             progress = 95 + Math.min(4, (attempts - 45) * 0.1);
          }
          
          setTaskProgress({ percentage: Math.floor(progress), message: '生成当前卷蓝图中...' });

          // 1. 首先检查是否有失败的 AI 任务（按 novelId + operationType 精确定位）
          try {
            const tasksResponse = await aiTaskService.getAITasks(
              0,
              10,
              undefined,
              undefined,
              parseInt(novelId!)
            );
            const tasks = tasksResponse?.content || [];

            // 只关注“基于确认大纲生成当前卷蓝图”这一类任务，避免被其他任务误伤
            const relatedTasks = tasks.filter((t: any) => {
              const rawParams = t?.parameters;
              if (!rawParams || typeof rawParams !== 'string') return false;
              try {
                const parsed = JSON.parse(rawParams);
                return parsed?.operationType === 'GENERATE_VOLUMES_FROM_CONFIRMED_OUTLINE';
              } catch {
                return false;
              }
            });

            const latestTask = relatedTasks.sort((a: any, b: any) => {
              return new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime();
            })[0];

            if (latestTask) {
              const latestTaskId = extractTaskId(latestTask);
              if (latestTaskId && !currentTaskIdRef.current) {
                rememberVolumeGenerationTask(latestTaskId);
              }

              console.log('[轮询] 当前卷蓝图任务状态:', latestTask.status, '错误信息:', latestTask.errorMessage);

              if (latestTask.status === 'FAILED' || latestTask.status === 'CANCELLED') {
                cleanupPolling();
                setTaskProgress(null);
                clearVolumeGenerationTracking(latestTaskId);

                const errorMsg = latestTask.errorMessage || '任务失败';
                message.error({
                  content: `当前卷蓝图生成失败：${errorMsg}`,
                  duration: 8
                });

                console.error('[轮询] 当前卷蓝图任务失败，错误信息:', errorMsg);
                reject(new Error(errorMsg));
                return;
              }
            }
          } catch (taskError) {
            console.warn('[轮询] 查询AI任务状态失败:', taskError);
            // 不阻断主流程，继续检查小说状态
          }

          // 2. 检查小说的创作阶段
          let novelInfo: any = null;
          try {
            const res: any = await api.get(`/novels/${novelId}?_=${Date.now()}`);
            novelInfo = res?.data || res;
            console.log('[轮询] 小说创作阶段:', novelInfo?.creationStage);
            consecutiveErrors = 0; // 请求成功，重置错误计数
          } catch (e) {
            console.warn('[轮询] 获取小说信息失败:', e);
            consecutiveErrors++;
            
            // 如果连续多次获取失败，可能是网络问题或服务异常
            if (consecutiveErrors >= maxConsecutiveErrors) {
              cleanupPolling();
              setTaskProgress(null);
              clearVolumeGenerationTracking();
               
              message.error({
                content: '无法连接到服务器，请检查网络连接或稍后重试',
                duration: 8
              });
              
              reject(new Error('连续多次请求失败'));
              return;
            }
          }

          // 只有当创作阶段为 VOLUMES_GENERATED 时，才认为卷生成完成
          if (novelInfo && novelInfo.creationStage === 'VOLUMES_GENERATED') {
            console.log('[轮询] 检测到创作阶段已更新为 VOLUMES_GENERATED，开始加载卷列表...');

            // 再次查询卷列表，确保获取到当前卷蓝图
            let list: any[] = [];
            try {
              const res: any = await api.get(`/volumes/novel/${novelId}?_=${Date.now()}`);
              list = Array.isArray(res) ? res : (Array.isArray(res?.data) ? res.data : []);
              console.log('[轮询] 成功加载卷列表，数量:', list.length);
            } catch (e) {
              console.warn('[轮询] 加载卷列表失败:', e);
              // 兜底：走原服务
              try {
                list = await novelVolumeService.getVolumesByNovelId(novelId!);
                console.log('[轮询] 通过兜底服务加载卷列表，数量:', list.length);
              } catch {}
            }

            if (Array.isArray(list) && list.length > 0) {
              cleanupPolling();
              clearVolumeGenerationTracking();
              console.log('[轮询] 当前卷蓝图生成完成，已清除生成跟踪');
              if (!isMountedRef.current) {
                resolve();
                return;
              }

              // 当前卷蓝图生成完成，直接跳到步骤2
              setTaskProgress({ percentage: 100, message: '当前卷蓝图生成完成！' });
              setVolumes(list);
              setCurrentStep(2);
              saveCreationState(2);

              const firstVolume = [...list].sort((a, b) => {
                const aNumber = Number((a as any).volumeNumber ?? 0);
                const bNumber = Number((b as any).volumeNumber ?? 0);
                return aNumber - bNumber;
              })[0];

              if (firstVolume?.id) {
                navigate(`/novels/${novelId}/writing-studio`, {
                  state: {
                    initialVolumeId: firstVolume.id,
                    sessionData: null
                  }
                });
              } else {
                setTimeout(() => setTaskProgress(null), 2000);
              }
              resolve();
            } else {
              console.warn('[轮询] 创作阶段已更新但卷列表为空，继续轮询...');
            }
          }
        } catch (error) {
          console.warn('轮询失败:', error);
          consecutiveErrors++;
          
          // 连续错误处理
          if (consecutiveErrors >= maxConsecutiveErrors) {
            cleanupPolling();
            setTaskProgress(null);
            clearVolumeGenerationTracking();
             
            message.error({
              content: '生成过程中出现异常，请刷新页面重试',
              duration: 8
            });
            
            reject(new Error('连续多次轮询失败'));
            return;
          }
        }

        // 超时处理
        if (attempts >= maxAttempts) {
          cleanupPolling();
          clearVolumeGenerationTracking();
          console.log('[轮询] 轮询超时，已清除生成跟踪');
          setTaskProgress(null);
          
          message.warning({
            content: '当前卷蓝图生成超时，请刷新页面查看是否已生成，或重新尝试',
            duration: 8
          });
          
          reject(new Error('当前卷蓝图生成超时'));
        }
      }, 4000); // 每次轮询间隔4秒
      volumePollIntervalRef.current = intervalId;

      setStopPolling(() => () => {
        cleanupPolling();
      });
    });
  };

  // 取消卷生成任务
  const cancelVolumeGeneration = async () => {
    const taskId = currentTaskIdRef.current;

    if (stopPolling) {
      stopPolling();
      setStopPolling(null);
    }

    try {
      if (taskId) {
        await aiTaskService.cancelAITask(taskId);
        message.info('已请求停止生成，页面将停止继续轮询');
      } else {
        message.info('已停止当前页面轮询，后台任务状态可能稍后同步');
      }
    } catch (error: any) {
      console.error('[取消生成] 请求停止任务失败:', error);
      message.warning(error?.message || '停止请求失败，已停止当前页面轮询');
    } finally {
      setTaskProgress(null);
      clearVolumeGenerationTracking(taskId);
    }
  };

  // 加载大纲模板列表
  const loadOutlineTemplates = async () => {
    setLoadingTemplates(true);
    try {
      const templates = await getWritingStyleTemplates('outline');
      console.log('大纲模板响应:', templates);

      console.log('解析后的模板列表:', templates);
      setOutlineTemplates(templates);

      const savedParams: any = readGenerationParams();
      const savedTemplateId = savedParams.templateId;
      const currentTemplateId = selectedTemplateId ?? outlineForm.getFieldValue('templateId');
      const preferredTemplateId = [savedTemplateId, currentTemplateId]
        .find((id) => id && templates.some((t: any) => t.id === id));
      const defaultTemplate = templates.find((t: any) => t.isDefault);
      const nextTemplateId = preferredTemplateId ?? defaultTemplate?.id;

      setSelectedTemplateId(nextTemplateId);
      outlineForm.setFieldValue('templateId', nextTemplateId);
    } catch (error) {
      console.error('加载大纲模板失败:', error);
    } finally {
      setLoadingTemplates(false);
    }
  };

  const loadVolumeTemplates = async () => {
    setLoadingVolumeTemplates(true);
    try {
      const [legacyTemplates, currentBlueprintTemplate] = await Promise.all([
        getWritingStyleTemplates('volume_split'),
        getPromptTemplateByKey(CURRENT_VOLUME_BLUEPRINT_PROMPT_KEY)
      ]);
      const templates = [
        ...(currentBlueprintTemplate ? [currentBlueprintTemplate] : []),
        ...legacyTemplates.filter((template: any) => template?.promptKey === CURRENT_VOLUME_BLUEPRINT_PROMPT_KEY)
      ].filter((template, index, list) => (
        template?.id && list.findIndex(item => Number(item.id) === Number(template.id)) === index
      ));
      setVolumeTemplates(templates);

      const savedParams: any = readGenerationParams();
      const currentTemplateId = selectedVolumeTemplateId ?? outlineForm.getFieldValue('volumeTemplateId');
      const preferredTemplateId = [currentTemplateId, savedParams.volumeTemplateId]
        .map((id) => {
          const parsedId = Number(id);
          return Number.isFinite(parsedId) && parsedId > 0 ? parsedId : undefined;
        })
        .find((id) => id !== undefined && templates.some((template: any) => Number(template.id) === id));
      const defaultTemplateId = currentBlueprintTemplate?.id ?? templates.find((template: any) => template?.isDefault)?.id;
      const nextTemplateId = preferredTemplateId ?? defaultTemplateId;

      setSelectedVolumeTemplateId(nextTemplateId);
      outlineForm.setFieldValue('volumeTemplateId', nextTemplateId);
    } catch (error) {
      console.error('加载当前卷蓝图模板失败:', error);
    } finally {
      setLoadingVolumeTemplates(false);
    }
  };

  const openWorkflowSettings = () => {
    const savedParams: any = readGenerationParams();
    const targetChapters = Number((novel as any)?.targetTotalChapters || savedParams.targetChapters || 300);
    const wordsPerChapter = Number((novel as any)?.wordsPerChapter || savedParams.wordsPerChapter || 2000);
    const savedVolumeId = Number(savedParams.currentVolumeId || 0);
    const targetVolume = volumes.find((volume) => Number(volume.id) === savedVolumeId)
      || volumes.find((volume) => Number(volume.id) === selectedVolumeId)
      || volumes.find((volume) => Number(volume.volumeNumber) === Number(savedParams.currentVolumeNumber || 0))
      || volumes.find((volume) => Number(volume.volumeNumber) === 1)
      || volumes[0];
    const currentVolumeId = Number(targetVolume?.id || 0);
    const currentVolumeNumber = Number(targetVolume?.volumeNumber || 1);
    setSelectedVolumeId(currentVolumeId);
    setSelectedVolumeNumber(currentVolumeNumber);
    outlineForm.setFieldsValue({
      basicIdea: currentSuperOutline?.basicIdea || novel?.description || '',
      targetChapters,
      wordsPerChapter,
      targetWords: targetChapters * wordsPerChapter,
      volumeCount: 1,
      currentVolumeId,
      currentVolumeNumber,
      templateId: selectedTemplateId ?? savedParams.templateId,
      volumeTemplateId: selectedVolumeTemplateId ?? savedParams.volumeTemplateId,
    });
    setTotalWords(targetChapters * wordsPerChapter);
    setSettingsOnly(true);
    setQuickStartVisible(true);
    void loadOutlineTemplates();
    void loadVolumeTemplates();
  };

  const saveWorkflowSettings = () => {
    const values = outlineForm.getFieldsValue();
    saveGenerationParams({
      targetChapters: values.targetChapters,
      wordsPerChapter: values.wordsPerChapter,
      targetWords: values.targetWords,
      currentVolumeId: Number(values.currentVolumeId || selectedVolumeId || 0),
      currentVolumeNumber: Number(values.currentVolumeNumber || selectedVolumeNumber || 1),
      templateId: selectedTemplateId,
      volumeTemplateId: selectedVolumeTemplateId,
      model: selectedOutlineModel,
    });
    setQuickStartVisible(false);
    setSettingsOnly(false);
    message.success('创作设置已保存');
  };

  // 生成故事大纲，确认后再生成当前卷蓝图
  const handleGenerateVolumes = async (values: any) => {
    // 立即滚动到顶部以便用户看到进度条
    window.scrollTo({ top: 0, behavior: 'smooth' });

    if (!novelId) return;

    // 防止重复提交
    if (isGenerating || currentTaskId) {
      message.warning('任务正在进行中，请勿重复提交');
      return;
    }

    if (values.basicIdea && values.basicIdea.length > 20000) {
      message.error('核心构思字数不能超过20000字');
      return;
    }

    const selectedBlueprint = getBlueprintVolumeSelection();
    const currentVolumeId = Number(values.currentVolumeId || selectedBlueprint.id || 0);
    const currentVolumeNumber = Number(values.currentVolumeNumber || selectedBlueprint.number || 1);
    setSelectedVolumeId(currentVolumeId);
    setSelectedVolumeNumber(currentVolumeNumber);

    setLoading(true);
    setIsGenerating(true);
    const controller = new AbortController();
    outlineGenerateAbortRef.current = controller;
    try {
      // 先保存章节总数、字数等小说配置
      if (novel) {
        try {
          const updateData: any = {};
          if (values.targetChapters) {
            updateData.targetTotalChapters = values.targetChapters;
            console.log('[handleGenerateVolumes] 保存目标总章数到小说:', values.targetChapters);
          }
          if (values.targetWords) {
            updateData.totalWordTarget = values.targetWords;
            console.log('[handleGenerateVolumes] 保存目标总字数到小说:', values.targetWords);
          }
          // 同步保存每章字数到小说配置，供后续写作阶段使用
          if (values.wordsPerChapter) {
            updateData.wordsPerChapter = values.wordsPerChapter;
            console.log('[handleGenerateVolumes] 保存每章字数到小说:', values.wordsPerChapter);
          }
          
          if (Object.keys(updateData).length > 0) {
            await api.put(`/novels/${novelId}`, {
              ...novel,
              ...updateData
            });
            // 更新本地小说对象
            setNovel({ ...novel, ...updateData } as any);
          }
        } catch (error) {
          console.warn('[handleGenerateVolumes] 保存小说配置失败，但继续生成大纲:', error);
        }
      }

      // 检查AI配置
      console.log('[handleGenerateVolumes] 检查AI配置...');
      const aiConfigValid = checkAIConfig();
      console.log('[handleGenerateVolumes] AI配置有效性:', aiConfigValid);
      
      if (!aiConfigValid) {
        // 显示详细的配置信息帮助调试
        const configFromStorage = localStorage.getItem('novel-ai-config');
        console.error('[handleGenerateVolumes] AI配置无效！localStorage内容:', configFromStorage);
        
        if (configFromStorage) {
          try {
            const parsedConfig = JSON.parse(configFromStorage);
            console.error('[handleGenerateVolumes] 解析后的配置:', parsedConfig);
            console.error('[handleGenerateVolumes] provider:', parsedConfig.provider);
            console.error('[handleGenerateVolumes] apiKey:', parsedConfig.apiKey ? '已设置（长度:' + parsedConfig.apiKey.length + '）' : '未设置');
            console.error('[handleGenerateVolumes] model:', parsedConfig.model);
            console.error('[handleGenerateVolumes] baseUrl:', parsedConfig.baseUrl);
          } catch (e) {
            console.error('[handleGenerateVolumes] 配置解析失败:', e);
          }
        } else {
          console.error('[handleGenerateVolumes] localStorage中没有找到AI配置');
        }
        
        message.error({
          content: AI_CONFIG_ERROR_MESSAGE + '（请检查浏览器控制台查看详细信息）',
          duration: 5
        });
        setIsGeneratingOutline(false);
        setLoading(false);
        setIsGenerating(false);
        return;
      }
      
      console.log('[handleGenerateVolumes] AI配置验证通过');

      // 流式生成大纲（SSE）
      setIsGeneratingOutline(true);
      // A new outline begins a fresh setup chain. Downstream assets are rebuilt
      // only after the user confirms this newly generated outline.
      setConfirmedSuperOutline(null);
      setConfirmedBlueprintVolumeId(null);
      setCurrentVolumePreview('');
      setCurrentVolumeRequirement('');
      setCurrentStep(0);
      saveCreationState(0);
      setCurrentSuperOutline(null);
      prepareOutlineStream({
        outlineId: 0,
        basicIdea: values.basicIdea,
        targetChapterCount: values.targetChapters || 300,
        targetWordCount: values.targetWords || 1000000,
        createdAt: new Date().toISOString()
      });

      // 保存生成参数到 localStorage，供重新生成时使用
      const generationParams = {
        templateId: selectedTemplateId || values.templateId,
        volumeTemplateId: selectedVolumeTemplateId ?? values.volumeTemplateId,
        outlineWordLimit: values.outlineWordLimit || 2000,
        volumeCount: 1,
        currentVolumeOnly: true,
        generationMode: 'current_volume',
        targetChapters: values.targetChapters || 300,
        wordsPerChapter: values.wordsPerChapter || 2000,
        targetWords: values.targetWords || 1000000,
        currentVolumeId,
        currentVolumeNumber,
        model: selectedOutlineModel
      };
      localStorage.setItem(`novel_${novelId}_generation_params`, JSON.stringify(generationParams));

      const sseResp = await fetch(`/api/outline/generate-stream`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'Accept': 'text/event-stream',
          'Cache-Control': 'no-cache',
          ...(localStorage.getItem('token') ? { 'Authorization': `Bearer ${localStorage.getItem('token')}` } : {})
        },
        signal: controller.signal,
        body: JSON.stringify(withAIConfig({
          novelId: novelId,
          basicIdea: values.basicIdea,
          targetWordCount: values.targetWords || 1000000,
          targetChapterCount: values.targetChapters || 300,
          regenerationRequirement: values.regenerationRequirement,
          regenerationMode: values.regenerationMode || 'fresh',
          templateId: generationParams.templateId,
          outlineWordLimit: generationParams.outlineWordLimit,
          volumeCount: 1,
          currentVolumeOnly: true,
          currentVolumeId,
          currentVolumeNumber,
          generationMode: 'current_volume'
        }, {
          model: selectedOutlineModel
        }))
      });

      await assertSSEStreamResponse(sseResp, '生成全书大纲');

      const reader = sseResp.body!.getReader();

      const decoder = new TextDecoder('utf-8');
      let buffer = '';
      while (true) {
        const { value, done } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });

        const parsed = extractSseEvents(buffer);
        buffer = parsed.remaining;

        for (const evt of parsed.events) {
          const eventName = evt.event;
          const data = evt.data;
          if (eventName === 'meta') {
            try {
              const meta = JSON.parse(data);
              updateOutlineStreamMeta({ outlineId: meta.outlineId || 0 });
            } catch {}
          } else if (eventName === 'done') {
            finalizeOutlineStream();
            setIsGeneratingOutline(false);
            setHasSuperOutline(true);
            
            // 后端流式生成时已自动保存到 novel_outlines 表（状态为DRAFT）
            // 前端只需提示用户生成完成即可
            message.success('大纲生成完成！您可以查看、修改或确认大纲');
            
            // 保持 currentSuperOutline，这样页面会继续显示大纲内容而不是回到"准备开始创作"状态
            // currentSuperOutline 已经在 chunk 事件中不断更新
            
            // 重新加载大纲数据，确保获取到最新的status
            setTimeout(() => {
              checkSuperOutline();
            }, 500);
          } else if (eventName === 'error') {
            throw new Error(data || '生成失败');
          } else if (eventName === 'chunk' || (eventName === 'message' && data)) {
            appendOutlineStreamChunk(data);
          }
        }
      }
    } catch (error: any) {
      finalizeOutlineStream();
      console.error('[生成大纲失败]', error);
      if (error?.name !== 'AbortError') {
        message.error({
          content: formatAIErrorMessage(error),
          duration: 5,
          style: { marginTop: '20vh' }
        });
      }

      // 确保完全重置状态
      setIsGeneratingOutline(false);
      setCurrentSuperOutline(null);
      setLoading(false);
      setIsGenerating(false);
    } finally {
      if (outlineGenerateAbortRef.current === controller) {
        outlineGenerateAbortRef.current = null;
      }
      // 防止状态残留
      setIsGeneratingOutline(false);
      setLoading(false);
      setIsGenerating(false);
    }
  };

const handleViewDetails = async (volume: NovelVolume) => {
    setSelectedVolume(volume);

    try {
      const detail = await novelVolumeService.getVolumeDetail(volume.id);
      const latestVolume = (detail && (detail.volume || (detail.data && detail.data.volume))) || null;
      if (latestVolume) {
        setSelectedVolume(latestVolume as NovelVolume);
      }
    } catch (e) {
      console.error('获取卷详情失败:', e);
      // 忽略错误，保留现有数据
    }
    setDetailModalVisible(true);
  };

  const openVolumeEditModal = (volume: NovelVolume) => {
    setSelectedVolume(volume);
    volumeEditForm.setFieldsValue({
      title: volume.title || '',
      theme: volume.theme || '',
      contentOutline: volume.contentOutline || ''
    });
    setVolumeEditModalVisible(true);
  };

  const handleSaveVolume = async () => {
    if (!selectedVolume) {
      return;
    }

    try {
      setIsSavingVolume(true);
      const values = await volumeEditForm.validateFields();
      const updatedVolume = await novelVolumeService.updateVolume(selectedVolume.id, values);
      const nextVolume = {
        ...selectedVolume,
        ...values,
        ...(updatedVolume || {})
      };

      setSelectedVolume(nextVolume);
      setVolumes((prevVolumes) =>
        prevVolumes.map((volume) =>
          String(volume.id) === String(selectedVolume.id) ? { ...volume, ...nextVolume } : volume
        )
      );
      setVolumeEditModalVisible(false);
      message.success('卷信息已更新');

      try {
        const detail = await novelVolumeService.getVolumeDetail(selectedVolume.id);
        const latestVolume = (detail && (detail.volume || (detail.data && detail.data.volume))) || detail || null;
        if (latestVolume) {
          setSelectedVolume(latestVolume as NovelVolume);
          setVolumes((prevVolumes) =>
            prevVolumes.map((volume) =>
              String(volume.id) === String(selectedVolume.id)
                ? { ...volume, ...(latestVolume as NovelVolume) }
                : volume
            )
          );
        }
      } catch (error) {
        console.warn('刷新卷详情失败，已保留本地更新结果', error);
      }
    } catch (error: any) {
      if (error?.errorFields) {
        return;
      }
      message.error(error?.response?.data?.message || error?.message || '更新失败');
    } finally {
      setIsSavingVolume(false);
    }
  };

  // 删除卷

const saveCreationState = (step: number) => {
    try {
      const stateData = {
        currentStep: step,
        hasConfirmedOutline: !!confirmedSuperOutline,
        hasVolumes: volumes.length > 0,
        volumesCount: volumes.length,
        lastUpdated: Date.now()
      };
      localStorage.setItem(`novel_creation_state_${novelId}`, JSON.stringify(stateData));
      console.log('[saveCreationState] 创作状态已保存:', stateData);
    } catch (error) {
      console.warn('[saveCreationState] 保存创作状态失败:', error);
    }
  };

  // 从本地存储恢复创作状态
  const restoreCreationState = () => {
    try {
      const saved = localStorage.getItem(`novel_creation_state_${novelId}`);
      if (saved) {
        const stateData = JSON.parse(saved);
        console.log('[restoreCreationState] 恢复创作状态:', stateData);
        return stateData.currentStep || 0;
      }
    } catch (error) {
      console.warn('[restoreCreationState] 恢复创作状态失败:', error);
    }
    return 0;
  };

  // 从后端获取创作状态
  const fetchCreationStageFromBackend = async (): Promise<number | null> => {
    try {
      // 直接使用已加载的小说信息，或重新获取
      const res: any = await api.get(`/novels/${novelId}?_=${Date.now()}`);
      const novelInfo = res?.data || res;
      
      if (novelInfo && novelInfo.creationStage) {
        console.log('[fetchCreationStageFromBackend] 后端创作状态:', novelInfo.creationStage);
        
        // 根据后端状态映射到前端步骤
        const stageToStepMap: Record<string, number> = {
          'OUTLINE_PENDING': 0,
          'OUTLINE_CONFIRMED': 1,
          'OUTLINE_READY': 1,
          'VOLUMES_GENERATED': 2,
          'DETAILED_OUTLINE_GENERATED': 2,
          'WRITING_IN_PROGRESS': 2,
          'WRITING_COMPLETED': 2
        };
        
        const backendStep = stageToStepMap[novelInfo.creationStage] ?? 0;
        console.log(`[fetchCreationStageFromBackend] 映射步骤: ${novelInfo.creationStage} -> ${backendStep}`);
        return backendStep;
      }
    } catch (error) {
      console.warn('[fetchCreationStageFromBackend] 获取后端创作状态失败:', error);
    }
    return null;
  };

  // 检查并更新流程步骤
  const updateProcessStep = () => {
    // 严格检查：只有 confirmedSuperOutline 不为空才认为大纲已确认
    // 不再依赖 novel.outline 字段，因为流式生成时会自动保存但状态可能是DRAFT
    const hasConfirmedOutline = !!confirmedSuperOutline;
    const hasVolumes = volumes.length > 0;
    const allHaveDetailedOutline = volumes.length > 0 && volumes.every(v => v.contentOutline && v.contentOutline.length > 100);

    console.log('[updateProcessStep] 状态检查:', {
      hasConfirmedOutline,
      hasVolumes,
      allHaveDetailedOutline,
      confirmedSuperOutline: !!confirmedSuperOutline,
      currentStep
    });

    let newStep = currentStep;

    // 改进的状态判断逻辑
    if (!hasConfirmedOutline) {
      // 没有确认的大纲，停留在第一步（确认大纲）
      newStep = 0;
      console.log('[updateProcessStep] 无已确认大纲 -> 步骤0');
    } else if (hasConfirmedOutline && !hasVolumes) {
      // 大纲已确认但第一卷尚未确认，停留在第一卷预览步骤。
      newStep = 1;
      console.log('[updateProcessStep] 有大纲但无卷 -> 步骤1（第一卷预览）');
    } else if (hasConfirmedOutline && hasVolumes) {
      // 有大纲和卷，直接进入步骤2（写作阶段）
      newStep = 2;
      console.log('[updateProcessStep] 有大纲和卷 -> 步骤2（写作阶段）');
    }

    // 如果步骤有变化，更新状态并保存
    if (newStep !== currentStep) {
      console.log(`[updateProcessStep] 状态变化: ${currentStep} -> ${newStep}`, {
        hasConfirmedOutline,
        hasConfirmedOutlineState: !!confirmedSuperOutline,
        hasNovelOutline: !!(novel && (novel as any).outline && (novel as any).outline.trim().length > 0),
        hasVolumes,
        allHaveDetailedOutline,
        volumesCount: volumes.length,
        novelTitle: novel?.title || 'Loading...'
      });
      setCurrentStep(newStep);
      saveCreationState(newStep);
    } else {
      console.log(`[updateProcessStep] 步骤无变化，保持: ${currentStep}`, {
        hasConfirmedOutline,
        hasConfirmedOutlineState: !!confirmedSuperOutline,
        hasNovelOutline: !!(novel && (novel as any).outline && (novel as any).outline.trim().length > 0),
        hasVolumes,
        allHaveDetailedOutline,
        volumesCount: volumes.length
      });
    }
  };

  // 在相关状态变化后更新流程步骤
  useEffect(() => {
    // 确保数据已加载完成再更新步骤
    // 需要等待 novel 加载完成（不为 null）和 volumes 数据加载完成
    if (novel !== null && volumes.length >= 0) {
      console.log('数据加载完成，开始更新流程步骤', {
        novelLoaded: novel !== null,
        volumesLoaded: volumes.length >= 0,
        confirmedSuperOutlineExists: !!confirmedSuperOutline,
        novelHasOutline: !!(novel && (novel as any).outline && (novel as any).outline.trim().length > 0)
      });
      updateProcessStep();
    } else {
      console.log('等待数据加载完成...', {
        novelLoaded: novel !== null,
        volumesLoaded: volumes.length >= 0
      });
    }
  }, [confirmedSuperOutline, volumes, novel]);

const regenerateSuperOutline = async () => {
    if (!currentSuperOutline) {
      message.warning('未找到大纲信息');
      return;
    }

    // 检查AI配置
    if (!checkAIConfig()) {
      message.error(AI_CONFIG_ERROR_MESSAGE);
      return;
    }

    setIsGeneratingOutline(true);
    setOutlineGenerationVisible(false);

    const controller = new AbortController();
    outlineGenerateAbortRef.current = controller;

    try {
      // 直接使用之前保存的构思重新生成，不需要用户再次输入
      // 从 currentSuperOutline 或 novel 中获取原始构思
      const basicIdea = currentSuperOutline.basicIdea || novel?.description || '';

      if (!basicIdea || !basicIdea.trim()) {
        message.warning('未找到原始构思，无法重新生成');
        setIsGeneratingOutline(false);
        return;
      }

      // 读取之前保存的生成参数（模板ID、大纲字数限制等）
      const savedParams: any = readGenerationParams();
      const outlineModel = pickOutlineModel(
        availableModels,
        savedParams.model || savedParams.modelId || selectedOutlineModel
      );
      prepareOutlineStream({
        outlineId: currentSuperOutline?.id || 0,
        basicIdea,
        targetChapterCount: currentSuperOutline.targetChapterCount || 500,
        targetWordCount: currentSuperOutline.targetWordCount || 1000000,
        createdAt: (currentSuperOutline as any)?.createdAt || new Date().toISOString()
      });

      const sseResp = await fetch(`/api/outline/generate-stream`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'Accept': 'text/event-stream',
          'Cache-Control': 'no-cache',
          ...(localStorage.getItem('token') ? { 'Authorization': `Bearer ${localStorage.getItem('token')}` } : {})
        },
        signal: controller.signal,
        body: JSON.stringify(withAIConfig({
          novelId: novelId,
          basicIdea: basicIdea, // 使用之前的构思，不携带已生成的大纲内容
          targetWordCount: currentSuperOutline.targetWordCount || 1000000,
          targetChapterCount: currentSuperOutline.targetChapterCount || 500,
          // 使用之前保存的模板ID和大纲字数限制
          templateId: savedParams.templateId,
          outlineWordLimit: savedParams.outlineWordLimit || 2000,
          volumeCount: 1,
          currentVolumeOnly: true,
          generationMode: 'current_volume'
        }, {
          model: outlineModel
        }))
      });

      await assertSSEStreamResponse(sseResp, '重新生成全书大纲');

      const reader = sseResp.body!.getReader();

      const decoder = new TextDecoder('utf-8');
      let buffer = '';
      while (true) {
        const { value, done } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });

        const parsed = extractSseEvents(buffer);
        buffer = parsed.remaining;

        for (const evt of parsed.events) {
          const eventName = evt.event;
          const data = evt.data;
          if (eventName === 'meta') {
            try {
              const meta = JSON.parse(data);
              updateOutlineStreamMeta({ outlineId: meta.outlineId || currentSuperOutline?.id || 0 });
            } catch {}
          } else if (eventName === 'done') {
            finalizeOutlineStream();
            setIsGeneratingOutline(false);
            message.success('大纲重新生成完成！');
            
            // 重新加载数据
            setTimeout(() => {
              checkSuperOutline();
            }, 500);
          } else if (eventName === 'error') {
            throw new Error(data || '生成失败');
          } else if (data) {
            appendOutlineStreamChunk(data);
          }
        }
      }
    } catch (error: any) {
      finalizeOutlineStream();
      console.error('[重新生成大纲失败]', error);
      setIsGeneratingOutline(false);
      if (error?.name !== 'AbortError') {
        message.error(formatAIErrorMessage(error));
      }
    } finally {
      if (outlineGenerateAbortRef.current === controller) {
        outlineGenerateAbortRef.current = null;
      }
    }
  };

  // 生成单个卷的详细大纲

const enterWriting = (volume: NovelVolume) => {
    navigate(`/novels/${novelId}/writing-studio`, {
      state: {
        initialVolumeId: volume.id,
        sessionData: null
      }
    });
  };

  // 开始创作（跳转到新的写作工作室）
  const startWritingFromFirstVolume = () => {
    if (volumes.length === 0) {
      message.warning('请先生成当前卷蓝图');
      return;
    }

    // 找到第一卷（按volumeNumber排序）
    const sortedVolumes = [...volumes].sort((a, b) => a.volumeNumber - b.volumeNumber);
    const firstVolume = sortedVolumes[0];

    // 卷已经从大纲拆分出来，包含了必要的信息（title, theme, description），可以直接开始写作

    // 跳转到新的writing-studio页面
    navigate(`/novels/${novelId}/writing-studio`, {
      state: {
        initialVolumeId: firstVolume.id,
        sessionData: null
      }
    });
  };

  return (
    <div className="volume-management-page volume-management-page--foundation">
      {/* 顶部操作区已按需求删除，避免占用视野 */}

      {/* 顶部统计信息 */}

      {/* 简化的工作流程指示器 */}

      {/* 卷列表的展示仅保留在第二步与第三步中，避免重复 */}

      {/* 全书大纲确认后，依次生成看点预测、角色档案和第一卷蓝图。 */}
      {Number(novelId) > 0 && (
        <NovelOutlineSetup
          novelId={Number(novelId)}
          model={selectedOutlineModel}
          initialIdea={currentSuperOutline?.basicIdea || novel?.description || (location.state as LocationState | null)?.initialIdea || ''}
          defaultTargetChapters={(novel as any)?.targetTotalChapters || 300}
          defaultWordsPerChapter={(novel as any)?.wordsPerChapter || 2000}
          outlineContent={(currentSuperOutline as any)?.plotStructure || (currentSuperOutline as any)?.outline || ''}
          outlineGenerating={isGeneratingOutline}
          outlineConfirmed={Boolean(confirmedSuperOutline || currentSuperOutline?.status === 'CONFIRMED' || currentStep > 0)}
          outlineConfirming={isConfirmingOutline}
          onGenerateOutline={async (values: OutlineGenerationInput) => {
            const targetWords = values.targetChapters * values.wordsPerChapter;
            outlineForm.setFieldsValue({ ...values, targetWords, volumeCount: 1 });
            await handleGenerateVolumes({
              ...values,
              targetWords,
              volumeCount: 1,
            });
          }}
          onSaveOutline={saveOutlineContent}
          onConfirmOutline={confirmSuperOutline}
          blueprintContent={currentVolumePreview}
          blueprintRequirement={currentVolumeRequirement}
          blueprintGenerating={isGeneratingCurrentVolumePreview}
          blueprintConfirmed={confirmedBlueprintVolumeId !== null}
          blueprintVolumeNumber={selectedVolumeNumber}
          onBlueprintRequirementChange={setCurrentVolumeRequirement}
          onInvalidateBlueprint={() => {
            setConfirmedBlueprintVolumeId(null);
            setCurrentVolumePreview('');
            setCurrentVolumeRequirement('');
          }}
          onOpenSettings={openWorkflowSettings}
          onGenerateBlueprint={(requirement = '', mode = 'fresh') => {
            const blueprintSelection = getBlueprintVolumeSelection();
            return streamCurrentVolumeBlueprint(requirement, {
              model: selectedOutlineModel,
              regenerationMode: mode,
              currentVolumeId: blueprintSelection.id || undefined,
              currentVolumeNumber: blueprintSelection.number,
            });
          }}
          onStartWriting={() => {
            if (!confirmedBlueprintVolumeId) return;
            navigate(`/novels/${novelId}/writing-studio`, {
              state: { initialVolumeId: confirmedBlueprintVolumeId, sessionData: null }
            });
          }}
        />
      )}

      {/* Legacy outline screen retained temporarily while the volume entry is migrated. */}
      {false && currentStep === 0 && (
        <Card
          title={
            <div style={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
              <div style={{
                width: '28px',
                height: '28px',
                borderRadius: '8px',
                background: 'linear-gradient(135deg, #667eea 0%, #764ba2 100%)',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                color: 'white',
                fontSize: '14px',
                fontWeight: 700,
                boxShadow: '0 4px 10px rgba(118, 75, 162, 0.3)'
              }}>
                1
              </div>
              <span style={{ fontSize: '18px', fontWeight: 600, color: '#1f2937' }}>
                生成小说大纲
              </span>
            </div>
          }
          style={{
            marginBottom: 24,
            border: 'none',
            boxShadow: '0 4px 20px rgba(0,0,0,0.08)',
            borderRadius: '16px'
          }}
        >
          {/* 任务进度条 - 美化版 */}
          {taskProgress && (
            <div style={{
              marginBottom: 24,
              background: '#ffffff',
              borderRadius: '16px',
              padding: '24px',
              boxShadow: '0 4px 20px rgba(0,0,0,0.05)',
              border: '1px solid rgba(226, 232, 240, 0.8)',
              position: 'relative',
              overflow: 'hidden'
            }}>
              {/* 背景装饰 */}
              <div style={{
                position: 'absolute',
                top: 0,
                right: 0,
                width: '150px',
                height: '150px',
                background: 'radial-gradient(circle, rgba(99, 102, 241, 0.05) 0%, rgba(255,255,255,0) 70%)',
                pointerEvents: 'none'
              }} />

              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '16px' }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
                  <div style={{
                    width: '32px',
                    height: '32px',
                    borderRadius: '8px',
                    background: 'rgba(99, 102, 241, 0.1)',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    color: '#6366f1'
                  }}>
                    <ReloadOutlined spin style={{ fontSize: '16px' }} />
                  </div>
                  <div>
                    <div style={{ fontWeight: 600, color: '#1f2937', fontSize: '15px' }}>任务进行中</div>
                    <div style={{ fontSize: '12px', color: '#6b7280' }}>AI 正在全力处理您的请求</div>
                  </div>
                </div>
                <div style={{ 
                  fontWeight: 700, 
                  color: '#6366f1', 
                  fontSize: '18px',
                  fontVariantNumeric: 'tabular-nums'
                }}>
                  {taskProgress?.percentage ?? 0}%
                </div>
              </div>
              
              <Progress
                percent={taskProgress?.percentage ?? 0}
                status="active"
                strokeColor={{ '0%': '#6366f1', '100%': '#8b5cf6' }}
                showInfo={false}
                trailColor="#f3f4f6"
                strokeWidth={10}
                style={{ marginBottom: '12px' }}
              />
              
              <div style={{ 
                display: 'flex', 
                alignItems: 'center', 
                gap: '8px', 
                fontSize: '13px', 
                color: '#4b5563',
                background: '#f8fafc',
                padding: '8px 12px',
                borderRadius: '8px',
                border: '1px solid #f1f5f9'
              }}>
                <RobotOutlined style={{ color: '#6366f1' }} />
                {taskProgress?.message || '正在生成'}
              </div>
            </div>
          )}

          {!hasSuperOutline ? (
              <div style={{
              maxWidth: '1000px', 
              margin: '0 auto',
              padding: '40px 20px'
            }}>
              {/* 生成中状态 */}
              {isGeneratingOutline ? (
                <div>
                  {/* 精简的顶部提示 - 苹果简约风格 */}
                  <div style={{ 
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    gap: '16px',
                    marginBottom: '28px',
                    padding: '20px 28px',
                    background: 'linear-gradient(135deg, #3b82f6 0%, #2563eb 100%)',
                    borderRadius: '16px',
                    color: 'white',
                    boxShadow: '0 4px 20px rgba(59, 130, 246, 0.25)'
                  }}>
                    <div className="vm-generating-badge vm-generating-badge--outline">
                      <RobotOutlined style={{ fontSize: '18px', color: 'white' }} />
                    </div>
                    <div style={{ flex: 1 }}>
                      <div style={{ fontSize: '17px', fontWeight: 600, marginBottom: '4px' }}>
                        AI 正在为您生成大纲
                      </div>
                      <div style={{ fontSize: '14px', opacity: 0.9 }}>
                        请稍候，精彩的故事即将呈现...
                      </div>
                    </div>
                    <div className="vm-generating-live-dot" style={{
                      width: '8px',
                      height: '8px',
                      borderRadius: '50%',
                      background: '#22c55e',
                      boxShadow: '0 0 16px #22c55e'
                    }} />
                  </div>

                  {/* 大纲内容展示卡片 */}
              <Card
                style={{
                      borderRadius: '16px',
                      border: '1px solid #e2e8f0',
                      boxShadow: '0 4px 24px rgba(0, 0, 0, 0.06)',
                      overflow: 'hidden',
                      background: '#ffffff'
                    }}
                    bodyStyle={{ padding: 0 }}
                  >
                    {/* 卡片头部 */}
                    <div style={{
                      background: 'linear-gradient(135deg, #f8fafc 0%, #f1f5f9 100%)',
                      borderBottom: '2px solid #e2e8f0',
                      padding: '16px 24px',
                      display: 'flex',
                      alignItems: 'center',
                      gap: '12px'
                    }}>
                      <div style={{
                        width: '36px',
                        height: '36px',
                        borderRadius: '10px',
                        background: 'var(--primary-600)',
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'center',
                        fontSize: '18px',
                        boxShadow: '0 2px 8px rgba(102, 126, 234, 0.3)'
                      }}>
                        <BookOutlined style={{ fontSize: '18px', color: 'white' }} />
                      </div>
                      <div style={{ flex: 1 }}>
                        <div style={{ fontSize: '16px', fontWeight: 600, color: '#1e293b' }}>
                          故事大纲
                        </div>
                        <div style={{ fontSize: '12px', color: '#64748b', marginTop: '2px' }}>
                          AI 正在实时生成内容
                        </div>
                      </div>
                      <div style={{
                        padding: '4px 12px',
                        background: 'rgba(102, 126, 234, 0.1)',
                        borderRadius: '6px',
                        fontSize: '12px',
                        color: '#667eea',
                        fontWeight: 500
                      }}>
                        生成中
                      </div>
                    </div>

                    {/* 大纲内容区 */}
                    <div className="outline-content">
                      {(currentSuperOutline as any)?.plotStructure ? (
                        <div className="outline-content-wrapper" style={{ animation: 'fadeIn 0.3s ease-in' }}>
                          <div className="outline-markdown">
                            {isGeneratingOutline ? (
                              <div style={{ whiteSpace: 'pre-wrap', wordBreak: 'break-word' }}>
                                {(currentSuperOutline as any).plotStructure}
                              </div>
                            ) : (
                              <ReactMarkdown remarkPlugins={[remarkGfm, remarkBreaks]}>
                                {(currentSuperOutline as any).plotStructure}
                              </ReactMarkdown>
                            )}
                          </div>
                        </div>
                      ) : (
                        <div style={{
                          textAlign: 'center',
                          padding: '80px 20px',
                          color: '#94a3b8'
                        }}>
                          <div className="vm-generating-placeholder-icon" style={{
                            fontSize: '56px',
                            marginBottom: '20px'
                          }}>
                            <ClockCircleOutlined style={{ fontSize: 52 }} />
                          </div>
                          <div style={{
                        fontSize: '16px',
                            fontWeight: 500,
                            color: '#64748b',
                            marginBottom: '8px'
                          }}>
                            AI 正在构思您的故事
                          </div>
                          <div style={{
                            fontSize: '13px',
                            color: '#94a3b8'
                          }}>
                            内容将实时显示在这里
                          </div>
                        </div>
                      )}
                    </div>
              </Card>
                </div>
              ) : (
                /* 等待生成状态 */
                <div style={{ textAlign: 'center', padding: '72px 20px' }}>
                  <div style={{
                    width: 56,
                    height: 56,
                    borderRadius: 16,
                    background: '#f8fafc',
                    border: '1px solid #e2e8f0',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    margin: '0 auto 18px'
                  }}>
                    <SettingOutlined style={{ fontSize: 24, color: '#334155' }} />
                  </div>
                  <Title level={3} style={{ marginBottom: 8, color: '#0f172a', fontSize: 22 }}>
                    开始创作前，请先设定参数
                  </Title>
                  <Text style={{ fontSize: 14, color: '#64748b', display: 'block', marginBottom: 20 }}>
                    系统将根据参数生成故事大纲与当前卷蓝图。
                  </Text>
                  <Alert
                    type="info"
                    showIcon
                    message="如果弹窗已关闭，可点击下方按钮重新打开参数设置。"
                    style={{
                      maxWidth: 560,
                      margin: '0 auto 20px',
                      textAlign: 'left',
                      borderRadius: 12
                    }}
                  />
                  <div>
                    <Button
                      type="primary"
                      size="large"
                      icon={<SettingOutlined />}
                      onClick={() => {
                        // 重置所有状态
                        setIsGeneratingOutline(false);
                        setCurrentSuperOutline(null);
                        setLoading(false);
                        setIsGenerating(false);
                        // 打开配置弹窗
                        setSettingsOnly(false);
                        setQuickStartVisible(true);
                        loadOutlineTemplates();
                        loadVolumeTemplates();
                        message.info('请重新配置参数');
                      }}
                      style={{
                        height: 44,
                        fontSize: 15,
                        borderRadius: 12,
                        padding: '0 28px',
                        fontWeight: 600
                      }}
                    >
                      打开参数设置
                    </Button>
                  </div>
                </div>
              )}
            </div>
          ) : (
            /* 生成完成状态 - 使用和生成中一样的风格 */
            <div style={{ 
              maxWidth: '1000px', 
              margin: '0 auto',
              padding: '40px 20px'
            }}>
              {/* 成功提示横条 */}
              <div style={{ 
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                gap: '12px',
                marginBottom: '24px',
                padding: '16px 24px',
                background: 'linear-gradient(135deg, #52c41a 0%, #73d13d 100%)',
                  borderRadius: '12px',
                color: 'white',
                boxShadow: '0 4px 16px rgba(82, 196, 26, 0.25)'
              }}>
                <div style={{
                  width: '32px',
                  height: '32px',
                  borderRadius: '50%',
                  background: 'rgba(255, 255, 255, 0.2)',
                  backdropFilter: 'blur(10px)',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  fontSize: '18px'
                }}>
                  <CheckCircleOutlined style={{ fontSize: 18, color: 'white' }} />
                </div>
                <div style={{ flex: 1 }}>
                  <div style={{ fontSize: '16px', fontWeight: 600, marginBottom: '2px' }}>
                    大纲生成完成
                  </div>
                  <div style={{ fontSize: '13px', opacity: 0.9 }}>
                    您可以查看大纲内容，或进行调整后确认
                  </div>
                </div>
              </div>

              {/* 大纲内容展示卡片 - 和生成中一样的风格 */}
                <Card
                  style={{
                  borderRadius: '16px',
                  border: '1px solid #e2e8f0',
                  boxShadow: '0 4px 24px rgba(0, 0, 0, 0.06)',
                  overflow: 'hidden',
                  background: '#ffffff',
                  marginBottom: '24px'
                }}
                bodyStyle={{ padding: 0 }}
              >
                {/* 卡片头部 */}
                <div style={{
                  background: 'linear-gradient(135deg, #f8fafc 0%, #f1f5f9 100%)',
                  borderBottom: '2px solid #e2e8f0',
                  padding: '16px 24px',
                  display: 'flex',
                  alignItems: 'center',
                  gap: '12px'
                }}>
                  <div style={{
                    width: '36px',
                    height: '36px',
                    borderRadius: '10px',
                    background: 'linear-gradient(135deg, #52c41a 0%, #73d13d 100%)',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    fontSize: '18px',
                    boxShadow: '0 2px 8px rgba(82, 196, 26, 0.3)'
                  }}>
                    <BookOutlined style={{ fontSize: '18px', color: 'white' }} />
                  </div>
                  <div style={{ flex: 1 }}>
                    <div style={{ fontSize: '16px', fontWeight: 600, color: '#1e293b' }}>
                      故事大纲
                    </div>
                    <div style={{ fontSize: '12px', color: '#64748b', marginTop: '2px' }}>
                      AI 已为您生成完整大纲
                    </div>
                  </div>
                  <div style={{
                    padding: '4px 12px',
                    background: 'rgba(82, 196, 26, 0.1)',
                    borderRadius: '6px',
                    fontSize: '12px',
                    color: '#52c41a',
                    fontWeight: 500
                  }}>
                    已完成
                  </div>
                </div>

                {/* 大纲内容区 */}
                {!isEditingOutline ? (
                  <div className="outline-content">
                    <div className="outline-content-wrapper">
                      <div className="outline-markdown">
                        <ReactMarkdown remarkPlugins={[remarkGfm, remarkBreaks]}>
                          {((currentSuperOutline as any)?.plotStructure) || '大纲内容加载中...'}
                        </ReactMarkdown>
                      </div>
                    </div>
                  </div>
                ) : (
                  <div style={{ padding: '28px', background: '#ffffff' }}>
                    <TextArea
                      value={editedOutlineContent}
                      onChange={(e) => setEditedOutlineContent(e.target.value)}
                      placeholder="请输入大纲内容..."
                      style={{
                        minHeight: '450px',
                        maxHeight: '650px',
                        fontSize: '15px',
                        lineHeight: '1.9',
                        fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Microsoft YaHei", sans-serif',
                        border: '2px solid #e2e8f0',
                        borderRadius: '8px',
                        padding: '16px',
                        resize: 'vertical'
                      }}
                    />
                  </div>
                )}
                    </Card>

              {!isEditingOutline && (
                <div
                  style={{
                    maxWidth: 560,
                    margin: '0 auto 28px',
                    padding: '20px 22px',
                    background: 'linear-gradient(135deg, #f8fffe 0%, #ecfeff 100%)',
                    border: '1px solid #c7f9f1',
                    borderRadius: '18px',
                    boxShadow: '0 12px 30px rgba(15, 118, 110, 0.08)',
                    textAlign: 'left'
                  }}
                >
                  <div style={{ fontSize: '15px', fontWeight: 600, color: '#134e4a', marginBottom: 8 }}>
                    当前卷蓝图模板
                  </div>
                  <div style={{ fontSize: '13px', color: '#4b5563', marginBottom: 14, lineHeight: 1.7 }}>
                    只影响本次确认后的当前卷蓝图，不会重新生成当前大纲。
                  </div>
                  <OutlineTemplateSelect
                    value={selectedVolumeTemplateId}
                    options={volumeTemplates}
                    loading={loadingVolumeTemplates}
                    onChange={(val) => {
                      setSelectedVolumeTemplateId(val);
                      outlineForm.setFieldValue('volumeTemplateId', val);
                      saveGenerationParams({ volumeTemplateId: val });
                    }}
                  />
                  <div className="vm-template-hint">
                    {selectedVolumeTemplate?.description || '未选择时使用系统默认当前卷蓝图提示词。'}
                  </div>
                </div>
              )}

              {/* 操作按钮 */}
              <div style={{ textAlign: 'center' }}>
                {!isEditingOutline ? (
                  <Space size="large">
                    <Button
                      icon={<EditOutlined />}
                      onClick={startEditingOutline}
                      size="large"
                      style={{
                        height: '48px',
                        padding: '0 28px',
                        borderRadius: '12px',
                        border: '1px solid #d9d9d9',
                        fontSize: '15px',
                        fontWeight: 500
                      }}
                    >
                      编辑大纲
                    </Button>
                    <Button
                      icon={<ReloadOutlined />}
                      onClick={() => setOutlineGenerationVisible(true)}
                      size="large"
                      style={{
                        height: '48px',
                        padding: '0 28px',
                        borderRadius: '12px',
                        border: '1px solid #d9d9d9',
                        fontSize: '15px',
                        fontWeight: 500
                      }}
                    >
                      重新生成
                    </Button>
                    <Button
                      type="primary"
                      icon={<ArrowRightOutlined />}
                      onClick={confirmSuperOutline}
                      loading={isConfirmingOutline}
                      size="large"
                      style={{
                        height: '48px',
                        padding: '0 32px',
                        borderRadius: '12px',
                        background: 'var(--primary-600)',
                        border: 'none',
                        boxShadow: '0 4px 15px rgba(102, 126, 234, 0.4)',
                        fontSize: '15px',
                        fontWeight: 500
                      }}
                    >
                      {isConfirmingOutline ? '正在确认...' : '确认大纲'}
                    </Button>
                  </Space>
                ) : (
                  <Space size="large">
                    <Button
                      onClick={cancelEditingOutline}
                      size="large"
                      style={{
                        height: '48px',
                        padding: '0 28px',
                        borderRadius: '12px',
                        border: '1px solid #d9d9d9',
                        fontSize: '15px',
                        fontWeight: 500
                      }}
                    >
                      取消
                    </Button>
                    <Button
                      type="primary"
                      icon={<CheckCircleOutlined />}
                      onClick={saveEditedOutline}
                      loading={isConfirmingOutline}
                      size="large"
                      style={{
                        height: '48px',
                        padding: '0 32px',
                        borderRadius: '12px',
                        background: 'linear-gradient(135deg, #10b981 0%, #059669 100%)',
                        border: 'none',
                        boxShadow: '0 4px 15px rgba(16, 185, 129, 0.4)',
                        fontSize: '15px',
                        fontWeight: 500
                      }}
                    >
                      {isConfirmingOutline ? '保存中...' : '保存大纲'}
                    </Button>
                  </Space>
                )}
              </div>
            </div>
          )}
                    </Card>
      )}

      {/* 第一步：第一卷蓝图预览。生成结果在确认前不会写入卷表。 */}
      {false && currentStep === 1 && volumes.length === 0 && (
        <div style={{ maxWidth: 1240, margin: '0 auto', padding: '20px 20px 32px' }}>
          <Card
            title={null}
            style={{ borderRadius: 8, border: '1px solid #d9e2ec', overflow: 'hidden' }}
            bodyStyle={{ padding: 0 }}
          >
            <div style={{ padding: '22px 24px', borderBottom: '1px solid #d9e2ec', display: 'flex', alignItems: 'center', gap: 12 }}>
              <BookOutlined style={{ fontSize: 20, color: '#1677ff' }} />
              <div style={{ flex: 1 }}>
                <div style={{ fontSize: 16, fontWeight: 600, color: '#1f2937' }}>第一卷蓝图</div>
                <div style={{ fontSize: 13, color: '#64748b', marginTop: 2 }}>
                  {isGeneratingCurrentVolumePreview ? 'AI 正在实时规划本卷故事与单元剧情' : '确认后保存第一卷并进入写作'}
                </div>
              </div>
              {isGeneratingCurrentVolumePreview && <Tag color="processing">生成中</Tag>}
              {!isGeneratingCurrentVolumePreview && currentVolumePreview.trim() && <Tag color="success">待确认</Tag>}
            </div>

            <div style={{ padding: '24px 30px' }}>
              {currentVolumePreview.trim() ? (
                <div className="first-volume-preview-markdown" style={{ minHeight: 320, maxHeight: '52vh', overflow: 'auto', padding: '0 8px' }}>
                  <ReactMarkdown remarkPlugins={[remarkGfm, remarkBreaks]}>{currentVolumePreview}</ReactMarkdown>
                </div>
              ) : (
                <div style={{ minHeight: 280, display: 'grid', placeItems: 'center', color: '#64748b' }}>
                  {isGeneratingCurrentVolumePreview ? '正在生成第一卷蓝图...' : '第一卷蓝图尚未生成'}
                </div>
              )}
            </div>

            <div style={{ padding: '20px 30px 26px', borderTop: '1px solid #d9e2ec' }}>
              <TextArea
                value={currentVolumeRequirement}
                onChange={(event) => setCurrentVolumeRequirement(event.target.value)}
                placeholder="输入本次希望调整的方向，例如：开局更紧凑、加强某个角色、降低升级节奏"
                autoSize={{ minRows: 3, maxRows: 5 }}
                disabled={isGeneratingCurrentVolumePreview || isConfirmingCurrentVolumePreview}
                maxLength={1200}
                showCount
              />
              <Space style={{ marginTop: 14, width: '100%', justifyContent: 'flex-end' }}>
                <Button
                  icon={<ReloadOutlined spin={isGeneratingCurrentVolumePreview} />}
                  onClick={() => {
                    const blueprintSelection = getBlueprintVolumeSelection();
                    return streamCurrentVolumeBlueprint(currentVolumeRequirement, {
                      currentVolumeId: blueprintSelection.id || undefined,
                      currentVolumeNumber: blueprintSelection.number,
                    });
                  }}
                  loading={isGeneratingCurrentVolumePreview}
                  disabled={isConfirmingCurrentVolumePreview}
                >
                  {currentVolumePreview.trim() ? '按要求重新生成' : `生成第${selectedVolumeNumber}卷`}
                </Button>
                <Button
                  type="primary"
                  icon={<CheckCircleOutlined />}
                  onClick={() => {
                    const blueprintSelection = getBlueprintVolumeSelection();
                    void persistCurrentVolumeBlueprint(currentVolumePreview, undefined, {
                      currentVolumeId: blueprintSelection.id || undefined,
                      currentVolumeNumber: blueprintSelection.number,
                    });
                  }}
                  loading={isConfirmingCurrentVolumePreview}
                  disabled={isGeneratingCurrentVolumePreview || !currentVolumePreview.trim()}
                >
                  开始创作
                </Button>
              </Space>
            </div>
          </Card>
        </div>
      )}

      {/* 已由上方的预览流程替代，保留旧版轮询界面以避免一次性删除大段历史代码。 */}
      {false && currentStep === 1 && volumes.length === 0 && (
        <Card
          title={null}
          style={{
            marginBottom: 24,
            border: 'none',
            boxShadow: '0 4px 20px rgba(0,0,0,0.08)',
            borderRadius: '16px',
            overflow: 'hidden'
          }}
        >
            <div style={{
            maxWidth: '1000px', 
            margin: '0 auto',
            padding: '40px 20px'
          }}>
            {/* 生成中状态 */}
            {(isConfirmingOutline || (taskProgress?.percentage ?? 0) > 0) ? (
              <div>
                {/* 精简的顶部提示 */}
                <div style={{ 
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  gap: '12px',
                  marginBottom: '24px',
                  padding: '16px 24px',
              background: 'var(--primary-600)',
                  borderRadius: '12px',
                  color: 'white',
                  boxShadow: '0 4px 16px rgba(102, 126, 234, 0.25)'
                }}>
                  <div className="vm-generating-badge vm-generating-badge--compact">
              <BarChartOutlined style={{ fontSize: 18, color: 'white' }} />
            </div>
                  <div style={{ flex: 1 }}>
                    <div style={{ fontSize: '16px', fontWeight: 600, marginBottom: '2px' }}>
                      AI 正在为您生成当前卷蓝图
                    </div>
                    <div style={{ fontSize: '13px', opacity: 0.9 }}>
                      请稍候，正在规划本卷故事与单元剧情...
                    </div>
                  </div>
                  <div className="vm-generating-live-dot" style={{
                    width: '6px',
                    height: '6px',
                    borderRadius: '50%',
                    background: '#52c41a',
                    boxShadow: '0 0 12px #52c41a'
                  }} />
                </div>

                {/* 进度卡片 */}
                <Card
                  style={{
                    borderRadius: '16px',
                    border: '1px solid #e2e8f0',
                    boxShadow: '0 4px 24px rgba(0, 0, 0, 0.06)',
                    overflow: 'hidden',
                    background: '#ffffff'
                  }}
                  bodyStyle={{ padding: 0 }}
                >
                  {/* 卡片头部 */}
                  <div style={{
                    background: 'linear-gradient(135deg, #f8fafc 0%, #f1f5f9 100%)',
                    borderBottom: '2px solid #e2e8f0',
                    padding: '16px 24px',
                    display: 'flex',
                    alignItems: 'center',
                    gap: '12px'
                  }}>
                    <div style={{
                      width: '36px',
                      height: '36px',
                      borderRadius: '10px',
                      background: 'var(--primary-600)',
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      fontSize: '18px',
                      boxShadow: '0 2px 8px rgba(102, 126, 234, 0.3)'
                    }}>
                      <BarChartOutlined style={{ fontSize: 18, color: 'white' }} />
                    </div>
                    <div style={{ flex: 1 }}>
                      <div style={{ fontSize: '16px', fontWeight: 600, color: '#1e293b' }}>
                        生成进度
                      </div>
                      <div style={{ fontSize: '12px', color: '#64748b', marginTop: '2px' }}>
                        AI 正在实时生成当前卷蓝图
                      </div>
                    </div>
                    <div style={{
                      padding: '4px 12px',
                      background: 'rgba(102, 126, 234, 0.1)',
                      borderRadius: '6px',
                      fontSize: '12px',
                      color: '#667eea',
                      fontWeight: 500
                    }}>
                      生成中
                    </div>
                  </div>

                  {/* 进度内容区 */}
                  <div style={{
                    padding: '28px',
                    minHeight: '200px',
                    background: '#ffffff'
                  }}>
                    <Progress
                      percent={taskProgress?.percentage || 0}
                      status={(taskProgress?.percentage || 0) === 100 ? 'success' : 'active'}
                      strokeColor={{
                        '0%': '#667eea',
                        '100%': '#764ba2',
                      }}
                      strokeWidth={12}
                      style={{ marginBottom: 16 }}
                    />
                    <div style={{ 
                      textAlign: 'center',
                      fontSize: '15px',
                      color: '#334155',
                      fontWeight: 500
                    }}>
                      {taskProgress?.message || '正在分析大纲并生成当前卷蓝图...'}
                    </div>
                    
                    {/* 取消按钮 */}
                    <div style={{ textAlign: 'center', marginTop: '16px' }}>
                      <Button 
                        danger 
                        onClick={cancelVolumeGeneration}
                        style={{ 
                          borderRadius: '8px',
                          fontWeight: 500
                        }}
                      >
                        取消生成
                      </Button>
                    </div>
                    
                    <Alert
                      type="info"
                      showIcon
                      message="当前卷蓝图生成中"
                      description="系统正在根据您确认的大纲规划本卷故事与单元剧情，通常需要 1-2 分钟，请耐心等待。"
                      style={{ marginTop: 24, borderRadius: 12 }}
                    />
                  </div>
                </Card>
              </div>
            ) : (
              /* 等待开始状态 */
              <div style={{ textAlign: 'center', padding: '60px 20px' }}>
                <div style={{
                  width: '120px',
                  height: '120px',
                  borderRadius: '50%',
                  background: 'var(--primary-600)',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  margin: '0 auto 32px',
                  fontSize: '64px',
                  boxShadow: '0 12px 40px rgba(102, 126, 234, 0.3)'
                }}>
                  <BarChartOutlined style={{ fontSize: 54, color: 'white' }} />
                </div>
                <Title level={2} style={{ marginBottom: '16px', color: '#1f2937', fontSize: '32px' }}>
                  准备生成当前卷蓝图
                </Title>
                <Text style={{ fontSize: '16px', color: '#6b7280', display: 'block', marginBottom: '24px' }}>
                  AI 将根据您确认的大纲生成详细的当前卷蓝图
                </Text>
                
              <div style={{
                  marginTop: '32px',
                  padding: '20px',
                  background: '#f8fafc',
                borderRadius: '12px',
                  border: '1px solid #e2e8f0',
                  textAlign: 'left',
                  maxWidth: '600px',
                  margin: '32px auto 0'
                }}>
                  <div style={{ fontSize: '14px', color: '#475569', lineHeight: '1.8' }}>
                    <div style={{ marginBottom: '12px' }}>
                      <strong>即将进行：</strong>
                    </div>
                    <div style={{ paddingLeft: '20px' }}>
                      • 分析大纲内容和结构<br/>
                      • 生成当前卷大致故事<br/>
                      • 设计本卷单元剧情<br/>
                      • 保留后续卷方向和钩子
                    </div>
                  </div>
                </div>
              </div>
            )}
          </div>
        </Card>
      )}

      {/* 第二步：卷列表和写作 */}
      {false && currentStep === 2 && volumes.length > 0 && (
        <div style={{ position: 'relative', paddingBottom: '100px' }}>
          <Card
            title={null}
            style={{
              marginBottom: 20,
              border: '1px solid rgba(226, 232, 240, 0.8)',
              boxShadow: '0 4px 20px rgba(15, 23, 42, 0.04), 0 1px 3px rgba(15, 23, 42, 0.02)',
              borderRadius: '16px',
              background: 'linear-gradient(135deg, #ffffff 0%, #fefefe 100%)'
            }}
            bodyStyle={{ padding: '20px 24px' }}
          >
            {/* 卷列表 */}
            <div style={{ marginBottom: 20 }}>
              <div className="volume-list-toolbar">
                <div className="volume-list-title-group">
                  <div className="volume-list-icon">
                    <BookOutlined />
                  </div>
                  <div className="volume-list-title-meta">
                    <Title level={4} style={{ margin: 0, color: '#0f172a', fontWeight: 700, fontSize: '18px', letterSpacing: '-0.02em' }}>
                      卷列表
                    </Title>
                    <Text type="secondary" style={{ fontSize: '12px', color: '#64748b', fontWeight: 500 }}>
                      已生成 {volumes.length} 个卷蓝图，当前先写当前卷
                    </Text>
                  </div>
                </div>
                <div className="volume-list-actions">
                  <Tooltip title={isRegeneratingVolumes ? '正在重新生成当前卷蓝图' : '重新生成当前卷蓝图'}>
                    <Button
                      aria-label={isRegeneratingVolumes ? '正在重新生成当前卷蓝图' : '重新生成当前卷蓝图'}
                      className="volume-list-refresh-button"
                      icon={<ReloadOutlined spin={isRegeneratingVolumes} />}
                      loading={isRegeneratingVolumes}
                      disabled={isRegeneratingVolumes}
                      onClick={async (e) => {
                        e.stopPropagation();
                        const sortedVolumes = [...volumes].sort((a, b) => {
                          const numberDiff = Number(a.volumeNumber || 0) - Number(b.volumeNumber || 0);
                          if (numberDiff !== 0) return numberDiff;
                          return Number(a.chapterStart || 0) - Number(b.chapterStart || 0);
                        });
                        const regenerationTarget = sortedVolumes[sortedVolumes.length - 1];
                        if (!regenerationTarget?.id) {
                          message.warning('未找到可重新生成的当前卷');
                          return;
                        }
                        Modal.confirm({
                          title: `重新生成${regenerationTarget.title || `第${regenerationTarget.volumeNumber}卷`}蓝图`,
                          content: '只会原位更新当前卷蓝图，并清理本卷尚未写作部分的旧章纲。其他卷、已写正文和已写章节对应的章纲都会保留。',
                          okText: '确认重新生成',
                          cancelText: '取消',
                          onOk: async () => {
                            try {
                              setIsRegeneratingVolumes(true);
                              isRegeneratingRef.current = true;
                              setFakeProgress(0);
                              fakeProgressRef.current = 0;
                              setRegenerateProgress({ percentage: 0, message: '正在提交重新生成任务...' });

                              // 启动假进度条动画：每500ms增加5-10%，最多到85%
                              const fakeProgressInterval = setInterval(() => {
                                if (fakeProgressRef.current >= 85) {
                                  clearInterval(fakeProgressInterval);
                                  return;
                                }
                                const increment = Math.floor(Math.random() * 6) + 5; // 5-10%
                                fakeProgressRef.current = Math.min(fakeProgressRef.current + increment, 85);
                                setFakeProgress(fakeProgressRef.current);
                              }, 500);

                              const volumeTemplateId = getSelectedVolumeTemplateId();
                              const response = await api.post(
                                `/volumes/${novelId}/generate-from-outline`,
                                withAIConfig({
                                  currentVolumeOnly: true,
                                  generationMode: 'current_volume',
                                  volumeCount: 1,
                                  replaceVolumeId: Number(regenerationTarget.id),
                                  ...(volumeTemplateId ? { volumeTemplateId } : {})
                                }, {
                                  model: selectedOutlineModel
                                })
                              );

                              if (response.data?.taskId) {
                                const taskId = response.data.taskId;
                                setRegenerateProgress({ percentage: 10, message: '已提交任务，正在保留已写内容并重生成蓝图...' });

                                // 开始轮询任务状态
                                const pollInterval = setInterval(async () => {
                                  try {
                                    const taskResp = await api.get(`/ai-tasks/${taskId}`);
                                    const task = taskResp.data || taskResp;

                                    // 更新进度：使用真实进度和假进度的较大值（通过 ref 读取真实假进度值）
                                    if (task.progress !== undefined) {
                                      const realProgress = task.progress;
                                      fakeProgressRef.current = Math.max(fakeProgressRef.current, realProgress);
                                      setFakeProgress(fakeProgressRef.current);
                                      setRegenerateProgress({
                                        percentage: fakeProgressRef.current,
                                        message: task.message || '正在重新生成当前卷蓝图...'
                                      });
                                    }

                                    if (task.status === 'COMPLETED') {
                                      clearInterval(pollInterval);
                                      clearInterval(fakeProgressInterval);
                                      setFakeProgress(100);
                                      fakeProgressRef.current = 100;
                                      setRegenerateProgress({ percentage: 100, message: '重新生成完成！' });
                                      message.success('当前卷蓝图重新生成完成');

                                      // 延迟一下再刷新，让用户看到100%
                                      setTimeout(() => {
                                        setIsRegeneratingVolumes(false);
                                        isRegeneratingRef.current = false;
                                        setRegenerateProgress(null);
                                        setFakeProgress(0);
                                        fakeProgressRef.current = 0;
                                        loadVolumes();
                                      }, 1000);
                                    } else if (task.status === 'FAILED') {
                                      clearInterval(pollInterval);
                                      clearInterval(fakeProgressInterval);
                                      setIsRegeneratingVolumes(false);
                                      isRegeneratingRef.current = false;
                                      setRegenerateProgress(null);
                                      setFakeProgress(0);
                                      fakeProgressRef.current = 0;
                                      message.error('当前卷蓝图生成失败: ' + (task.error || '未知错误'));
                                    }
                                  } catch (err) {
                                    console.error('轮询任务状态失败:', err);
                                  }
                                }, 2000);

                                // 10分钟后停止轮询（通过 ref 读取真实状态，避免过期闭包）
                                setTimeout(() => {
                                  clearInterval(pollInterval);
                                  clearInterval(fakeProgressInterval);
                                  if (isRegeneratingRef.current) {
                                    setIsRegeneratingVolumes(false);
                                    isRegeneratingRef.current = false;
                                    setRegenerateProgress(null);
                                    setFakeProgress(0);
                                    fakeProgressRef.current = 0;
                                    message.warning('任务超时，请刷新页面查看结果');
                                  }
                                }, 600000);
                              } else {
                                clearInterval(fakeProgressInterval);
                                setFakeProgress(100);
                                fakeProgressRef.current = 100;
                                setRegenerateProgress({ percentage: 100, message: '重新生成完成！' });
                                setTimeout(() => {
                                  setIsRegeneratingVolumes(false);
                                  isRegeneratingRef.current = false;
                                  setRegenerateProgress(null);
                                  setFakeProgress(0);
                                  fakeProgressRef.current = 0;
                                  loadVolumes();
                                }, 1000);
                              }
                            } catch (error: any) {
                              console.error('重新生成当前卷蓝图失败:', error);
                              setIsRegeneratingVolumes(false);
                              isRegeneratingRef.current = false;
                              setRegenerateProgress(null);
                              setFakeProgress(0);
                              fakeProgressRef.current = 0;
                              message.error(formatAIErrorMessage(error));
                            }
                          }
                        });
                      }}
                    />
                  </Tooltip>
                </div>
              </div>

              {/* 卷列表容器 - 优化布局，一行4个 */}
              <div style={{
                maxHeight: 'calc(100vh - 350px)',
                overflowY: 'auto',
                paddingRight: '8px',
                paddingTop: '8px',
                marginBottom: '24px'
              }}>
                <div style={{
                  display: 'grid',
                  gridTemplateColumns: 'repeat(4, 1fr)',
                  gap: '24px'
                }}>
              {volumes.map((volume) => (
                <Card
                  key={volume.id}
                  hoverable
                  onClick={() => handleViewDetails(volume)}
                  style={{
                    border: '1px solid rgba(226, 232, 240, 0.8)',
                    borderRadius: '14px',
                    background: 'linear-gradient(145deg, #ffffff 0%, #fafbfc 100%)',
                    transition: 'all 0.3s cubic-bezier(0.4, 0, 0.2, 1)',
                    boxShadow: '0 2px 8px rgba(15, 23, 42, 0.04)',
                    cursor: 'pointer',
                    height: '100%',
                    position: 'relative',
                    overflow: 'hidden'
                  }}
                  bodyStyle={{ padding: '16px' }}
                  onMouseEnter={(e) => {
                    e.currentTarget.style.boxShadow = '0 12px 24px rgba(59, 130, 246, 0.12)';
                    e.currentTarget.style.transform = 'translateY(-4px)';
                    e.currentTarget.style.borderColor = 'rgba(59, 130, 246, 0.3)';
                  }}
                  onMouseLeave={(e) => {
                    e.currentTarget.style.boxShadow = '0 2px 8px rgba(15, 23, 42, 0.04)';
                    e.currentTarget.style.transform = 'translateY(0)';
                    e.currentTarget.style.borderColor = 'rgba(226, 232, 240, 0.8)';
                  }}
                >
                  {/* 顶部装饰条 */}
                  <div style={{
                    position: 'absolute',
                    top: 0,
                    left: 0,
                    right: 0,
                    height: '3px',
                    background: 'linear-gradient(90deg, #3b82f6 0%, #8b5cf6 50%, #ec4899 100%)'
                  }} />

                  {/* 标题行 - 紧凑版 */}
                  <div style={{ marginBottom: 12 }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 8 }}>
                      <div style={{
                        width: 36,
                        height: 36,
                        borderRadius: '10px',
                        background: 'linear-gradient(135deg, #3b82f6 0%, #2563eb 100%)',
                        color: '#fff',
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'center',
                        fontSize: 15,
                        fontWeight: 700,
                        flexShrink: 0,
                        boxShadow: '0 3px 10px rgba(59, 130, 246, 0.25)'
                      }}>
                        {volume.volumeNumber}
                      </div>
                      <div style={{ flex: 1, minWidth: 0 }}>
                        <div style={{
                          fontSize: '14px',
                          fontWeight: 700,
                          color: '#0f172a',
                          marginBottom: 4,
                          overflow: 'hidden',
                          textOverflow: 'ellipsis',
                          whiteSpace: 'nowrap',
                          letterSpacing: '-0.01em'
                        }}>
                          {volume.title}
                        </div>
                        <Tag
                          style={{
                            background: 'linear-gradient(135deg, #ecfdf5 0%, #d1fae5 100%)',
                            color: '#059669',
                            border: '1px solid #a7f3d0',
                            borderRadius: '6px',
                            padding: '1px 8px',
                            fontSize: '11px',
                            fontWeight: 600
                          }}
                        >
                          ✓ 已生成
                        </Tag>
                      </div>
                    </div>
                  </div>

                  {/* 内容区域 - 紧凑版 */}
                  <div style={{ marginBottom: 12 }}>
                    <div style={{ marginBottom: 10 }}>
                      <div style={{
                        fontSize: '11px',
                        color: '#64748b',
                        marginBottom: 4,
                        fontWeight: 600,
                        textTransform: 'uppercase',
                        letterSpacing: '0.05em'
                      }}>
                        主题
                      </div>
                      <div style={{
                        fontSize: '12px',
                        color: '#334155',
                        lineHeight: '1.5',
                        overflow: 'hidden',
                        textOverflow: 'ellipsis',
                        display: '-webkit-box',
                        WebkitLineClamp: 2,
                        WebkitBoxOrient: 'vertical'
                      }}>
                        {volume.theme}
                      </div>
                    </div>

                    <div>
                      <div style={{
                        fontSize: '11px',
                        color: '#64748b',
                        marginBottom: 4,
                        fontWeight: 600,
                        textTransform: 'uppercase',
                        letterSpacing: '0.05em'
                      }}>
                        大纲预览
                      </div>
                      <div style={{
                        fontSize: '11px',
                        color: '#64748b',
                        lineHeight: '1.5',
                        overflow: 'hidden',
                        textOverflow: 'ellipsis',
                        display: '-webkit-box',
                        WebkitLineClamp: 2,
                        WebkitBoxOrient: 'vertical'
                      }}>
                        {volume.contentOutline || '暂无大纲'}
                      </div>
                    </div>
                  </div>

                  {/* 底部信息 - 紧凑版 */}
                  <div style={{
                    paddingTop: 10,
                    borderTop: '1px solid #f1f5f9',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    marginBottom: 10
                  }}>
                    <Text style={{ fontSize: '11px', color: '#64748b', fontWeight: 500 }}>
                      预计字数
                    </Text>
                    <Text strong style={{ fontSize: '13px', color: '#3b82f6', fontWeight: 700 }}>
                      {(volume.estimatedWordCount || 0).toLocaleString()} 字
                    </Text>
                  </div>

                  {/* 操作按钮 - 紧凑版 */}
                  <div style={{
                    display: 'flex',
                    gap: '8px'
                  }}>
                    <Button
                      size="small"
                      icon={<EyeOutlined />}
                      onClick={(e) => {
                        e.stopPropagation();
                        handleViewDetails(volume);
                      }}
                      style={{
                        flex: 1,
                        borderRadius: '8px',
                        border: '1.5px solid #e2e8f0',
                        height: '32px',
                        fontSize: '12px',
                        fontWeight: 500,
                        transition: 'all 0.2s ease'
                      }}
                      onMouseEnter={(e) => {
                        e.stopPropagation();
                        e.currentTarget.style.borderColor = '#3b82f6';
                        e.currentTarget.style.color = '#2563eb';
                        e.currentTarget.style.background = 'linear-gradient(135deg, #eff6ff 0%, #dbeafe 100%)';
                      }}
                      onMouseLeave={(e) => {
                        e.stopPropagation();
                        e.currentTarget.style.borderColor = '#e2e8f0';
                        e.currentTarget.style.color = '';
                        e.currentTarget.style.background = '';
                      }}
                    >
                      查看
                    </Button>
                    <Button
                      size="small"
                      type="primary"
                      icon={<EditOutlined />}
                      onClick={(e) => {
                        e.stopPropagation();
                        enterWriting(volume);
                      }}
                      style={{
                        flex: 1,
                        borderRadius: '8px',
                        height: '32px',
                        fontSize: '12px',
                        background: 'linear-gradient(135deg, #3b82f6 0%, #2563eb 100%)',
                        border: 'none',
                        fontWeight: 600,
                        boxShadow: '0 3px 8px rgba(59, 130, 246, 0.2)',
                        transition: 'all 0.2s ease'
                      }}
                      onMouseEnter={(e) => {
                        e.stopPropagation();
                        e.currentTarget.style.background = 'linear-gradient(135deg, #2563eb 0%, #1d4ed8 100%)';
                        e.currentTarget.style.boxShadow = '0 4px 12px rgba(59, 130, 246, 0.3)';
                      }}
                      onMouseLeave={(e) => {
                        e.stopPropagation();
                        e.currentTarget.style.background = 'linear-gradient(135deg, #3b82f6 0%, #2563eb 100%)';
                        e.currentTarget.style.boxShadow = '0 3px 8px rgba(59, 130, 246, 0.2)';
                      }}
                    >
                      写作
                    </Button>
                  </div>
                </Card>
              ))}
                </div>
              </div>
            </div>
          </Card>

          {/* 重新生成中的遮罩层 - 背景虚化 + 弹窗 */}
          {isRegeneratingVolumes && (
            <>
              {/* 背景虚化层 */}
              <div style={{
                position: 'fixed',
                top: 0,
                left: 0,
                right: 0,
                bottom: 0,
                background: 'rgba(0, 0, 0, 0.5)',
                backdropFilter: 'blur(8px)',
                WebkitBackdropFilter: 'blur(8px)',
                zIndex: 998,
                animation: 'fadeIn 0.3s ease-in-out'
              }} />
              
              {/* 中心弹窗 */}
              <div style={{
                position: 'fixed',
                top: '50%',
                left: '50%',
                transform: 'translate(-50%, -50%)',
                zIndex: 999,
                background: 'rgba(255, 255, 255, 0.98)',
                borderRadius: '20px',
                boxShadow: '0 25px 80px rgba(0, 0, 0, 0.4)',
                border: '1px solid rgba(102, 126, 234, 0.3)',
                minWidth: '520px',
                maxWidth: '600px',
                animation: 'slideIn 0.4s ease-out'
              }}>
                <div style={{
                  textAlign: 'center',
                  padding: '48px 40px'
                }}>
                  <ReloadOutlined spin style={{ 
                    fontSize: '64px', 
                    color: '#667eea', 
                    marginBottom: '28px',
                    filter: 'drop-shadow(0 4px 12px rgba(102, 126, 234, 0.3))'
                  }} />
                  <Title level={3} style={{ 
                    marginBottom: '20px', 
                    color: '#1f2937', 
                    fontWeight: 600,
                    fontSize: '24px'
                  }}>
                    正在重新生成当前卷蓝图
                  </Title>
                  <Text type="secondary" style={{ 
                    display: 'block', 
                    marginBottom: '36px', 
                    fontSize: '15px', 
                    lineHeight: '1.6',
                    color: '#6b7280'
                  }}>
                    {regenerateProgress?.message || '正在处理中，请稍候...'}
                  </Text>
                  
                  {/* 使用假进度条，平滑动画 */}
                  <Progress
                    percent={Math.max(fakeProgress, regenerateProgress?.percentage || 0)}
                    strokeColor={{
                      '0%': '#667eea',
                      '50%': '#764ba2',
                      '100%': '#f093fb'
                    }}
                    strokeWidth={12}
                    style={{ marginBottom: '28px' }}
                    strokeLinecap="round"
                    trailColor="#e5e7eb"
                  />
                  
                  <div style={{
                    background: 'linear-gradient(135deg, #f0f4ff 0%, #e8edff 100%)',
                    padding: '18px 24px',
                    borderRadius: '12px',
                    border: '1px solid #d0d9ff',
                    boxShadow: '0 2px 8px rgba(102, 126, 234, 0.1)'
                  }}>
                    <Text style={{ 
                      fontSize: '13px', 
                      color: '#4b5563', 
                      lineHeight: '1.8',
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      gap: '8px'
                    }}>
                      <BulbOutlined style={{ fontSize: 16, color: '#667eea' }} />
                      正在清理旧卷数据并基于当前大纲重新拆分，请勿关闭页面
                    </Text>
                  </div>
                </div>
              </div>
            </>
          )}

          {/* 开始创作按钮 - 固定在底部中间，美化版 */}
          <div style={{
            position: 'fixed',
            bottom: '32px',
            left: '50%',
            transform: 'translateX(-50%)',
            zIndex: 1000,
            textAlign: 'center'
          }}>
            <Button
              type="primary"
              size="large"
              icon={<PlayCircleOutlined />}
              onClick={startWritingFromFirstVolume}
              disabled={volumes.length === 0}
              style={{
                height: '52px',
                padding: '0 40px',
                fontSize: '16px',
                fontWeight: 600,
                borderRadius: '26px',
                background: 'linear-gradient(135deg, #3b82f6 0%, #2563eb 50%, #1d4ed8 100%)',
                border: 'none',
                boxShadow: '0 8px 24px rgba(59, 130, 246, 0.35), 0 4px 12px rgba(37, 99, 235, 0.2)',
                transition: 'all 0.3s cubic-bezier(0.4, 0, 0.2, 1)',
                display: 'flex',
                alignItems: 'center',
                gap: '8px'
              }}
              onMouseEnter={(e) => {
                e.currentTarget.style.transform = 'translateY(-2px)';
                e.currentTarget.style.boxShadow = '0 12px 32px rgba(59, 130, 246, 0.45), 0 6px 16px rgba(37, 99, 235, 0.25)';
                e.currentTarget.style.background = 'linear-gradient(135deg, #2563eb 0%, #1d4ed8 50%, #1e40af 100%)';
              }}
              onMouseLeave={(e) => {
                e.currentTarget.style.transform = 'translateY(0)';
                e.currentTarget.style.boxShadow = '0 8px 24px rgba(59, 130, 246, 0.35), 0 4px 12px rgba(37, 99, 235, 0.2)';
                e.currentTarget.style.background = 'linear-gradient(135deg, #3b82f6 0%, #2563eb 50%, #1d4ed8 100%)';
              }}
            >
              开始创作
            </Button>
          </div>
        </div>
      )}


      {/* 智能创作设置弹窗 */}
      <Modal
        title={
          <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
            <RobotOutlined style={{ color: '#1890ff' }} />
            配置AI创作工作室
          </div>
        }
        open={generateModalVisible}
        onCancel={() => setGenerateModalVisible(false)}
        onOk={() => generateForm.submit()}
        confirmLoading={loading}
        width={600}
      >
        <Form
          form={generateForm}
          layout="vertical"
          onFinish={handleGenerateVolumes}
          initialValues={{}}
        >
          <Form.Item
            name="basicIdea"
            label="基本创作构思"
            rules={[
              { required: true, message: '请输入创作构思' },
              {
                validator: (_, value) => {
                  if (value && value.length > 20000) {
                    return Promise.reject(new Error(`基本创作构思字数不能超过20000字（当前 ${value.length} 字）`));
                  }
                  return Promise.resolve();
                },
              },
            ]}
          >
            <TextArea
              rows={6}
              placeholder="请详细描述您的小说构思，包括故事背景、主要角色、核心冲突、独特设定等...&#10;&#10;描述越详细，后续当前卷蓝图越精准！"
              showCount={{
                formatter: ({ count }) => {
                  if (count > 20000) {
                    return <span style={{ color: '#ef4444' }}>已超过20000字限制（当前 {count} 字）</span>;
                  }
                  return null;
                },
              }}
            />
          </Form.Item>

          {/* 大纲字数限制 */}
          <Form.Item
            name="outlineWordLimit"
            label="大纲字数限制"
            initialValue={2000}
            tooltip="控制生成的大纲长度，建议2000-4000字"
          >
            <InputNumber
              min={1000}
              max={10000}
              step={500}
              style={{ width: '100%' }}
              addonAfter="字"
            />
          </Form.Item>

          {/* 移除启用超级大纲模式勾选 */}

          {/* 移除模式说明提示，统一为流式大纲生成 */}

          <Row gutter={16}>
            <Col span={12}>
              <Form.Item
                name="targetChapters"
                label="目标章数"
                initialValue={300}
              >
                <InputNumber
                  min={50}
                  max={1000}
                  style={{ width: '100%' }}
                  addonAfter="章"
                  onChange={(value) => {
                    const wordsPerChapter = generateForm.getFieldValue('wordsPerChapter') || 2000;
                    const total = (value || 300) * wordsPerChapter;
                    setTotalWordsGenerate(total);
                    generateForm.setFieldValue('targetWords', total);
                  }}
                />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item
                name="wordsPerChapter"
                label="每章字数"
                initialValue={2000}
              >
                <InputNumber
                  min={2000}
                  max={10000}
                  style={{ width: '100%' }}
                  addonAfter="字/章"
                  onChange={(value) => {
                    const chapters = generateForm.getFieldValue('targetChapters') || 300;
                    const total = (value || 2000) * chapters;
                    setTotalWordsGenerate(total);
                    generateForm.setFieldValue('targetWords', total);
                  }}
                />
              </Form.Item>
            </Col>
          </Row>

          {/* 显示计算出的总字数 */}
          <div style={{
            marginBottom: '16px',
            padding: '10px 12px',
            background: '#f0f9ff',
            borderRadius: '6px',
            border: '1px solid #bfdbfe',
            fontSize: '13px',
            color: '#1e40af',
          }}>
            <strong>预计总字数：</strong>
            <span style={{ fontSize: '16px', fontWeight: 600, color: '#2563eb', marginLeft: '8px' }}>
              {(totalWordsGenerate / 10000).toFixed(1)}
            </span>
            <span> 万字</span>
            <span style={{ marginLeft: '8px', fontSize: '12px', color: '#3b82f6' }}>
              ({totalWordsGenerate.toLocaleString()}字)
            </span>
          </div>

          {/* 隐藏的总字数字段 */}
          <Form.Item name="targetWords" hidden initialValue={1000000}>
            <InputNumber />
          </Form.Item>

          <Form.Item name="volumeCount" hidden initialValue={1}>
            <InputNumber />
          </Form.Item>

          <Form.Item
            label="生成模型"
            tooltip="用于本次大纲与当前卷蓝图生成"
          >
            <AIModelSelect
              value={selectedOutlineModel}
              options={availableModels}
              loading={loadingModels}
              onChange={setSelectedOutlineModel}
            />
            {selectedOutlineModelInfo && (
              <div className="vm-template-hint">
                {selectedOutlineModelInfo.description || '已选择当前模型'}
              </div>
            )}
          </Form.Item>
        </Form>
      </Modal>

      {/* 大纲生成参数。 */}
      <Modal
        title={null}
        open={quickStartVisible}
        onCancel={() => {
          setQuickStartVisible(false);
          if (!settingsOnly && isGeneratingOutline) {
            setIsGeneratingOutline(false);
            setLoading(false);
            setIsGenerating(false);
            message.info('已取消大纲生成');
          }
          setSettingsOnly(false);
        }}
        onOk={() => settingsOnly ? saveWorkflowSettings() : outlineForm.submit()}
        confirmLoading={settingsOnly ? false : isGeneratingOutline}
        okText={settingsOnly ? '保存设置' : isGeneratingOutline ? '生成中...' : '开始生成'}
        cancelText="取消"
        width={580}
        centered
        okButtonProps={{
          size: 'large',
          style: {
            background: 'var(--primary-600)',
            border: 'none',
            height: '42px',
            fontSize: '15px',
            fontWeight: 500
          }
        }}
        cancelButtonProps={{
          size: 'large',
          style: { height: '42px' }
        }}
      >
        <div style={{ padding: '0' }}>
          {/* 头部 - 简约风格 */}
          <div style={{ textAlign: 'center', marginBottom: 24 }}>
            <div style={{
              width: 48,
              height: 48,
              borderRadius: 14,
              background: '#f8fafc',
              border: '1px solid #e2e8f0',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              margin: '0 auto 16px'
            }}>
              <SettingOutlined style={{ fontSize: 22, color: '#334155' }} />
            </div>
            <h2 style={{
              fontSize: 20,
              fontWeight: 600,
              color: '#0f172a',
              margin: '0 0 8px',
              letterSpacing: '-0.01em'
            }}>
              创作参数设置
            </h2>
            <p style={{
              fontSize: 13,
              color: '#64748b',
              margin: 0,
              lineHeight: 1.6
            }}>
              用于生成故事大纲与当前卷蓝图，后续流程仍可继续调整。
            </p>
          </div>

          <Form
            form={outlineForm}
            layout="vertical"
            onFinish={(values) => {
              if (settingsOnly) {
                saveWorkflowSettings();
                return;
              }
              handleGenerateVolumes(values);
              setQuickStartVisible(false);
            }}
          >
            <Row gutter={20}>
              <Col span={12}>
                <Form.Item
                  name="targetChapters"
                  label={
                    <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '4px' }}>
                      <span style={{ fontSize: '14px', fontWeight: 600, color: '#334155' }}>预期总章数</span>
                      <Tooltip title="整本小说预计包含的章节数量">
                        <InfoCircleOutlined style={{ color: '#94a3b8', fontSize: '13px' }} />
                      </Tooltip>
                    </div>
                  }
                  initialValue={300}
                >
                  <InputNumber
                    min={50}
                    max={1000}
                    style={{ width: '100%', borderRadius: '8px' }}
                    addonAfter={<span style={{ color: '#64748b' }}>章</span>}
                    size="large"
                    onChange={(value) => {
                      const wordsPerChapter = outlineForm.getFieldValue('wordsPerChapter') || 2000;
                      const total = (value || 300) * wordsPerChapter;
                      setTotalWords(total);
                      outlineForm.setFieldValue('targetWords', total);
                    }}
                  />
                </Form.Item>
              </Col>
              <Col span={12}>
                <Form.Item
                  name="wordsPerChapter"
                  label={
                    <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '4px' }}>
                      <span style={{ fontSize: '14px', fontWeight: 600, color: '#334155' }}>单章平均字数</span>
                      <Tooltip title="每一章节的预估字数">
                        <InfoCircleOutlined style={{ color: '#94a3b8', fontSize: '13px' }} />
                      </Tooltip>
                    </div>
                  }
                  initialValue={2000}
                >
                  <InputNumber
                    min={2000}
                    max={10000}
                    style={{ width: '100%', borderRadius: '8px' }}
                    addonAfter={<span style={{ color: '#64748b' }}>字/章</span>}
                    size="large"
                    onChange={(value) => {
                      const chapters = outlineForm.getFieldValue('targetChapters') || 300;
                      const total = (value || 2000) * chapters;
                      setTotalWords(total);
                      outlineForm.setFieldValue('targetWords', total);
                    }}
                  />
                </Form.Item>
              </Col>
            </Row>

            <Form.Item
              name="currentVolumeId"
              label={
                <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '4px' }}>
                  <span style={{ fontSize: '14px', fontWeight: 600, color: '#334155' }}>选择卷</span>
                   <Tooltip title="选择本次要生成或调整蓝图的卷；已写正文的卷不支持重新生成蓝图">
                    <InfoCircleOutlined style={{ color: '#94a3b8', fontSize: '13px' }} />
                  </Tooltip>
                </div>
              }
            >
              <OutlineTemplateSelect
                value={selectedVolumeId}
                options={volumeSelectionOptions}
                loading={loading}
                showDefaultOption={false}
                placeholder="请选择要生成的卷"
                onChange={(value) => {
                  const nextId = Number(value || 0);
                  const target = volumes.find((volume) => Number(volume.id) === nextId);
                  const nextNumber = Number(target?.volumeNumber || 1);
                  setSelectedVolumeId(nextId);
                  setSelectedVolumeNumber(nextNumber);
                  outlineForm.setFieldsValue({
                    currentVolumeId: nextId,
                    currentVolumeNumber: nextNumber,
                  });
                  saveGenerationParams({
                    currentVolumeId: nextId,
                    currentVolumeNumber: nextNumber,
                  });
                  if (target?.id) {
                    setConfirmedBlueprintVolumeId(Number(target.id));
                    setCurrentVolumePreview(target.contentOutline || '');
                  } else {
                    setConfirmedBlueprintVolumeId(null);
                    setCurrentVolumePreview('');
                  }
                }}
              />
              <div className="vm-template-hint">
                 {volumes.length > 0 ? '已生成的卷可直接选择继续创作；只有尚未写正文的卷支持重新生成蓝图。' : '当前尚未生成卷蓝图，将从第1卷开始。'}
              </div>
            </Form.Item>

            {/* 统计显示 - 苹果风格优化 */}
            <div style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              padding: '16px 20px',
              background: 'linear-gradient(135deg, #f8fafc 0%, #f1f5f9 100%)',
              borderRadius: '12px',
              border: '1px solid #e2e8f0',
              marginBottom: '24px'
            }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
                <div style={{ 
                  width: '36px', 
                  height: '36px', 
                  borderRadius: '10px', 
                  background: '#e0e7ff', 
                  color: '#4f46e5',
                  display: 'flex', 
                  alignItems: 'center', 
                  justifyContent: 'center',
                  fontSize: '18px'
                }}>
                  <BarChartOutlined style={{ fontSize: 18 }} />
                </div>
                <div>
                  <div style={{ fontSize: '12px', color: '#64748b', fontWeight: 500 }}>预计全书规模</div>
                  <div style={{ fontSize: '13px', color: '#475569' }}>根据章数与字数自动计算</div>
                </div>
              </div>
              <div style={{ textAlign: 'right' }}>
                <div style={{ fontSize: '20px', fontWeight: 700, color: '#0f172a', lineHeight: 1 }}>
                  {(totalWords / 10000).toFixed(1)} <span style={{ fontSize: '14px', fontWeight: 500, color: '#64748b' }}>万字</span>
                </div>
                <div style={{ fontSize: '12px', color: '#94a3b8', marginTop: '4px' }}>
                  ≈ {totalWords.toLocaleString()} 字
                </div>
              </div>
            </div>

            <Form.Item name="targetWords" hidden initialValue={1000000}>
              <InputNumber />
            </Form.Item>

            <Form.Item name="volumeCount" hidden initialValue={1}>
              <InputNumber />
            </Form.Item>
            <Form.Item name="currentVolumeNumber" hidden initialValue={1}>
              <InputNumber />
            </Form.Item>
            <Form.Item
              name="volumeTemplateId"
              label={
                <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '4px' }}>
                  <span style={{ fontSize: '14px', fontWeight: 600, color: '#334155' }}>当前卷蓝图模板</span>
                  <Tooltip title="确认大纲后，将使用这里选定的模板来生成当前卷蓝图">
                    <InfoCircleOutlined style={{ color: '#94a3b8', fontSize: '13px' }} />
                  </Tooltip>
                </div>
              }
            >
              <OutlineTemplateSelect
                value={selectedVolumeTemplateId}
                options={volumeTemplates}
                loading={loadingVolumeTemplates}
                onChange={(val) => {
                  setSelectedVolumeTemplateId(val);
                  outlineForm.setFieldValue('volumeTemplateId', val);
                  saveGenerationParams({ volumeTemplateId: val });
                }}
              />

              <div className="vm-template-hint">
                {selectedVolumeTemplate?.description || '会在确认大纲后用于当前卷蓝图，未选择时使用系统默认模板。'}
              </div>
            </Form.Item>
            {/* 模板选择器 - 使用原生 select（更稳定，避免某些环境下 antd Select 无法展开） */}
            <Form.Item 
              name="templateId" 
              label={
                <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '4px' }}>
                  <span style={{ fontSize: '14px', fontWeight: 600, color: '#334155' }}>大纲模板</span>
                  <Tooltip title="选择一个模板来指导大纲生成结构">
                    <InfoCircleOutlined style={{ color: '#94a3b8', fontSize: '13px' }} />
                  </Tooltip>
                </div>
              }
            >
              <OutlineTemplateSelect
                value={selectedTemplateId}
                options={outlineTemplates}
                loading={loadingTemplates}
                onChange={(val) => {
                  setSelectedTemplateId(val);
                  outlineForm.setFieldValue('templateId', val);
                  saveGenerationParams({ templateId: val });
                }}
              />

              {(() => {
                const selected = Array.isArray(outlineTemplates)
                  ? outlineTemplates.find((t: any) => t?.id === selectedTemplateId)
                  : null;
                return selected?.description ? (
                  <div className="vm-template-hint">{selected.description}</div>
                ) : null;
              })()}
            </Form.Item>

            <Form.Item
              label={
                <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '4px' }}>
                  <span style={{ fontSize: '14px', fontWeight: 600, color: '#334155' }}>生成模型</span>
                  <Tooltip title="用于本次大纲与当前卷蓝图生成">
                    <InfoCircleOutlined style={{ color: '#94a3b8', fontSize: '13px' }} />
                  </Tooltip>
                </div>
              }
            >
              <AIModelSelect
                value={selectedOutlineModel}
                options={availableModels}
                loading={loadingModels}
                onChange={(value) => {
                  setSelectedOutlineModel(value);
                  saveGenerationParams({ model: value });
                }}
              />

              {selectedOutlineModelInfo && (
                <div className="vm-template-hint">
                  {selectedOutlineModelInfo.description || '已选择当前模型'}
                </div>
              )}
            </Form.Item>

            {/* 隐藏的构思字段，从创建页面自动填充 */}
            <Form.Item name="basicIdea" hidden>
              <Input />
            </Form.Item>
          </Form>

          <Alert
            type="info"
            showIcon
            message="这些参数将影响大纲与当前卷蓝图的生成效果，后续流程仍可继续调整。"
            style={{ marginTop: 16, borderRadius: 12 }}
          />
        </div>
      </Modal>

      {/* 卷详情弹窗 - 全新设计 */}
      <Modal
        open={detailModalVisible}
        onCancel={() => {
          setDetailModalVisible(false);
        }}
        footer={null}
        width={900}
        centered
        styles={{
          body: { padding: 0, maxHeight: '80vh', overflowY: 'auto' }
        }}
        closeIcon={<span style={{ color: '#64748b', fontSize: '18px' }}>✕</span>}
      >
        {selectedVolume && (
          <div>
            {/* 头部区域 - 精简现代 */}
            <div style={{
              background: 'var(--gradient-primary)',
              padding: '32px',
              borderRadius: '16px 16px 0 0'
            }}>
              <div style={{
                display: 'flex',
                alignItems: 'flex-start',
                justifyContent: 'space-between',
                marginBottom: '20px'
              }}>
                <div>
                  <div style={{
                    fontSize: '12px',
                    color: 'rgba(255, 255, 255, 0.8)',
                    marginBottom: '6px',
                    fontWeight: 500,
                    letterSpacing: '0.5px'
                  }}>
                    VOL.{selectedVolume.volumeNumber}
                  </div>
                  <div style={{
                    fontSize: '26px',
                    fontWeight: 700,
                    color: '#ffffff',
                    marginBottom: '8px',
                    lineHeight: 1.3
                  }}>
                    {selectedVolume.title}
                  </div>
                  <div style={{
                    fontSize: '14px',
                    color: 'rgba(255, 255, 255, 0.9)',
                    fontWeight: 400
                  }}>
                    {selectedVolume.theme}
                  </div>
                </div>
                <Tag
                  color={novelVolumeService.getStatusColor(selectedVolume.status)}
                  style={{
                    margin: 0,
                    padding: '6px 14px',
                    fontSize: '12px',
                    fontWeight: 600,
                    borderRadius: '20px',
                    border: 'none'
                  }}
                >
                  {novelVolumeService.getStatusText(selectedVolume.status)}
                </Tag>
              </div>
              
              {/* 元信息 */}
              <div style={{ display: 'flex', gap: '16px', flexWrap: 'wrap' }}>
                <div style={{
                  background: 'rgba(255, 255, 255, 0.15)',
                  backdropFilter: 'blur(10px)',
                  padding: '8px 16px',
                  borderRadius: '10px',
                  fontSize: '13px',
                  color: 'white',
                  fontWeight: 500,
                  display: 'flex',
                  alignItems: 'center',
                  gap: '6px'
                }}>
                  <BookOutlined style={{ opacity: 0.9 }} />
                  <span>第{selectedVolume.chapterStart}-{selectedVolume.chapterEnd}章</span>
                </div>
                <div style={{
                  background: 'rgba(255, 255, 255, 0.15)',
                  backdropFilter: 'blur(10px)',
                  padding: '8px 16px',
                  borderRadius: '10px',
                  fontSize: '13px',
                  color: 'white',
                  fontWeight: 500,
                  display: 'flex',
                  alignItems: 'center',
                  gap: '6px'
                }}>
                  <EditOutlined style={{ opacity: 0.9 }} />
                  <span>约{selectedVolume.estimatedWordCount}字</span>
                </div>
              </div>
            </div>

            {/* 内容区域 */}
            <div style={{ padding: '24px', background: '#f8fafc' }}>
              {/* 卷描述 */}
              <div style={{
                background: '#ffffff',
                borderRadius: '12px',
                padding: '20px',
                marginBottom: '16px',
                border: '1px solid #e2e8f0',
                boxShadow: '0 1px 3px rgba(0, 0, 0, 0.05)'
              }}>
                <div style={{
                  fontSize: '14px',
                  fontWeight: 600,
                  color: '#475569',
                  marginBottom: '12px',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between'
                }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                    <BookOutlined style={{ fontSize: 16, color: '#475569' }} />
                    卷信息
                  </div>
                  <Button
                    type="link"
                    size="small"
                    icon={<EditOutlined />}
                    onClick={() => openVolumeEditModal(selectedVolume)}
                  >
                    编辑
                  </Button>
                </div>

                <div style={{ marginBottom: 16 }}>
                  <div style={{ fontSize: '13px', color: '#6b7280', marginBottom: 4, fontWeight: 500 }}>
                    卷标题
                  </div>
                  <div style={{ fontSize: '14px', color: '#374151', lineHeight: 1.6 }}>
                    {selectedVolume.title}
                  </div>
                </div>

                <div style={{ marginBottom: 16 }}>
                  <div style={{ fontSize: '13px', color: '#6b7280', marginBottom: 4, fontWeight: 500 }}>
                    主题
                  </div>
                  <div style={{ fontSize: '14px', color: '#374151', lineHeight: 1.6 }}>
                    {selectedVolume.theme}
                  </div>
                </div>

                <div>
                  <div style={{ fontSize: '13px', color: '#6b7280', marginBottom: 4, fontWeight: 500 }}>
                    大纲
                  </div>
                  <div style={{
                    fontSize: '14px',
                    lineHeight: 1.8,
                    color: '#334155',
                    whiteSpace: 'pre-wrap',
                    wordWrap: 'break-word',
                    wordBreak: 'break-word',
                    maxHeight: '400px',
                    overflowY: 'auto',
                    padding: '12px',
                    background: '#f8fafc',
                    borderRadius: '8px',
                    border: '1px solid #e2e8f0'
                  }}>
                    {selectedVolume.contentOutline || '暂无大纲'}
                  </div>
                </div>
              </div>
            </div>
          </div>
        )}
      </Modal>

      <Modal
        title="编辑卷信息"
        open={volumeEditModalVisible}
        onCancel={() => setVolumeEditModalVisible(false)}
        onOk={handleSaveVolume}
        confirmLoading={isSavingVolume}
        okText="保存"
        cancelText="取消"
        width={720}
        destroyOnClose
      >
        <Form
          form={volumeEditForm}
          layout="vertical"
        >
          <Form.Item
            name="title"
            label="卷名称"
            rules={[{ required: true, message: '请输入卷名称' }]}
          >
            <Input placeholder="请输入卷名称" maxLength={120} />
          </Form.Item>

          <Form.Item
            name="theme"
            label="主题"
            rules={[{ required: true, message: '请输入卷主题' }]}
          >
            <Input.TextArea
              rows={3}
              placeholder="请输入本卷主题"
              maxLength={300}
              showCount
            />
          </Form.Item>

          <Form.Item
            name="contentOutline"
            label="大纲"
            rules={[{ required: true, message: '请输入卷大纲' }]}
          >
            <Input.TextArea
              rows={12}
              placeholder="请输入本卷大纲"
              showCount
              maxLength={20000}
            />
          </Form.Item>
        </Form>
      </Modal>

      {/* 浮动操作按钮 */}
      {false && volumes.length > 0 && (
        <FloatButton.Group
          shape="circle"
          style={{ right: 24, bottom: 24 }}
        >
          <FloatButton
            icon={<SettingOutlined />}
            tooltip="设置"
            onClick={() => {
              // 可以添加设置功能
              notification.info({
                message: '设置功能',
                description: '敬请期待更多设置选项',
                placement: 'topRight'
              });
            }}
          />
          <FloatButton
            icon={<BarChartOutlined />}
            tooltip="统计报告"
          />
          <FloatButton
            type="primary"
            icon={<PlusOutlined />}
            tooltip="添加新卷"
            onClick={() => setGenerateModalVisible(true)}
          />
        </FloatButton.Group>
      )}

      {/* 重新生成大纲弹窗 */}
      <Modal
        title={
          <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
            <ReloadOutlined style={{ color: '#1890ff' }} />
            重新生成大纲
          </div>
        }
        open={outlineGenerationVisible}
        onCancel={() => setOutlineGenerationVisible(false)}
        onOk={regenerateSuperOutline}
        confirmLoading={isGeneratingOutline}
        width={600}
        okText="确认重新生成"
        cancelText="取消"
        okButtonProps={{
          danger: true
        }}
      >
        <div style={{ padding: '20px 0' }}>
          <Alert
            message="确认重新生成大纲？"
            description={
              <div>
                <p style={{ marginBottom: 8 }}>将使用您之前输入的创作构思和选择的模板重新生成完整大纲。</p>
                <p style={{ marginBottom: 8 }}>• 原有大纲内容将被完全覆盖</p>
                <p style={{ marginBottom: 8 }}>• AI将从零开始生成新的大纲</p>
                <p style={{ marginBottom: 0 }}>• 生成过程采用流式输出，您可以实时看到进度</p>
              </div>
            }
            type="warning"
            showIcon
            style={{ marginBottom: 16 }}
          />

          {currentSuperOutline?.basicIdea && (
            <div style={{
              padding: '12px 16px',
              background: '#f5f5f5',
              borderRadius: '8px',
              marginBottom: 16
            }}>
              <div style={{ fontSize: '13px', color: '#666', marginBottom: 4 }}>原始构思：</div>
              <div style={{ fontSize: '14px', color: '#333', lineHeight: '1.6' }}>
                {currentSuperOutline.basicIdea.length > 200
                  ? currentSuperOutline.basicIdea.substring(0, 200) + '...'
                  : currentSuperOutline.basicIdea}
              </div>
            </div>
          )}

          {(() => {
            try {
              const savedParams: any = readGenerationParams();
              const outlineTemplate = outlineTemplates.find((t: any) => t.id === savedParams.templateId);
              const volumeTemplate = volumeTemplates.find((t: any) => t.id === savedParams.volumeTemplateId);

              return (
                <div style={{ display: 'grid', gap: 12, marginBottom: 16 }}>
                  <div style={{
                    padding: '12px 16px',
                    background: '#e6f7ff',
                    borderRadius: '8px',
                    border: '1px solid #91d5ff'
                  }}>
                    <div style={{ fontSize: '13px', color: '#666', marginBottom: 4 }}>大纲模板：</div>
                    <div style={{ fontSize: '14px', color: '#1890ff', fontWeight: 500 }}>
                      {outlineTemplate?.name || '系统默认'}
                    </div>
                    <div style={{ fontSize: '12px', color: '#666', marginTop: 4 }}>
                      {outlineTemplate?.description || '用于重新生成当前大纲。'}
                    </div>
                  </div>
                  <div style={{
                    padding: '12px 16px',
                    background: '#ecfeff',
                    borderRadius: '8px',
                    border: '1px solid #99f6e4'
                  }}>
                    <div style={{ fontSize: '13px', color: '#666', marginBottom: 4 }}>当前卷蓝图模板：</div>
                    <div style={{ fontSize: '14px', color: '#0f766e', fontWeight: 500 }}>
                      {volumeTemplate?.name || '系统默认'}
                    </div>
                    <div style={{ fontSize: '12px', color: '#666', marginTop: 4 }}>
                      {volumeTemplate?.description || '用于确认大纲后的当前卷蓝图。'}
                    </div>
                  </div>
                </div>
              );
            } catch (e) {
              console.warn('读取模板信息失败', e);
            }
            return null;
          })()}

          <Alert
            message="提示"
            description="如果您想修改构思或模板后再生成，可以点击下方“修改模板和参数”按钮，打开配置弹窗。"
            type="info"
            showIcon
          />

          <div style={{ marginTop: 16, textAlign: 'right' }}>
            <Button
              type="link"
              size="small"
              onClick={() => {
                try {
                  const savedParams: any = readGenerationParams();

                  const basicIdea = (currentSuperOutline as any)?.basicIdea || novel?.description || '';
                  const targetChapters = (novel as any)?.targetTotalChapters || savedParams.targetChapters || 300;
                  const wordsPerChapter = (novel as any)?.wordsPerChapter || savedParams.wordsPerChapter || 2000;
                  const targetWords = (novel as any)?.totalWordTarget || savedParams.targetWords || (targetChapters * wordsPerChapter);
                  outlineForm.setFieldsValue({
                    basicIdea,
                    targetChapters,
                    wordsPerChapter,
                    targetWords,
                    volumeCount: 1,
                    templateId: savedParams.templateId,
                    volumeTemplateId: savedParams.volumeTemplateId
                  });

                  if (savedParams.templateId) {
                    setSelectedTemplateId(savedParams.templateId);
                  }
                  setSelectedVolumeTemplateId(savedParams.volumeTemplateId ?? undefined);
                  if (savedParams.model || savedParams.modelId) {
                    setSelectedOutlineModel(
                      pickOutlineModel(availableModels, savedParams.model || savedParams.modelId)
                    );
                  }
                } catch (e) {
                  console.warn('预填快速开始参数失败', e);
                }

                setOutlineGenerationVisible(false);
                setSettingsOnly(false);
                setQuickStartVisible(true);
                loadOutlineTemplates();
                loadVolumeTemplates();
              }}
            >
              修改模板和参数（打开配置弹窗）
            </Button>
          </div>
        </div>
      </Modal>

      {/* 快速开始区域 - 仅在无卷时展示 */}
      {/* 已移除底部重复的"开始您的创作之旅"块 */}
    </div>
  );
};

export default VolumeManagementPage;
