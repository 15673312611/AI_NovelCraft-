import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  Alert,
  App,
  Button,
  Checkbox,
  Empty,
  InputNumber,
  Modal,
  Progress,
  Switch,
  Tag,
  Tooltip,
} from 'antd'
import {
  CheckCircleOutlined,
  ClockCircleOutlined,
  CloudDownloadOutlined,
  CloudUploadOutlined,
  DeleteOutlined,
  ExclamationCircleOutlined,
  LinkOutlined,
  PauseCircleOutlined,
  PlayCircleOutlined,
  ReloadOutlined,
  RocketOutlined,
  SafetyCertificateOutlined,
  SyncOutlined,
  UserOutlined,
} from '@ant-design/icons'
import './TomatoPublisherModal.css'

export type TomatoPublishMode = 'manual' | 'auto'
export type TomatoPublishRecordStatus = 'published' | 'prepared' | 'failed'

export interface TomatoPublisherChapter {
  id: number
  chapterNumber: number | null
  title: string
  content: string
  wordCount?: number
}

export interface TomatoPublishRecord {
  chapterNumber: number
  title: string
  status: TomatoPublishRecordStatus
  updatedAt: string
  message?: string
}

export interface TomatoPublisherSettings {
  fromChapter: number
  toChapter: number
  dailyLimit: number
  mode: TomatoPublishMode
  scheduleEnabled: boolean
  scheduleTime: string
}

interface TomatoPublisherModalProps {
  open: boolean
  onClose: () => void
  novelId: number
  novelTitle: string
  chapters: TomatoPublisherChapter[]
  currentChapterNumber?: number | null
  onLoadChapter?: (chapterId: number) => Promise<TomatoPublisherChapter>
}

interface PersistedTomatoPublisherState {
  version: number
  settings: TomatoPublisherSettings
  history: TomatoPublishRecord[]
}

const STORAGE_PREFIX = 'novel-creation-system:tomato-publisher:v1:'
const BRIDGE_SOURCE = 'novel-creation-system'
const EXTENSION_SOURCE = 'tomato-publisher-extension'
const MAX_SYNC_CHAPTERS = 200

const storageKey = (novelId: number) => `${STORAGE_PREFIX}${novelId}`

const sortedChapterNumbers = (chapters: TomatoPublisherChapter[]): number[] =>
  chapters
    .map((chapter) => Number(chapter.chapterNumber))
    .filter((chapterNumber) => Number.isFinite(chapterNumber) && chapterNumber > 0)
    .sort((a, b) => a - b)

const defaultSettings = (chapters: TomatoPublisherChapter[], currentChapterNumber?: number | null): TomatoPublisherSettings => {
  const numbers = sortedChapterNumbers(chapters)
  const first = numbers[0] || Math.max(1, Number(currentChapterNumber) || 1)
  const last = numbers[numbers.length - 1] || first
  const current = Number(currentChapterNumber)
  const fromChapter = Number.isFinite(current) && current > 0 ? Math.min(Math.max(current, first), last) : first

  return {
    fromChapter,
    toChapter: Math.max(fromChapter, last),
    dailyLimit: 2,
    mode: 'manual',
    scheduleEnabled: false,
    scheduleTime: '09:00',
  }
}

const normalizeSettings = (
  settings: Partial<TomatoPublisherSettings> | undefined,
  chapters: TomatoPublisherChapter[],
  currentChapterNumber?: number | null,
): TomatoPublisherSettings => {
  const fallback = defaultSettings(chapters, currentChapterNumber)
  const fromChapter = Math.max(1, Number(settings?.fromChapter) || fallback.fromChapter)
  const toChapter = Math.max(fromChapter, Number(settings?.toChapter) || fallback.toChapter)
  const dailyLimit = Math.min(20, Math.max(1, Number(settings?.dailyLimit) || fallback.dailyLimit))

  return {
    fromChapter,
    toChapter,
    dailyLimit,
    mode: settings?.mode === 'auto' ? 'auto' : 'manual',
    scheduleEnabled: settings?.scheduleEnabled === true,
    scheduleTime: /^\d{2}:\d{2}$/.test(String(settings?.scheduleTime || ''))
      ? String(settings?.scheduleTime)
      : fallback.scheduleTime,
  }
}

