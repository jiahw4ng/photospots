import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { api } from './client'
import type { Genre, Spot, SpotDetail, SpotNode } from './types'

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

// Zooms that have map clusters; mirrors MinNodeZoom and MaxNodeZoom in internal/spots.
// Closer in than MAX_NODE_ZOOM, the map draws spots.
export const MIN_NODE_ZOOM = 10
export const MAX_NODE_ZOOM = 16

export interface NodesParams extends SpotsParams {
  zoom: number
}

// useNodes fetches the map clusters in view; it is idle when zoomed in past them.
export function useNodes({ bbox, zoom, minPhotographers, genre }: NodesParams) {
  return useQuery<SpotNode[]>({
    queryKey: ['nodes', bbox, zoom, minPhotographers, genre],
    queryFn: ({ signal }) =>
      api
        .get<{ nodes: SpotNode[] }>('/nodes', {
          params: { bbox, zoom, min_photographers: minPhotographers, genre },
          signal,
        })
        .then(r => r.data.nodes ?? []),
    enabled: bbox != null && zoom <= MAX_NODE_ZOOM,
    placeholderData: keepPreviousData, // keep bubbles while the next view loads
  })
}

export function useSpot(id: number | null, genre: string) {
  return useQuery({
    queryKey: ['spot', id, genre],
    queryFn: ({ signal }) => api.get<SpotDetail>(`/spots/${id}`, { params: { genre }, signal }).then(r => r.data),
    enabled: id != null,
  })
}
