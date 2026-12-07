import type { Spot } from './api/types'

export const spotLabel = (s: Pick<Spot, 'id' | 'label'>) => s.label || `Spot #${s.id}`

// fmtTime shows a time as the clock reads in timeZone (the spot's, from the
// API), so a viewer abroad sees local times there rather than their own.
export const fmtTime = (iso: string, timeZone: string) =>
  new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', timeZone })