const normalizeHistory = (history: unknown): TomatoPublishRecord[] => {
  if (!Array.isArray(history)) return []

  return history
    .map((record) => {
      const raw = record as Partial<TomatoPublishRecord>
      const chapterNumber = Number(raw.chapterNumber)
      if (!Number.isFinite(chapterNumber) || chapterNumber <= 0) return null
      const status: TomatoPublishRecordStatus = raw.status === 'published' || raw.status === 'failed'
        ? raw.status
        : 'prepared'
      return {
        chapterNumber,
        title: String(raw.title || `第${chapterNumber}章`),
        status,
        updatedAt: String(raw.updatedAt || new Date(0).toISOString()),
        ...(raw.message ? { message: String(raw.message) } : {}),
      }
    })
    .filter((record): record is TomatoPublishRecord => Boolean(record))
    .sort((a, b) => b.chapterNumber - a.chapterNumber)
}

const mergeRecords = (previous: TomatoPublishRecord[], next: TomatoPublishRecord[]): TomatoPublishRecord[] => {
  const recordMap = new Map(previous.map((record) => [record.chapterNumber, record]))
  next.forEach((record) => recordMap.set(record.chapterNumber, record))
  return [...recordMap.values()].sort((a, b) => b.chapterNumber - a.chapterNumber)
}

const isSameDay = (left: string, right = new Date().toISOString()): boolean => {
  const leftDate = new Date(left)
  const rightDate = new Date(right)
  if (Number.isNaN(leftDate.getTime()) || Number.isNaN(rightDate.getTime())) return false
  return leftDate.toLocaleDateString() === rightDate.toLocaleDateString()
}

const formatTime = (value: string): string => {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '时间未知' : date.toLocaleString('zh-CN', { hour12: false })
}

