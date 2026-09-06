import React, { useEffect, useMemo, useState } from 'react'
import DOMPurify from 'dompurify'
import { useSelector } from 'react-redux'
import { Button, Empty, Modal, Spin, message } from 'antd'
import { BellIcon, CheckIcon, ChevronRightIcon } from '@heroicons/react/24/outline'
import type { RootState } from '@/store'
import {
  notificationService,
  type AppNotificationDetail,
  type AppNotificationListItem,
} from '@/services/notificationService'
import './NotificationCenter.css'

type NotificationBox = 'unread' | 'all'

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

  return content
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => `<p>${line}</p>`)
    .join('')
}

const NotificationCenter: React.FC = () => {
  const { isAuthenticated } = useSelector((state: RootState) => state.auth)
  const [listOpen, setListOpen] = useState(false)
  const [detailOpen, setDetailOpen] = useState(false)
  const [box, setBox] = useState<NotificationBox>('unread')
  const [unreadCount, setUnreadCount] = useState(0)
  const [listLoading, setListLoading] = useState(false)
  const [detailLoading, setDetailLoading] = useState(false)
  const [markingAll, setMarkingAll] = useState(false)
  const [items, setItems] = useState<AppNotificationListItem[]>([])
  const [detail, setDetail] = useState<AppNotificationDetail | null>(null)
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [page, setPage] = useState(0)
  const [totalPages, setTotalPages] = useState(0)
  const [loadingMore, setLoadingMore] = useState(false)

  useEffect(() => {
    if (!isAuthenticated) {
      setUnreadCount(0)
      setItems([])
      setDetail(null)
      setSelectedId(null)
      setListOpen(false)
      setDetailOpen(false)
      return
    }

    let active = true

    const refreshCount = async () => {
      try {
        const count = await notificationService.getUnreadCount()
        if (active) {
          setUnreadCount(count)
        }
      } catch {
        if (active) {
          setUnreadCount(0)
        }
      }
    }

    void refreshCount()

    const timer = window.setInterval(() => {
      void refreshCount()
    }, 60000)

    const handleFocus = () => {
      void refreshCount()
    }

    const handleVisibilityChange = () => {
      if (!document.hidden) {
        void refreshCount()
      }
    }

    window.addEventListener('focus', handleFocus)
    document.addEventListener('visibilitychange', handleVisibilityChange)

    return () => {
      active = false
      window.clearInterval(timer)
      window.removeEventListener('focus', handleFocus)
      document.removeEventListener('visibilitychange', handleVisibilityChange)
    }
  }, [isAuthenticated])

  const loadList = async (nextBox: NotificationBox, nextPage = 0, append = false) => {
    if (append) {
      setLoadingMore(true)
    } else {
      setListLoading(true)
    }

    try {
      const data = await notificationService.getNotifications(nextBox, nextPage, 12)
      const nextItems = data.content || []
      setItems((current) => (append ? [...current, ...nextItems] : nextItems))
      setPage(nextPage)
      setTotalPages(Number(data.totalPages || 0))
    } catch (error: any) {
      message.error(error?.message || '加载通知失败')
    } finally {
      setListLoading(false)
      setLoadingMore(false)
    }
  }

  const openListModal = () => {
    setListOpen(true)
    void loadList(box, 0, false)
  }

  const handleChangeBox = (nextBox: NotificationBox) => {
    if (box === nextBox && items.length > 0) {
      return
    }
    setBox(nextBox)
    void loadList(nextBox, 0, false)
  }

  const syncReadLocally = (notificationId: number) => {
    let changed = false
    setItems((current) =>
      current.map((item) => {
        if (item.id !== notificationId || item.isRead) {
          return item
        }
        changed = true
        return {
          ...item,
          isRead: true,
          readAt: new Date().toISOString(),
        }
      }),
    )

    if (changed) {
      setUnreadCount((current) => Math.max(current - 1, 0))
    }
  }

  const handleOpenDetail = async (item: AppNotificationListItem) => {
    setSelectedId(item.id)
    setDetail(null)
    setListOpen(false)
    setDetailOpen(true)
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

      if (box === 'unread') {
        void loadList(box, 0, false)
      }
    } catch (error: any) {
      message.error(error?.message || '加载通知详情失败')
      setDetailOpen(false)
    } finally {
      setDetailLoading(false)
    }
  }

  const handleMarkAllRead = async () => {
    setMarkingAll(true)
    try {
      const count = await notificationService.markAllAsRead()
      if (count > 0) {
        setUnreadCount(0)
        setItems((current) =>
          current.map((item) => ({
            ...item,
            isRead: true,
            readAt: item.readAt || new Date().toISOString(),
          })),
        )
      }

      if (box === 'unread') {
        await loadList(box, 0, false)
      }
    } catch (error: any) {
      message.error(error?.message || '一键已读失败')
    } finally {
      setMarkingAll(false)
    }
  }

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

  return (
    <>
      <div className="notification-center-anchor">
        <button className="header-icon-btn header-notification-btn" onClick={openListModal} aria-label="通知中心">
          <BellIcon style={{ width: 18, height: 18 }} />
          {unreadCount > 0 && <span className="notification-count-badge">{unreadLabel}</span>}
        </button>
      </div>

      <Modal
        open={listOpen}
        onCancel={() => setListOpen(false)}
        footer={null}
        centered
        width={560}
        title={null}
        className="notification-list-modal"
      >
        <div className="notification-list-shell">
          <div className="notification-list-header">
            <div className="notification-list-header-left">
              <div className="notification-list-icon">
                <BellIcon style={{ width: 16, height: 16 }} />
              </div>
              <div className="notification-popover-copy">
                <h3>通知中心</h3>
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
              <span>未读</span>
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
            {listLoading ? (
              <div className="notification-state-wrap">
                <Spin />
              </div>
            ) : items.length === 0 ? (
              <div className="notification-state-wrap">
                <Empty description={box === 'unread' ? '暂无未读通知' : '暂无通知记录'} />
              </div>
            ) : (
              <>
                <div className="notification-card-list">
                  {items.map((item) => (
                    <button
                      key={item.id}
                      className={`notification-card ${selectedId === item.id ? 'selected' : ''} ${item.isRead ? 'read-card' : 'unread-card'}`}
                      onClick={() => void handleOpenDetail(item)}
                    >
                      <div className="notification-card-top">
                        <div className="notification-card-status">
                          <span className="notification-card-time">
                            {formatDateTime(item.publishTime || item.publishedAt)}
                          </span>
                        </div>
                        <span className="notification-card-type">{item.category || '系统通知'}</span>
                      </div>

                      <div className="notification-card-title-row">
                        <span className="notification-card-title">{item.title}</span>
                        <ChevronRightIcon style={{ width: 14, height: 14 }} className="notification-card-arrow" />
                      </div>

                      <div className="notification-card-summary">{item.summary || '点击查看通知详情'}</div>
                    </button>
                  ))}
                </div>

                {hasMore && (
                  <div className="notification-card-more">
                    <Button loading={loadingMore} onClick={() => void loadList(box, page + 1, true)}>
                      加载更多
                    </Button>
                  </div>
                )}
              </>
            )}
          </div>
        </div>
      </Modal>

      <Modal
        open={detailOpen}
        onCancel={() => setDetailOpen(false)}
        footer={null}
        centered
        width={640}
        title={null}
        className="notification-detail-modal"
      >
        {detailLoading ? (
          <div className="notification-state-wrap notification-detail-loading">
            <Spin />
          </div>
        ) : detail ? (
          <div className="notification-detail-shell">
            <div className="notification-detail-header">
              <div className="notification-detail-meta">
                <span className="notification-detail-category">{detail.category}</span>
                <span>{formatDateTime(detail.publishTime || detail.publishedAt)}</span>
                <span>{detail.isRead ? '已读' : '未读'}</span>
              </div>
              <h3>{detail.title}</h3>
              {detail.summary && <p>{detail.summary}</p>}
            </div>

            <div
              className="notification-detail-content"
              dangerouslySetInnerHTML={{ __html: formattedContent }}
            />

            {detail.actionUrl && (
              <a
                className="notification-detail-action"
                href={detail.actionUrl}
                target={detail.actionUrl.startsWith('http') ? '_blank' : undefined}
                rel={detail.actionUrl.startsWith('http') ? 'noopener noreferrer' : undefined}
              >
                <span>{detail.actionText || '查看详情'}</span>
                <ChevronRightIcon style={{ width: 16, height: 16 }} />
              </a>
            )}
          </div>
        ) : (
          <div className="notification-state-wrap notification-detail-loading">
            <Empty description="暂无通知内容" />
          </div>
        )}
      </Modal>
    </>
  )
}

export default NotificationCenter
