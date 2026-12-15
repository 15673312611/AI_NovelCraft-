import { useEffect, useState } from 'react'
import { creditService, type AIModel } from '@/services/creditService'

const PREF_MODEL_KEY = 'zp_preferred_model_v2'

let cachedModels: AIModel[] | null = null
let pendingPromise: Promise<AIModel[]> | null = null

export function useDissectionModels() {
  const [models, setModels] = useState<AIModel[]>(cachedModels ?? [])
  const [preferredModel, setPreferredModelState] = useState<string>(() => {
    try {
      return localStorage.getItem(PREF_MODEL_KEY) || ''
    } catch {
      return ''
    }
  })

  useEffect(() => {
    if (cachedModels) return
    if (!pendingPromise) {
      pendingPromise = creditService
        .getAvailableModels()
        .then(list => {
          cachedModels = list.filter(m => m.available !== false)
          return cachedModels
        })
        .catch(() => [])
    }
    void pendingPromise.then(list => setModels(list))
  }, [])

  const setPreferredModel = (val: string) => {
    setPreferredModelState(val)
    try {
      if (val) localStorage.setItem(PREF_MODEL_KEY, val)
      else localStorage.removeItem(PREF_MODEL_KEY)
    } catch {
      // ignore
    }
  }

  return { models, preferredModel, setPreferredModel }
}