const TomatoPublisherModal: React.FC<TomatoPublisherModalProps> = ({
  open,
  onClose,
  novelId,
  novelTitle,
  chapters,
  currentChapterNumber,
  onLoadChapter,
}) => {
  const { message } = App.useApp()
  const chapterNumbers = useMemo(() => sortedChapterNumbers(chapters), [chapters])
  const chapterSignature = `${novelId}:${chapterNumbers.join(',')}`
  const [settings, setSettings] = useState<TomatoPublisherSettings>(() => defaultSettings(chapters, currentChapterNumber))
  const [history, setHistory] = useState<TomatoPublishRecord[]>([])
  const [selectedChapterNumbers, setSelectedChapterNumbers] = useState<number[]>([])
  const [extensionConnected, setExtensionConnected] = useState(false)
  const [extensionVersion, setExtensionVersion] = useState('')
  const [connectionAttempt, setConnectionAttempt] = useState(0)
  const [authRequired, setAuthRequired] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [syncStatus, setSyncStatus] = useState('')
  const [hydrated, setHydrated] = useState(false)
  const initializedSignatureRef = useRef('')
  const lastHelloAtRef = useRef(0)
  const connectionSettledRef = useRef(false)

  const sendBridgeMessage = useCallback((type: string, payload: Record<string, unknown> = {}) => {
    window.postMessage({
      source: BRIDGE_SOURCE,
      type,
      payload,
    }, '*')
  }, [])

  const sendExtensionHello = useCallback((force = false) => {
    const now = Date.now()
    // The bridge answers every hello. Throttle duplicate probes so opening the
    // modal does not cause a burst of postMessage events and rerenders.
    if (!force && now - lastHelloAtRef.current < 350) return
    lastHelloAtRef.current = now
    sendBridgeMessage('TOMATO_PUBLISHER_PAGE_HELLO', { novelId })
  }, [novelId, sendBridgeMessage])

  const applyExtensionRecords = useCallback((records: unknown) => {
    const normalized = normalizeHistory(records)
    if (normalized.length === 0) return
    setHistory((previous) => {
      const merged = mergeRecords(previous, normalized)
      if (merged.length === previous.length && merged.every((record, index) => {
        const current = previous[index]
        return current.chapterNumber === record.chapterNumber
          && current.title === record.title
          && current.status === record.status
          && current.updatedAt === record.updatedAt
          && current.message === record.message
      })) {
        return previous
      }
      return merged
    })
  }, [])

  useEffect(() => {
    if (!open) {
      initializedSignatureRef.current = ''
      connectionSettledRef.current = false
      setHydrated(false)
      setExtensionConnected(false)
      setExtensionVersion('')
      setAuthRequired(false)
      return
    }

    if (initializedSignatureRef.current === chapterSignature) return
    initializedSignatureRef.current = chapterSignature

    const fallback = defaultSettings(chapters, currentChapterNumber)
    let nextSettings = fallback
    let nextHistory: TomatoPublishRecord[] = []

    try {
      const raw = window.localStorage.getItem(storageKey(novelId))
      if (raw) {
        const persisted = JSON.parse(raw) as Partial<PersistedTomatoPublisherState>
        nextSettings = normalizeSettings(persisted.settings, chapters, currentChapterNumber)
        nextHistory = normalizeHistory(persisted.history)
      }
    } catch (error) {
      console.warn('读取番茄发布配置失败', error)
    }

    setSettings(nextSettings)
    setHistory(nextHistory)
    setSelectedChapterNumbers([])
    setSyncStatus('')
    connectionSettledRef.current = false
    setHydrated(true)

    sendExtensionHello()
  }, [chapterSignature, chapters, currentChapterNumber, novelId, open, sendExtensionHello])

  useEffect(() => {
    if (!open || !hydrated) return

    let cancelled = false
    let timer: number | null = null
    let attempts = 0

    const probe = () => {
      if (cancelled) return
      if (connectionSettledRef.current) return
      sendExtensionHello()
      attempts += 1
      if (attempts < 5) {
        timer = window.setTimeout(probe, 700)
      }
    }

    probe()
    return () => {
      cancelled = true
      if (timer !== null) window.clearTimeout(timer)
    }
  }, [connectionAttempt, hydrated, open, sendExtensionHello])

  useEffect(() => {
    if (!open || !hydrated) return
    try {
      const persisted: PersistedTomatoPublisherState = {
        version: 1,
        settings,
        history,
      }
      window.localStorage.setItem(storageKey(novelId), JSON.stringify(persisted))
    } catch (error) {
      console.warn('保存番茄发布配置失败', error)
    }
  }, [history, hydrated, novelId, open, settings])

  useEffect(() => {
    if (!open || !hydrated || !extensionConnected || !novelId) return
    sendBridgeMessage('TOMATO_PUBLISH_SETTINGS', {
      novelId,
      novelTitle,
      settings,
    })
  }, [extensionConnected, hydrated, novelId, novelTitle, open, sendBridgeMessage, settings])

  useEffect(() => {
    if (!open) return

    const handleBridgeMessage = (event: MessageEvent) => {
      if (event.source !== window || !event.data || event.data.source !== EXTENSION_SOURCE) return
      const { type, payload } = event.data as { type?: string; payload?: Record<string, unknown> }
      if (type === 'TOMATO_EXTENSION_READY') {
        connectionSettledRef.current = true
        const version = String(payload?.version || '')
        setExtensionConnected(true)
        setExtensionVersion((previous) => previous === version ? previous : version)
        setAuthRequired(false)
      }
      if (type === 'TOMATO_EXTENSION_ERROR') {
        connectionSettledRef.current = false
        setExtensionConnected(false)
        setExtensionVersion('')
        const status = String(payload?.message || '插件后台暂时不可用')
        setSyncStatus((previous) => previous === status ? previous : status)
      }
      if (type === 'TOMATO_EXTENSION_STATE') {
        connectionSettledRef.current = true
        const version = String(payload?.version || '')
        setExtensionConnected(true)
        setExtensionVersion((previous) => previous === version ? previous : version)
        applyExtensionRecords(payload?.results)
      }
      if (type === 'TOMATO_EXTENSION_SYNC_ACK') {
        connectionSettledRef.current = true
        setExtensionConnected(true)
        setSyncStatus(String(payload?.message || '发布计划已同步到插件'))
        message.success(String(payload?.message || '发布计划已同步到插件'))
      }
      if (type === 'TOMATO_EXTENSION_SETTINGS_ACK') {
        connectionSettledRef.current = true
        setSyncStatus(String(payload?.message || '发布设置已保存'))
      }
      if (type === 'TOMATO_AUTH_REQUIRED') {
        setAuthRequired(true)
        setSyncStatus(String(payload?.message || '请先登录番茄作家中心'))
      }
      if (type === 'TOMATO_PUBLISH_RESULT') {
        const resultNovelId = Number(payload?.novelId)
        if (resultNovelId !== novelId) return
        const chapterNumber = Number(payload?.chapterNumber)
        if (!Number.isFinite(chapterNumber) || chapterNumber <= 0) return
        const nextRecord: TomatoPublishRecord = {
          chapterNumber,
          title: String(payload?.title || `第${chapterNumber}章`),
          status: payload?.status === 'published' || payload?.status === 'failed' ? payload.status : 'prepared',
          updatedAt: String(payload?.updatedAt || new Date().toISOString()),
          ...(payload?.message ? { message: String(payload.message) } : {}),
        }
        setHistory((previous) => mergeRecords(previous, [nextRecord]))
        if (nextRecord.status === 'published') {
          setSelectedChapterNumbers((previous) => previous.filter((number) => number !== chapterNumber))
          message.success(`第${chapterNumber}章已记录为已发布`)
        }
      }
    }

    window.addEventListener('message', handleBridgeMessage)
    sendExtensionHello()
    return () => window.removeEventListener('message', handleBridgeMessage)
  }, [applyExtensionRecords, message, open, sendExtensionHello])

  useEffect(() => {
    if (!open) return

    const handleVisibilityChange = () => {
      if (document.visibilityState === 'visible') {
        setConnectionAttempt((previous) => previous + 1)
      }
    }

    document.addEventListener('visibilitychange', handleVisibilityChange)
    return () => document.removeEventListener('visibilitychange', handleVisibilityChange)
  }, [open])

  const historyMap = useMemo(
    () => new Map(history.map((record) => [record.chapterNumber, record])),
    [history],
  )

  const chaptersByNumber = useMemo(
    () => new Map(
      chapters
        .filter((chapter) => Number.isFinite(Number(chapter.chapterNumber)) && Number(chapter.chapterNumber) > 0)
        .map((chapter) => [Number(chapter.chapterNumber), chapter]),
    ),
    [chapters],
  )

  const planChapters = useMemo(() => {
    return [...chaptersByNumber.values()]
      .filter((chapter) => {
        const number = Number(chapter.chapterNumber)
        return number >= settings.fromChapter && number <= settings.toChapter
      })
      .sort((a, b) => Number(a.chapterNumber) - Number(b.chapterNumber))
  }, [chaptersByNumber, settings.fromChapter, settings.toChapter])

  const unpublishedPlanChapters = useMemo(
    () => planChapters.filter((chapter) => historyMap.get(Number(chapter.chapterNumber))?.status !== 'published'),
    [historyMap, planChapters],
  )

  const recommendedChapterNumbers = useMemo(
    () => unpublishedPlanChapters.slice(0, settings.dailyLimit).map((chapter) => Number(chapter.chapterNumber)),
    [settings.dailyLimit, unpublishedPlanChapters],
  )

  useEffect(() => {
    if (!open || !hydrated) return
    const availableNumbers = new Set(unpublishedPlanChapters.map((chapter) => Number(chapter.chapterNumber)))
    setSelectedChapterNumbers((previous) => {
      const retained = previous.filter((number) => availableNumbers.has(number))
      return retained.length > 0 ? retained : recommendedChapterNumbers
    })
  }, [hydrated, open, recommendedChapterNumbers, unpublishedPlanChapters])

  const publishedCount = useMemo(
    () => history.filter((record) => record.status === 'published').length,
    [history],
  )
  const todayPublishedCount = useMemo(
    () => history.filter((record) => record.status === 'published' && isSameDay(record.updatedAt)).length,
    [history],
  )
  const planProgress = planChapters.length > 0
    ? Math.min(100, Math.round((planChapters.filter((chapter) => historyMap.get(Number(chapter.chapterNumber))?.status === 'published').length / planChapters.length) * 100))
    : 0

  const updateSettings = (patch: Partial<TomatoPublisherSettings>) => {
    setSettings((previous) => normalizeSettings({ ...previous, ...patch }, chapters, currentChapterNumber))
  }

  const selectRecommended = () => {
    setSelectedChapterNumbers(recommendedChapterNumbers)
    message.info(recommendedChapterNumbers.length > 0 ? `已选择推荐范围：第${recommendedChapterNumbers[0]} - ${recommendedChapterNumbers[recommendedChapterNumbers.length - 1]}章` : '当前范围没有待发布章节')
  }

  const toggleChapter = (chapterNumber: number, checked: boolean) => {
    setSelectedChapterNumbers((previous) => {
      if (checked) return [...new Set([...previous, chapterNumber])].sort((a, b) => a - b)
      return previous.filter((number) => number !== chapterNumber)
    })
  }

  const loadChapterContent = async (chapter: TomatoPublisherChapter): Promise<TomatoPublisherChapter> => {
    if (chapter.content?.trim() || !onLoadChapter || !chapter.id) return chapter
    try {
      return await onLoadChapter(chapter.id)
    } catch (error) {
      console.warn(`读取第${chapter.chapterNumber}章正文失败`, error)
      return chapter
    }
  }

  const syncPlan = async (onlySelected: boolean) => {
    if (!extensionConnected) {
      message.warning('未检测到浏览器插件，请先下载并在扩展管理页加载插件')
      return
    }

    const targetNumbers = onlySelected
      ? selectedChapterNumbers
      : unpublishedPlanChapters.map((chapter) => Number(chapter.chapterNumber))
    const targetChapters = targetNumbers
      .map((number) => chaptersByNumber.get(number))
      .filter((chapter): chapter is TomatoPublisherChapter => Boolean(chapter))

    if (targetChapters.length === 0) {
      message.info('当前范围没有可同步的章节')
      return
    }
    if (targetChapters.length > MAX_SYNC_CHAPTERS) {
      message.warning(`一次最多同步${MAX_SYNC_CHAPTERS}章，请缩小发布范围后重试`)
      return
    }

    setSyncing(true)
    setSyncStatus(`正在读取${targetChapters.length}章正文...`)
    try {
      const loadedChapters = await Promise.all(targetChapters.map(loadChapterContent))
      const readyChapters = loadedChapters.filter((chapter) => chapter.content?.trim())
      if (readyChapters.length === 0) {
        throw new Error('没有读取到可发布正文，请先完成章节内容')
      }

      sendBridgeMessage('TOMATO_PUBLISH_SYNC', {
        novelId,
        novelTitle,
        syncedAt: new Date().toISOString(),
        selectedChapterNumbers: onlySelected
          ? selectedChapterNumbers.filter((number) => targetNumbers.includes(number))
          : [],
        history,
        settings,
        chapters: readyChapters.map((chapter) => ({
          id: chapter.id,
          chapterNumber: Number(chapter.chapterNumber),
          title: chapter.title,
          content: chapter.content,
          wordCount: chapter.wordCount || chapter.content.replace(/\s+/g, '').length,
        })),
      })
      setSyncStatus(`已发送${readyChapters.length}章，等待插件确认`)
    } catch (error: any) {
      const errorMessage = String(error?.message || '同步发布计划失败')
      setSyncStatus(errorMessage)
      message.error(errorMessage)
    } finally {
      setSyncing(false)
    }
  }

  const markSelectedPublished = () => {
    if (selectedChapterNumbers.length === 0) {
      message.info('请先选择要标记的章节')
      return
    }
    const now = new Date().toISOString()
    const records = selectedChapterNumbers.map((chapterNumber) => ({
      chapterNumber,
      title: chaptersByNumber.get(chapterNumber)?.title || `第${chapterNumber}章`,
      status: 'published' as const,
      updatedAt: now,
    }))
    setHistory((previous) => mergeRecords(previous, records))
    sendBridgeMessage('TOMATO_PUBLISH_MARK', { novelId, results: records })
    setSelectedChapterNumbers([])
    message.success(`已标记${records.length}章为已发布`)
  }

  const removeHistoryRecord = (record: TomatoPublishRecord) => {
    setHistory((previous) => previous.filter((item) => item.chapterNumber !== record.chapterNumber))
    sendBridgeMessage('TOMATO_PUBLISH_UNMARK', { novelId, chapterNumber: record.chapterNumber })
    message.success(`第${record.chapterNumber}章已恢复为待发布`)
  }

  const openTomatoCenter = () => {
    window.open('https://fanqienovel.com/main/writer/book-manage', '_blank', 'noopener,noreferrer')
  }

  const retryExtensionConnection = () => {
    connectionSettledRef.current = false
    setExtensionConnected(false)
    setExtensionVersion('')
    setConnectionAttempt((previous) => previous + 1)
    sendExtensionHello(true)
  }

  const reloadWritingPage = () => {
    window.location.reload()
  }

  const connectionText = extensionConnected
    ? `插件已连接${extensionVersion ? ` · v${extensionVersion}` : ''}`
    : '未检测到插件'

  return (
    <Modal
      open={open}
      onCancel={onClose}
      footer={null}
      width={1120}
      centered
      destroyOnClose
      className="tomato-publisher-modal"
      styles={{ body: { padding: 0 } }}
    >
      <div className="tomato-publisher-shell">
        <header className="tomato-publisher-hero">
          <div className="tomato-publisher-hero-main">
            <div className="tomato-publisher-hero-icon"><RocketOutlined /></div>
            <div>
              <div className="tomato-publisher-kicker">插件中心 / 番茄小说</div>
              <h2>自动发布番茄</h2>
              <p>{novelTitle || '当前小说'} · 发布计划与章节同步</p>
            </div>
          </div>
          <div className={`tomato-publisher-connection ${extensionConnected ? 'is-online' : 'is-offline'}`}>
            <span className="tomato-publisher-connection-dot" />
            <span>{connectionText}</span>
            {!extensionConnected && (
              <Button type="link" size="small" onClick={retryExtensionConnection}>重新检测</Button>
            )}
          </div>
        </header>

        <div className="tomato-publisher-content">
          <aside className="tomato-publisher-settings">
            <div className="tomato-publisher-section-heading">
              <span className="tomato-publisher-section-icon"><SyncOutlined /></span>
              <div>
                <strong>发布计划</strong>
                <span>控制章节范围与节奏</span>
              </div>
            </div>

            <div className="tomato-publisher-field">
              <div className="tomato-publisher-field-label">章节范围</div>
              <div className="tomato-publisher-range-inputs">
                <InputNumber
                  min={1}
                  value={settings.fromChapter}
                  onChange={(value) => updateSettings({ fromChapter: Math.max(1, Number(value) || 1) })}
                  aria-label="发布起始章节"
                />
                <span>至</span>
                <InputNumber
                  min={settings.fromChapter}
                  value={settings.toChapter}
                  onChange={(value) => updateSettings({ toChapter: Math.max(settings.fromChapter, Number(value) || settings.fromChapter) })}
                  aria-label="发布结束章节"
                />
              </div>
              <div className="tomato-publisher-field-hint">
                当前范围共 {planChapters.length} 章，已发布 {planChapters.filter((chapter) => historyMap.get(Number(chapter.chapterNumber))?.status === 'published').length} 章
              </div>
            </div>

            <div className="tomato-publisher-recommendation">
              <div>
                <span className="tomato-publisher-recommendation-label"><SafetyCertificateOutlined /> 推荐发布</span>
                <strong>{recommendedChapterNumbers.length > 0 ? `第${recommendedChapterNumbers[0]} - ${recommendedChapterNumbers[recommendedChapterNumbers.length - 1]}章` : '暂无待发布章节'}</strong>
              </div>
              <Button type="link" size="small" onClick={selectRecommended} disabled={recommendedChapterNumbers.length === 0}>采用</Button>
            </div>

            <div className="tomato-publisher-field">
              <div className="tomato-publisher-field-label">每天最多发布</div>
              <div className="tomato-publisher-limit-row">
                <InputNumber
                  min={1}
                  max={20}
                  value={settings.dailyLimit}
                  onChange={(value) => updateSettings({ dailyLimit: Math.min(20, Math.max(1, Number(value) || 1)) })}
                  aria-label="每天最多发布章节数"
                />
                <span>章</span>
              </div>
            </div>

            <div className="tomato-publisher-mode-block">
              <div className="tomato-publisher-field-label">发布确认方式</div>
              <div className="tomato-publisher-mode-options">
                <button
                  type="button"
                  className={`tomato-publisher-mode-option ${settings.mode === 'manual' ? 'is-active' : ''}`}
                  onClick={() => updateSettings({ mode: 'manual' })}
                >
                  <PauseCircleOutlined />
                  <span>人工确认</span>
                  <small>填入后手动点击发布</small>
                </button>
                <button
                  type="button"
                  className={`tomato-publisher-mode-option ${settings.mode === 'auto' ? 'is-active' : ''}`}
                  onClick={() => updateSettings({ mode: 'auto' })}
                >
                  <PlayCircleOutlined />
                  <span>自动提交</span>
                  <small>成功识别页面后自动提交</small>
                </button>
              </div>
            </div>

            <div className="tomato-publisher-schedule">
              <div className="tomato-publisher-schedule-row">
                <div className="tomato-publisher-schedule-icon"><ClockCircleOutlined /></div>
                <div className="tomato-publisher-schedule-copy">
                  <strong>定时发布</strong>
                  <span>浏览器运行时按计划唤起插件</span>
                </div>
                <Switch checked={settings.scheduleEnabled} onChange={(checked) => updateSettings({ scheduleEnabled: checked })} aria-label="启用定时发布" />
              </div>
              {settings.scheduleEnabled && (
                <input
                  className="tomato-publisher-time-input"
                  type="time"
                  value={settings.scheduleTime}
                  onChange={(event) => updateSettings({ scheduleTime: event.target.value })}
                  aria-label="定时发布时间"
                />
              )}
            </div>

            <div className="tomato-publisher-sidebar-actions">
              <Button icon={<CloudDownloadOutlined />} onClick={openTomatoCenter}>打开番茄作家中心</Button>
              <a className="tomato-publisher-download-link" href="/plugins/novel-tomato-publisher.zip" download>
                <CloudDownloadOutlined /> 下载浏览器插件
              </a>
            </div>
          </aside>

          <main className="tomato-publisher-main">
            <div className="tomato-publisher-stat-grid">
              <div className="tomato-publisher-stat"><span>计划章节</span><strong>{planChapters.length}</strong></div>
              <div className="tomato-publisher-stat"><span>待发布</span><strong>{unpublishedPlanChapters.length}</strong></div>
              <div className="tomato-publisher-stat"><span>今日已发布</span><strong className="is-success">{todayPublishedCount}</strong></div>
              <div className="tomato-publisher-stat"><span>计划进度</span><strong>{planProgress}%</strong></div>
            </div>

            <div className="tomato-publisher-progress-row">
              <Progress percent={planProgress} showInfo={false} strokeColor="#7657d9" trailColor="#e9e7f4" />
              <span>{publishedCount > 0 ? `累计已记录 ${publishedCount} 章` : '还没有发布记录'}</span>
            </div>

            {authRequired && (
              <Alert
                type="warning"
                showIcon
                icon={<ExclamationCircleOutlined />}
                message="插件需要登录番茄作家中心"
                description="请在番茄页面完成登录或验证，回到插件面板后继续填入。"
                action={<Button size="small" onClick={openTomatoCenter}>去登录</Button>}
                className="tomato-publisher-alert"
              />
            )}
            {!extensionConnected && (
              <Alert
                type="warning"
                showIcon
                message="插件还没有和当前页面建立连接"
                description="请确认扩展已启用，并在扩展管理页点击一次“重新加载”，然后点击“重新检测”。如果你刚刚下载的是压缩包，请先解压后加载整个文件夹。"
                action={(
                  <div className="tomato-publisher-connect-actions">
                    <Button size="small" type="primary" onClick={retryExtensionConnection}>重新检测</Button>
                    <Button size="small" onClick={reloadWritingPage}>刷新写作页</Button>
                    <Button size="small" onClick={openTomatoCenter}>打开番茄页面</Button>
                  </div>
                )}
                className="tomato-publisher-alert tomato-publisher-connect-alert"
              />
            )}
            {syncStatus && extensionConnected && !authRequired && (
              <Alert type="info" showIcon message={syncStatus} className="tomato-publisher-alert" />
            )}

            <div className="tomato-publisher-list-header">
              <div>
                <h3>章节队列</h3>
                <span>勾选章节后同步到插件，发布状态会在下次打开时保留</span>
              </div>
              <div className="tomato-publisher-list-actions">
                <Tooltip title="按当前计划重新选择下一批">
                  <Button size="small" icon={<ReloadOutlined />} onClick={selectRecommended}>推荐下一批</Button>
                </Tooltip>
                <Button size="small" icon={<CheckCircleOutlined />} onClick={markSelectedPublished} disabled={selectedChapterNumbers.length === 0}>标记已发布</Button>
              </div>
            </div>

            <div className="tomato-publisher-chapter-list">
              {planChapters.length === 0 ? (
                <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="当前范围没有章节" />
              ) : (
                planChapters.map((chapter) => {
                  const chapterNumber = Number(chapter.chapterNumber)
                  const record = historyMap.get(chapterNumber)
                  const published = record?.status === 'published'
                  const selected = selectedChapterNumbers.includes(chapterNumber)
                  return (
                    <div key={chapterNumber} className={`tomato-publisher-chapter-row ${published ? 'is-published' : ''} ${selected ? 'is-selected' : ''}`}>
                      <Checkbox checked={selected} disabled={published} onChange={(event) => toggleChapter(chapterNumber, event.target.checked)} />
                      <div className="tomato-publisher-chapter-number">第{chapterNumber}章</div>
                      <div className="tomato-publisher-chapter-info">
                        <strong title={chapter.title}>{chapter.title || '未命名章节'}</strong>
                        <span>{chapter.content?.trim() ? `${(chapter.wordCount || chapter.content.replace(/\s+/g, '').length).toLocaleString()} 字` : '正文将在同步时读取'}</span>
                      </div>
                      <div className="tomato-publisher-chapter-status">
                        {record?.status === 'published' && <Tag color="success">已发布</Tag>}
                        {record?.status === 'prepared' && <Tag color="processing">已填入</Tag>}
                        {record?.status === 'failed' && <Tag color="error">需重试</Tag>}
                        {!record && <Tag>待发布</Tag>}
                      </div>
                    </div>
                  )
                })
              )}
            </div>

            <div className="tomato-publisher-footer-actions">
              <Button icon={<CloudUploadOutlined />} onClick={() => void syncPlan(true)} loading={syncing} disabled={selectedChapterNumbers.length === 0}>同步已选章节</Button>
              <Button type="primary" icon={<RocketOutlined />} onClick={() => void syncPlan(false)} loading={syncing} disabled={unpublishedPlanChapters.length === 0}>同步整个发布计划</Button>
            </div>

            <section className="tomato-publisher-history">
              <div className="tomato-publisher-history-heading">
                <div>
                  <h3>发布记录</h3>
                  <span>记录保存在当前浏览器的本小说配置中</span>
                </div>
                <Tag icon={<UserOutlined />}>{history.length} 条记录</Tag>
              </div>
              {history.length === 0 ? (
                <div className="tomato-publisher-history-empty">发布或手动标记章节后，记录会显示在这里。</div>
              ) : (
                <div className="tomato-publisher-history-list">
                  {history.slice(0, 8).map((record) => (
                    <div className="tomato-publisher-history-row" key={`${record.chapterNumber}-${record.updatedAt}`}>
                      <div className="tomato-publisher-history-status">
                        {record.status === 'published' ? <CheckCircleOutlined /> : record.status === 'failed' ? <ExclamationCircleOutlined /> : <SyncOutlined />}
                      </div>
                      <div className="tomato-publisher-history-info">
                        <strong>第{record.chapterNumber}章 · {record.title}</strong>
                        <span>{record.status === 'published' ? '已发布' : record.status === 'prepared' ? '已填入待确认' : record.message || '发布失败'} · {formatTime(record.updatedAt)}</span>
                      </div>
                      <Button type="text" size="small" icon={<DeleteOutlined />} onClick={() => removeHistoryRecord(record)} title="恢复为待发布" aria-label={`恢复第${record.chapterNumber}章为待发布`} />
                    </div>
                  ))}
                </div>
              )}
            </section>

            <div className="tomato-publisher-notice">
              <LinkOutlined /> 自动模式仍会在登录、验证码、页面结构变化时暂停；插件只操作当前账号可见的作家中心页面，不绕过登录或安全验证。
            </div>
          </main>
        </div>
      </div>
    </Modal>
  )
}

export default TomatoPublisherModal
