import React, { useEffect, useMemo, useRef, useState, useCallback } from 'react'
import DOMPurify from 'dompurify'
import { useSelector } from 'react-redux'
import { Button, Empty, Modal, Spin, message } from 'antd'
import {
  BellIcon,
  CheckIcon,
  ChevronRightIcon,
  ArrowLeftIcon,
  XMarkIcon,
  MegaphoneIcon,
} from '@heroicons/react/24/outline'
import type { RootState } from '@/store'
import {
  notificationService,
  type AppNotificationDetail,
  type AppNotificationListItem,
} from '@/services/notificationService'
import './NotificationCenter.css'

type NotificationBox = 'unread' | 'all'
type ViewMode = 'list' | 'detail'

const formatDateTime = (value?: string) => {
  if (!value) return ''
  const date = new Date(value.replace(' ', 'T'))
  if (Number.isNaN(date.getTime())) {
    return value
  }
  return `${date.getMonth() + 1}-${date.getDate()} ${String(date.getHours()).padStart(2, '0')}:${String(date.getMinutes()).padStart(2, '0')}`
}

const formatContent = (content: string) => {
  if (!content) return ''
  if (content.includes('<') && content.includes('>')) {
    return content
  }

  let formatted = content
    .replace(/^### (.+)$/gm, '<h3>$1</h3>')
    .replace(/^## (.+)$/gm, '<h2>$1</h2>')
    .replace(/^# (.+)$/gm, '<h1>$1</h1>')
    .replace(/\*\*(.+?)\*\*/g, '<strong>$1</strong>')
    .replace(/__(.+?)__/g, '<strong>$1</strong>')
    .replace(/\*([^*]+)\*/g, '<em>$1</em>')
    .replace(/_([^_]+)_/g, '<em>$1</em>')
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\[([^\]]+)\]\(([^)]+)\)/g, '<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>')
    .replace(/^[•\-\*] (.+)$/gm, '<li>$1</li>')
    .replace(/^\d+\. (.+)$/gm, '<li>$1</li>')
    .replace(/^---+$/gm, '<hr />')
    .replace(/^> (.+)$/gm, '<blockquote><p>$1</p></blockquote>')
    .replace(/\n\n/g, '</p><p>')
    .replace(/\n/g, '<br />')

  formatted = formatted.replace(/(<li>.*<\/li>)+/g, (match) => {
    return `<ul>${match}</ul>`
  })

  if (!formatted.startsWith('<')) {
    formatted = `<p>${formatted}</p>`
  }

  return formatted
}

const POPUP_SEEN_PREFIX = 'nc_popup_seen_'
const POPUP_DAILY_PREFIX = 'nc_popup_daily_'

const checkShouldPopup = (item: AppNotificationListItem): boolean => {
  if (item.isRead) return false
  if (item.popupType === 'NONE') return false

  const timestamp = item.updatedAt || item.publishedAt || item.publishTime || 'v1'
  if (item.popupType === 'DAILY') {
    const today = new Date().toDateString()
    const dailyKey = `${POPUP_DAILY_PREFIX}${item.id}_${today}`
    return !localStorage.getItem(dailyKey)
  }

  // 默认首次未读弹窗：按版本时间记录，后台一旦更新该通知就会再次弹窗提醒
  const seenKey = `${POPUP_SEEN_PREFIX}${item.id}_${timestamp}`
  return !localStorage.getItem(seenKey)
}

const markPopupHandled = (item: AppNotificationListItem) => {
  try {
    const timestamp = item.updatedAt || item.publishedAt || item.publishTime || 'v1'
    const today = new Date().toDateString()
    localStorage.setItem(`${POPUP_DAILY_PREFIX}${item.id}_${today}`, '1')
    localStorage.setItem(`${POPUP_SEEN_PREFIX}${item.id}_${timestamp}`, '1')
  } catch {
    // ignore storage quota error
  }
}

const DISMISSED_TICKER_KEY = 'nc_dismissed_ticker_ids'

