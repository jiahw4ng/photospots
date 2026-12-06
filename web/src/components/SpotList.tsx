import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import LinearProgress from '@mui/material/LinearProgress'
import List from '@mui/material/List'
import Typography from '@mui/material/Typography'
import { useGenres } from '../api/queries'
import type { Spot } from '../api/types'
import SpotFilters from './SpotFilters'
import SpotListItem from './SpotListItem'

const LIST_LIMIT = 60

interface Props {
  spots: Spot[]
  loading: boolean
  error: Error | null
  minPhotographers: number
  onMinPhotographersChange: (n: number) => void
  genre: string
  onGenreChange: (slug: string) => void
  onNearMe: () => void
  onSelect: (id: number) => void
}

export default function SpotList({ spots, loading, error, onSelect, ...filters }: Props) {
  const { data: genres = [] } = useGenres()
  return (
    <>
      <Typography variant="h1">Photo spots</Typography>
      <Typography color="text.secondary">
        Spots in view, ranked by how many different photographers shot there.
      </Typography>
      <SpotFilters genres={genres} {...filters} />

      {error && (
        <Alert severity="error" sx={{ my: 1 }}>
          Could not load spots: {error.message}
        </Alert>
      )}
      <Box sx={{ height: 4, my: 0.5 }}>{loading && <LinearProgress />}</Box>
      <Typography color="text.secondary">{spots.length} spots</Typography>

      <List disablePadding>
        {spots.slice(0, LIST_LIMIT).map(s => (
          <SpotListItem key={s.id} spot={s} onSelect={onSelect} />
        ))}
      </List>
    </>
  )
}
