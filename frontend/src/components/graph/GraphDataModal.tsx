// Note: 本组件已从原旧版离散图谱全面升级为「叙事状态账本」（Narrative Ledger）。
// 旧版图谱（graph_character_state, graph_relationship_state 等多表）已弃用，
// 现在统一对接后端 chapter_narrative_states 单章状态快照与滚动审计数据。
import React, { useState, useEffect } from 'react'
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
}) => {
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [chapters, setChapters] = useState<ChapterItem[]>([])
  const [selectedChapter, setSelectedChapter] = useState<number>(1)
  const [ledger, setLedger] = useState<NarrativeLedgerData>(defaultLedger)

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
    if (visible && novelId) {
      loadLedger(novelId)
    }
  }, [visible, novelId])

  const loadLedger = async (nId: number, chNum?: number) => {
    setLoading(true)
    try {
      const url = `/agentic/narrative-ledger/${nId}${chNum ? `?chapterNumber=${chNum}` : ''}`
      const resp: any = await api.get(url)
      if (resp && resp.status === 'success') {
        const chList: ChapterItem[] = resp.chapters || []
        setChapters(chList)
        const curCh = resp.currentChapter || (chList.length > 0 ? chList[chList.length - 1].chapterNumber : 1)
        setSelectedChapter(curCh)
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
      } else {
        message.warning(resp?.message || '未获取到账本数据')
      }
    } catch (err: any) {
      console.error('加载叙事账本失败:', err)
      message.error('加载叙事账本失败')
    } finally {
      setLoading(false)
    }
  }

  const handleChapterChange = (val: number) => {
    if (!novelId) return
    setSelectedChapter(val)
    loadLedger(novelId, val)
  }

  const handleSave = async () => {
    if (!novelId || selectedChapter <= 0) return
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
        <span>
          <UserOutlined /> 主角底牌与身份
        </span>
      ),
      children: (
        <div style={{ padding: '8px 0' }}>
          <Row gutter={[16, 16]}>
            <Col span={8}>
              <Card title="主角姓名" size="small">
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
            <Col span={16}>
              <Card title="外界表面身份与公开定位" size="small">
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
            <Col span={12}>
              <Card
                title="已暴露能力与公开表现"
                size="small"
                extra={<Text type="secondary">外界亲眼见识过的实力</Text>}
              >
                <div style={{ marginBottom: 12, minHeight: 48 }}>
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
                <Space style={{ width: '100%' }}>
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
            <Col span={12}>
              <Card
                title="尚未暴露的隐藏底牌与秘密"
                size="small"
                extra={<Text type="danger">核心装逼打脸筹码</Text>}
              >
                <div style={{ marginBottom: 12, minHeight: 48 }}>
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
                <Space style={{ width: '100%' }}>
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
        <span>
          <TeamOutlined /> 配角知情度与生命周期 ({characterList.length})
        </span>
      ),
      children: (
        <div style={{ padding: '8px 0' }}>
          <div style={{ marginBottom: 12, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <Text type="secondary">
              💡 核心配角终生常驻；场外人物休眠待命；纯路人连续 8 章未登场自动休眠淘汰。点击 <strong>⭐</strong> 可为任意角色授予免死金牌。
            </Text>
            <Button type="primary" size="small" icon={<PlusOutlined />} onClick={openAddCharacter}>
              新增配角
            </Button>
          </div>
          <Table
            size="small"
            bordered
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
                          icon={isCore ? <StarFilled style={{ color: '#faad14' }} /> : <StarOutlined />}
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
                title: '对主角底细的真实知情度（核心信息差）',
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
                      <Button type="link" danger size="small" icon={<DeleteOutlined />} />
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
        <span>
          <AlertOutlined /> 危机与定局事实
        </span>
      ),
      children: (
        <div style={{ padding: '8px 0' }}>
          {/* 上方：未决危机 */}
          <Card
            title={
              <Space>
                <span>未决危机 (Crises，当前头上悬着的雷，上限 3 条)</span>
                <Tag color="red">{(ledger.crises || []).length}/3</Tag>
              </Space>
            }
            size="small"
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
                  style={{
                    padding: '8px 12px',
                    marginBottom: 8,
                    background: '#fff7e6',
                    border: '1px solid #ffd591',
                    borderRadius: 4,
                    display: 'flex',
                    justifyContent: 'space-between',
                    alignItems: 'center',
                  }}
                >
                  <div>
                    <Tag color={crisis.urgency === 'HIGH' ? 'red' : crisis.urgency === 'MEDIUM' ? 'orange' : 'blue'}>
                      {crisis.urgency}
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
            <Col span={12}>
              <Card
                title={
                  <Space>
                    <SafetyCertificateOutlined style={{ color: '#1677ff' }} />
                    <span>本卷核心定局大事实 (Volume Anchors)</span>
                  </Space>
                }
                size="small"
                extra={<Tag color="blue">整卷常驻·绝不淘汰</Tag>}
              >
                <div style={{ marginBottom: 12 }}>
                  {(ledger.volumeAnchors || []).map((anchor, idx) => (
                    <div
                      key={idx}
                      style={{
                        padding: '6px 10px',
                        marginBottom: 6,
                        background: '#e6f4ff',
                        border: '1px solid #91caff',
                        borderRadius: 4,
                        display: 'flex',
                        justifyContent: 'space-between',
                        alignItems: 'center',
                      }}
                    >
                      <Text strong>{anchor}</Text>
                      <Button
                        size="small"
                        type="text"
                        danger
                        icon={<DeleteOutlined />}
                        onClick={() => handleDeleteAnchor(idx)}
                      />
                    </div>
                  ))}
                  {(!ledger.volumeAnchors || ledger.volumeAnchors.length === 0) && (
                    <Empty description="暂无本卷核心事实" image={Empty.PRESENTED_IMAGE_SIMPLE} />
                  )}
                </div>
                <Space style={{ width: '100%' }}>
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
            <Col span={12}>
              <Card
                title="近期阶段落地事实 (Recent Milestones)"
                size="small"
                extra={<Tag color="cyan">滚动保留最新 4 条</Tag>}
              >
                <div style={{ marginBottom: 12 }}>
                  {(ledger.recentMilestones || []).map((ms, idx) => (
                    <div
                      key={idx}
                      style={{
                        padding: '6px 10px',
                        marginBottom: 6,
                        background: '#f5f5f5',
                        borderRadius: 4,
                        display: 'flex',
                        justifyContent: 'space-between',
                        alignItems: 'center',
                      }}
                    >
                      <Text>{ms}</Text>
                      <Button
                        size="small"
                        type="text"
                        danger
                        icon={<DeleteOutlined />}
                        onClick={() => handleDeleteRecent(idx)}
                      />
                    </div>
                  ))}
                  {(!ledger.recentMilestones || ledger.recentMilestones.length === 0) && (
                    <Empty description="暂无近期微观落点" image={Empty.PRESENTED_IMAGE_SIMPLE} />
                  )}
                </div>
                <Space style={{ width: '100%' }}>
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
        <span>
          <BulbOutlined /> 草蛇灰线·伏笔种子池 ({((ledger.seedBank as any[]) || []).length})
        </span>
      ),
      children: (
        <div style={{ padding: '8px 0' }}>
          <div style={{ marginBottom: 12, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <Text type="secondary">
              🌿 伏笔种子库：正文中随手埋下的微小线索、奇异道具或反常细节，规划后续批次章纲时会提示 AI 伺机引动回收。
            </Text>
            <Button type="primary" size="small" icon={<PlusOutlined />} onClick={openAddSeed}>
              手动埋设伏笔
            </Button>
          </div>
          <Table
            size="small"
            bordered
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
                    <Button type="link" danger size="small" icon={<DeleteOutlined />} />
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
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', paddingRight: 32 }}>
            <Space>
              <BookOutlined style={{ color: '#1677ff', fontSize: 18 }} />
              <span style={{ fontSize: 16, fontWeight: 600 }}>叙事状态账本 - 《{novelTitle}》</span>
            </Space>
            <Space>
              <span style={{ fontSize: 13, color: '#595959' }}>查看章节快照：</span>
              <Select
                value={selectedChapter}
                onChange={handleChapterChange}
                style={{ width: 180 }}
                size="small"
              >
                {chapters.map((ch) => (
                  <Select.Option key={ch.chapterNumber} value={ch.chapterNumber}>
                    第 {ch.chapterNumber} 章 ({ch.title || '未命名'})
                  </Select.Option>
                ))}
                {chapters.length === 0 && (
                  <Select.Option value={1}>第 1 章 (初始)</Select.Option>
                )}
              </Select>
              <Button size="small" icon={<ReloadOutlined />} onClick={() => loadLedger(novelId || 0, selectedChapter)}>
                刷新
              </Button>
              <Button
                type="primary"
                size="small"
                icon={<SaveOutlined />}
                loading={saving}
                onClick={handleSave}
              >
                保存平账数据
              </Button>
            </Space>
          </div>
        }
        open={visible}
        onCancel={onClose}
        footer={null}
        width={1150}
        className="graph-data-modal"
      >
        {loading ? (
          <div style={{ textAlign: 'center', padding: '60px 0' }}>
            <Spin size="large" />
            <p style={{ marginTop: 16, color: '#999' }}>加载第 {selectedChapter} 章叙事账本中...</p>
          </div>
        ) : (
          <Tabs items={tabItems} defaultActiveKey="protagonist" />
        )}
      </Modal>

      {/* 新增/编辑角色知情度与生命周期弹窗 */}
      <Modal
        title={editingCharName ? `编辑角色「${editingCharName}」档案` : '新增角色档案'}
        open={charModalVisible}
        onCancel={() => setCharModalVisible(false)}
        onOk={handleSaveCharacter}
        width={520}
      >
        <Form form={charForm} layout="vertical">
          <Row gutter={12}>
            <Col span={12}>
              <Form.Item
                label="角色姓名"
                name="name"
                rules={[{ required: true, message: '请输入角色姓名' }]}
              >
                <Input placeholder="如：龙五" />
              </Form.Item>
            </Col>
            <Col span={12}>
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
            <Col span={12}>
              <Form.Item label="当前在场状态" name="status" initialValue="ACTIVE">
                <Select>
                  <Select.Option value="ACTIVE">ACTIVE - 当前在场活跃</Select.Option>
                  <Select.Option value="DORMANT">DORMANT - 场外休眠（闭关/外派/被囚）</Select.Option>
                  <Select.Option value="EXITED">EXITED - 战死/彻底退隐</Select.Option>
                </Select>
              </Form.Item>
            </Col>
            <Col span={12}>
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
        title="添加未决危机 (Crises)"
        open={crisisModalVisible}
        onCancel={() => setCrisisModalVisible(false)}
        onOk={handleSaveCrisis}
        width={480}
      >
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
        title="埋入伏笔种子 (SeedBank)"
        open={seedModalVisible}
        onCancel={() => setSeedModalVisible(false)}
        onOk={handleSaveSeed}
        width={480}
      >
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