const getDismissedTickerIds = (): number[] => {
  try {
    const raw = sessionStorage.getItem(DISMISSED_TICKER_KEY)
    return raw ? JSON.parse(raw) : []
  } catch {
    return []
  }
}

const addDismissedTickerId = (id: number) => {
  try {
    const current = getDismissedTickerIds()
    if (!current.includes(id)) {
      sessionStorage.setItem(DISMISSED_TICKER_KEY, JSON.stringify([...current, id]))
    }
  } catch {
    // ignore sessionStorage errors
  }
}

const NotificationCenter: React.FC = () => {
  const { isAuthenticated } = useSelector((state: RootState) => state.auth)

  // 统一弹窗状态
  const [modalOpen, setModalOpen] = useState(false)
  const [viewMode, setViewMode] = useState<ViewMode>('list')
  const [box, setBox] = useState<NotificationBox>('unread')
  const [unreadCount, setUnreadCount] = useState(0)

  // 数据列表与详情
  const [items, setItems] = useState<AppNotificationListItem[]>([])
  const [latestUnread, setLatestUnread] = useState<AppNotificationListItem | null>(null)
  const [selectedItem, setSelectedItem] = useState<AppNotificationListItem | null>(null)
  const [detail, setDetail] = useState<AppNotificationDetail | null>(null)

  // 加载与操作状态
  const [listLoading, setListLoading] = useState(false)
  const [detailLoading, setDetailLoading] = useState(false)
  const [markingAll, setMarkingAll] = useState(false)
  const [page, setPage] = useState(0)
  const [totalPages, setTotalPages] = useState(0)
  const [loadingMore, setLoadingMore] = useState(false)

  // 跑马灯状态
  const [tickerDismissed, setTickerDismissed] = useState(false)
  const [tickerExiting, setTickerExiting] = useState(false)
  const [isAutoPopup, setIsAutoPopup] = useState(false)

  // 缓存引用以避免重复发起网络请求
  const hasPrefetchedRef = useRef(false)
  const hasCheckedPopupRef = useRef(false)
  const activeBoxRef = useRef<NotificationBox>('unread')
  activeBoxRef.current = box

  // 加载通知列表
  const loadList = useCallback(
    async (nextBox: NotificationBox, nextPage = 0, append = false, silent = false) => {
      if (append) {
        setLoadingMore(true)
      } else if (!silent) {
        setListLoading(true)
      }

      try {
        const data = await notificationService.getNotifications(nextBox, nextPage, 12)
        const nextItems = data.content || []
        setItems((current) => (append ? [...current, ...nextItems] : nextItems))
        setPage(nextPage)
        setTotalPages(Number(data.totalPages || 0))

        // 如果是未读列表且为第一页，自动提取最新未读用于跑马灯
        if (nextBox === 'unread' && nextPage === 0) {
          const firstUnread = nextItems.find((it) => !it.isRead) || null
          setLatestUnread(firstUnread)
          if (firstUnread) {
            const dismissed = getDismissedTickerIds()
            setTickerDismissed(dismissed.includes(firstUnread.id))
          }
        }
      } catch (error: any) {
        if (!silent) {
          message.error(error?.message || '加载通知失败')
        }
      } finally {
        setListLoading(false)
        setLoadingMore(false)
      }
    },
    [],
  )

  // 刷新未读数并自动预取第一页未读通知
  const refreshNotifications = useCallback(
    async (silent = true) => {
      if (!isAuthenticated) return
      try {
        const count = await notificationService.getUnreadCount()
        setUnreadCount(count)
        if (count > 0) {
          await loadList('unread', 0, false, silent)
        } else {
          setLatestUnread(null)
        }
      } catch {
        // silent catch
      }
    },
    [isAuthenticated, loadList],
  )

  useEffect(() => {
    if (!isAuthenticated) {
      setUnreadCount(0)
      setItems([])
      setDetail(null)
      setSelectedItem(null)
      setModalOpen(false)
      setIsAutoPopup(false)
      setLatestUnread(null)
      hasPrefetchedRef.current = false
      hasCheckedPopupRef.current = false
      return
    }

    void refreshNotifications(true)

    const timer = window.setInterval(() => {
      void refreshNotifications(true)
    }, 60000)

    const handleFocus = () => {
      void refreshNotifications(true)
    }

    const handleVisibilityChange = () => {
      if (!document.hidden) {
        void refreshNotifications(true)
      }
    }

    window.addEventListener('focus', handleFocus)
    document.addEventListener('visibilitychange', handleVisibilityChange)

    return () => {
      window.clearInterval(timer)
      window.removeEventListener('focus', handleFocus)
      document.removeEventListener('visibilitychange', handleVisibilityChange)
    }
  }, [isAuthenticated, refreshNotifications])

  // 鼠标悬停预加载
  const handlePrefetch = useCallback(() => {
    if (hasPrefetchedRef.current || items.length > 0) return
    hasPrefetchedRef.current = true
    void loadList(box, 0, false, true)
  }, [box, items.length, loadList])

  // 打开弹窗（列表视图）
  const handleOpenModal = useCallback(() => {
    setViewMode('list')
    setModalOpen(true)
    // 如果列表已有内容则静默更新，否则正常显示加载态
    const shouldSilent = items.length > 0
    void loadList(box, 0, false, shouldSilent)
  }, [box, items.length, loadList])

  // 关闭弹窗
  const handleCloseModal = useCallback(() => {
    setIsAutoPopup(false)
    setModalOpen(false)
  }, [])

  // 切换未读 / 全部
  const handleChangeBox = useCallback(
    (nextBox: NotificationBox) => {
      if (box === nextBox && items.length > 0) return
      setBox(nextBox)
      void loadList(nextBox, 0, false)
    },
    [box, items.length, loadList],
  )

  // 本地同步已读状态
  const syncReadLocally = useCallback((notificationId: number) => {
    setItems((current) =>
      current.map((item) => {
        if (item.id !== notificationId || item.isRead) return item
        return {
          ...item,
          isRead: true,
          readAt: new Date().toISOString(),
        }
      }),
    )
    setUnreadCount((current) => Math.max(current - 1, 0))
    setLatestUnread((current) => (current && current.id === notificationId ? null : current))
  }, [])

  // 查看详情（单弹窗内平滑切换到详情视图）
  const handleOpenDetail = useCallback(
    async (item: AppNotificationListItem) => {
      setSelectedItem(item)
      setDetail(null)
      setViewMode('detail')
      setModalOpen(true)
      setDetailLoading(true)

      try {
        const nextDetail = await notificationService.getNotificationDetail(item.id)
        setDetail(nextDetail)

        if (!item.isRead) {
          await notificationService.markAsRead(item.id)
          syncReadLocally(item.id)
          setDetail((current) =>
            current && current.id === item.id
              ? { ...current, isRead: true, readAt: new Date().toISOString() }
              : current,
          )
        }
      } catch (error: any) {
        message.error(error?.message || '加载通知详情失败')
      } finally {
        setDetailLoading(false)
      }
    },
    [syncReadLocally],
  )

  // 从详情返回列表
  const handleBackToList = useCallback(() => {
    setIsAutoPopup(false)
    setViewMode('list')
    if (box === 'unread') {
      void loadList(box, 0, false, true)
    }
  }, [box, loadList])

  // 自动弹出公告
  const handleOpenPopup = useCallback(
    async (item: AppNotificationListItem) => {
      setIsAutoPopup(true)
      markPopupHandled(item)
      await handleOpenDetail(item)
    },
    [handleOpenDetail],
  )

  // 监听未读列表，若发现有未读强提醒公告且未被阻断则自动居中弹窗
  useEffect(() => {
    if (!isAuthenticated || hasCheckedPopupRef.current || items.length === 0) return
    if (box !== 'unread') return
    const popupItem = items.find((it) => checkShouldPopup(it))
    if (popupItem) {
      hasCheckedPopupRef.current = true
      const timer = window.setTimeout(() => {
        void handleOpenPopup(popupItem)
      }, 450)
      return () => window.clearTimeout(timer)
    }
  }, [isAuthenticated, items, box, handleOpenPopup])

  // 全部已读
  const handleMarkAllRead = useCallback(async () => {
    setMarkingAll(true)
    try {
      const count = await notificationService.markAllAsRead()
      if (count > 0 || unreadCount > 0) {
        setUnreadCount(0)
        setLatestUnread(null)
        setItems((current) =>
          current.map((item) => ({
            ...item,
            isRead: true,
            readAt: item.readAt || new Date().toISOString(),
          })),
        )
        if (box === 'unread') {
          await loadList(box, 0, false, true)
        }
        message.success('已全部标记为已读')
      }
    } catch (error: any) {
      message.error(error?.message || '一键已读失败')
    } finally {
      setMarkingAll(false)
    }
  }, [box, loadList, unreadCount])

  // 叉掉跑马灯
  const handleDismissTicker = useCallback(
    (e: React.MouseEvent) => {
      e.stopPropagation()
      if (!latestUnread) return
      setTickerExiting(true)
      setTimeout(() => {
        addDismissedTickerId(latestUnread.id)
        setTickerDismissed(true)
        setTickerExiting(false)
      }, 240)
    },
    [latestUnread],
  )

  const formattedContent = useMemo(() => {
    if (!detail) return ''
    return DOMPurify.sanitize(formatContent(detail.content), {
      USE_PROFILES: { html: true },
      ADD_ATTR: ['target', 'rel', 'class'],
    })
  }, [detail])

  if (!isAuthenticated) {
    return null
  }

  const unreadLabel = unreadCount > 99 ? '99+' : unreadCount
  const hasMore = page + 1 < totalPages
  const showTicker = Boolean(latestUnread && !tickerDismissed && unreadCount > 0)

  // 拼接跑马灯滚动文本
  const tickerText = latestUnread
    ? `${latestUnread.title}${latestUnread.summary ? `：${latestUnread.summary}` : ''}`
    : ''

  return (
    <div className="notification-center-container">
      {/* 左侧慢速滚动新通知文字栏 */}
      {showTicker && latestUnread && (
        <div
          className={`notification-ticker-pill ${tickerExiting ? 'is-exiting' : ''}`}
          role="region"
          aria-label="最新未读通知"
        >
          {/* 左侧小喇叭与呼吸灯徽章 */}
          <div className="ticker-badge" onClick={() => void handleOpenDetail(latestUnread)}>
            <span className="ticker-pulse-dot" />
            <MegaphoneIcon className="ticker-icon" />
            <span className="ticker-category">{latestUnread.category || '新通知'}</span>
          </div>

          {/* 慢速滚动文字跑道 */}
          <div
            className="ticker-marquee-viewport"
            onClick={() => void handleOpenDetail(latestUnread)}
            title="点击阅读此通知详情"
          >
            <div className="ticker-marquee-track">
              <span className="ticker-marquee-text">{tickerText}</span>
              <span className="ticker-marquee-text spacer" aria-hidden="true">
                &nbsp;&nbsp;&nbsp;&nbsp;✦&nbsp;&nbsp;&nbsp;&nbsp;{tickerText}
              </span>
            </div>
          </div>

          {/* 右侧快捷操作区 */}
          <div className="ticker-actions">
            <button
              type="button"
              className="ticker-btn-all"
              onClick={handleOpenModal}
              title="查看全部通知"
            >
              <span>查看全部</span>
              <ChevronRightIcon className="ticker-arrow-icon" />
            </button>
            <button
              type="button"
              className="ticker-btn-close"
              onClick={handleDismissTicker}
              title="关闭此条提示"
              aria-label="关闭跑马灯提示"
            >
              <XMarkIcon className="ticker-close-icon" />
            </button>
          </div>
        </div>
      )}

      {/* 通知中心铃铛按钮 */}
      <div className="notification-center-anchor">
        <button
          className="header-icon-btn header-notification-btn"
          onClick={handleOpenModal}
          onMouseEnter={handlePrefetch}
          aria-label="通知中心"
          title="通知中心"
        >
          <BellIcon style={{ width: 18, height: 18 }} />
          {unreadCount > 0 && <span className="notification-count-badge">{unreadLabel}</span>}
        </button>
      </div>

      {/* 统一丝滑弹窗（单 Modal 架构，零闪烁切换） */}
      <Modal
        open={modalOpen}
        onCancel={handleCloseModal}
        footer={null}
        centered
        width={580}
        title={null}
        destroyOnClose={false}
        className={`notification-unified-modal ${isAutoPopup ? 'is-popup-alert' : ''}`}
        wrapClassName="notification-modal-wrapper"
        maskTransitionName="nc-mask-fade"
        transitionName="nc-modal-zoom"
      >
        <div className="notification-modal-shell">
          {/* 视图1：通知列表视图 */}
          <div className={`notification-view-pane list-pane ${viewMode === 'list' ? 'is-active' : 'is-hidden-left'}`}>
            <div className="notification-list-header">
              <div className="notification-list-header-left">
                <div className="notification-list-icon">
                  <BellIcon style={{ width: 18, height: 18 }} />
                </div>
                <div className="notification-popover-copy">
                  <h3>通知中心</h3>
                  {unreadCount > 0 && <span className="notification-unread-hint">{unreadCount} 条未读</span>}
                </div>
              </div>

              <div className="notification-list-header-right">
                <Button
                  type="text"
                  className="notification-list-readall-btn"
                  icon={<CheckIcon style={{ width: 15, height: 15 }} />}
                  onClick={() => void handleMarkAllRead()}
                  loading={markingAll}
                  disabled={unreadCount === 0}
                >
                  全部已读
                </Button>
              </div>
            </div>

            <div className="notification-list-switcher">
              <button
                type="button"
                className={`notification-switch-btn ${box === 'unread' ? 'active' : ''}`}
                onClick={() => handleChangeBox('unread')}
              >
                <span>未读通知</span>
                {box === 'unread' && unreadCount > 0 && <span className="switch-count-pill">{unreadLabel}</span>}
              </button>
              <button
                type="button"
                className={`notification-switch-btn ${box === 'all' ? 'active' : ''}`}
                onClick={() => handleChangeBox('all')}
              >
                <span>历史记录</span>
              </button>
            </div>

            <div className="notification-list-content">
              {listLoading && items.length === 0 ? (
                <div className="notification-state-wrap">
                  <Spin tip="正在载入通知..." />
                </div>
              ) : items.length === 0 ? (
                <div className="notification-state-wrap">
                  <Empty
                    image={Empty.PRESENTED_IMAGE_SIMPLE}
                    description={box === 'unread' ? '暂无未读通知，所有消息已处理' : '暂无通知历史记录'}
                  />
                </div>
              ) : (
                <>
                  <div className="notification-card-list">
                    {items.map((item) => (
                      <div
                        key={item.id}
                        role="button"
                        tabIndex={0}
                        className={`notification-card ${selectedItem?.id === item.id ? 'selected' : ''} ${item.isRead ? 'read-card' : 'unread-card'}`}
                        onClick={() => void handleOpenDetail(item)}
                        onKeyDown={(e) => {
                          if (e.key === 'Enter' || e.key === ' ') {
                            e.preventDefault()
                            void handleOpenDetail(item)
                          }
                        }}
                      >
                        <div className="notification-card-top">
                          <div className="notification-card-status">
                            {!item.isRead && <span className="unread-dot-badge" />}
                            <span className="notification-card-type">{item.category || '系统通知'}</span>
                          </div>
                          <span className="notification-card-time">
                            {formatDateTime(item.publishTime || item.publishedAt)}
                          </span>
                        </div>

                        <div className="notification-card-title-row">
                          <span className="notification-card-title">{item.title}</span>
                          <ChevronRightIcon className="notification-card-arrow" />
                        </div>

                        {item.summary && <div className="notification-card-summary">{item.summary}</div>}
                      </div>
                    ))}
                  </div>

                  {hasMore && (
                    <div className="notification-card-more">
                      <Button
                        type="dashed"
                        block
                        loading={loadingMore}
                        onClick={() => void loadList(box, page + 1, true)}
                      >
                        加载更多历史通知
                      </Button>
                    </div>
                  )}
                </>
              )}
            </div>
          </div>

          {/* 视图2：通知详情视图 */}
          <div className={`notification-view-pane detail-pane ${viewMode === 'detail' ? 'is-active' : 'is-hidden-right'}`}>
            <div className="notification-detail-nav">
              <button
                type="button"
                className="notification-back-btn"
                onClick={handleBackToList}
                title="返回通知列表"
              >
                <ArrowLeftIcon className="back-icon" />
                <span>返回列表</span>
              </button>
              <div className="detail-status-pill">
                {detail?.isRead ?? selectedItem?.isRead ? (
                  <span className="read-status read">已读</span>
                ) : (
                  <span className="read-status unread">未读</span>
                )}
              </div>
            </div>

            <div className="notification-detail-body">
              {detailLoading && !detail ? (
                <div className="notification-state-wrap notification-detail-loading">
                  <Spin tip="正在载入通知详情..." />
                </div>
              ) : selectedItem || detail ? (
                <div className="notification-detail-shell">
                  <div className="notification-detail-header">
                    {isAutoPopup && (
                      <div className="notification-popup-badge-bar">
                        <span className="popup-pulse-dot" />
                        <MegaphoneIcon style={{ width: 14, height: 14 }} />
                        <span>新公告提醒</span>
                      </div>
                    )}
                    <div className="notification-detail-meta">
                      <span className="notification-detail-category">
                        {detail?.category || selectedItem?.category || '系统通知'}
                      </span>
                      <span className="notification-detail-time">
                        {formatDateTime(
                          detail?.publishTime || detail?.publishedAt || selectedItem?.publishTime || selectedItem?.publishedAt,
                        )}
                      </span>
                    </div>
                    <h3 className="notification-detail-title">{detail?.title || selectedItem?.title}</h3>
                    {(detail?.summary || selectedItem?.summary) && (
                      <p className="notification-detail-summary">{detail?.summary || selectedItem?.summary}</p>
                    )}
                  </div>

                  <div className="notification-detail-content-box">
                    {detailLoading ? (
                      <div className="detail-content-spinner">
                        <Spin size="small" />
                        <span>加载正文中...</span>
                      </div>
                    ) : formattedContent ? (
                      <div
                        className="notification-detail-content"
                        dangerouslySetInnerHTML={{ __html: formattedContent }}
                      />
                    ) : (
                      <div className="notification-detail-content fallback-text">
                        <p>{detail?.summary || selectedItem?.summary || '暂无详细描述'}</p>
                      </div>
                    )}
                  </div>

                  <div className="notification-detail-footer-bar">
                    <div className="notification-footer-left">
                      {isAutoPopup && (
                        <button
                          type="button"
                          className="notification-see-all-btn"
                          onClick={handleBackToList}
                        >
                          <span>查看所有通知</span>
                        </button>
                      )}
                    </div>
                    <div className="notification-footer-right">
                      {detail?.actionUrl && (
                        <a
                          className="notification-detail-action"
                          href={detail.actionUrl}
                          target={detail.actionUrl.startsWith('http') ? '_blank' : undefined}
                          rel={detail.actionUrl.startsWith('http') ? 'noopener noreferrer' : undefined}
                        >
                          <span>{detail.actionText || '前往查看'}</span>
                          <ChevronRightIcon style={{ width: 15, height: 15 }} />
                        </a>
                      )}
                      <button
                        type="button"
                        className="notification-confirm-btn"
                        onClick={handleCloseModal}
                      >
                        <span>我知道了</span>
                      </button>
                    </div>
                  </div>
                </div>
              ) : (
                <div className="notification-state-wrap">
                  <Empty description="未找到通知内容" />
                </div>
              )}
            </div>
          </div>
        </div>
      </Modal>
    </div>
  )
}

export default NotificationCenter
