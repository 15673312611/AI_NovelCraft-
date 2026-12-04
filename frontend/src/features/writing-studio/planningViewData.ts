import type { VolumeChapterOutline } from '@/services/volumeChapterOutlineService'
import type { VolumeCharacterProfile } from '@/services/volumeCharacterProfileService'

export type VolumeProfileEditableKey = 'description'

export const VOLUME_PROFILE_EDITABLE_FIELDS: Array<{ key: VolumeProfileEditableKey; label: string }> = [
  { key: 'description', label: '角色档案' },
]

export const formatKeyPlotPointsText = (raw: unknown): string => {
    if (raw == null) return ''
    const extractFromObject = (obj: any): string => {
      if (!obj || typeof obj !== 'object') return ''
      const content = typeof obj.content === 'string' ? obj.content.trim() : ''
      if (content) return content
      const direction = typeof obj.direction === 'string' ? obj.direction.trim() : ''
      if (direction) return direction
      const hardConstraints = obj.hard_constraints ?? obj.hardConstraints
      if (Array.isArray(hardConstraints)) {
        const joined = hardConstraints
          .map((item: any) => String(item ?? '').trim())
          .filter(Boolean)
          .join('\n')
        if (joined) return joined
      }
      const sceneBeats = obj.scene_beats ?? obj.sceneBeats
      if (Array.isArray(sceneBeats)) {
        const joined = sceneBeats
          .map((item: any) => String(item ?? '').trim())
          .filter(Boolean)
          .join('\n')
        if (joined) return joined
      }
      const hook = typeof obj.hook === 'string' ? obj.hook.trim() : ''
      if (hook) return hook
      return ''
    }
    if (Array.isArray(raw)) {
      return raw
        .map((item) => String(item ?? '').trim())
        .filter(Boolean)
        .join('\n')
    }
    if (typeof raw === 'string') {
      const trimmed = raw.trim()
      if (!trimmed) return ''
      try {
        const parsed = JSON.parse(trimmed)
        if (Array.isArray(parsed)) {
          return parsed
            .map((item) => String(item ?? '').trim())
            .filter(Boolean)
            .join('\n')
        }
        if (typeof parsed === 'string') {
          const inner = parsed.trim()
          if (inner.startsWith('[') || inner.startsWith('{')) {
            try {
              const innerParsed = JSON.parse(inner)
              if (Array.isArray(innerParsed)) {
                return innerParsed
                  .map((item) => String(item ?? '').trim())
                  .filter(Boolean)
                  .join('\n')
              }
              if (typeof innerParsed === 'string') {
                return innerParsed
              }
              if (innerParsed && typeof innerParsed === 'object') {
                return extractFromObject(innerParsed)
              }
            } catch (innerError) {
              return parsed
            }
          }
          return parsed
        }
        if (parsed && typeof parsed === 'object') {
          return extractFromObject(parsed)
        }
      } catch (error) {
        return trimmed
      }
      return trimmed
    }
    if (typeof raw === 'object') {
      const extracted = extractFromObject(raw as any)
      return extracted || ''
    }
    return String(raw)
  }

export const formatForeshadowDetailText = (raw: unknown): string => {
    if (raw == null) return ''
    
    // 处理对象类型，提取 content 字段
    if (typeof raw === 'object' && raw !== null) {
      const obj = raw as any
      if (obj.content) {
        return String(obj.content)
      }
      // 如果没有 content 字段，返回完整 JSON
      try {
        return JSON.stringify(raw, null, 2)
      } catch (error) {
        return String(raw)
      }
    }
    
    // 处理字符串类型
    if (typeof raw === 'string') {
      const trimmed = raw.trim()
      if (!trimmed) return ''
      
      try {
        const parsed = JSON.parse(trimmed)
        
        // 如果解析后是对象，尝试提取 content
        if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
          if (parsed.content) {
            return String(parsed.content)
          }
          // 没有 content，返回完整 JSON
          return JSON.stringify(parsed, null, 2)
        }
        
        // 处理双重编码的情况
        if (typeof parsed === 'string') {
          const inner = parsed.trim()
          if (inner.startsWith('[') || inner.startsWith('{')) {
            try {
              const innerParsed = JSON.parse(inner)
              if (innerParsed && typeof innerParsed === 'object' && !Array.isArray(innerParsed)) {
                if (innerParsed.content) {
                  return String(innerParsed.content)
                }
                return JSON.stringify(innerParsed, null, 2)
              }
              if (typeof innerParsed === 'string') {
                return innerParsed
              }
              return JSON.stringify(innerParsed, null, 2)
            } catch (innerError) {
              return parsed
            }
          }
          return parsed
        }
        
        // 其他类型直接转字符串
        return String(parsed)
      } catch (error) {
        // JSON 解析失败，直接返回原文本
        return trimmed
      }
    }
    
    return String(raw)
  }

