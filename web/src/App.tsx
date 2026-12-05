import Box from '@mui/material/Box'
import type { Map as LeafletMap } from 'leaflet'
import { useState } from 'react'
import { useSpots } from './api/queries'
import SpotDetail from './components/SpotDetail'
import SpotList from './components/SpotList'
import SpotMap from './components/SpotMap'

export default function App() {
  const [map, setMap] = useState<LeafletMap | null>(null)
  const [bbox, setBbox] = useState<string | null>(null)
  const [minPhotographers, setMinPhotographers] = useState(3)
  const [genre, setGenre] = useState('')
  const [selectedId, setSelectedId] = useState<number | null>(null)

  const spots = useSpots({ bbox, minPhotographers, genre })

  const nearMe = () => {
    if (!navigator.geolocation) return alert('Could not get your location.')
    navigator.geolocation.getCurrentPosition(
      p => map?.setView([p.coords.latitude, p.coords.longitude], 15),
      () => alert('Could not get your location.'),
    )
  }

  return (
    <Box
      sx={{
        display: 'grid',
        height: '100dvh',
        gridTemplateColumns: { xs: '1fr', md: '1fr 380px' },
        gridTemplateRows: { xs: '55% 45%', md: '100%' },
      }}
    >
      <SpotMap spots={spots.data ?? []} onBoundsChange={setBbox} onSelect={setSelectedId} onMapReady={setMap} />
      <Box
        component="aside"
        sx={{
          overflowY: 'auto',
          p: 2,
          bgcolor: 'background.paper',
          borderColor: 'divider',
          borderLeftWidth: { xs: 0, md: 1 },
          borderTopWidth: { xs: 1, md: 0 },
          borderStyle: 'solid',
        }}
      >
        {selectedId == null ? (
          <SpotList
            spots={spots.data ?? []}
            loading={spots.isFetching}
            error={spots.error}
            minPhotographers={minPhotographers}
            onMinPhotographersChange={setMinPhotographers}
            genre={genre}
            onGenreChange={setGenre}
            onNearMe={nearMe}
            onSelect={setSelectedId}
          />
        ) : (
          <SpotDetail id={selectedId} genre={genre} map={map} onBack={() => setSelectedId(null)} />
        )}
      </Box>
    </Box>
  )
}
