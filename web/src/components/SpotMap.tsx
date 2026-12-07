import { divIcon, latLngBounds, type DivIcon, type LatLngBounds, type Map as LeafletMap } from 'leaflet'
import { useEffect } from 'react'
import { CircleMarker, MapContainer, Marker, TileLayer, Tooltip, useMap, useMapEvents } from 'react-leaflet'
import { MIN_NODE_ZOOM } from '../api/queries'
import type { Spot, SpotNode } from '../api/types'
import { spotLabel } from '../format'

export interface MapView {
  bbox: string // minLon,minLat,maxLon,maxLat
  zoom: number
}

interface Props {
  spots: Spot[]
  nodes: SpotNode[] | null // map clusters; null when zoomed in past them, to draw spots instead
  onViewChange: (view: MapView) => void
  onSelect: (id: number) => void
  onMapReady: (map: LeafletMap) => void
}

const spotStyle = { weight: 1, color: '#7a2f0c', fillColor: '#f08a4b', fillOpacity: 0.75 }

// minLon,minLat,maxLon,maxLat rounded so small jitter doesn't make a new query.
const toBBox = (b: LatLngBounds) =>
  [b.getWest(), b.getSouth(), b.getEast(), b.getNorth()].map(n => n.toFixed(5)).join(',')

function MapEvents({ onViewChange, onMapReady }: Pick<Props, 'onViewChange' | 'onMapReady'>) {
  const map = useMap()
  useMapEvents({ moveend: () => onViewChange({ bbox: toBBox(map.getBounds()), zoom: map.getZoom() }) })
  useEffect(() => {
    onMapReady(map)
    onViewChange({ bbox: toBBox(map.getBounds()), zoom: map.getZoom() })
  }, [map, onViewChange, onMapReady])
  return null
}

// Cluster bubbles grow with the log of their photographers, so a busy
// area stands out without covering the map. Icons are cached because
// react-leaflet rebuilds a marker's DOM whenever its icon changes.
const clusterIcons = new Map<string, DivIcon>()
function clusterIcon(spotCount: number, photographers: number): DivIcon {
  const size = Math.round(26 + 8 * Math.log10(Math.max(1, photographers)))
  const key = `${spotCount}/${size}`
  let icon = clusterIcons.get(key)
  if (!icon) {
    icon = divIcon({
      className: '', // not leaflet-div-icon, which adds a white box
      iconSize: [size, size],
      html: `<div style="width:100%;height:100%;box-sizing:border-box;border-radius:50%;
        display:flex;align-items:center;justify-content:center;
        background:rgba(240,138,75,0.85);border:2px solid #7a2f0c;
        color:#3d1606;font:600 12px/1 system-ui,sans-serif">${spotCount}</div>`,
    })
    clusterIcons.set(key, icon)
  }
  return icon
}

// zoomInto fits a cluster's spots in view, zooming in at least one level
// so the cluster always splits or opens up.
function zoomInto(map: LeafletMap, n: SpotNode) {
  const [west, south, east, north] = n.bounds
  const bounds = latLngBounds([south, west], [north, east])
  const zoom = Math.max(map.getBoundsZoom(bounds.pad(0.3)), map.getZoom() + 1)
  map.flyTo(bounds.getCenter(), Math.min(zoom, map.getMaxZoom()), { duration: 0.5 })
}

function NodeMarkers({ nodes, onSelect }: { nodes: SpotNode[]; onSelect: (id: number) => void }) {
  const map = useMap()
  const maxSingle = Math.max(1, ...nodes.filter(n => n.spot_count === 1).map(n => n.photographers))
  return nodes.map(n => {
    const label = spotLabel({ id: n.top_spot_id, label: n.top_label })
    if (n.spot_count === 1) {
      return (
        <CircleMarker
          key={n.id}
          center={[n.lat, n.lon]}
          radius={4 + 10 * (n.photographers / maxSingle)}
          pathOptions={spotStyle}
          eventHandlers={{ click: () => onSelect(n.top_spot_id) }}
        >
          <Tooltip>
            {label} · {n.photographers} photographers
          </Tooltip>
        </CircleMarker>
      )
    }
    return (
      <Marker
        key={n.id}
        position={[n.lat, n.lon]}
        icon={clusterIcon(n.spot_count, n.photographers)}
        eventHandlers={{ click: () => zoomInto(map, n) }}
      >
        <Tooltip>
          {label} + {n.spot_count - 1} more · {n.photographers} photographers
        </Tooltip>
      </Marker>
    )
  })
}

export default function SpotMap({ spots, nodes, onViewChange, onSelect, onMapReady }: Props) {
  const maxScore = Math.max(1, ...spots.map(s => s.score))
  return (
    <MapContainer
      center={[1.3, 103.83]}
      zoom={12}
      minZoom={MIN_NODE_ZOOM}
      preferCanvas
      style={{ height: '100%', width: '100%' }}
    >
      <TileLayer
        url="https://tile.openstreetmap.org/{z}/{x}/{y}.png"
        maxZoom={19}
        attribution="&copy; OpenStreetMap contributors"
      />
      <MapEvents onViewChange={onViewChange} onMapReady={onMapReady} />
      {nodes ? (
        <NodeMarkers nodes={nodes} onSelect={onSelect} />
      ) : (
        spots.map(s => (
          <CircleMarker
            key={s.id}
            center={[s.lat, s.lon]}
            radius={4 + 10 * (s.score / maxScore)}
            pathOptions={spotStyle}
            eventHandlers={{ click: () => onSelect(s.id) }}
          >
            <Tooltip>
              {spotLabel(s)} · {s.photographer_count} photographers
            </Tooltip>
          </CircleMarker>
        ))
      )}
    </MapContainer>
  )
}