export const getOutlinePreview = (outline: VolumeChapterOutline): string => {
    const text = outline.direction || formatKeyPlotPointsText(outline.keyPlotPoints) || ''
    const flattened = text.replace(/\s+/g, ' ').trim()
    if (!flattened) return ''
    return flattened.length > 50 ? `${flattened.slice(0, 50)}...` : flattened
  }

export const normalizeVolumeCharacterProfile = (profile: VolumeCharacterProfile): VolumeCharacterProfile => {
    const raw = (profile.rawProfile || '').trim()

    const firstNonEmpty = (...candidates: any[]): string | undefined => {
      for (const item of candidates) {
        if (item === null || item === undefined) continue
        const text = String(item).trim()
        if (text.length > 0) return text
      }
      return undefined
    }

    const extractJsonObjectText = (text: string): string | null => {
      const start = text.indexOf('{')
      const end = text.lastIndexOf('}')
      if (start >= 0 && end > start) return text.slice(start, end + 1)
      return null
    }

    const readRawObject = (text: string): Record<string, any> | null => {
      const trimmed = text.trim()
      if (!trimmed) return null

      const attempts = [trimmed]
      const extracted = extractJsonObjectText(trimmed)
      if (extracted && extracted !== trimmed) attempts.unshift(extracted)

      for (const candidate of attempts) {
        const looksJson =
          candidate.startsWith('{') ||
          candidate.startsWith('[') ||
          candidate.startsWith('"') ||
          candidate.startsWith('`')
        if (!looksJson) continue

        let normalized = candidate
        if (normalized.startsWith('```')) {
          normalized = normalized.replace(/^```[a-zA-Z]*\s*/m, '').replace(/```$/m, '').trim()
        }

        try {
          const parsed = JSON.parse(normalized)
          if (parsed && typeof parsed === 'object') {
            if (Array.isArray(parsed)) {
              const first = parsed.find((item) => item && typeof item === 'object' && !Array.isArray(item))
              return first ? (first as Record<string, any>) : null
            }
            return parsed as Record<string, any>
          }
          if (typeof parsed === 'string') {
            try {
              const parsed2 = JSON.parse(parsed)
              if (parsed2 && typeof parsed2 === 'object' && !Array.isArray(parsed2)) {
                return parsed2 as Record<string, any>
              }
            } catch {
              // ignore
            }
          }
        } catch {
          // ignore and continue
        }
      }

      return null
    }

    const rawObj = raw ? readRawObject(raw) : null

    const getFromRaw = (...keys: string[]): string | undefined => {
      if (!rawObj) return undefined
      for (const key of keys) {
        if (!key) continue
        const value = (rawObj as any)[key]
        const text = value === null || value === undefined ? '' : String(value).trim()
        if (text.length > 0) return text
      }
      return undefined
    }

    const normalized: VolumeCharacterProfile = { ...profile }
    normalized.name = firstNonEmpty(profile.name, profile.characterName)
    normalized.summary = firstNonEmpty(profile.summary, getFromRaw('summary', '摘要'))
    normalized.description = firstNonEmpty(profile.description, getFromRaw('description', '描述'))
    normalized.characterName = firstNonEmpty(
      profile.characterName,
      profile.name,
      getFromRaw('character_name', 'characterName', '人物', '角色名', '角色名称', '姓名', 'name')
    )
    normalized.currentPersona = firstNonEmpty(
      profile.currentPersona,
      getFromRaw('current_persona', 'currentPersona', '当前人设', '人设', 'persona')
    )
    normalized.coreMotivation = firstNonEmpty(
      profile.coreMotivation,
      getFromRaw('core_motivation', 'coreMotivation', '核心动机', '动机', 'motivation')
    )
    normalized.stanceRelationships = firstNonEmpty(
      profile.stanceRelationships,
      getFromRaw('stance_relationships', 'stanceRelationships', '立场关系', '关系', 'stance')
    )
    normalized.unfinishedGoals = firstNonEmpty(
      profile.unfinishedGoals,
      getFromRaw('unfinished_goals', 'unfinishedGoals', '未竟目标', '未完成目标', '目标', 'goals')
    )
    normalized.behaviorBottomLine = firstNonEmpty(
      profile.behaviorBottomLine,
      getFromRaw('behavior_bottom_line', 'behaviorBottomLine', '行为底线', '底线', '原则', 'bottom_line')
    )

    return normalized
  }

