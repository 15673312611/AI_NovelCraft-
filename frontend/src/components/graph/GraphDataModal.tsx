// Note: 本组件已从原旧版离散图谱全面升级为「叙事状态账本」（Narrative Ledger）。
// 旧版图谱（graph_character_state, graph_relationship_state 等多表）已弃用，
// 现在统一对接后端 chapter_narrative_states 单章状态快照与滚动审计数据。
import React, { useState, useEffect, useRef } from 'react'
import {
  Modal,
  Tabs,
  Table,
  Tag,
  Spin,
  message,
  Empty,
  Form,
  Input,
  InputNumber,
  Select,
  Button,
  Card,
  Space,
  Popconfirm,
  Row,
  Col,
  Typography,
  Tooltip,
  Alert,
} from 'antd'
import {
  BookOutlined,
  UserOutlined,
  TeamOutlined,
  AlertOutlined,
  BulbOutlined,
  SaveOutlined,
  ReloadOutlined,
  PlusOutlined,
  DeleteOutlined,
  EditOutlined,
  StarOutlined,
  StarFilled,
  SafetyCertificateOutlined,
} from '@ant-design/icons'
import api from '@/services/api'
import './GraphDataModal.css'

const { Text } = Typography

export interface GraphDataModalProps {
  visible: boolean
  novelId: number | null
  novelTitle: string
  onClose: () => void
  model?: string
  proseSaving?: boolean
  beforeSync?: () => Promise<boolean>
}

export interface ProtagonistState {
  name: string
  publicIdentity: string
  revealedSkills: string[]
  hiddenCards: string[]
}

export interface CharacterState {
  name: string
  roleType?: 'CORE' | 'ACTIVE' | 'PASSING' | string
  status?: 'ACTIVE' | 'DORMANT' | 'EXITED' | string
  location?: string
  attitude: string
  knownTruth: string
  lastAppearedChapter: number
}

export interface CrisisState {
  id: string
  description: string
  introducedChapter: number
  urgency: 'HIGH' | 'MEDIUM' | 'LOW' | string
}

export interface SeedState {
  id: string
  clue: string
  plantedChapter: number
  status: 'PENDING' | 'ACTIVATED' | 'RESOLVED' | string
}

export interface NarrativeLedgerData {
  protagonist: ProtagonistState
  characters: Record<string, {
    roleType?: string
    status?: string
    location?: string
    attitude: string
    knownTruth: string
    lastAppearedChapter: number
  }>
  crises: CrisisState[]
  volumeAnchors?: string[]
  recentMilestones?: string[]
  milestones: string[]
  seedBank?: SeedState[]
}

export interface ChapterItem {
  chapterNumber: number
  title: string
  updatedAt?: string
  memoryState?: string
  lastError?: string
}

const defaultLedger: NarrativeLedgerData = {
  protagonist: {
    name: '主角',
    publicIdentity: '',
    revealedSkills: [],
    hiddenCards: [],
  },
  characters: {},
  crises: [],
  volumeAnchors: [],
  recentMilestones: [],
  milestones: [],
  seedBank: [],
}

