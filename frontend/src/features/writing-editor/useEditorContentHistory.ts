import { useRef, useState, type RefObject } from 'react'

type ContentHistoryMode = 'typing' | 'replace' | 'transaction'

type ContentHistorySnapshot = {
  content: string
  selectionStart: number
  selectionEnd: number
}

const MAX_CONTENT_HISTORY_ENTRIES = 50
const TYPING_HISTORY_GROUP_WINDOW = 700


interface EditorHistoryOptions {
  textareaRef: RefObject<HTMLTextAreaElement>
  setContent: (content: string) => void
  onChangeContent: (content: string) => void
  setSelectionInfo: (selection: null) => void
  setShowPolishButton: (visible: boolean) => void
}

export function useEditorContentHistory({ textareaRef, setContent, onChangeContent, setSelectionInfo, setShowPolishButton }: EditorHistoryOptions) {
  const historyCurrentRef = useRef<ContentHistorySnapshot>({
    content: '',
    selectionStart: 0,
    selectionEnd: 0,
  })
  const historyPastRef = useRef<ContentHistorySnapshot[]>([])
  const historyFutureRef = useRef<ContentHistorySnapshot[]>([])
  const historyDocumentIdRef = useRef<number | string | null | undefined>(undefined)
  const historyLastEditRef = useRef<{
    mode: ContentHistoryMode
    timestamp: number
    transactionId?: number
  } | null>(null)
  const historyTransactionSequenceRef = useRef(0)
  const activeHistoryTransactionRef = useRef<number | null>(null)
  const [canUndo, setCanUndo] = useState(false)
  const [canRedo, setCanRedo] = useState(false)

  const syncHistoryControls = () => {
    setCanUndo(historyPastRef.current.length > 0)
    setCanRedo(historyFutureRef.current.length > 0)
  }

  const resetContentHistory = (nextContent: string) => {
    historyCurrentRef.current = {
      content: nextContent,
      selectionStart: 0,
      selectionEnd: 0,
    }
    historyPastRef.current = []
    historyFutureRef.current = []
    historyLastEditRef.current = null
    activeHistoryTransactionRef.current = null
    syncHistoryControls()
  }

  const beginContentHistoryTransaction = () => {
    const transactionId = historyTransactionSequenceRef.current + 1
    historyTransactionSequenceRef.current = transactionId
    activeHistoryTransactionRef.current = transactionId
    historyLastEditRef.current = null
    return transactionId
  }

  const endContentHistoryTransaction = (transactionId: number) => {
    if (activeHistoryTransactionRef.current === transactionId) {
      activeHistoryTransactionRef.current = null
      historyLastEditRef.current = null
    }
  }

  const commitEditorContent = (nextContent: string, mode: ContentHistoryMode = 'replace') => {
    const textarea = textareaRef.current
    const current = {
      ...historyCurrentRef.current,
      selectionStart: Math.min(
        textarea?.selectionStart ?? historyCurrentRef.current.selectionStart,
        historyCurrentRef.current.content.length,
      ),
      selectionEnd: Math.min(
        textarea?.selectionEnd ?? historyCurrentRef.current.selectionEnd,
        historyCurrentRef.current.content.length,
      ),
    }
    if (nextContent === current.content) return

    const now = Date.now()
    const lastEdit = historyLastEditRef.current
    const transactionId = activeHistoryTransactionRef.current
    const shouldMergeTyping =
      mode === 'typing'
      && lastEdit?.mode === 'typing'
      && now - lastEdit.timestamp <= TYPING_HISTORY_GROUP_WINDOW
    const shouldMergeTransaction =
      mode === 'transaction'
      && transactionId !== null
      && lastEdit?.mode === 'transaction'
      && lastEdit.transactionId === transactionId

    if (!shouldMergeTyping && !shouldMergeTransaction) {
      historyPastRef.current = [...historyPastRef.current, current].slice(-MAX_CONTENT_HISTORY_ENTRIES)
      historyFutureRef.current = []
    }

    historyCurrentRef.current = {
      ...current,
      content: nextContent,
    }
    historyLastEditRef.current = {
      mode,
      timestamp: now,
      ...(mode === 'transaction' && transactionId !== null ? { transactionId } : {}),
    }
    syncHistoryControls()
    setContent(nextContent)
    onChangeContent(nextContent)
  }

  const restoreHistorySnapshot = (snapshot: ContentHistorySnapshot) => {
    historyCurrentRef.current = snapshot
    historyLastEditRef.current = null
    activeHistoryTransactionRef.current = null
    syncHistoryControls()
    setContent(snapshot.content)
    onChangeContent(snapshot.content)
    setSelectionInfo(null)
    setShowPolishButton(false)

    window.setTimeout(() => {
      const textarea = textareaRef.current
      if (!textarea) return
      const start = Math.max(0, Math.min(snapshot.selectionStart, snapshot.content.length))
      const end = Math.max(start, Math.min(snapshot.selectionEnd, snapshot.content.length))
      textarea.focus()
      textarea.setSelectionRange(start, end)
    }, 0)
  }

  const handleUndo = () => {
    const past = historyPastRef.current
    if (past.length === 0) return

    const previous = past[past.length - 1]
    historyPastRef.current = past.slice(0, -1)
    historyFutureRef.current = [historyCurrentRef.current, ...historyFutureRef.current]
      .slice(0, MAX_CONTENT_HISTORY_ENTRIES)
    restoreHistorySnapshot(previous)
  }

  const handleRedo = () => {
    const future = historyFutureRef.current
    if (future.length === 0) return

    const next = future[0]
    historyFutureRef.current = future.slice(1)
    historyPastRef.current = [...historyPastRef.current, historyCurrentRef.current]
      .slice(-MAX_CONTENT_HISTORY_ENTRIES)
    restoreHistorySnapshot(next)
  }

  const syncDocumentHistory = (documentId: number | string | null, nextContent: string) => {
    if (historyDocumentIdRef.current !== documentId) {
      historyDocumentIdRef.current = documentId
      resetContentHistory(nextContent)
    } else if (nextContent !== historyCurrentRef.current.content) {
      // A chapter can first arrive without正文 and be hydrated later, or be
      // replaced by the chapter generator outside this component. Treat an
      // empty-to-generated hydration as a new baseline so Ctrl+Z cannot erase
      // the original generated chapter back to an empty string.
      if (historyCurrentRef.current.content === '' && nextContent.trim() !== '') {
        resetContentHistory(nextContent)
      } else {
        historyPastRef.current = [...historyPastRef.current, historyCurrentRef.current]
          .slice(-MAX_CONTENT_HISTORY_ENTRIES)
        historyFutureRef.current = []
        historyCurrentRef.current = {
          ...historyCurrentRef.current,
          content: nextContent,
        }
        historyLastEditRef.current = null
        syncHistoryControls()
      }
    }
  }

  return { canUndo, canRedo, beginContentHistoryTransaction, endContentHistoryTransaction, commitEditorContent, handleUndo, handleRedo, syncDocumentHistory }
}
