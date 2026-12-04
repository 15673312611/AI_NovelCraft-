import { normalizeVolumeCharacterProfile, getVolumeProfileDetailFields } from '@/features/writing-studio/planningViewData'

import React from 'react'

import { Modal, Button } from 'antd'

import { type VolumeCharacterProfile } from '@/services/volumeCharacterProfileService'

interface ProfileDetailModalProps {
  profileDetailVisible: boolean
  setProfileDetailVisible: React.Dispatch<React.SetStateAction<boolean>>
  setDetailProfile: React.Dispatch<React.SetStateAction<VolumeCharacterProfile | null>>
  setEditingProfile: React.Dispatch<React.SetStateAction<VolumeCharacterProfile | null>>
  VOLUME_PLANNING_DETAIL_MODAL_Z_INDEX: number
  detailProfile: VolumeCharacterProfile | null
  editingProfile: VolumeCharacterProfile | null
  profileSaving: boolean
  handleSaveDetailProfile: () => Promise<void>
}

export default function ProfileDetailModal({
  profileDetailVisible,
  setProfileDetailVisible,
  setDetailProfile,
  setEditingProfile,
  VOLUME_PLANNING_DETAIL_MODAL_Z_INDEX,
  detailProfile,
  editingProfile,
  profileSaving,
  handleSaveDetailProfile
}: ProfileDetailModalProps) {
  return (
    <Modal
        title={null}
        open={profileDetailVisible}
        onCancel={() => {
          setProfileDetailVisible(false)
          setDetailProfile(null)
          setEditingProfile(null)
        }}
        footer={null}
        width={1000}
        centered
        destroyOnClose
        className="volume-planning-modal vpm-detail-modal profile-detail-dialog"
        zIndex={VOLUME_PLANNING_DETAIL_MODAL_Z_INDEX}
        styles={{
          content: { padding: 0, borderRadius: '20px', overflow: 'hidden' },
          body: { padding: 0, maxHeight: '82vh', overflow: 'hidden' },
        }}
      >
        {detailProfile
          ? (() => {
              const profile = normalizeVolumeCharacterProfile(detailProfile)
              const profileDraft = editingProfile ?? profile
              const isCreatingProfile = !profile.id
              return (
                <div className="vpm-detail">
                  <div className="vpm-detail-header vpm-detail-header-space">
                    <div className="vpm-detail-title">
                      {isCreatingProfile ? '新增角色' : (profile.name || profile.characterName || '未命名角色')}
                    </div>
                    <div className="vpm-detail-actions">
                      {editingProfile ? (
                        <>
                          <Button
                            size="small"
                            onClick={() => {
                              if (isCreatingProfile) {
                                setProfileDetailVisible(false)
                                setDetailProfile(null)
                              }
                              setEditingProfile(null)
                            }}
                          >
                            取消
                          </Button>
                          <Button size="small" type="primary" loading={profileSaving} onClick={handleSaveDetailProfile}>
                            {isCreatingProfile ? '创建' : '保存'}
                          </Button>
                        </>
                      ) : (
                        <>
                          <Button size="small" onClick={() => setEditingProfile({ ...profile })}>编辑</Button>
                        </>
                      )}
                    </div>
                  </div>

                  <div className="vpm-profile-detail-content">
                    {isCreatingProfile && (
                      <div className="vpm-detail-block">
                        <div className="vpm-detail-key">角色名</div>
                        <textarea
                          className="vpm-edit-textarea"
                          value={typeof (profileDraft.name ?? profileDraft.characterName) === 'string' ? String(profileDraft.name ?? profileDraft.characterName) : ''}
                          onChange={(e) =>
                            setEditingProfile((prev) =>
                              prev ? { ...prev, name: e.target.value, characterName: e.target.value } : prev
                            )
                          }
                          rows={2}
                          placeholder="请输入角色名称"
                        />
                      </div>
                    )}
                    {getVolumeProfileDetailFields(profileDraft).map((field) => (
                      <div className="vpm-detail-block" key={field.key}>
                        <div className="vpm-detail-key">{field.label}</div>
                        {editingProfile ? (
                          <textarea
                            className="vpm-edit-textarea"
                            value={typeof profileDraft[field.key] === 'string' ? profileDraft[field.key] ?? '' : ''}
                            onChange={(e) =>
                              setEditingProfile((prev) =>
                                prev ? { ...prev, [field.key]: e.target.value } : prev
                              )
                            }
                            rows={8}
                          />
                        ) : (
                          <div className="vpm-detail-value prewrap">{field.value || '暂无'}</div>
                        )}
                      </div>
                    ))}
                  </div>
                </div>
              )
            })()
          : null}
      </Modal>
  )
}
