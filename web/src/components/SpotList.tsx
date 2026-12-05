import MyLocationIcon from '@mui/icons-material/MyLocation'
import Alert from '@mui/material/Alert'
import Avatar from '@mui/material/Avatar'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import FormControl from '@mui/material/FormControl'
import InputLabel from '@mui/material/InputLabel'
import LinearProgress from '@mui/material/LinearProgress'
import List from '@mui/material/List'
import ListItemButton from '@mui/material/ListItemButton'
import MenuItem from '@mui/material/MenuItem'
import Select from '@mui/material/Select'
import Stack from '@mui/material/Stack'
import Typography from '@mui/material/Typography'
import { useGenres } from '../api/queries'
import type { Spot } from '../api/types'
import { spotLabel } from '../format'
import GenreChips from './GenreChips'

const MIN_PHOTOGRAPHER_OPTIONS = [2, 3, 5, 10, 20]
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

export default function SpotList(props: Props) {
  const { spots, loading, error, minPhotographers, genre, onSelect } = props
  const { data: genres = [] } = useGenres()
  const hidden = genres.filter(g => g.hidden_by_default)

  return (
    <>
      <Typography variant="h1">Photo spots</Typography>
      <Typography color="text.secondary">
        Spots in view, ranked by how many different photographers shot there.
      </Typography>

      <Stack direction="row" useFlexGap sx={{ flexWrap: 'wrap', gap: 1, alignItems: 'center', my: 1.5 }}>
        <Button variant="contained" size="small" startIcon={<MyLocationIcon />} onClick={props.onNearMe}>
          Near me
        </Button>
        <FormControl size="small" sx={{ minWidth: 130 }}>
          <InputLabel id="minp-label">Min photographers</InputLabel>
          <Select
            labelId="minp-label"
            label="Min photographers"
            value={minPhotographers}
            onChange={e => props.onMinPhotographersChange(Number(e.target.value))}
          >
            {MIN_PHOTOGRAPHER_OPTIONS.map(n => (
              <MenuItem key={n} value={n}>{n}</MenuItem>
            ))}
          </Select>
        </FormControl>
        <FormControl size="small" sx={{ minWidth: 150 }}>
          <InputLabel id="genre-label">Genre</InputLabel>
          <Select labelId="genre-label" label="Genre" value={genre} onChange={e => props.onGenreChange(e.target.value)}>
            <MenuItem value="">All</MenuItem>
            {genres.map(g => (
              <MenuItem key={g.slug} value={g.slug}>{g.name} ({g.spots})</MenuItem>
            ))}
          </Select>
        </FormControl>
      </Stack>

      {genre === '' && hidden.length > 0 && (
        <Typography color="text.secondary">
          Spots that are mostly {hidden.map(g => g.name.toLowerCase()).join(', ')} are hidden; pick that genre to see them.
        </Typography>
      )}
      {error && <Alert severity="error" sx={{ my: 1 }}>Could not load spots: {error.message}</Alert>}
      <Box sx={{ height: 4, my: 0.5 }}>{loading && <LinearProgress />}</Box>
      <Typography color="text.secondary">{spots.length} spots</Typography>

      <List disablePadding>
        {spots.slice(0, LIST_LIMIT).map(s => (
          <ListItemButton
            key={s.id}
            onClick={() => onSelect(s.id)}
            divider
            sx={{ px: 0, gap: 1.25, alignItems: 'flex-start' }}
          >
            <Avatar variant="rounded" src={s.cover_thumb} alt="" sx={{ width: 64, height: 48 }} slotProps={{ img: { loading: 'lazy' } }} />
            <Box sx={{ minWidth: 0 }}>
              <Typography
                sx={{ fontWeight: 600, display: '-webkit-box', WebkitLineClamp: 2, WebkitBoxOrient: 'vertical', overflow: 'hidden' }}
              >
                {spotLabel(s)}
              </Typography>
              <Typography color="text.secondary">
                {s.photographer_count} photographers · {s.photo_count} photos
              </Typography>
              <GenreChips slugs={s.genres} />
            </Box>
          </ListItemButton>
        ))}
      </List>
    </>
  )
}