const GraphDataModal: React.FC<GraphDataModalProps> = ({
  visible,
  novelId,
  novelTitle,
  onClose,
  model = '',
  proseSaving = false,
  beforeSync,
}) => {
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [chapters, setChapters] = useState<ChapterItem[]>([])
  const [selectedChapter, setSelectedChapter] = useState<number>(1)
  const [ledger, setLedger] = useState<NarrativeLedgerData>(defaultLedger)
  const [memoryState, setMemoryState] = useState<string>('missing')
  const [memoryError, setMemoryError] = useState('')
  const [legacyThrough, setLegacyThrough] = useState(0)
  const [graphMigration, setGraphMigration] = useState<{ status: string; throughChapter: number; message: string } | null>(null)
  const [rebuildingMemory, setRebuildingMemory] = useState(false)
  const [syncError, setSyncError] = useState('')
  const rebuildingRef = useRef(false)
  const loadVersionRef = useRef(0)
  const loadActiveRef = useRef(false)
  const rebuildVersionRef = useRef(0)
  const viewRef = useRef({ novelId, visible })
  viewRef.current = { novelId, visible }

  // Sub-modal states for adding/editing items
  const [charModalVisible, setCharModalVisible] = useState(false)
  const [editingCharName, setEditingCharName] = useState<string | null>(null)
  const [charForm] = Form.useForm()

  const [crisisModalVisible, setCrisisModalVisible] = useState(false)
  const [crisisForm] = Form.useForm()

  const [seedModalVisible, setSeedModalVisible] = useState(false)
  const [seedForm] = Form.useForm()

  const [anchorInput, setAnchorInput] = useState('')
  const [recentInput, setRecentInput] = useState('')
  const [skillInput, setSkillInput] = useState('')
  const [cardInput, setCardInput] = useState('')

  useEffect(() => {
    setSyncError('')
    setMemoryError('')
    setMemoryState('missing')
    setChapters([])
    setLedger(defaultLedger)
    setRebuildingMemory(false)
    rebuildingRef.current = false
    if (visible && novelId) {
      void loadLedger(novelId)
    }
    return () => {
      // 切换小说或关闭弹窗后，旧请求仍可在服务端完成，但不能覆盖新视图。
      loadVersionRef.current += 1
      loadActiveRef.current = false
      rebuildVersionRef.current += 1
      rebuildingRef.current = false
    }
  }, [visible, novelId])

  const loadLedger = async (nId: number, chNum?: number, quiet = false): Promise<any | null> => {
    const version = ++loadVersionRef.current
    loadActiveRef.current = true
    const isCurrent = () => version === loadVersionRef.current && viewRef.current.visible && viewRef.current.novelId === nId
    if (!quiet) setLoading(true)
    try {
      const url = `/agentic/narrative-ledger/${nId}${chNum ? `?chapterNumber=${chNum}` : ''}`
      const resp: any = await api.get(url)
      if (!isCurrent()) return null
      if (resp && resp.status === 'success') {
        const chList: ChapterItem[] = resp.chapters || []
        setChapters(chList)
        const curCh = resp.currentChapter || (chList.length > 0 ? chList[chList.length - 1].chapterNumber : 1)
        setSelectedChapter(curCh)
        const state = resp.memoryState || (resp.ledger ? 'ready' : 'missing')
        // ready 标记必须同时有可读取快照，避免展示空账本并允许保存。
        const missingSnapshot = state === 'ready' && !resp.ledger
        setMemoryState(missingSnapshot ? 'missing' : state)
        setMemoryError(missingSnapshot ? '账本快照无法读取，请重新同步' : resp.memoryError || '')
        setLegacyThrough(resp.legacyThrough || 0)
        setGraphMigration(resp.graphMigration || null)
        if (resp.ledger) {
          setLedger({
            protagonist: resp.ledger.protagonist || { name: '主角', publicIdentity: '', revealedSkills: [], hiddenCards: [] },
            characters: resp.ledger.characters || {},
            crises: resp.ledger.crises || [],
            volumeAnchors: resp.ledger.volumeAnchors || [],
            recentMilestones: resp.ledger.recentMilestones || [],
            milestones: resp.ledger.milestones || [],
            seedBank: resp.ledger.seedBank || [],
          })
        } else {
          setLedger(defaultLedger)
        }
        return missingSnapshot ? { ...resp, memoryState: 'missing', memoryError: '账本快照无法读取，请重新同步' } : resp
      } else {
        throw new Error(resp?.message || '未获取到账本数据')
      }
    } catch (err: any) {
      if (!isCurrent()) return null
      console.error('加载叙事账本失败:', err)
      setMemoryState('unavailable')
      setMemoryError(err?.message || '加载叙事账本失败，请刷新后重试')
      setLedger(defaultLedger)
      if (!quiet) message.error(err?.message || '加载叙事账本失败')
      return null
    } finally {
      if (isCurrent()) {
        loadActiveRef.current = false
        setLoading(false)
      }
    }
  }

  useEffect(() => {
    if (!visible || !novelId || memoryState !== 'running' || rebuildingMemory) return
    // 此处只查询状态，不重新调用 AI；已有任务完成后自动更新当前章节。
    const timer = window.setInterval(() => {
      if (!loadActiveRef.current) void loadLedger(novelId, selectedChapter, true)
    }, 5000)
    return () => window.clearInterval(timer)
  }, [visible, novelId, selectedChapter, memoryState, rebuildingMemory])

  const handleChapterChange = (val: number) => {
    if (!novelId) return
    setSelectedChapter(val)
    loadLedger(novelId, val)
  }

  const handleSave = async () => {
    if (!novelId || selectedChapter <= 0 || loading || rebuildingRef.current) return
    if (memoryState !== 'ready') {
      message.warning('当前章节账本尚未同步，请先重试记忆同步')
      return
    }
    setSaving(true)
    try {
      const resp: any = await api.put(`/agentic/narrative-ledger/${novelId}`, {
        chapterNumber: selectedChapter,
        ledger,
      })
      if (resp && resp.status === 'success') {
        message.success(`第 ${selectedChapter} 章叙事状态账本已保存！后续生成将严格以此平账数据为准。`)
        loadLedger(novelId, selectedChapter)
      } else {
        message.error(resp?.message || '保存账本失败')
      }
    } catch (err: any) {
      console.error('保存账本异常:', err)
      message.error('保存账本异常')
    } finally {
      setSaving(false)
    }
  }

  const handleRebuildMemory = async (refreshChapter?: number) => {
    if (!novelId || rebuildingRef.current || memoryState === 'running') return
    if (proseSaving) {
      message.warning('请等待正文保存完成后再同步账本')
      return
    }
    rebuildingRef.current = true
    const version = ++rebuildVersionRef.current
    const isCurrent = () => version === rebuildVersionRef.current && viewRef.current.visible && viewRef.current.novelId === novelId
    setRebuildingMemory(true)
    setSyncError('')
    try {
      // 写作页先落库待保存正文，防止提取旧正文后立即被自动保存作废。
      if (beforeSync && !await beforeSync()) return
      if (!isCurrent()) return
      // 页面模型只是备用：用户点击后，仍先用基础模型，失败才允许切换。
      const result: any = await api.post(`/novels/${novelId}/memory/rebuild`, { model, retry: true, ...(refreshChapter ? { refreshChapter } : {}) })
      if (!isCurrent()) return
      if (result && result.status === 'error') throw new Error(result.message || '故事记忆同步失败')
      const latest = await loadLedger(novelId, selectedChapter)
      if (!isCurrent()) return
      if (!latest) {
        setSyncError('同步请求已结束，但未能读取最新账本，请刷新后查看')
        return
      }
      const pending = (latest.chapters as ChapterItem[]).find(chapter => chapter.memoryState !== 'ready' && chapter.memoryState !== 'legacy')
      if (pending) {
        message.warning(`已同步一批；第${pending.chapterNumber}章起仍待同步，可继续重试`)
      } else if ((latest.memoryState === 'ready' && latest.ledger) || latest.memoryState === 'legacy') {
        message.success('故事记忆已同步')
      } else {
        setSyncError(latest.memoryError || '尚未取得有效账本，请确认正文已保存后重试')
      }
    } catch (error: any) {
      if (!isCurrent()) return
      const reason = error?.message || '故事记忆同步失败'
      setSyncError(reason)
      message.error(reason)
      // 批次可能已有前几章成功。失败也重读，避免把后续章的失败显示成当前章失败。
      await loadLedger(novelId, selectedChapter, true)
    } finally {
      if (isCurrent()) {
        rebuildingRef.current = false
        setRebuildingMemory(false)
      }
    }
  }

  // --- Protagonist helpers ---
  const handleAddSkill = () => {
    const val = skillInput.trim()
    if (!val) return
    if (!ledger.protagonist.revealedSkills.includes(val)) {
      setLedger({
        ...ledger,
        protagonist: {
          ...ledger.protagonist,
          revealedSkills: [...ledger.protagonist.revealedSkills, val],
        },
      })
    }
    setSkillInput('')
  }

  const handleRemoveSkill = (skill: string) => {
    setLedger({
      ...ledger,
      protagonist: {
        ...ledger.protagonist,
        revealedSkills: ledger.protagonist.revealedSkills.filter((s) => s !== skill),
      },
    })
  }

  const handleAddCard = () => {
    const val = cardInput.trim()
    if (!val) return
    if (!ledger.protagonist.hiddenCards.includes(val)) {
      setLedger({
        ...ledger,
        protagonist: {
          ...ledger.protagonist,
          hiddenCards: [...ledger.protagonist.hiddenCards, val],
        },
      })
    }
    setCardInput('')
  }

  const handleRemoveCard = (card: string) => {
    setLedger({
      ...ledger,
      protagonist: {
        ...ledger.protagonist,
        hiddenCards: ledger.protagonist.hiddenCards.filter((c) => c !== card),
      },
    })
  }

  // --- Characters helpers ---
  const characterList = Object.entries(ledger.characters || {}).map(([name, char]) => ({
    name,
    roleType: char.roleType || 'ACTIVE',
    status: char.status || 'ACTIVE',
    location: char.location || '',
    attitude: char.attitude,
    knownTruth: char.knownTruth,
    lastAppearedChapter: char.lastAppearedChapter,
  }))

  const handleToggleCoreRole = (name: string, currentRole?: string) => {
    const nextRole = currentRole === 'CORE' ? 'ACTIVE' : 'CORE'
    const updated = { ...ledger.characters }
    if (updated[name]) {
      updated[name] = { ...updated[name], roleType: nextRole }
      setLedger({ ...ledger, characters: updated })
      message.success(nextRole === 'CORE' ? `已将「${name}」锁定为核心人物（终生免死）` : `已取消「${name}」核心锁定`)
    }
  }

  const openAddCharacter = () => {
    setEditingCharName(null)
    charForm.resetFields()
    charForm.setFieldsValue({
      roleType: 'ACTIVE',
      status: 'ACTIVE',
      location: '',
      lastAppearedChapter: selectedChapter,
    })
    setCharModalVisible(true)
  }

  const openEditCharacter = (record: CharacterState) => {
    setEditingCharName(record.name)
    charForm.setFieldsValue({
      name: record.name,
      roleType: record.roleType || 'ACTIVE',
      status: record.status || 'ACTIVE',
      location: record.location || '',
      attitude: record.attitude,
      knownTruth: record.knownTruth,
      lastAppearedChapter: record.lastAppearedChapter,
    })
    setCharModalVisible(true)
  }

  const handleSaveCharacter = () => {
    charForm.validateFields().then((values) => {
      const { name, roleType, status, location, attitude, knownTruth, lastAppearedChapter } = values
      const updatedChars = { ...ledger.characters }
      if (editingCharName && editingCharName !== name) {
        delete updatedChars[editingCharName]
      }
      updatedChars[name] = {
        roleType: roleType || 'ACTIVE',
        status: status || 'ACTIVE',
        location: location || '',
        attitude: attitude || '',
        knownTruth: knownTruth || '',
        lastAppearedChapter: Number(lastAppearedChapter) || selectedChapter,
      }
      setLedger({ ...ledger, characters: updatedChars })
      setCharModalVisible(false)
      message.success(editingCharName ? '角色认知已更新' : '已添加新角色')
    })
  }

  const handleDeleteCharacter = (name: string) => {
    const updated = { ...ledger.characters }
    delete updated[name]
    setLedger({ ...ledger, characters: updated })
    message.success(`已从账本移除角色「${name}」`)
  }

  // --- Crises helpers ---
  const openAddCrisis = () => {
    crisisForm.resetFields()
    crisisForm.setFieldsValue({ urgency: 'HIGH', introducedChapter: selectedChapter })
    setCrisisModalVisible(true)
  }

  const handleSaveCrisis = () => {
    crisisForm.validateFields().then((values) => {
      if ((ledger.crises || []).length >= 3) {
        message.warning('未决危机最多保留3条，请先解决或移除旧危机')
      }
      const newCrisis: CrisisState = {
        id: `crisis_${Date.now()}`,
        description: values.description,
        introducedChapter: Number(values.introducedChapter) || selectedChapter,
        urgency: values.urgency || 'MEDIUM',
      }
      setLedger({
        ...ledger,
        crises: [...(ledger.crises || []), newCrisis].slice(0, 3),
      })
      setCrisisModalVisible(false)
      message.success('已登记新危机')
    })
  }

  const handleDeleteCrisis = (id: string) => {
    setLedger({
      ...ledger,
      crises: (ledger.crises || []).filter((c) => c.id !== id),
    })
    message.success('已化解/移除该危机')
  }

  // --- Milestones helpers ---
  const handleAddAnchor = () => {
    const val = anchorInput.trim()
    if (!val) return
    const updated = [...(ledger.volumeAnchors || []), val]
    setLedger({ ...ledger, volumeAnchors: updated.slice(-6) })
    setAnchorInput('')
  }

  const handleDeleteAnchor = (idx: number) => {
    const updated = [...(ledger.volumeAnchors || [])]
    updated.splice(idx, 1)
    setLedger({ ...ledger, volumeAnchors: updated })
  }

  const handleAddRecent = () => {
    const val = recentInput.trim()
    if (!val) return
    const updated = [...(ledger.recentMilestones || []), val]
    setLedger({ ...ledger, recentMilestones: updated.slice(-4) })
    setRecentInput('')
  }

  const handleDeleteRecent = (idx: number) => {
    const updated = [...(ledger.recentMilestones || [])]
    updated.splice(idx, 1)
    setLedger({ ...ledger, recentMilestones: updated })
  }

  // --- SeedBank helpers ---
  const openAddSeed = () => {
    seedForm.resetFields()
    seedForm.setFieldsValue({ status: 'PENDING', plantedChapter: selectedChapter })
    setSeedModalVisible(true)
  }

  const handleSaveSeed = () => {
    seedForm.validateFields().then((values) => {
      const newSeed: SeedState = {
        id: `seed_${Date.now()}`,
        clue: values.clue,
        plantedChapter: Number(values.plantedChapter) || selectedChapter,
        status: values.status || 'PENDING',
      }
      setLedger({
        ...ledger,
        seedBank: [...(ledger.seedBank || []), newSeed],
      })
      setSeedModalVisible(false)
      message.success('已埋入伏笔种子')
    })
  }

  const handleSeedStatusChange = (id: string, newStatus: string) => {
    setLedger({
      ...ledger,
      seedBank: (ledger.seedBank || []).map((s) => (s.id === id ? { ...s, status: newStatus } : s)),
    })
  }

  const handleDeleteSeed = (id: string) => {
    setLedger({
      ...ledger,
      seedBank: (ledger.seedBank || []).filter((s) => s.id !== id),
    })
    message.success('已移除该伏笔')
  }

  // --- Tabs Configuration ---
  const tabItems = [
    {
      key: 'protagonist',
      label: (
        <span className="ledger-tab-label">
          <UserOutlined /> 主角档案
        </span>
      ),
      children: (
        <div className="ledger-section">
          <div className="ledger-section-heading">
            <div>
              <h3>身份与信息差</h3>
              <p>区分公开身份、已暴露能力与隐藏底牌，保持后续剧情的信息差。</p>
            </div>
          </div>
          <Row gutter={[16, 16]}>
            <Col xs={24} md={8}>
              <Card title="主角姓名" size="small" className="ledger-card ledger-identity-card">
                <Input
                  value={ledger.protagonist?.name || ''}
                  onChange={(e) =>
                    setLedger({
                      ...ledger,
                      protagonist: { ...ledger.protagonist, name: e.target.value },
                    })
                  }
                  placeholder="如：叶辰"
                />
              </Card>
            </Col>
            <Col xs={24} md={16}>
              <Card title="公开身份" size="small" className="ledger-card ledger-identity-card">
                <Input
                  value={ledger.protagonist?.publicIdentity || ''}
                  onChange={(e) =>
                    setLedger({
                      ...ledger,
                      protagonist: { ...ledger.protagonist, publicIdentity: e.target.value },
                    })
                  }
                  placeholder="外界当前已知的表面身份（如：落魄退役士兵、上门赘婿）"
                />
              </Card>
            </Col>
            <Col xs={24} md={12}>
              <Card
                title={<span className="ledger-card-title"><SafetyCertificateOutlined />已暴露能力</span>}
                size="small"
                className="ledger-card ledger-card--public"
                extra={<span className="ledger-card-hint">外界已知</span>}
              >
                <p className="ledger-card-description">已被他人亲眼见识的实力与公开表现。</p>
                <div className="ledger-tag-list">
                  {(ledger.protagonist?.revealedSkills || []).map((skill) => (
                    <Tag
                      key={skill}
                      color="blue"
                      closable
                      onClose={() => handleRemoveSkill(skill)}
                      style={{ marginBottom: 6 }}
                    >
                      {skill}
                    </Tag>
                  ))}
                  {(!ledger.protagonist?.revealedSkills || ledger.protagonist.revealedSkills.length === 0) && (
                    <Text type="secondary">暂无已暴露能力记录</Text>
                  )}
                </div>
                <Space className="ledger-add-row">
                  <Input
                    size="small"
                    placeholder="输入能力并回车添加"
                    value={skillInput}
                    onChange={(e) => setSkillInput(e.target.value)}
                    onPressEnter={handleAddSkill}
                  />
                  <Button size="small" icon={<PlusOutlined />} onClick={handleAddSkill}>
                    添加
                  </Button>
                </Space>
              </Card>
            </Col>
            <Col xs={24} md={12}>
              <Card
                title={<span className="ledger-card-title"><SafetyCertificateOutlined />隐藏底牌</span>}
                size="small"
                className="ledger-card ledger-card--secret"
                extra={<span className="ledger-card-hint">尚未公开</span>}
              >
                <p className="ledger-card-description">尚未暴露的能力与秘密，为后续转折保留空间。</p>
                <div className="ledger-tag-list">
                  {(ledger.protagonist?.hiddenCards || []).map((card) => (
                    <Tag
                      key={card}
                      color="volcano"
                      closable
                      onClose={() => handleRemoveCard(card)}
                      style={{ marginBottom: 6 }}
                    >
                      {card}
                    </Tag>
                  ))}
                  {(!ledger.protagonist?.hiddenCards || ledger.protagonist.hiddenCards.length === 0) && (
                    <Text type="secondary">暂无隐藏底牌记录</Text>
                  )}
                </div>
                <Space className="ledger-add-row">
                  <Input
                    size="small"
                    placeholder="输入隐藏底牌并回车添加"
                    value={cardInput}
                    onChange={(e) => setCardInput(e.target.value)}
                    onPressEnter={handleAddCard}
                  />
                  <Button size="small" icon={<PlusOutlined />} onClick={handleAddCard}>
                    添加
                  </Button>
                </Space>
              </Card>
            </Col>
          </Row>
        </div>
      ),
    },
    {
      key: 'characters',
      label: (
        <span className="ledger-tab-label">
          <TeamOutlined /> 配角认知 <span className="ledger-tab-count">{characterList.length}</span>
        </span>
      ),
      children: (
        <div className="ledger-section">
          <div className="ledger-section-heading">
            <div>
              <h3>人物认知与去向</h3>
              <p>记录配角的态度、知情程度与在场状态。点击星标可锁定核心人物。</p>
            </div>
            <Button type="primary" size="small" icon={<PlusOutlined />} onClick={openAddCharacter}>
              新增配角
            </Button>
          </div>
          <div className="ledger-notice"><BulbOutlined /><span>核心配角长期保留；场外人物休眠待命；临时过客连续 8 章未登场会自动休眠淘汰。</span></div>
          <Table
            size="small"
            className="ledger-table"
            scroll={{ x: 980 }}
            locale={{ emptyText: <Empty description="暂无配角档案，添加人物以记录认知与去向" image={Empty.PRESENTED_IMAGE_SIMPLE} /> }}
            pagination={false}
            dataSource={characterList}
            rowKey="name"
            columns={[
              {
                title: '角色姓名',
                dataIndex: 'name',
                key: 'name',
                width: 140,
                render: (val: string, record: CharacterState) => {
                  const isCore = record.roleType === 'CORE'
                  return (
                    <Space size={4}>
                      <Tooltip title={isCore ? '点击取消核心锁定' : '点击设为核心人物（终生免死）'}>
                        <Button
                          type="text"
                          size="small"
                          aria-label={isCore ? `取消${record.name}核心锁定` : `锁定${record.name}为核心人物`}
                          icon={isCore ? <StarFilled style={{ color: '#c4933b' }} /> : <StarOutlined />}
                          onClick={() => handleToggleCoreRole(record.name, record.roleType)}
                        />
                      </Tooltip>
                      <strong>{val}</strong>
                      {isCore && <Tag color="gold" style={{ marginLeft: 2, fontSize: 10 }}>核心</Tag>}
                      {record.roleType === 'PASSING' && <Tag style={{ marginLeft: 2, fontSize: 10 }}>过客</Tag>}
                    </Space>
                  )
                },
              },
              {
                title: '在场状态 / 位置',
                dataIndex: 'status',
                key: 'status',
                width: 150,
                render: (status: string, record: CharacterState) => {
                  if (status === 'DORMANT') {
                    return (
                      <div>
                        <Tag color="purple">场外休眠</Tag>
                        <div style={{ fontSize: 11, color: '#8c8c8c' }}>{record.location || '场外待命中'}</div>
                      </div>
                    )
                  }
                  if (status === 'EXITED') {
                    return <Tag color="red">已战死/退隐</Tag>
                  }
                  return <Tag color="green">在场活跃</Tag>
                },
              },
              {
                title: '当前对主角态度',
                dataIndex: 'attitude',
                key: 'attitude',
                width: 200,
              },
              {
                title: '真实知情度 · 信息差',
                dataIndex: 'knownTruth',
                key: 'knownTruth',
                render: (val: string) => {
                  const isClueless =
                    val.includes('不知') || val.includes('普通') || val.includes('毫不知情') || val.includes('废物')
                  return (
                    <div>
                      <Tag color={isClueless ? 'default' : 'geekblue'}>
                        {isClueless ? '未知全貌' : '有所察觉/已知晓'}
                      </Tag>
                      <span>{val}</span>
                    </div>
                  )
                },
              },
              {
                title: '最后出场',
                dataIndex: 'lastAppearedChapter',
                key: 'lastAppearedChapter',
                width: 90,
                render: (val: number) => `第 ${val} 章`,
              },
              {
                title: '操作',
                key: 'action',
                width: 110,
                render: (_: any, record: CharacterState) => (
                  <Space size="small">
                    <Button
                      type="link"
                      size="small"
                      icon={<EditOutlined />}
                      onClick={() => openEditCharacter(record)}
                    >
                      编辑
                    </Button>
                    <Popconfirm
                      title={`确定删除角色「${record.name}」在账本中的记录吗？`}
                      onConfirm={() => handleDeleteCharacter(record.name)}
                    >
                      <Button type="link" danger size="small" icon={<DeleteOutlined />} aria-label={`删除角色${record.name}`} />
                    </Popconfirm>
                  </Space>
                ),
              },
            ]}
          />
        </div>
      ),
    },
    {
      key: 'crises_milestones',
      label: (
        <span className="ledger-tab-label">
          <AlertOutlined /> 危机与事实 <span className="ledger-tab-count">{(ledger.crises || []).length}</span>
        </span>
      ),
      children: (
        <div className="ledger-section">
          <div className="ledger-section-heading">
            <div>
              <h3>悬而未决，与已经发生</h3>
              <p>追踪需要解决的冲突，沉淀不可逆的剧情事实。</p>
            </div>
          </div>
          {/* 上方：未决危机 */}
          <Card
            title={
              <Space>
                <span className="ledger-card-title"><AlertOutlined />未决危机</span>
                <Tag color="red">{(ledger.crises || []).length}/3</Tag>
              </Space>
            }
            size="small"
            className="ledger-card ledger-crisis-card"
            style={{ marginBottom: 16 }}
            extra={
              <Button
                size="small"
                icon={<PlusOutlined />}
                disabled={(ledger.crises || []).length >= 3}
                onClick={openAddCrisis}
              >
                添加危机
              </Button>
            }
          >
            {(ledger.crises || []).length === 0 ? (
              <Empty description="当前暂无未决危机" image={Empty.PRESENTED_IMAGE_SIMPLE} />
            ) : (
              (ledger.crises || []).map((crisis) => (
                <div
                  key={crisis.id}
                  className="ledger-record ledger-record--crisis"
                >
                  <div>
                    <Tag color={crisis.urgency === 'HIGH' ? 'red' : crisis.urgency === 'MEDIUM' ? 'orange' : 'blue'}>
                      {crisis.urgency === 'HIGH' ? '紧急' : crisis.urgency === 'MEDIUM' ? '关注' : crisis.urgency === 'LOW' ? '潜在' : crisis.urgency}
                    </Tag>
                    <Text strong>{crisis.description}</Text>
                    <div style={{ fontSize: 12, color: '#8c8c8c', marginTop: 4 }}>
                      引入章节：第 {crisis.introducedChapter} 章
                    </div>
                  </div>
                  <Popconfirm title="确认已化解或移除此危机？" onConfirm={() => handleDeleteCrisis(crisis.id)}>
                    <Button size="small" type="link" danger>
                      已化解/删除
                    </Button>
                  </Popconfirm>
                </div>
              ))
            )}
          </Card>

          {/* 下方：双层事实架构 */}
          <Row gutter={[16, 16]}>
            {/* 本卷核心定局基石 */}
            <Col xs={24} md={12}>
              <Card
                title={
                  <Space>
                    <SafetyCertificateOutlined />
                    <span>本卷核心事实</span>
                  </Space>
                }
                size="small"
                className="ledger-card"
                extra={<span className="ledger-card-hint">整卷保留 · 最多 6 条</span>}
              >
                <div style={{ marginBottom: 12 }}>
                  {(ledger.volumeAnchors || []).map((anchor, idx) => (
                    <div
                      key={idx}
                      className="ledger-record ledger-record--anchor"
                    >
                      <Text strong>{anchor}</Text>
                      <Button
                        size="small"
                        type="text"
                        danger
                        icon={<DeleteOutlined />}
                        aria-label={`删除核心事实${idx + 1}`}
                        onClick={() => handleDeleteAnchor(idx)}
                      />
                    </div>
                  ))}
                  {(!ledger.volumeAnchors || ledger.volumeAnchors.length === 0) && (
                    <Empty description="暂无本卷核心事实" image={Empty.PRESENTED_IMAGE_SIMPLE} />
                  )}
                </div>
                <Space className="ledger-add-row">
                  <Input
                    size="small"
                    placeholder="如：第1章：偶得神秘残戒，立下三年复仇之誓"
                    value={anchorInput}
                    onChange={(e) => setAnchorInput(e.target.value)}
                    onPressEnter={handleAddAnchor}
                  />
                  <Button size="small" icon={<PlusOutlined />} onClick={handleAddAnchor}>
                    添加核心基石
                  </Button>
                </Space>
              </Card>
            </Col>

            {/* 近期落地事实 */}
            <Col xs={24} md={12}>
              <Card
                title="近期落地事实"
                size="small"
                className="ledger-card"
                extra={<span className="ledger-card-hint">最新 4 条</span>}
              >
                <div style={{ marginBottom: 12 }}>
                  {(ledger.recentMilestones || []).map((ms, idx) => (
                    <div
                      key={idx}
                      className="ledger-record"
                    >
                      <Text>{ms}</Text>
                      <Button
                        size="small"
                        type="text"
                        danger
                        icon={<DeleteOutlined />}
                        aria-label={`删除近期事实${idx + 1}`}
                        onClick={() => handleDeleteRecent(idx)}
                      />
                    </div>
                  ))}
                  {(!ledger.recentMilestones || ledger.recentMilestones.length === 0) && (
                    <Empty description="暂无近期微观落点" image={Empty.PRESENTED_IMAGE_SIMPLE} />
                  )}
                </div>
                <Space className="ledger-add-row">
                  <Input
                    size="small"
                    placeholder="如：第8章：主角扣下赵管家账本并重伤其随从"
                    value={recentInput}
                    onChange={(e) => setRecentInput(e.target.value)}
                    onPressEnter={handleAddRecent}
                  />
                  <Button size="small" icon={<PlusOutlined />} onClick={handleAddRecent}>
                    添加近期事实
                  </Button>
                </Space>
              </Card>
            </Col>
          </Row>
        </div>
      ),
    },
    {
      key: 'seedBank',
      label: (
        <span className="ledger-tab-label">
          <BulbOutlined /> 伏笔种子 <span className="ledger-tab-count">{(ledger.seedBank || []).length}</span>
        </span>
      ),
      children: (
        <div className="ledger-section">
          <div className="ledger-section-heading">
            <div>
              <h3>让每条线索，都有回响</h3>
              <p>记录微小线索、奇异道具与反常细节，在后续章纲规划时寻找呼应与回收的时机。</p>
            </div>
            <Button type="primary" size="small" icon={<PlusOutlined />} onClick={openAddSeed}>
              手动埋设伏笔
            </Button>
          </div>
          <Table
            size="small"
            className="ledger-table"
            scroll={{ x: 680 }}
            locale={{ emptyText: <Empty description="暂无伏笔种子，记录一条等待呼应的线索" image={Empty.PRESENTED_IMAGE_SIMPLE} /> }}
            pagination={false}
            dataSource={ledger.seedBank || []}
            rowKey="id"
            columns={[
              {
                title: '埋下章节',
                dataIndex: 'plantedChapter',
                key: 'plantedChapter',
                width: 100,
                render: (val: number) => `第 ${val} 章`,
              },
              {
                title: '伏笔线索细节',
                dataIndex: 'clue',
                key: 'clue',
                render: (val: string) => <span>{val}</span>,
              },
              {
                title: '状态',
                dataIndex: 'status',
                key: 'status',
                width: 140,
                render: (status: string, record: SeedState) => (
                  <Select
                    size="small"
                    value={status || 'PENDING'}
                    style={{ width: 110 }}
                    onChange={(val) => handleSeedStatusChange(record.id, val)}
                  >
                    <Select.Option value="PENDING">
                      <Tag color="orange">埋藏中</Tag>
                    </Select.Option>
                    <Select.Option value="ACTIVATED">
                      <Tag color="cyan">发酵中</Tag>
                    </Select.Option>
                    <Select.Option value="RESOLVED">
                      <Tag color="green">已回收</Tag>
                    </Select.Option>
                  </Select>
                ),
              },
              {
                title: '操作',
                key: 'action',
                width: 80,
                render: (_: any, record: SeedState) => (
                  <Popconfirm title="确定移除此伏笔种子吗？" onConfirm={() => handleDeleteSeed(record.id)}>
                    <Button type="link" danger size="small" icon={<DeleteOutlined />} aria-label="删除伏笔种子" />
                  </Popconfirm>
                ),
              },
            ]}
          />
        </div>
      ),
    },
  ]

  return (
    <>
      <Modal
        title={
          <div className="ledger-heading">
            <span className="ledger-heading-icon"><BookOutlined /></span>
            <div className="ledger-heading-copy">
              <div className="ledger-heading-title">叙事状态账本</div>
              <div className="ledger-heading-subtitle">《{novelTitle}》 · 人物、冲突与伏笔的章节记忆</div>
            </div>
          </div>
        }
        open={visible}
        onCancel={onClose}
        footer={
          <div className="ledger-footer">
            <span className="ledger-footer-hint"><SafetyCertificateOutlined />修改后请保存至当前章节快照</span>
            <Space>
              <Button onClick={onClose}>关闭</Button>
              <Button type="primary" icon={<SaveOutlined />} loading={saving} disabled={memoryState !== 'ready' || loading || rebuildingMemory} onClick={handleSave}>
                保存账本
              </Button>
            </Space>
          </div>
        }
        width={1150}
        centered
        className="graph-data-modal"
      >
        <div className="ledger-toolbar">
          <div className="ledger-snapshot-control">
            <span className="ledger-toolbar-label">章节快照</span>
            <Select
              aria-label="查看章节快照"
              value={selectedChapter}
              onChange={handleChapterChange}
              className="ledger-chapter-select"
            >
              {chapters.map((ch) => (
                <Select.Option key={ch.chapterNumber} value={ch.chapterNumber}>
                  第 {ch.chapterNumber} 章 · {ch.title || '未命名'}{ch.memoryState && ch.memoryState !== 'ready' ? ` · ${ch.memoryState === 'legacy' ? '已由迁移账本覆盖' : ch.memoryState === 'failed' ? '同步失败' : ch.memoryState === 'running' ? '同步中' : '待同步'}` : ''}
                </Select.Option>
              ))}
              {chapters.length === 0 && (
                <Select.Option value={1}>第 1 章 · 初始</Select.Option>
              )}
            </Select>
            <Button icon={<ReloadOutlined />} onClick={() => loadLedger(novelId || 0, selectedChapter)}>
              刷新
            </Button>
          </div>
          <span className="ledger-snapshot-caption">以当前章节为准，回看故事状态</span>
        </div>
        <div className="ledger-content">
          {loading ? (
            <div className="ledger-loading">
              <Spin size="large" />
              <p>正在读取第 {selectedChapter} 章的故事记忆…</p>
            </div>
          ) : (
            <>
              {syncError && <Alert type="error" showIcon message={syncError} style={{ marginBottom: 16 }} />}
              {graphMigration && memoryState !== 'legacy' && (memoryState !== 'ready' || graphMigration.status === 'migrated') && (
                <Alert
                  type={graphMigration.status === 'migrated' ? 'info' : 'warning'}
                  showIcon
                  message={graphMigration.status === 'migrated' ? `旧图谱已迁移至第 ${graphMigration.throughChapter} 章` : '旧图谱未自动迁移'}
                  description={graphMigration.message}
                  style={{ marginBottom: 16 }}
                />
              )}
              {memoryState === 'legacy' && (
                <Alert
                  type="info"
                  showIcon
                  message={`旧图谱已迁移至第 ${legacyThrough} 章`}
                  description={<>
                    <p>{memoryError}</p>
                    <Space wrap>
                      {legacyThrough > 0 && <Button size="small" type="primary" onClick={() => novelId && loadLedger(novelId, legacyThrough)}>查看第 {legacyThrough} 章接续账本</Button>}
                      <Button size="small" loading={rebuildingMemory} onClick={() => handleRebuildMemory(selectedChapter)}>按正文重建历史快照（调用 AI）</Button>
                    </Space>
                  </>}
                  style={{ marginBottom: 16 }}
                />
              )}
              {chapters.length === 0 && memoryState !== 'unavailable' && <Empty description="暂无已保存正文，无需同步账本" />}
              {memoryState !== 'ready' && memoryState !== 'legacy' && (chapters.length > 0 || memoryState === 'unavailable') && (
                <div className="ledger-memory-warning" role="status">
                  <span>{`第 ${selectedChapter} 章账本${memoryState === 'running' ? '正在同步' : memoryState === 'failed' ? '同步失败' : '尚未同步'}。${memoryState === 'running' ? '请稍候，完成后会自动刷新。' : memoryError || '当前章节尚无可用账本，请重试同步。'}`}</span>
                  <Button size="small" loading={rebuildingMemory} disabled={memoryState === 'running' || proseSaving || loading} onClick={() => handleRebuildMemory()}>重试同步</Button>
                </div>
              )}
              {memoryState === 'ready' && <Tabs items={tabItems} defaultActiveKey="protagonist" />}
            </>
          )}
        </div>
      </Modal>

      {/* 新增/编辑角色知情度与生命周期弹窗 */}
      <Modal
        title={editingCharName ? `编辑角色「${editingCharName}」档案` : '新增角色档案'}
        open={charModalVisible}
        onCancel={() => setCharModalVisible(false)}
        onOk={handleSaveCharacter}
        width={520}
        className="graph-ledger-editor"
        centered
        okText="确认档案"
        cancelText="取消"
      >
        <p className="ledger-editor-description">明确人物的认知边界，让态度与行动有据可循。</p>
        <Form form={charForm} layout="vertical">
          <Row gutter={12}>
            <Col xs={24} sm={12}>
              <Form.Item
                label="角色姓名"
                name="name"
                rules={[{ required: true, message: '请输入角色姓名' }]}
              >
                <Input placeholder="如：龙五" />
              </Form.Item>
            </Col>
            <Col xs={24} sm={12}>
              <Form.Item label="角色级别" name="roleType" initialValue="ACTIVE">
                <Select>
                  <Select.Option value="CORE">CORE - 核心骨架（终生免死）</Select.Option>
                  <Select.Option value="ACTIVE">ACTIVE - 主线涉案配角</Select.Option>
                  <Select.Option value="PASSING">PASSING - 临时过客/路人</Select.Option>
                </Select>
              </Form.Item>
            </Col>
          </Row>

          <Row gutter={12}>
            <Col xs={24} sm={12}>
              <Form.Item label="当前在场状态" name="status" initialValue="ACTIVE">
                <Select>
                  <Select.Option value="ACTIVE">ACTIVE - 当前在场活跃</Select.Option>
                  <Select.Option value="DORMANT">DORMANT - 场外休眠（闭关/外派/被囚）</Select.Option>
                  <Select.Option value="EXITED">EXITED - 战死/彻底退隐</Select.Option>
                </Select>
              </Form.Item>
            </Col>
            <Col xs={24} sm={12}>
              <Form.Item label="场外去向/当前位置" name="location">
                <Input placeholder="如：镇守北境、在后山闭关" />
              </Form.Item>
            </Col>
          </Row>

          <Form.Item
            label="对主角当前态度"
            name="attitude"
            rules={[{ required: true, message: '请输入当前态度' }]}
          >
            <Input placeholder="如：绝对死忠，但因误会以为主角只是统领" />
          </Form.Item>

          <Form.Item
            label="对主角底细的真实知情度（核心信息差）"
            name="knownTruth"
            rules={[{ required: true, message: '请写明知情度' }]}
          >
            <Input.TextArea
              rows={3}
              placeholder="核心！写清到底知不知道主角底牌，如：完全知晓其为天神殿主；或只当成普通退役保镖"
            />
          </Form.Item>

          <Form.Item
            label="最后登场章节"
            name="lastAppearedChapter"
            rules={[{ required: true, message: '请输入章节号' }]}
          >
            <InputNumber min={1} style={{ width: '100%' }} />
          </Form.Item>
        </Form>
      </Modal>

      {/* 新增危机弹窗 */}
      <Modal
        title="添加未决危机"
        open={crisisModalVisible}
        onCancel={() => setCrisisModalVisible(false)}
        onOk={handleSaveCrisis}
        width={480}
        className="graph-ledger-editor"
        centered
        okText="添加危机"
        cancelText="取消"
      >
        <p className="ledger-editor-description">记录尚待解决的冲突，以及它开始影响故事的章节。</p>
        <Form form={crisisForm} layout="vertical">
          <Form.Item
            label="危机描述"
            name="description"
            rules={[{ required: true, message: '请输入危机描述' }]}
          >
            <Input.TextArea rows={3} placeholder="如：黑虎堂限期三日内交出林氏码头，主角需在此之前彻底拔除暗桩" />
          </Form.Item>
          <Form.Item label="紧急程度" name="urgency" initialValue="HIGH">
            <Select>
              <Select.Option value="HIGH">HIGH - 极度紧急/倒计时逼近</Select.Option>
              <Select.Option value="MEDIUM">MEDIUM - 阶段性主要矛盾</Select.Option>
              <Select.Option value="LOW">LOW - 远期潜在威胁</Select.Option>
            </Select>
          </Form.Item>
          <Form.Item label="引入章节" name="introducedChapter" initialValue={selectedChapter}>
            <InputNumber min={1} style={{ width: '100%' }} />
          </Form.Item>
        </Form>
      </Modal>

      {/* 新增伏笔种子弹窗 */}
      <Modal
        title="埋入伏笔种子"
        open={seedModalVisible}
        onCancel={() => setSeedModalVisible(false)}
        onOk={handleSaveSeed}
        width={480}
        className="graph-ledger-editor"
        centered
        okText="埋入伏笔"
        cancelText="取消"
      >
        <p className="ledger-editor-description">留下值得回看的细节，为后续剧情准备一次呼应。</p>
        <Form form={seedForm} layout="vertical">
          <Form.Item
            label="伏笔线索 / 异常细节"
            name="clue"
            rules={[{ required: true, message: '请输入线索细节' }]}
          >
            <Input.TextArea rows={3} placeholder="如：主角在旧档案袋夹层中发现一枚带有暗红龙纹的残破青铜扳指" />
          </Form.Item>
          <Form.Item label="伏笔状态" name="status" initialValue="PENDING">
            <Select>
              <Select.Option value="PENDING">PENDING - 埋藏中（等待后续呼应）</Select.Option>
              <Select.Option value="ACTIVATED">ACTIVATED - 发酵中（已出现微小异动）</Select.Option>
              <Select.Option value="RESOLVED">RESOLVED - 已回收/兑现</Select.Option>
            </Select>
          </Form.Item>
          <Form.Item label="埋设章节" name="plantedChapter" initialValue={selectedChapter}>
            <InputNumber min={1} style={{ width: '100%' }} />
          </Form.Item>
        </Form>
      </Modal>
    </>
  )
}

export default GraphDataModal
export { GraphDataModal as NarrativeLedgerModal }
