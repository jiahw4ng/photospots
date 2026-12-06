import Link from '@mui/material/Link'
import Typography from '@mui/material/Typography'
import type { Spot } from '../api/types'
import { spotLabel } from '../format'
import GenreChips from './GenreChips'

// The spot's name, coordinates with a maps link, and genres.
export default function SpotHeader({ spot: s }: { spot: Spot }) {
  return (
    <>
      <Typography variant="h2" sx={{ mt: 1.5 }}>
        {spotLabel(s)}
      </Typography>
      <Typography color="text.secondary">
        {s.lat.toFixed(5)}, {s.lon.toFixed(5)} ·{' '}
        <Link href={`https://www.google.com/maps/search/?api=1&query=${s.lat},${s.lon}`} target="_blank" rel="noopener">
          Open in Maps
        </Link>
      </Typography>
      <GenreChips slugs={s.genres} />
    </>
  )
}
