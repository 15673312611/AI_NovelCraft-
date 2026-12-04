import { getProfileInitial, buildProfileSummary, buildOutlineSummary } from '@/features/writing-studio/planningViewData'

import React from 'react'

import { Spin, Modal, Button, Progress, InputNumber, Tooltip } from 'antd'
import { ReloadOutlined, ArrowRightOutlined, DeleteOutlined } from '@ant-design/icons'

import { type VolumeChapterOutline } from '@/services/volumeChapterOutlineService'
import { type VolumeCharacterProfile } from '@/services/volumeCharacterProfileService'

interface VolumePlanningModalProps {
  volumePlanningVisible: boolean
  setVolumePlanningVisible: React.Dispatch<React.SetStateAction<boolean>>
  VOLUME_PLANNING_MODAL_Z_INDEX: 1200
  volumeTitle: string
  volumeRangeText: string
  outlineCoverageText: string
  progressText: string
  outlineRangeText: string
  isGeneratingNextVolume: boolean
  handleGenerateNextVolumeBlueprint: (skipConfirmation?: boolean) => void
  profileCount: number | null
  openProfileGenerateModal: (mode?: "replace" | "append") => Promise<void>
  isGeneratingProfiles: boolean
  profileReady: boolean
  planningProfilesLoading: boolean
  handleOpenCreateProfile: () => void
  refreshPlanningProfiles: (volumeIdOverride?: number) => Promise<void>
  planningProfiles: VolumeCharacterProfile[]
  setDetailProfile: React.Dispatch<React.SetStateAction<VolumeCharacterProfile | null>>
  setEditingProfile: React.Dispatch<React.SetStateAction<VolumeCharacterProfile | null>>
  setProfileDetailVisible: React.Dispatch<React.SetStateAction<boolean>>
  handleDeletePlanningProfile: (profile: VolumeCharacterProfile) => Promise<void>
  profileDeletingId: number | null
  handleSyncProfilesFromArchive: () => Promise<void>
  isSyncingProfiles: boolean
  nextOutlineBatchInfo: { isComplete: boolean; isFirstBatch: boolean; startCiv: number; endCiv: number; count: number; rangeLabel: string; buttonLabel: string; shortButtonLabel: string; fullDescription: string; actionPrefix?: undefined; } | { isComplete: boolean; isFirstBatch: boolean; startCiv: number; endCiv: number; count: number; rangeLabel: string; actionPrefix: string; buttonLabel: string; shortButtonLabel: string; fullDescription: string; }
  outlineBatchSize: number
  setOutlineBatchSize: React.Dispatch<React.SetStateAction<number>>
  openOutlineGenerateModal: () => Promise<void>
  isGeneratingOutline: boolean
  sortedOutlineList: VolumeChapterOutline[]
  outlineReminderInfo: { volumeId?: number; lastOutlineChapterInVolume: number; currentChapterInVolume?: number; totalChapters?: number; } | null
  setRegenFrom: React.Dispatch<React.SetStateAction<number>>
  setRegenTo: React.Dispatch<React.SetStateAction<number>>
  setRegenModalVisible: React.Dispatch<React.SetStateAction<boolean>>
  isRegenerating: boolean
  planningOutlinesLoading: boolean
  refreshPlanningOutlines: (volumeIdOverride?: number) => Promise<void>
  outlineGenerateProgress: string
  outlineGeneratePercent: number
  handleOpenPlanningOutlineDetail: (item: VolumeChapterOutline) => Promise<void>
  handleDeletePlanningOutline: (item: VolumeChapterOutline) => Promise<void>
  isOutlineChapterWritten: (chapterNumber: number) => boolean
  outlineDeletingId: number | null
}

