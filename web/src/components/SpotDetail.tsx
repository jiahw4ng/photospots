import ArrowBackIcon from '@mui/icons-material/ArrowBack'
import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import Link from '@mui/material/Link'
import Skeleton from '@mui/material/Skeleton'
import Stack from '@mui/material/Stack'
import Typography from '@mui/material/Typography'
import type { Map as LeafletMap } from 'leaflet'
import { useEffect } from 'react'
import { useSpot } from '../api/queries'
import { spotLabel } from '../format'
import GenreChips from './GenreChips'
import Histogram from './Histogram'
import PhotoGrid from './PhotoGrid'
import SunTimes from './SunTimes'

const HOURS = Array.from({ length: 24 }, (_, h) => `${h}:00`)
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

// Below these counts a histogram says more about chance than the spot.
const MIN_TIMED = 3
const MIN_DATED = 6

interface Props {
  id: number
  genre: string // the gallery puts photos in this genre first
  map: LeafletMap | null
  onBack: () => void
}

function Heading({ children }: { children: React.ReactNode }) {
  return (
    <Typography
      variant="overline"
      component="h3"
      color="text.secondary"
      sx={{ display: 'block', fontSize: 12, lineHeight: 1.4, mt: 2.25, mb: 0.75 }}
    >
      {children}
    </Typography>
  )
}

export default function SpotDetail({ id, genre, map, onBack }: Props) {
  const { data, isPending, error } = useSpot(id, genre)

  const lat = data?.spot.lat
  const lon = data?.spot.lon
  useEffect(() => {
    if (map && lat != null && lon != null) map.panTo([lat, lon])
  }, [map, lat, lon])

  const back = (
    <Button variant="outlined" size="small" startIcon={<ArrowBackIcon />} onClick={onBack}>
      All spots
    </Button>
  )
  if (isPending) {
    return (
      <>
        {back}
        <Skeleton variant="text" sx={{ fontSize: 24, mt: 1.5 }} />
        <Skeleton variant="rectangular" height={120} sx={{ mt: 1 }} />
      </>
    )
  }
  if (error) {
    return (
      <>
        {back}
        <Alert severity="error" sx={{ mt: 1.5 }}>Could not load spot: {error.message}</Alert>
      </>
    )
  }

  const { spot: s, photos, sun } = data
  const timed = s.hour_histogram.reduce((a, b) => a + b, 0)
  const dated = s.month_histogram.reduce((a, b) => a + b, 0)
  return (
    <>
      {back}
      <Typography variant="h2" sx={{ mt: 1.5 }}>{spotLabel(s)}</Typography>
      <Typography color="text.secondary">
        {s.lat.toFixed(5)}, {s.lon.toFixed(5)} ·{' '}
        <Link href={`https://www.google.com/maps/search/?api=1&query=${s.lat},${s.lon}`} target="_blank" rel="noopener">
          Open in Maps
        </Link>
      </Typography>
      <GenreChips slugs={s.genres} />

      <Stack direction="row" sx={{ gap: 2, my: 1 }}>
        {[
          [s.photographer_count, 'photographers'],
          [s.photo_count, 'photos'],
          [`${Math.round(s.radius_m)} m`, 'spread'],
        ].map(([value, name]) => (
          <Box key={name}>
            <Typography sx={{ fontSize: 18, fontWeight: 700 }}>{value}</Typography>
            <Typography color="text.secondary">{name}</Typography>
          </Box>
        ))}
      </Stack>

      <Heading>When people shoot here</Heading>
      {timed >= MIN_TIMED ? (
        <Histogram values={s.hour_histogram} labels={HOURS} ticks={['0h', '6h', '12h', '18h', '23h']} />
      ) : (
        <Typography color="text.secondary">Not enough photos with a time of day yet.</Typography>
      )}
      {dated >= MIN_DATED && (
        <>
          <Heading>Time of year</Heading>
          <Histogram values={s.month_histogram} labels={MONTHS} ticks={['Jan', 'Apr', 'Jul', 'Oct', 'Dec']} peakCount={3} />
        </>
      )}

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
