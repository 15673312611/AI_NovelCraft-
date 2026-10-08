import api from './api'
import { withAIConfig } from '../utils/aiRequest'

export interface VolumeCharacterProfile {
  id?: number
  novelId?: number
  volumeId?: number
  volumeNumber?: number
  characterName?: string
  name?: string
  summary?: string
  description?: string
  currentPersona?: string
  coreMotivation?: string
  stanceRelationships?: string
  unfinishedGoals?: string
  behaviorBottomLine?: string
  rawProfile?: string
  createdAt?: string
  updatedAt?: string
}

export const getVolumeCharacterProfiles = async (
  volumeId: number
): Promise<{ volumeId: number; count: number; profiles: VolumeCharacterProfile[] }> => {
  const res: any = await api.get(`/volumes/${volumeId}/character-profiles?_=${Date.now()}`)
  if (res && typeof res === 'object' && Array.isArray(res.profiles)) {
    return {
      volumeId: Number(res.volumeId ?? volumeId),
      count: Number(res.count ?? res.profiles.length ?? 0),
      profiles: res.profiles as VolumeCharacterProfile[],
    }
  }
  if (Array.isArray(res)) {
    return {
      volumeId,
      count: res.length,
      profiles: res as VolumeCharacterProfile[],
    }
  }
  return { volumeId, count: 0, profiles: [] }
}

export const syncVolumeCharacterProfiles = async (
  volumeId: number
): Promise<{ volumeId: number; count: number; profiles: VolumeCharacterProfile[] }> => {
  const res: any = await api.post(`/volumes/${volumeId}/character-profiles/sync`)
  if (res && typeof res === 'object' && Array.isArray(res.profiles)) {
    return {
      volumeId: Number(res.volumeId ?? volumeId),
      count: Number(res.count ?? res.profiles.length ?? 0),
      profiles: res.profiles as VolumeCharacterProfile[],
    }
  }
  return { volumeId, count: 0, profiles: [] }
}

export const generateVolumeCharacterProfiles = async (
  volumeId: number,
  model?: string,
  userRequirement?: string,
  options?: {
    appendOnly?: boolean
    appendCount?: number
    existingProfiles?: string
  }
): Promise<{ volumeId: number; count: number; profiles: VolumeCharacterProfile[] }> => {
  const body: Record<string, any> = {}
  const trimmedRequirement = userRequirement?.trim()
  if (trimmedRequirement) {
    body.userRequirement = trimmedRequirement
  }
  if (options?.appendOnly) {
    body.appendOnly = true
  }
  if (options?.appendCount) {
    body.appendCount = Math.min(8, Math.max(1, Math.round(options.appendCount)))
  }
  if (options?.existingProfiles?.trim()) {
    body.existingProfiles = options.existingProfiles.trim()
  }

  const requestBody = withAIConfig(body, { model })
  const res: any = await api.post(
    `/volumes/${volumeId}/character-profiles/generate`,
    requestBody
  )

  if (res && typeof res === 'object' && Array.isArray(res.profiles)) {
    return {
      volumeId: Number(res.volumeId ?? volumeId),
      count: Number(res.count ?? res.profiles.length ?? 0),
      profiles: res.profiles as VolumeCharacterProfile[],
    }
  }

  return { volumeId, count: 0, profiles: [] }
}

export const updateVolumeCharacterProfile = async (
  profileId: number,
  payload: Partial<VolumeCharacterProfile>
): Promise<VolumeCharacterProfile> => {
  const res: any = await api.put(`/volumes/character-profiles/${profileId}`, payload)
  return res as VolumeCharacterProfile
}

export const createVolumeCharacterProfile = async (
  volumeId: number,
  payload: Partial<VolumeCharacterProfile>
): Promise<VolumeCharacterProfile> => {
  const res: any = await api.post(`/volumes/${volumeId}/character-profiles`, payload)
  return res as VolumeCharacterProfile
}

export const deleteVolumeCharacterProfile = async (profileId: number): Promise<void> => {
  await api.delete(`/volumes/character-profiles/${profileId}`)
}
