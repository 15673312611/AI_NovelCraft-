import React, { useMemo, useState, useEffect, useLayoutEffect, useRef } from 'react'
import { createPortal } from 'react-dom'
import { Tree, Button, Input, Tooltip } from 'antd'
import {
  FolderAddOutlined,
  FileAddOutlined,
  SearchOutlined,
  DeleteOutlined,
  EditOutlined,
  FolderOutlined,
  FileTextOutlined,
  MoreOutlined,
} from '@ant-design/icons'
import type { DataNode, TreeProps } from 'antd/es/tree'
import type { NovelFolder } from '@/services/folderService'
import type { NovelDocument } from '@/services/documentService'
import type { Chapter } from '@/services/chapterServiceForStudio'
import type { WritingSearchResult, WritingSearchItem } from '@/services/writingSearchService'
import NovelSearchControls, { SearchMatch } from './studio/NovelSearchControls'
import './FileTree.css'

interface FileTreeNode {
  key: string
  title: React.ReactNode
  isLeaf?: boolean
  icon?: React.ReactNode
  children?: FileTreeNode[]
  data?: {
    type: 'root' | 'folder' | 'document' | 'chapter'
    folder?: NovelFolder
    document?: NovelDocument
    chapter?: Chapter
  }
}

interface FileTreeProps {
  novelTitle?: string
  folders: NovelFolder[]
  chapters: Chapter[]
  documents: NovelDocument[]
  selectedKey?: string
  onSelectChapter?: (chapter: Chapter) => void
  onSelectDocument: (document: NovelDocument) => void
  onSelectFolder?: (folder: NovelFolder | null) => void
  onExpandFolder?: (folder: NovelFolder) => void
  onCreateFolder?: (parentFolder?: NovelFolder | null, folderName?: string) => void
  onCreateDocument?: (folder: NovelFolder, documentName?: string) => void
  onQuickAddChapter?: (folder: NovelFolder) => void
  onSearch?: (keyword: string) => void
  onSearchClear?: () => void
  searchResult?: WritingSearchResult | null
  searchLoading?: boolean
  searchError?: string
  replaceBusy?: boolean
  onReplaceAll?: (replacement: string) => void
  onSearchRetry?: () => void
  onToolbarCreateFolder?: () => void
  onToolbarCreateDocument?: () => void
  onDeleteFolder?: (folder: NovelFolder) => void
  onDeleteDocument?: (document: NovelDocument) => void
  onDeleteChapter?: (chapter: Chapter) => void
  onRenameFolder?: (folder: NovelFolder, newName: string) => void
  onRenameDocument?: (document: NovelDocument, newName: string) => void
  onRenameChapter?: (chapter: Chapter, newName: string) => void
  onBackToList?: () => void
}

interface ContextMenuState {
  visible: boolean
  x: number
  y: number
  type: 'root' | 'folder' | 'document' | 'chapter' | null
  folder?: NovelFolder
  document?: NovelDocument
  chapter?: Chapter
}