export const getProfileInitial = (name?: string) => {
    const trimmed = (name || '').trim()
    if (!trimmed) return '角'
    return trimmed.slice(0, 1).toUpperCase()
  }

export const buildProfileSummary = (profile: VolumeCharacterProfile) => {
    // 新版角色档案优先用一句话摘要；旧数据回退到描述开头
    const text = String(profile.summary || profile.description || '').replace(/\s+/g, ' ').trim()
    if (!text) return '暂无摘要'
    return text.length > 70 ? `${text.slice(0, 70)}...` : text
  }

export const getVolumeProfileDetailFields = (
    profile: VolumeCharacterProfile
  ): Array<{ key: VolumeProfileEditableKey; label: string; value?: string }> =>
    VOLUME_PROFILE_EDITABLE_FIELDS.map((field) => ({
      key: field.key,
      label: field.label,
      value: profile[field.key] ? String(profile[field.key]) : undefined,
    }))

export const buildOutlineSummary = (outline: VolumeChapterOutline) => {
    const text = outline.direction || formatKeyPlotPointsText(outline.keyPlotPoints) || ''
    const flattened = text.replace(/\s+/g, ' ').trim()
    if (!flattened) return '暂无细纲摘要'
    return flattened.length > 100 ? `${flattened.slice(0, 100)}...` : flattened
  }

export const mapOutlineToEditingForm = (
    outline: VolumeChapterOutline,
    fallbackChapterNumber?: number
  ) => {
    console.log('🔄 映射章纲数据，原始伏笔字段:', {
      foreshadowAction: outline.foreshadowAction,
      foreshadowDetail: outline.foreshadowDetail
    })
    
    const keyPlotPointsText = formatKeyPlotPointsText(outline.keyPlotPoints)
    const directionText = (outline.direction || '').trim() || keyPlotPointsText || ''
    const foreshadowDetailText = formatForeshadowDetailText(outline.foreshadowDetail)
    const mapped = {
      outlineId: outline.id,
      globalChapterNumber: outline.globalChapterNumber ?? fallbackChapterNumber,
      chapterInVolume: outline.chapterInVolume ?? undefined,
      volumeNumber: outline.volumeNumber ?? undefined,
      direction: directionText,
      foreshadowAction: outline.foreshadowAction || 'NONE',
      foreshadowDetail: foreshadowDetailText,
      status: outline.status || undefined,
      // 兼容字段：旧数据可能把整坨 JSON 塞在 keyPlotPoints；现在统一用 direction 存纯文本细纲
      keyPlotPoints: undefined,
      emotionalTone: outline.emotionalTone || '',
      subplot: outline.subplot || '',
      antagonism: outline.antagonism || '',
    }
    
    console.log('✅ 映射后的伏笔字段:', {
      foreshadowAction: mapped.foreshadowAction,
      foreshadowDetail: mapped.foreshadowDetail
    })
    
    return mapped
  }