export default function VolumePlanningModal({
  volumePlanningVisible,
  setVolumePlanningVisible,
  VOLUME_PLANNING_MODAL_Z_INDEX,
  volumeTitle,
  volumeRangeText,
  outlineCoverageText,
  progressText,
  outlineRangeText,
  isGeneratingNextVolume,
  handleGenerateNextVolumeBlueprint,
  profileCount,
  openProfileGenerateModal,
  isGeneratingProfiles,
  profileReady,
  planningProfilesLoading,
  handleOpenCreateProfile,
  refreshPlanningProfiles,
  planningProfiles,
  setDetailProfile,
  setEditingProfile,
  setProfileDetailVisible,
  handleDeletePlanningProfile,
  profileDeletingId,
  handleSyncProfilesFromArchive,
  isSyncingProfiles,
  nextOutlineBatchInfo,
  outlineBatchSize,
  setOutlineBatchSize,
  openOutlineGenerateModal,
  isGeneratingOutline,
  sortedOutlineList,
  outlineReminderInfo,
  setRegenFrom,
  setRegenTo,
  setRegenModalVisible,
  isRegenerating,
  planningOutlinesLoading,
  refreshPlanningOutlines,
  outlineGenerateProgress,
  outlineGeneratePercent,
  handleOpenPlanningOutlineDetail,
  handleDeletePlanningOutline,
  isOutlineChapterWritten,
  outlineDeletingId
}: VolumePlanningModalProps) {
  return (
    <Modal
        title={null}
        open={volumePlanningVisible}
        onCancel={() => setVolumePlanningVisible(false)}
        footer={null}
        width={1480}
        centered
        destroyOnClose
        className="volume-planning-modal"
        zIndex={VOLUME_PLANNING_MODAL_Z_INDEX}
        styles={{
          content: { padding: 0, borderRadius: '20px', overflow: 'hidden' },
          body: { padding: 0, height: '86vh' },
        }}
      >
        <div className="vpm-shell">
          <div className="vpm-header">
            <div className="vpm-title-block">
              <div className="vpm-badge">卷规划</div>
              <div className="vpm-title">{volumeTitle}</div>
              <div className="vpm-subtitle">{volumeRangeText}</div>
            </div>
            <div className="vpm-header-meta">
              <div className="vpm-meta-pill">{outlineCoverageText}</div>
              <div className="vpm-meta-pill">{progressText}</div>
              {outlineRangeText && (
                <div className="vpm-meta-pill vpm-meta-accent">{outlineRangeText}</div>
              )}
            </div>
            <div className="vpm-header-actions">
              <Button
                className="vpm-next-volume-btn"
                type="primary"
                loading={isGeneratingNextVolume}
                onClick={() => handleGenerateNextVolumeBlueprint()}
                icon={<ArrowRightOutlined />}
              >
                结束本卷，开启下一卷
              </Button>
            </div>
          </div>

          <div className="vpm-body">
            <div className="vpm-panel">
              <div className="vpm-panel-header">
                <div className="vpm-panel-head">
                  <div className="vpm-panel-title">本卷人设</div>
                  <div className="vpm-panel-sub">
                    {profileCount ?? 0} 人
                  </div>
                </div>
                <div className="vpm-panel-actions">
                  <div className="vpm-panel-main-actions">
                    <Button
                      type="primary"
                      onClick={() => openProfileGenerateModal('replace')}
                      loading={isGeneratingProfiles}
                    >
                      {profileReady ? '重新生成人设' : '生成人设'}
                    </Button>
                    <Button
                      onClick={() => openProfileGenerateModal('append')}
                      disabled={planningProfilesLoading || isGeneratingProfiles}
                    >
                      AI新增
                    </Button>
                    <Button
                      onClick={handleOpenCreateProfile}
                      disabled={planningProfilesLoading || isGeneratingProfiles}
                    >
                      新增人设
                    </Button>
                  </div>
                  <div className="vpm-panel-icon-actions">
                    <Tooltip title="刷新">
                      <Button
                        aria-label="刷新"
                        className="vpm-panel-refresh-btn"
                        icon={<ReloadOutlined spin={planningProfilesLoading} />}
                        onClick={() => refreshPlanningProfiles()}
                        disabled={planningProfilesLoading || isGeneratingProfiles}
                      />
                    </Tooltip>
                  </div>
                </div>
              </div>

              <div className="vpm-panel-content">
                {planningProfilesLoading ? (
                  <div className="vpm-loading">
                    <Spin size="large" />
                    <div>加载人设中...</div>
                  </div>
                ) : planningProfiles.length > 0 ? (
                  <div className="vpm-profile-list">
                    {planningProfiles.map((profile, index) => {
                      const name = profile.name?.trim() || profile.characterName?.trim() || '未命名角色'
                      const profileKey = String(profile.id ?? `${name}-${index}`)
                      const summaryText = buildProfileSummary(profile)
                      return (
                        <div className="vpm-list-item" key={profileKey}>
                          <div className="vpm-li-left">
                            <div className="vpm-avatar">{getProfileInitial(profile.name || profile.characterName)}</div>
                          </div>
                          <div className="vpm-li-main">
                            <div className="vpm-li-title-row">
                              <div className="vpm-li-title" title={name}>{name}</div>
                            </div>
                            <div className="vpm-li-sub" title={summaryText}>
                              {summaryText}
                            </div>
                          </div>
                          <div className="vpm-li-actions">
                            <button
                              className="vpm-link-btn vpm-link-btn-primary"
                              onClick={() => {
                                setDetailProfile(profile)
                                setEditingProfile(null)
                                setProfileDetailVisible(true)
                              }}
                            >
                              查看
                            </button>
                            <button
                              className="vpm-link-btn vpm-link-btn-danger"
                              onClick={() => handleDeletePlanningProfile(profile)}
                              disabled={profileDeletingId === profile.id}
                            >
                              {profileDeletingId === profile.id ? '删除中...' : '删除'}
                            </button>
                          </div>
                        </div>
                      )
                    })}
                  </div>
                ) : (
                  <div className="vpm-empty">
                    <div className="vpm-empty-title">暂无人设</div>
                    <div style={{ marginTop: 14, display: 'flex', gap: 8, justifyContent: 'center', flexWrap: 'wrap' }}>
                      <Button
                        type="primary"
                        onClick={() => openProfileGenerateModal('replace')}
                        loading={isGeneratingProfiles}
                      >
                        生成人设
                      </Button>
                      <Button
                        onClick={handleSyncProfilesFromArchive}
                        loading={isSyncingProfiles}
                      >
                        从全书设定同步
                      </Button>
                      <Button
                        onClick={handleOpenCreateProfile}
                      >
                        新增人设
                      </Button>
                    </div>
                  </div>
                )}
              </div>
            </div>

            <div className="vpm-panel">
              <div className="vpm-panel-header">
                <div className="vpm-panel-head">
                  <div className="vpm-panel-title">本卷细纲</div>
                  <div className="vpm-panel-sub">
                    {outlineCoverageText}
                    {!nextOutlineBatchInfo.isComplete && nextOutlineBatchInfo.rangeLabel && (
                      <span style={{ marginLeft: 8, color: '#6366f1', fontWeight: 500 }}>
                        · 下次规划 {nextOutlineBatchInfo.rangeLabel}（共 {nextOutlineBatchInfo.count} 章）
                      </span>
                    )}
                  </div>
                </div>
                <div className="vpm-panel-actions">
                  <div className="vpm-panel-main-actions">
                    <div className="vpm-batch-input">
                      <Tooltip title="单次批量规划的章节数（建议 5 章，保持剧情节奏与伏笔连续）">
                        <span style={{ cursor: 'help' }}>单批</span>
                      </Tooltip>
                      <InputNumber
                        min={5}
                        max={15}
                        value={outlineBatchSize}
                        onChange={(val) => {
                          if (typeof val === 'number' && Number.isFinite(val)) {
                            setOutlineBatchSize(Math.min(15, Math.max(5, val)))
                          }
                        }}
                        size="small"
                      />
                    </div>
                    <Tooltip
                      title={
                        nextOutlineBatchInfo.isComplete
                          ? '本卷所有章节细纲均已生成完毕。若需修改特定章节，可使用右侧“重新生成”。'
                          : `点击规划 ${nextOutlineBatchInfo.rangeLabel}（共 ${nextOutlineBatchInfo.count} 章）细纲，自动承接伏笔与人物账本`
                      }
                    >
                      <Button
                        type="primary"
                        onClick={openOutlineGenerateModal}
                        loading={isGeneratingOutline}
                        disabled={nextOutlineBatchInfo.isComplete || outlineDeletingId !== null || isRegenerating}
                      >
                        {isGeneratingOutline ? '正在生成细纲...' : nextOutlineBatchInfo.buttonLabel}
                      </Button>
                    </Tooltip>
                    {sortedOutlineList.length > 0 && (
                      <Button
                        onClick={() => {
                          const last = outlineReminderInfo?.lastOutlineChapterInVolume || sortedOutlineList.length
                          const from = Math.max(1, last - 7)
                          setRegenFrom(from)
                          setRegenTo(last)
                          setRegenModalVisible(true)
                        }}
                        disabled={isGeneratingOutline || isRegenerating || outlineDeletingId !== null}
                      >
                        重新生成
                      </Button>
                    )}
                  </div>
                  <div className="vpm-panel-icon-actions">
                    <Tooltip title="刷新本卷细纲">
                      <Button
                        aria-label="刷新本卷细纲"
                        className="vpm-panel-refresh-btn"
                        icon={<ReloadOutlined spin={planningOutlinesLoading} />}
                        onClick={() => refreshPlanningOutlines()}
                        disabled={planningOutlinesLoading || isGeneratingOutline}
                      />
                    </Tooltip>
                  </div>
                </div>
              </div>


              <div className="vpm-panel-content">
                {isGeneratingOutline && (
                  <div className="vpm-progress">
                    <div className="vpm-progress-text">
                      {outlineGenerateProgress || '细纲生成中...'}
                    </div>
                    <Progress percent={outlineGeneratePercent} size="small" />
                  </div>
                )}

                {planningOutlinesLoading ? (
                  <div className="vpm-loading">
                    <Spin size="large" />
                    <div>加载细纲中...</div>
                  </div>
                ) : sortedOutlineList.length > 0 ? (
                  <div className="vpm-outline-list">
                    {sortedOutlineList.map((item) => {
                      const chapterLabel = item.globalChapterNumber ?? item.chapterInVolume ?? '-'
                      const summaryText = buildOutlineSummary(item)
                      const chapterIsWritten = isOutlineChapterWritten(Number(item.globalChapterNumber ?? chapterLabel))
                      return (
                        <div className="vpm-list-item" key={item.id}>
                          <div className="vpm-li-left">
                            <div className="vpm-outline-index" aria-label={`第 ${chapterLabel} 章`}>
                              {chapterLabel}
                            </div>
                          </div>
                          <div className="vpm-li-main">
                            <div className="vpm-li-title-row">
                              <div className="vpm-li-title">第 {chapterLabel} 章</div>
                              {item.emotionalTone && (
                                <span className="vpm-outline-tag" title={item.emotionalTone}>
                                  {item.emotionalTone}
                                </span>
                              )}
                              {item.status && (
                                <span className="vpm-outline-status" title={item.status}>
                                  {item.status}
                                </span>
                              )}
                            </div>
                            <div className="vpm-li-sub" title={summaryText}>
                              {summaryText}
                            </div>
                          </div>
                          <div className="vpm-li-actions">
                            <button
                              className="vpm-link-btn"
                              onClick={() => handleOpenPlanningOutlineDetail(item)}
                            >
                              查看
                            </button>
                            <button
                              className="vpm-link-btn vpm-link-btn-danger"
                              aria-label={`删除第 ${chapterLabel} 章细纲`}
                              onClick={() => handleDeletePlanningOutline(item)}
                              disabled={chapterIsWritten || outlineDeletingId !== null || isGeneratingOutline || isRegenerating}
                              title={chapterIsWritten
                                ? '该章已有正文；如需调整章纲，请使用“重新生成”'
                                : '删除这条未写章节的细纲；后续批次会补齐该缺口'}
                            >
                              <DeleteOutlined />
                              {outlineDeletingId === Number(item.id) ? '删除中...' : '删除'}
                            </button>
                          </div>
                        </div>
                      )
                    })}
                  </div>
                ) : (
                  <div className="vpm-empty">
                    <div className="vpm-empty-title">暂无细纲</div>
                    <div className="vpm-empty-desc">建议先生成人设，再按批次生成细纲（默认每批 5 章，步调紧凑保持连贯）。</div>
                    <div style={{ marginTop: 14 }}>
                      <Button
                        type="primary"
                        onClick={openOutlineGenerateModal}
                        loading={isGeneratingOutline}
                      >
                        {nextOutlineBatchInfo.buttonLabel}
                      </Button>
                    </div>
                  </div>
                )}
              </div>
            </div>
          </div>
        </div>
      </Modal>
  )
}
