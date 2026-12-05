import type { LatLngBounds, Map as LeafletMap } from 'leaflet'
import { useEffect } from 'react'
import { CircleMarker, MapContainer, TileLayer, Tooltip, useMap, useMapEvents } from 'react-leaflet'
import type { Spot } from '../api/types'
import { spotLabel } from '../format'

interface Props {
  spots: Spot[]
  onBoundsChange: (bbox: string) => void
  onSelect: (id: number) => void
  onMapReady: (map: LeafletMap) => void
}

// minLon,minLat,maxLon,maxLat rounded so small jitter doesn't make a new query.
const toBBox = (b: LatLngBounds) =>
  [b.getWest(), b.getSouth(), b.getEast(), b.getNorth()].map(n => n.toFixed(5)).join(',')

function MapEvents({ onBoundsChange, onMapReady }: Pick<Props, 'onBoundsChange' | 'onMapReady'>) {
  const map = useMap()
  useMapEvents({ moveend: () => onBoundsChange(toBBox(map.getBounds())) })
  useEffect(() => {
    onMapReady(map)
    onBoundsChange(toBBox(map.getBounds()))
  }, [map, onBoundsChange, onMapReady])
  return null
}

export default function SpotMap({ spots, onBoundsChange, onSelect, onMapReady }: Props) {
  const maxScore = Math.max(1, ...spots.map(s => s.score))
  return (
    <MapContainer center={[1.3, 103.83]} zoom={12} preferCanvas style={{ height: '100%', width: '100%' }}>
      <TileLayer
        url="https://tile.openstreetmap.org/{z}/{x}/{y}.png"
        maxZoom={19}
        attribution="&copy; OpenStreetMap contributors"
      />
      <MapEvents onBoundsChange={onBoundsChange} onMapReady={onMapReady} />
      {spots.map(s => (
        <CircleMarker
          key={s.id}
          center={[s.lat, s.lon]}
          radius={4 + 10 * (s.score / maxScore)}
          pathOptions={{ weight: 1, color: '#7a2f0c', fillColor: '#f08a4b', fillOpacity: 0.75 }}
          eventHandlers={{ click: () => onSelect(s.id) }}
        >
          <Tooltip>
            {spotLabel(s)} · {s.photographer_count} photographers
          </Tooltip>
        </CircleMarker>
      ))}
    </MapContainer>
  )
}
