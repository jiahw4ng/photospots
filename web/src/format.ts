import type { Spot } from './api/types'

export const spotLabel = (s: Pick<Spot, 'id' | 'label'>) => s.label || `Spot #${s.id}`

export const fmtTime = (iso: string) =>
  new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
