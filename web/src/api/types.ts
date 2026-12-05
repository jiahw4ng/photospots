// Mirrors the JSON views in internal/api/model.go.

export interface Spot {
  id: number
  lat: number
  lon: number
  radius_m: number
  photo_count: number
  photographer_count: number
  score: number
  label: string
  cover_thumb: string
  hour_histogram: number[] // 24 buckets, local hour
  month_histogram: number[] // 12 buckets
  genres: string[] // slugs, most common first
  distance_m?: number
}

export interface Photo {
  title: string
  photographer: string
  thumb_url: string
  page_url: string
  license: string
  source: string
  taken_local?: string
  quality: number | null
  genres: string[]
}

export interface Genre {
  slug: string
  name: string
  hidden_by_default: boolean
  spots: number
}

export interface TimeWindow {
  start: string
  end: string
}

export interface SunDay {
  date: string
  sunrise: string
  sunset: string
  morning_blue_hour: TimeWindow
  morning_golden_hour: TimeWindow
  evening_golden_hour: TimeWindow
  evening_blue_hour: TimeWindow
}

export interface SpotDetail {
  spot: Spot
  photos: Photo[]
  sun: SunDay
}
