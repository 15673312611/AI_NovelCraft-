import React, { useEffect, useRef, useState } from 'react'
import { Alert, Button, Card, Empty, Input, InputNumber, Modal, Pagination, Popconfirm, Select, Space, Spin, Tabs, Tag, Typography, message } from 'antd'
import { BulbOutlined, DeleteOutlined, EditOutlined, LockOutlined, ReloadOutlined, StarFilled, StarOutlined, UnlockOutlined } from '@ant-design/icons'
import { inspirationService, type InspirationEdit, type InspirationEntry, type InspirationPool } from '@/services/inspirationService'

const labels: Record<string, string> = { UNUSED: '未用', ACTIVE: '在用', USED: '已用', ABANDONED: '放弃', CANDIDATE: '待整合', MERGED: '已合并', DISCARDED: '未保留' }

interface Props { visible: boolean; novelId: number; onClose: () => void }

const InspirationPoolModal: React.FC<Props> = ({ visible, novelId, onClose }) => {
  const [pool, setPool] = useState<InspirationPool | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [tab, setTab] = useState('pool')
  const [page, setPage] = useState(1)
  const [chapter, setChapter] = useState<number | null>(1)
  const [editing, setEditing] = useState<InspirationEntry | null>(null)
  const [expectation, setExpectation] = useState('')
  const [possibilities, setPossibilities] = useState('')
  const generation = useRef(0)

  const run = async (action: () => Promise<InspirationPool>) => {
    const current = ++generation.current
    setBusy(true)
    setError('')
    try {
      const data = await action()
      if (generation.current !== current) return false
      setPool(data)
      return true
    } catch (err: any) {
      if (generation.current === current) setError(err?.response?.data?.message || err?.message || '操作失败，请重试')
      return false
    } finally {
      if (generation.current === current) setBusy(false)
    }
  }

  useEffect(() => {
    setPool(null)
    setEditing(null)
    setPage(1)
    setError('')
    if (visible && novelId > 0) void run(() => inspirationService.get(novelId))
    return () => { generation.current++ }
  }, [visible, novelId])

  const update = (entry: InspirationEntry, edit: InspirationEdit) => run(() => inspirationService.update(novelId, entry, edit))
  const entries = pool?.entries || []
  const groups: Record<string, InspirationEntry[]> = {
    pool: entries.filter(e => e.stage === 'POOL' && !e.deleted && !e.cold && ['UNUSED', 'ACTIVE'].includes(e.status)),
    pending: entries.filter(e => e.stage === 'CANDIDATE' && !e.deleted && !e.reviewRequired),
    cold: entries.filter(e => e.stage === 'POOL' && e.cold && !e.deleted && e.status === 'UNUSED'),
    history: entries.filter(e => e.deleted || ['MERGED', 'DISCARDED'].includes(e.stage) || ['USED', 'ABANDONED'].includes(e.status) || (e.stage === 'CANDIDATE' && e.reviewRequired)),
  }
  const failures = Object.entries(pool?.jobs || {}).filter(([, job]) => ['failed', 'stale', 'running'].includes(job.state))
  const currentPage = Math.min(page, Math.max(1, Math.ceil(groups[tab].length / 8)))

  return <>
    <Modal title={<Space><BulbOutlined />灵感池</Space>} open={visible} onCancel={onClose} footer={null} width={920} styles={{ body: { maxHeight: '76vh', overflowY: 'auto' } }}>
      <Space direction="vertical" size="middle" style={{ width: '100%' }}>
        <Typography.Text type="secondary">每章只读正文产生候选，下一批章纲前去重整合。灵感是读者猜想；已用状态以真实正文为准。</Typography.Text>
        <Space wrap>
          <Button icon={<ReloadOutlined />} disabled={busy} onClick={() => void run(() => inspirationService.get(novelId))}>刷新</Button>
          <Button type="primary" disabled={busy} onClick={() => void run(() => inspirationService.consolidate(novelId))}>整合候选</Button>
          <InputNumber min={1} precision={0} value={chapter} onChange={setChapter} aria-label="重读章节号" addonBefore="第" addonAfter="章" style={{ width: 150 }} />
          <Button disabled={busy || !chapter} onClick={() => chapter && void run(() => inspirationService.read(novelId, chapter))}>生成 / 重试本章灵感</Button>
        </Space>
        {error && <Alert showIcon type="error" message={error} />}
        {pool?.lastConsolidationError && <Alert showIcon type="warning" message={`上次整合未完成：${pool.lastConsolidationError}`} />}
        {failures.length > 0 && <Alert type="info" showIcon message="章节重读状态" description={<Space wrap>{failures.map(([number, job]) => <Button key={number} size="small" disabled={busy} title={job.lastError} onClick={() => setChapter(Number(number))}>第 {number} 章：{job.state === 'failed' ? '待重试' : job.state === 'stale' ? '来源版本不同' : '生成中'}</Button>)}</Space>} />}
        <Tabs activeKey={tab} onChange={key => { setTab(key); setPage(1) }} items={Object.entries({ pool: '可用手记', pending: '待整合', cold: '冷藏', history: '历史 / 待复核' }).map(([key, name]) => ({ key, label: `${name} (${groups[key].length})` }))} />
        <Spin spinning={busy}>
          <Space direction="vertical" size="middle" style={{ width: '100%', minHeight: 120 }}>
            {groups[tab].length === 0 && <Empty description="暂无手记" image={Empty.PRESENTED_IMAGE_SIMPLE} />}
            {groups[tab].slice((currentPage - 1) * 8, currentPage * 8).map(entry => <Card key={entry.id} size="small" title={<Space wrap><span>#{entry.id}</span><Tag color={entry.status === 'ACTIVE' ? 'blue' : undefined}>{labels[entry.stage] || labels[entry.status]}</Tag>{entry.starred && <StarFilled style={{ color: '#d99c21' }} />}{entry.locked && <LockOutlined />}{entry.authorEdited && <Tag>人工维护</Tag>}{entry.reviewRequired && <Tag color="orange">来源为旧版正文，待复核</Tag>}{entry.deleted && <Tag>已删除</Tag>}</Space>}>
              <Space direction="vertical" style={{ width: '100%' }}>
                <Typography.Text strong>{entry.expectation}</Typography.Text>
                {(entry.possibilities || []).map((text, i) => <Typography.Paragraph key={i} style={{ marginBottom: 0 }}>{i + 1}. {text}</Typography.Paragraph>)}
                {!!entry.suggestions?.length && <Alert type="info" message="后续追加建议" description={entry.suggestions.join('\n')} />}
                {(entry.sources || []).map((source, i) => <Typography.Text key={i} type="secondary">第 {source.chapterNumber} 章依据：{source.evidence}</Typography.Text>)}
                {entry.reason && <Typography.Text type="secondary">{entry.reason}{entry.mergedInto ? ` → #${entry.mergedInto}` : ''}</Typography.Text>}
                {entry.resolution && <Typography.Text type="secondary">第 {entry.resolution.chapterNumber} 章确认：{entry.resolution.evidence}（{entry.resolution.reason}）</Typography.Text>}
                {(pool?.plans || []).filter(p => p.id === entry.id).map((p, i) => <Tag key={i}>第 {p.chapterNumber} 章计划：{p.detail}</Tag>)}
                <Space wrap>
                  <Button size="small" disabled={busy} icon={entry.starred ? <StarFilled /> : <StarOutlined />} onClick={() => void update(entry, { starred: !entry.starred })}>{entry.starred ? '取消星标' : '加星'}</Button>
                  <Button size="small" disabled={busy} icon={entry.locked ? <UnlockOutlined /> : <LockOutlined />} onClick={() => void update(entry, { locked: !entry.locked })}>{entry.locked ? '解锁' : '锁定'}</Button>
                  <Button size="small" disabled={busy} icon={<EditOutlined />} onClick={() => { setEditing(entry); setExpectation(entry.expectation); setPossibilities(entry.possibilities.join('\n')) }}>编辑</Button>
                  {entry.stage === 'POOL' && <Select size="small" aria-label={`手记 ${entry.id} 状态`} value={entry.status} disabled={busy} style={{ width: 100 }} onChange={status => void update(entry, { status })} options={['UNUSED', ...(entry.status === 'ACTIVE' ? ['ACTIVE'] : []), 'USED', 'ABANDONED'].map(value => ({ value, label: labels[value] }))} />}
                  {entry.cold && <Button size="small" disabled={busy} onClick={() => void update(entry, { cold: false })}>移出冷藏</Button>}
                  {entry.reviewRequired && <Popconfirm title="这条灵感来自不同版本的正文，确认对照当前正文后仍然适用？" onConfirm={() => update(entry, { confirmSource: true })}><Button size="small" disabled={busy}>确认仍适用</Button></Popconfirm>}
                  <Popconfirm title={entry.deleted ? '恢复这条手记？' : '删除这条手记？将保留历史记录以避免重复生成。'} onConfirm={() => update(entry, { deleted: !entry.deleted })}><Button size="small" danger={!entry.deleted} disabled={busy} icon={<DeleteOutlined />}>{entry.deleted ? '恢复' : '删除'}</Button></Popconfirm>
                </Space>
              </Space>
            </Card>)}
            {groups[tab].length > 8 && <Pagination current={currentPage} pageSize={8} total={groups[tab].length} onChange={setPage} showSizeChanger={false} size="small" />}
          </Space>
        </Spin>
      </Space>
    </Modal>
    <Modal title={editing ? `编辑手记 #${editing.id}` : '编辑手记'} open={visible && !!editing} confirmLoading={busy} onCancel={() => setEditing(null)} onOk={async () => {
      if (!editing) return
      const choices = possibilities.split('\n').map(s => s.trim()).filter(Boolean)
      if (!expectation.trim() || choices.length < 1 || choices.length > 6 || choices.some(s => s.length > 250)) { message.warning('请填写读者期待及 1 到 6 条方向，每行一条，每条最多 250 字'); return }
      if (await update(editing, { expectation: expectation.trim(), possibilities: choices })) setEditing(null)
    }}>
      <Space direction="vertical" style={{ width: '100%' }}>
        {error && <Alert showIcon type="error" message={error} />}
        <Typography.Text>读者期待</Typography.Text>
        <Input.TextArea value={expectation} onChange={e => setExpectation(e.target.value)} maxLength={250} showCount autoSize={{ minRows: 2, maxRows: 5 }} />
        <Typography.Text>可能的发展（每行一个替代方向）</Typography.Text>
        <Input.TextArea value={possibilities} onChange={e => setPossibilities(e.target.value)} autoSize={{ minRows: 4, maxRows: 10 }} />
        <Typography.Text type="secondary">保存后将保护你的文字，自动整合只会追加建议。</Typography.Text>
      </Space>
    </Modal>
  </>
}

export default InspirationPoolModal
