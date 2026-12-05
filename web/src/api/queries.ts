import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { api } from './client'
import type { Genre, Spot, SpotDetail } from './types'

export function useGenres() {
  return useQuery({
    queryKey: ['genres'],
    queryFn: ({ signal }) => api.get<{ genres: Genre[] }>('/genres', { signal }).then(r => r.data.genres ?? []),
    staleTime: Infinity, // only changes when the backend re-clusters
  })
}

// genreName turns a genre slug into its display name.
export function useGenreName() {
  const { data: genres = [] } = useGenres()
  return (slug: string) => genres.find(g => g.slug === slug)?.name ?? slug
}

export interface SpotsParams {
  bbox: string | null // minLon,minLat,maxLon,maxLat
  minPhotographers: number
  genre: string
}

export function useSpots({ bbox, minPhotographers, genre }: SpotsParams) {
  return useQuery<Spot[]>({
    queryKey: ['spots', bbox, minPhotographers, genre],
    queryFn: ({ signal }) =>
      api
        .get<{ spots: Spot[] }>('/spots', {
          params: { bbox, limit: 400, min_photographers: minPhotographers, genre },
          signal,
        })
        .then(r => r.data.spots ?? []),
    enabled: bbox != null,
    placeholderData: keepPreviousData, // keep markers while the next view loads
  })
}

export function useSpot(id: number | null, genre: string) {
  return useQuery({
    queryKey: ['spot', id, genre],
    queryFn: ({ signal }) =>
      api.get<SpotDetail>(`/spots/${id}`, { params: { genre }, signal }).then(r => r.data),
    enabled: id != null,
  })
}