const FileTree: React.FC<FileTreeProps> = ({
  novelTitle,
  folders,
  chapters,
  documents,
  selectedKey,
  onSelectChapter,
  onSelectDocument,
  onSelectFolder,
  onExpandFolder,
  onCreateFolder,
  onCreateDocument,
  onQuickAddChapter,
  onSearch,
  onSearchClear,
  searchResult,
  searchLoading,
  searchError,
  replaceBusy,
  onReplaceAll,
  onSearchRetry,
  onToolbarCreateDocument,
  onDeleteFolder,
  onDeleteDocument,
  onDeleteChapter,
  onRenameFolder,
  onRenameDocument,
  onRenameChapter,
  onBackToList,
}) => {
  const [searchKeyword, setSearchKeyword] = useState('')
  const [searchMode, setSearchMode] = useState(false)
  const visibleSearchDocuments = searchKeyword.trim() ? documents : []
  const isSearchComposingRef = useRef(false)

  const triggerSearch = (value: string) => {
    const trimmed = value.trim()
    if (trimmed) {
      onSearch?.(trimmed)
    } else {
      onSearchClear?.()
    }
  }

  const [expandedKeys, setExpandedKeys] = useState<React.Key[]>(['root', 'main-content'])
  const [contextMenu, setContextMenu] = useState<ContextMenuState>({
    visible: false,
    x: 0,
    y: 0,
    type: null,
  })
  const [editingKey, setEditingKey] = useState<string | null>(null)
  const [editingName, setEditingName] = useState('')
  const [editingType, setEditingType] = useState<'folder' | 'document' | 'chapter' | null>(null)
  const [creatingNewFolder, setCreatingNewFolder] = useState<{ parentId: number | null, tempKey: string } | null>(null)
  const [creatingNewDocument, setCreatingNewDocument] = useState<{ folderId: number, tempKey: string } | null>(null)
  const treeContainerRef = useRef<HTMLDivElement>(null)
  const contextMenuRef = useRef<HTMLDivElement>(null)
  const editInputRef = useRef<HTMLInputElement>(null)
  const blurTimeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  const closeContextMenu = () => setContextMenu({ visible: false, x: 0, y: 0, type: null })

  useEffect(() => {
    if (!contextMenu.visible) return
    const handleOutside = (event: MouseEvent) => {
      if (!contextMenuRef.current?.contains(event.target as Node)) closeContextMenu()
    }
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') closeContextMenu()
    }
    const handleScroll = (event: Event) => {
      if (!contextMenuRef.current?.contains(event.target as Node)) closeContextMenu()
    }
    document.addEventListener('pointerdown', handleOutside)
    document.addEventListener('keydown', handleKeyDown)
    document.addEventListener('scroll', handleScroll, true)
    window.addEventListener('resize', closeContextMenu)
    return () => {
      document.removeEventListener('pointerdown', handleOutside)
      document.removeEventListener('keydown', handleKeyDown)
      document.removeEventListener('scroll', handleScroll, true)
      window.removeEventListener('resize', closeContextMenu)
    }
  }, [contextMenu.visible])

  useLayoutEffect(() => {
    if (!contextMenu.visible || !contextMenuRef.current) return
    const menu = contextMenuRef.current
    menu.style.left = `${Math.max(8, Math.min(contextMenu.x, window.innerWidth - menu.offsetWidth - 8))}px`
    menu.style.top = `${Math.max(8, Math.min(contextMenu.y, window.innerHeight - menu.offsetHeight - 8))}px`
    menu.querySelector<HTMLButtonElement>('button')?.focus({ preventScroll: true })
  }, [contextMenu])

  useEffect(() => () => {
    if (blurTimeoutRef.current) clearTimeout(blurTimeoutRef.current)
  }, [])

  const handleContextMenu = (
    e: React.MouseEvent | MouseEvent,
    type: 'root' | 'folder' | 'document' | 'chapter',
    item?: NovelFolder | NovelDocument | Chapter
  ) => {
    e.preventDefault()
    e.stopPropagation()
    setContextMenu({
      visible: true,
      x: e.clientX,
      y: e.clientY,
      type,
      ...(type === 'folder'
        ? { folder: item as NovelFolder }
        : type === 'document'
          ? { document: item as NovelDocument }
          : type === 'chapter' ? { chapter: item as Chapter } : {}),
    })
  }

  const startCreatingFolder = (parentId: number | null) => {
    handleEditCancel()
    const tempKey = `temp-folder-${Date.now()}`
    setCreatingNewFolder({ parentId, tempKey })
    setEditingKey(tempKey)
    setEditingName('新建文件夹')
    setEditingType('folder')
    setExpandedKeys(keys => [...new Set([...keys, 'root', ...(parentId === null ? [] : [`folder-${parentId}`])])])
  }

  const handleMenuAction = (action: string) => {
    const { type, folder, document } = contextMenu
    if (action === 'rename') handleEditCancel()
    if (action === 'rename' && searchMode) {
      setSearchMode(false)
      setSearchKeyword('')
      onSearchClear?.()
      if (document) {
        const ancestors: string[] = ['root', `folder-${document.folderId}`]
        let parentId = folders.find(folder => folder.id === document.folderId)?.parentId
        while (parentId != null && !ancestors.includes(`folder-${parentId}`)) {
          ancestors.push(`folder-${parentId}`)
          parentId = folders.find(folder => folder.id === parentId)?.parentId
        }
        setExpandedKeys(keys => [...new Set([...keys, ...ancestors])])
      } else if (contextMenu.chapter) setExpandedKeys(keys => [...new Set([...keys, 'root', 'main-content'])])
    }
    setContextMenu({ visible: false, x: 0, y: 0, type: null })

    if (type === 'root') {
      if (action === 'newFolder') startCreatingFolder(null)
    } else if (type === 'folder' && folder) {
      switch (action) {
        case 'newDoc':
          // 检查是否是"主要内容"文件夹（虚拟节点）
          const isMainContent = folder.id === -999
          if (isMainContent) {
            // 主要内容文件夹，添加章节
            onQuickAddChapter?.(folder)
          } else {
            // 其他文件夹，创建临时文档节点，进入编辑状态
            const tempDocKey = `temp-doc-${Date.now()}`
            setCreatingNewDocument({ folderId: folder.id, tempKey: tempDocKey })
            setEditingKey(tempDocKey)
            setEditingName('新建文档')
            setEditingType('document')
            // 自动展开父文件夹
            const folderKey = `folder-${folder.id}`
            setExpandedKeys(prev => (prev.includes(folderKey) ? prev : [...prev, folderKey]))
            setTimeout(() => editInputRef.current?.select(), 0)
          }
          break
        case 'newFolder':
          if (folder.id !== -999) startCreatingFolder(folder.id)
          break
        case 'rename':
          // 启用内联编辑
          setEditingKey(`folder-${folder.id}`)
          setEditingName(folder.folderName)
          setEditingType('folder')
          setTimeout(() => editInputRef.current?.select(), 0)
          break
        case 'delete':
          onDeleteFolder?.(folder)
          break
      }
    } else if (type === 'document' && document) {
      switch (action) {
        case 'rename':
          // 启用内联编辑
          setEditingKey(`doc-${document.id}`)
          setEditingName(document.title)
          setEditingType('document')
          setTimeout(() => editInputRef.current?.select(), 0)
          break
        case 'delete':
          onDeleteDocument?.(document)
          break
      }
    } else if (type === 'chapter' && contextMenu.chapter) {
      const chapter = contextMenu.chapter
      switch (action) {
        case 'rename':
          setEditingKey(`chapter-${chapter.id}`)
          setEditingName(chapter.title)
          setEditingType('chapter')
          setTimeout(() => editInputRef.current?.select(), 0)
          break
        case 'delete':
          onDeleteChapter?.(chapter)
          break
      }
    }
  }

  // 处理内联编辑完成
  const handleEditComplete = () => {
    if (blurTimeoutRef.current) {
      clearTimeout(blurTimeoutRef.current)
      blurTimeoutRef.current = null
    }
    if (!editingKey || !editingName.trim()) {
      setEditingKey(null)
      setEditingName('')
      setEditingType(null)
      setCreatingNewFolder(null)
      setCreatingNewDocument(null)
      return
    }

    if (editingType === 'folder') {
      // 检查是否是创建新文件夹
      if (creatingNewFolder && editingKey === creatingNewFolder.tempKey) {
        // 创建新文件夹
        const parentFolder = folders.find(f => f.id === creatingNewFolder.parentId)
        if (parentFolder) {
          onCreateFolder?.(parentFolder, editingName.trim())
        } else {
          onCreateFolder?.(null, editingName.trim())
        }
        setCreatingNewFolder(null)
      } else {
        // 重命名现有文件夹
        const folderId = parseInt(editingKey.replace('folder-', ''), 10)
        const folder = folders.find(f => f.id === folderId)
        const trimmedName = editingName.trim()
        if (folder && trimmedName !== folder.folderName) {
          onRenameFolder?.(folder, trimmedName)
        }
      }
    } else if (editingType === 'document') {
      // 检查是否是创建新文档
      if (creatingNewDocument && editingKey === creatingNewDocument.tempKey) {
        // 创建新文档
        const folder = folders.find(f => f.id === creatingNewDocument.folderId)
        if (folder) {
          onCreateDocument?.(folder, editingName.trim())
        }
        setCreatingNewDocument(null)
      } else {
        // 重命名现有文档
        const docId = parseInt(editingKey.replace('doc-', ''), 10)
        const doc = documents.find(d => d.id === docId)
        const trimmedName = editingName.trim()
        if (doc && trimmedName !== doc.title) {
          onRenameDocument?.(doc, trimmedName)
        }
      }
    } else if (editingType === 'chapter') {
      const chapterId = parseInt(editingKey.replace('chapter-', ''), 10)
      const chapter = chapters.find((c) => c.id === chapterId)
      const trimmedName = editingName.trim()
      if (chapter && trimmedName !== chapter.title) {
        onRenameChapter?.(chapter, trimmedName)
      }
    }

    setEditingKey(null)
    setEditingName('')
    setEditingType(null)
  }

  // 处理内联编辑取消
  const handleEditCancel = () => {
    if (blurTimeoutRef.current) {
      clearTimeout(blurTimeoutRef.current)
      blurTimeoutRef.current = null
    }
    setEditingKey(null)
    setEditingName('')
    setEditingType(null)
    setCreatingNewFolder(null)
    setCreatingNewDocument(null)
  }

  // 延迟处理失焦，防止因展开/收起导致的意外失焦
  const handleEditBlur = () => {
    if (blurTimeoutRef.current) {
      clearTimeout(blurTimeoutRef.current)
    }
    blurTimeoutRef.current = setTimeout(() => {
      if (editInputRef.current?.isConnected) handleEditComplete()
    }, 150)
  }

  // 输入框获得焦点时选中所有文本
  const handleEditFocus = (e: React.FocusEvent<HTMLInputElement>) => {
    e.target.select()
  }

  const treeData: DataNode[] = useMemo(() => {
    // 递归构建文件夹树
    
    const buildFolderTree = (parentId: number | null): FileTreeNode[] => {
      const folderNodes = folders
        .filter((folder) => (folder.parentId ?? null) === parentId)
        .sort((a, b) => a.sortOrder - b.sortOrder)
        .map<FileTreeNode>((folder) => {
          const folderKey = `folder-${folder.id}`

          const folderDocuments = documents
            .filter((doc) => doc.folderId === folder.id)
            .sort((a, b) => {
              const orderA = a.sortOrder ?? a.id ?? 0
              const orderB = b.sortOrder ?? b.id ?? 0
              return orderA - orderB
            })

          const childFolders = buildFolderTree(folder.id)

          const docNodes: FileTreeNode[] = folderDocuments.map<FileTreeNode>((doc) => ({
            key: `doc-${doc.id}`,
            title: doc.title,
            isLeaf: true,
            icon: <FileTextOutlined style={{ color: '#3b82f6' }} />,
            data: {
              type: 'document',
              document: doc,
            },
          }))

          if (creatingNewDocument && creatingNewDocument.folderId === folder.id) {
            docNodes.push({
              key: creatingNewDocument.tempKey,
              title: '新建文档',
              isLeaf: true,
              icon: <FileTextOutlined style={{ color: '#3b82f6' }} />,
              data: {
                type: 'document',
                document: {
                  id: -1,
                  novelId: 0,
                  folderId: folder.id,
                  title: '新建文档',
                  content: '',
                  sortOrder: 999,
                } as NovelDocument,
              },
            })
          }

          const children = [...childFolders, ...docNodes]

          return {
            key: folderKey,
            title: folder.folderName,
            icon: <FolderOutlined style={{ color: '#f59e0b' }} />,
            data: {
              type: 'folder',
              folder,
            },
            children: children.length > 0 ? children : undefined,
            isLeaf: false, // 始终显示展开图标，让用户知道这是一个文件夹（内容可能懒加载）
          }
        })
      
      // 如果正在创建新文件夹，且父ID匹配，添加临时节点
      if (creatingNewFolder && creatingNewFolder.parentId === parentId) {
        folderNodes.push({
          key: creatingNewFolder.tempKey,
          title: '新建文件夹',
          icon: <FolderOutlined style={{ color: '#f59e0b' }} />,
          data: {
            type: 'folder',
            folder: {
              id: -1,
              novelId: 0,
              folderName: '新建文件夹',
              folderType: 'custom',
              parentId: parentId,
              sortOrder: 999,
              isSystem: false,
            } as NovelFolder,
          },
          children: [],
        })
      }
      
      return folderNodes
    }

    // 构建章节节点（作为"主要内容"的子节点）
    const chapterNodes: FileTreeNode[] = chapters
      .slice()
      .sort((a, b) => {
        const orderA = a.chapterNumber ?? a.id ?? 0
        const orderB = b.chapterNumber ?? b.id ?? 0
        return orderA - orderB
      })
      .map<FileTreeNode>((chapter) => {
        const hasNumber = typeof chapter.chapterNumber === 'number' && !Number.isNaN(chapter.chapterNumber)
        const displayTitle = hasNumber
          ? `第${chapter.chapterNumber}章 ${chapter.title || ''}`.trim()
          : chapter.title || `章节 ${chapter.id}`

        return {
          key: `chapter-${chapter.id}`,
          title: displayTitle,
          isLeaf: true,
          icon: <FileTextOutlined style={{ color: '#10b981' }} />,
          data: {
            type: 'chapter',
            chapter,
          },
        }
      })

    // 虚拟创建"主要内容"节点
    const mainContentNode: FileTreeNode = {
      key: 'main-content',
      title: '主要内容',
      icon: <FolderOutlined style={{ color: '#8b5cf6' }} />,
      data: {
        type: 'folder',
        folder: {
          id: -999,
          novelId: 0,
          folderName: '主要内容',
          folderType: 'chapter',
          parentId: null,
          sortOrder: 0,
          isSystem: true,
          createdAt: new Date().toISOString(),
          updatedAt: new Date().toISOString(),
        } as NovelFolder,
      },
      children: chapterNodes,
    }

    const topLevelFolders = buildFolderTree(null)
    const rootNode: FileTreeNode = {
      key: 'root',
      title: novelTitle || '作品目录',
      icon: <FolderOutlined style={{ color: '#6366f1', fontSize: '16px' }} />,
      data: {
        type: 'root',
      },
      children: [mainContentNode, ...topLevelFolders],
    }

    return [rootNode] as DataNode[]
  }, [folders, documents, chapters, novelTitle, creatingNewFolder, creatingNewDocument])

  const handleSelect: TreeProps['onSelect'] = (_keys, info) => {
    const nodeData = (info.node as any)?.data as FileTreeNode['data'] | undefined
    const nodeKey = info.node.key as string
    
    if (nodeData?.type === 'chapter' && nodeData.chapter) {
      onSelectChapter?.(nodeData.chapter)
    } else if (nodeData?.type === 'document' && nodeData.document) {
      onSelectDocument(nodeData.document)
    } else if (nodeData?.type === 'folder' || nodeData?.type === 'root') {
      // 点击文件夹或根节点时，切换展开/收起状态
      const willExpand = !expandedKeys.includes(nodeKey)
      setExpandedKeys(prev =>
        prev.includes(nodeKey) ? prev.filter(key => key !== nodeKey) : [...prev, nodeKey]
      )
      
      if (nodeData?.type === 'folder' && nodeData.folder) {
        if (willExpand) {
          onExpandFolder?.(nodeData.folder)
        }
        onSelectFolder?.(nodeData.folder)
      } else if (nodeData?.type === 'root') {
        onSelectFolder?.(null)
      }
    }
  }

  const handleExpand: TreeProps['onExpand'] = (keys, info) => {
    setExpandedKeys(keys as React.Key[])
    
    // 如果是展开操作（新增的key），触发文件夹文档加载
    if (info.expanded) {
      const nodeData = (info.node as any)?.data as FileTreeNode['data'] | undefined
      if (nodeData?.type === 'folder' && nodeData.folder) {
        onExpandFolder?.(nodeData.folder)
      }
    }
  }

  // Listen before the event reaches React's root: browser integrations can stop
  // contextmenu propagation before React's delegated listener receives it.
  useEffect(() => {
    const handleNativeContextMenu = (event: MouseEvent) => {
      const target = event.target
      if (!(target instanceof Element) || !treeContainerRef.current?.contains(target)) return
      if (target.closest('input, textarea, .file-tree-header, .file-tree-toolbar')) return
      if (searchMode) {
        const result = target.closest<HTMLElement>('[data-search-document-id]')
        const doc = documents.find(item => String(item.id) === result?.dataset.searchDocumentId && item.documentType === result?.dataset.searchDocumentType)
        if (doc) handleContextMenu(event, doc.documentType === 'chapter' || doc.folderId == null ? 'chapter' : 'document', doc)
        return
      }
      event.preventDefault()
      event.stopPropagation()
      const row = target.closest('.ant-tree-treenode')
      const key = row?.querySelector<HTMLElement>('[data-file-tree-key]')?.dataset.fileTreeKey
      if (key?.startsWith('temp-')) return
      if (key === 'main-content') {
        const folder = (treeData[0]?.children?.[0] as FileTreeNode | undefined)?.data?.folder
        if (folder) handleContextMenu(event, 'folder', folder)
      } else if (key?.startsWith('folder-')) {
        const folder = folders.find(item => `folder-${item.id}` === key)
        if (folder) handleContextMenu(event, 'folder', folder)
      } else if (key?.startsWith('doc-')) {
        const doc = documents.find(item => `doc-${item.id}` === key)
        if (doc) handleContextMenu(event, 'document', doc)
      } else if (key?.startsWith('chapter-')) {
        const chapter = chapters.find(item => `chapter-${item.id}` === key)
        if (chapter) handleContextMenu(event, 'chapter', chapter)
      } else {
        handleContextMenu(event, 'root')
      }
    }
    window.addEventListener('contextmenu', handleNativeContextMenu, true)
    return () => window.removeEventListener('contextmenu', handleNativeContextMenu, true)
  }, [searchMode, documents, handleContextMenu, treeData, folders, chapters])

  return (
    <div ref={treeContainerRef} className="file-tree-container">
      {/* 返回按钮 */}
      <div className="file-tree-header">
        <button 
          type="button"
          className="back-to-list-btn"
          onClick={() => {
            if (onBackToList) {
              onBackToList()
            } else {
              window.location.href = '/novels'
            }
          }}
          title="返回作品列表"
        >
          <svg className="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
            <path d="M19 12H5M12 19l-7-7 7-7"/>
          </svg>
          <span>返回</span>
        </button>
      </div>
      
      <div className="file-tree-toolbar">
        {searchMode ? (
          <div className="file-tree-search-wrapper">
            <Input
              className="file-tree-search-input"
              placeholder="搜索全书…"
              prefix={<SearchOutlined />}
              value={searchKeyword}
              allowClear
              maxLength={200}
              autoFocus
              onChange={(e) => {
                const value = e.target.value
                setSearchKeyword(value)
                if (isSearchComposingRef.current) {
                  return
                }
                triggerSearch(value)
              }}
              onCompositionStart={() => {
                isSearchComposingRef.current = true
              }}
              onCompositionEnd={(e) => {
                isSearchComposingRef.current = false
                const value = e.currentTarget.value
                setSearchKeyword(value)
                triggerSearch(value)
              }}
            />
            <Button
              type="text"
              size="small"
              onClick={() => {
                setSearchMode(false)
                setSearchKeyword('')
                onSearchClear?.()
              }}
            >
              取消
            </Button>
          </div>
          ) : (
            <div className="file-tree-toolbar-actions">
              <div className="file-tree-toolbar-secondary">
                <Tooltip title="搜索" overlayClassName="file-tree-tooltip">
                  <Button
                    type="text"
                    icon={<SearchOutlined />}
                    onClick={() => setSearchMode(true)}
                  />
                </Tooltip>
                <Button
                  type="text"
                  size="small"
                  className="file-tree-new-chapter-btn"
                  icon={<FileTextOutlined />}
                  onClick={() => {
                    // 针对“主要内容”虚拟文件夹，优先使用 onQuickAddChapter
                    const mainFolder: NovelFolder = {
                      id: -999,
                      novelId: 0,
                      folderName: '主要内容',
                      parentId: null,
                      sortOrder: 0,
                      isSystem: true,
                    } as any
                    onQuickAddChapter?.(mainFolder)
                  }}
                >
                  新增章节
                </Button>
                <Tooltip title="新建文档" overlayClassName="file-tree-tooltip">
                  <Button
                    type="text"
                    icon={<FileAddOutlined />}
                    onClick={() => {
                      // 尝试确定目标文件夹
                      let targetFolderId: number | null = null
                      
                      if (selectedKey && selectedKey.startsWith('folder-')) {
                        targetFolderId = parseInt(selectedKey.replace('folder-', ''))
                      } else if (selectedKey && selectedKey.startsWith('doc-')) {
                        const docId = parseInt(selectedKey.replace('doc-', ''))
                        const doc = documents.find(d => d.id === docId)
                        if (doc) targetFolderId = doc.folderId
                      }
                      
                      // 如果没有选中或选中无效，尝试使用第一个普通文件夹
                      if (targetFolderId === null || targetFolderId === -999) { // -999 is Main Content
                         const firstFolder = folders.find(f => !f.isSystem && f.id !== -999)
                         if (firstFolder) targetFolderId = firstFolder.id
                      }

                      if (targetFolderId !== null && targetFolderId !== -999) {
                        const tempDocKey = `temp-doc-${Date.now()}`
                        setCreatingNewDocument({ folderId: targetFolderId, tempKey: tempDocKey })
                        setEditingKey(tempDocKey)
                        setEditingName('新建文档')
                        setEditingType('document')
                        
                        const folderKey = `folder-${targetFolderId}`
                        if (!expandedKeys.includes(folderKey)) {
                          setExpandedKeys([...expandedKeys, folderKey])
                        }
                        setTimeout(() => editInputRef.current?.select(), 0)
                      } else {
                        onToolbarCreateDocument?.()
                      }
                    }}
                  />
                </Tooltip>
                <Tooltip title="新建文件夹" overlayClassName="file-tree-tooltip">
                  <Button
                    type="text"
                    icon={<FolderAddOutlined />}
                    onClick={() => {
                      const selectedFolder = folders.find(folder => `folder-${folder.id}` === selectedKey)
                      startCreatingFolder(selectedFolder?.id ?? null)
                    }}
                  />
                </Tooltip>
              </div>
            </div>
          )}
      </div>
      {!searchMode && (
        <Tree
          blockNode
          className="file-tree"
          treeData={treeData}
          expandedKeys={expandedKeys}
          onExpand={handleExpand}
          selectedKeys={selectedKey ? [selectedKey] : []}
          onSelect={handleSelect}
          showIcon={true}
          onRightClick={({ event, node }) => {
            event.preventDefault()
            const nodeData = (node as any)?.data as FileTreeNode['data'] | undefined
            if (String(node.key).startsWith('temp-')) { event.stopPropagation(); return }
            if (nodeData?.type === 'root') {
              handleContextMenu(event as any, 'root')
            } else if (nodeData?.type === 'folder' && nodeData.folder) {
              handleContextMenu(event as any, 'folder', nodeData.folder)
            } else if (nodeData?.type === 'document' && nodeData.document) {
              handleContextMenu(event as any, 'document', nodeData.document)
            } else if (nodeData?.type === 'chapter' && nodeData.chapter) {
              handleContextMenu(event as any, 'chapter', nodeData.chapter)
            }
          }}
          titleRender={(nodeData: any) => {
            const node = nodeData as FileTreeNode
            
            const moreButton = !String(node.key).startsWith('temp-') && editingKey !== node.key ? (
              <button type="button" className="file-tree-more" aria-label={`${typeof node.title === 'string' ? node.title : '项目'}的更多操作`}
                title="更多操作（也可右键）"
                onClick={(event) => {
                  const bounds = event.currentTarget.getBoundingClientRect()
                  handleContextMenu(event, node.data!.type, node.data?.folder ?? node.data?.document ?? node.data?.chapter)
                  setContextMenu(menu => ({ ...menu, x: bounds.right, y: bounds.bottom }))
                }}><MoreOutlined /></button>
            ) : null
            if (node.data?.type === 'root') {
              return <div className="file-tree-node" data-file-tree-key={node.key}><span className="file-tree-root-title">{node.title}</span>{moreButton}</div>
            }
            
            if (node.data?.type === 'folder' && node.data.folder) {
              const isMainContent = node.key === 'main-content'
              const isEditing = editingKey === node.key

              return (
                <div className="file-tree-node" data-file-tree-key={node.key}>
                  {isEditing ? (
                    <input
                      ref={editInputRef}
                      className="file-tree-inline-input"
                      value={editingName}
                      autoFocus
                      onChange={(e) => setEditingName(e.target.value)}
                      onBlur={handleEditBlur}
                      onFocus={handleEditFocus}
                      onKeyDown={(e) => {
                        e.stopPropagation()
                        if (e.nativeEvent.isComposing || e.keyCode === 229) return
                        if (e.key === 'Enter') {
                          e.preventDefault()
                          if (blurTimeoutRef.current) {
                            clearTimeout(blurTimeoutRef.current)
                            blurTimeoutRef.current = null
                          }
                          handleEditComplete()
                        } else if (e.key === 'Escape') {
                          e.preventDefault()
                          handleEditCancel()
                        }
                      }}
                      onClick={(e) => e.stopPropagation()}
                      onMouseDown={(e) => e.stopPropagation()}
                    />
                  ) : (
                    <span className="file-tree-node-title">{node.title}</span>
                  )}
                  {!isEditing && (
                    <span className="file-tree-node-actions">
                      <Tooltip title={isMainContent ? "新增章节" : "新增文档"} overlayClassName="file-tree-tooltip">
                        <Button
                          type="text"
                          size="small"
                          icon={<FileAddOutlined />}
                          onClick={(e) => {
                            e.preventDefault()
                            e.stopPropagation()
                            if (node.data?.folder) {
                              if (isMainContent) {
                                onQuickAddChapter?.(node.data.folder)
                              } else {
                                // 创建临时文档节点，进入编辑状态
                                const tempDocKey = `temp-doc-${Date.now()}`
                                setCreatingNewDocument({ folderId: node.data.folder.id, tempKey: tempDocKey })
                                setEditingKey(tempDocKey)
                                setEditingName('新建文档')
                                setEditingType('document')
                                // 自动展开父文件夹
                                const folderKey = `folder-${node.data.folder.id}`
                                if (!expandedKeys.includes(folderKey)) {
                                  setExpandedKeys([...expandedKeys, folderKey])
                                }
                                setTimeout(() => editInputRef.current?.select(), 0)
                              }
                            }
                          }}
                        />
                      </Tooltip>
                    </span>
                  )}
                  {moreButton}
                </div>
              )
            }
            
            if (node.data?.type === 'chapter' && node.data.chapter) {
              const isEditing = editingKey === node.key

              return (
                <div className="file-tree-node" data-file-tree-key={node.key}>
                  {isEditing ? (
                    <input
                      ref={editInputRef}
                      className="file-tree-inline-input"
                      value={editingName}
                      autoFocus
                      onChange={(e) => setEditingName(e.target.value)}
                      onBlur={handleEditBlur}
                      onFocus={handleEditFocus}
                      onKeyDown={(e) => {
                        e.stopPropagation()
                        if (e.nativeEvent.isComposing || e.keyCode === 229) return
                        if (e.key === 'Enter') {
                          e.preventDefault()
                          if (blurTimeoutRef.current) {
                            clearTimeout(blurTimeoutRef.current)
                            blurTimeoutRef.current = null
                          }
                          handleEditComplete()
                        } else if (e.key === 'Escape') {
                          e.preventDefault()
                          handleEditCancel()
                        }
                      }}
                      onClick={(e) => e.stopPropagation()}
                      onMouseDown={(e) => e.stopPropagation()}
                    />
                  ) : (
                    <span className="file-tree-node-title">{node.title}</span>
                  )}
                  {moreButton}
                </div>
              )
            }

            // 文档
            if (node.data?.type === 'document' && node.data.document) {
              const isEditing = editingKey === node.key
              
              return (
                <div className="file-tree-node" data-file-tree-key={node.key}>
                  {isEditing ? (
                    <input
                      ref={editInputRef}
                      className="file-tree-inline-input"
                      value={editingName}
                      autoFocus
                      onChange={(e) => setEditingName(e.target.value)}
                      onBlur={handleEditBlur}
                      onFocus={handleEditFocus}
                      onKeyDown={(e) => {
                        e.stopPropagation()
                        if (e.nativeEvent.isComposing || e.keyCode === 229) return
                        if (e.key === 'Enter') {
                          e.preventDefault()
                          if (blurTimeoutRef.current) {
                            clearTimeout(blurTimeoutRef.current)
                            blurTimeoutRef.current = null
                          }
                          handleEditComplete()
                        } else if (e.key === 'Escape') {
                          e.preventDefault()
                          handleEditCancel()
                        }
                      }}
                      onClick={(e) => e.stopPropagation()}
                      onMouseDown={(e) => e.stopPropagation()}
                    />
                  ) : (
                    <span className="file-tree-node-title">{node.title}</span>
                  )}
                  {moreButton}
                </div>
              )
            }
            
            return <span className="file-tree-node-title">{node.title}</span>
          }}
        />
      )}
      {searchMode && (
        <div className="file-tree-search-results">
          <NovelSearchControls keyword={searchKeyword.trim()} result={searchResult} loading={searchLoading} error={searchError} busy={replaceBusy} onReplace={onReplaceAll} onRetry={onSearchRetry} />
          {visibleSearchDocuments.length === 0 ? (
            <div className="search-empty">{searchLoading ? '正在查找匹配内容…' : searchError ? '暂时无法显示结果' : searchKeyword.trim() ? '没有找到匹配内容' : '输入角色名或正文关键词'}</div>
          ) : (
            <div className="search-result-list">
              {visibleSearchDocuments.map((doc) => (
                <div
                  key={`${doc.documentType}:${doc.id}`}
                  className="search-result-item"
                  data-search-document-id={doc.id}
                  data-search-document-type={doc.documentType}
                  role="button"
                  tabIndex={0}
                  onClick={() => onSelectDocument(doc)}
                  onKeyDown={event => { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); onSelectDocument(doc) } }}
                  onContextMenu={(e) => handleContextMenu(e, doc.documentType === 'chapter' || doc.folderId == null ? 'chapter' : 'document', doc as NovelDocument)}
                >
                  <FileTextOutlined className="search-result-icon" />
                  <div className="search-result-content">
                    <div className="search-result-title"><SearchMatch text={doc.title} keyword={searchKeyword.trim()} /></div>
                    <div className="search-result-meta">
                      {doc.documentType === 'chapter' ? '章节' : '文档'} · {(doc as WritingSearchItem).matches ?? 0} 处
                    </div>
                    {doc.content && <div className="novel-search-snippet"><SearchMatch text={doc.content} keyword={searchKeyword.trim()} /></div>}
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {contextMenu.visible && createPortal(
        <div ref={contextMenuRef} className="custom-context-menu file-tree-context-menu" role="menu" aria-label="文件操作"
          style={{ left: contextMenu.x, top: contextMenu.y }}
          onContextMenu={event => { event.preventDefault(); event.stopPropagation() }}
          onKeyDown={event => {
            if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
            event.preventDefault()
            const buttons = Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>('button'))
            const current = buttons.indexOf(document.activeElement as HTMLButtonElement)
            const next = event.key === 'Home' ? 0 : event.key === 'End' ? buttons.length - 1
              : (current + (event.key === 'ArrowDown' ? 1 : -1) + buttons.length) % buttons.length
            buttons[next]?.focus()
          }}>
          <div className="file-tree-menu-label">{contextMenu.folder?.folderName ?? contextMenu.document?.title ?? contextMenu.chapter?.title ?? '作品目录'}</div>
          {contextMenu.type === 'folder' && (
            <button type="button" role="menuitem" className="context-menu-item" onClick={() => handleMenuAction('newDoc')}>
              <FileAddOutlined className="context-menu-icon" /><span>{contextMenu.folder?.id === -999 ? '新建章节' : '新建文档'}</span>
            </button>
          )}
          {(contextMenu.type === 'root' || (contextMenu.type === 'folder' && contextMenu.folder?.id !== -999)) && (
            <button type="button" role="menuitem" className="context-menu-item" onClick={() => handleMenuAction('newFolder')}>
              <FolderAddOutlined className="context-menu-icon" /><span>新建文件夹</span>
            </button>
          )}
          {contextMenu.type !== 'root' && contextMenu.folder?.id !== -999 && (
            <>
              {contextMenu.type === 'folder' && <div className="context-menu-divider" role="separator" />}
              <button type="button" role="menuitem" className="context-menu-item" onClick={() => handleMenuAction('rename')}>
                <EditOutlined className="context-menu-icon" /><span>重命名</span>
              </button>
              <button type="button" role="menuitem" className="context-menu-item context-menu-item-danger" onClick={() => handleMenuAction('delete')}>
                <DeleteOutlined className="context-menu-icon" /><span>删除</span>
              </button>
            </>
          )}
        </div>, window.document.body
      )}
    </div>
  )
}

export default FileTree
