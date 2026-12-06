import ArrowBackIcon from '@mui/icons-material/ArrowBack'
import Alert from '@mui/material/Alert'
import Button from '@mui/material/Button'
import Skeleton from '@mui/material/Skeleton'
import Typography from '@mui/material/Typography'
import type { Map as LeafletMap } from 'leaflet'
import { useEffect } from 'react'
import { useSpot } from '../api/queries'
import type { SpotDetail as SpotDetailData } from '../api/types'
import Heading from './Heading'
import PhotoGrid from './PhotoGrid'
import ShootingTimes from './ShootingTimes'
import SpotHeader from './SpotHeader'
import SpotStats from './SpotStats'
import SunTimes from './SunTimes'

interface Props {
  id: number
  genre: string // the gallery puts photos in this genre first
  map: LeafletMap | null
  onBack: () => void
}

export default function SpotDetail({ id, genre, map, onBack }: Props) {
  const { data, isPending, error } = useSpot(id, genre)
  usePanTo(map, data?.spot.lat, data?.spot.lon)

  return (
    <>
      <Button variant="outlined" size="small" startIcon={<ArrowBackIcon />} onClick={onBack}>
        All spots
      </Button>
      {isPending ? (
        <Loading />
      ) : error ? (
        <Alert severity="error" sx={{ mt: 1.5 }}>
          Could not load spot: {error.message}
        </Alert>
      ) : (
        <Details data={data} />
      )}
    </>
  )
}

// Pans the map to the spot once it has loaded.
function usePanTo(map: LeafletMap | null, lat?: number, lon?: number) {
  useEffect(() => {
    if (map && lat != null && lon != null) map.panTo([lat, lon])
  }, [map, lat, lon])
}

function Loading() {
  return (
    <>
      <Skeleton variant="text" sx={{ fontSize: 24, mt: 1.5 }} />
      <Skeleton variant="rectangular" height={120} sx={{ mt: 1 }} />
    </>
  )
}

function Details({ data: { spot, photos, sun } }: { data: SpotDetailData }) {
  return (
    <>
      <SpotHeader spot={spot} />
      <SpotStats spot={spot} />
      <ShootingTimes spot={spot} />

      <Heading>Light today</Heading>
      <SunTimes sun={sun} />

      <Heading>Best photos (one per photographer)</Heading>
      <PhotoGrid photos={photos} />
      <Typography color="text.secondary" sx={{ fontSize: 11, mt: 0.75 }}>
        Photos from Wikimedia Commons and Flickr, © their photographers. Click a photo for its licence and source.
      </Typography>
    </>
  )
}
