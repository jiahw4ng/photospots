import MyLocationIcon from '@mui/icons-material/MyLocation'
import Button from '@mui/material/Button'
import FormControl from '@mui/material/FormControl'
import InputLabel from '@mui/material/InputLabel'
import MenuItem from '@mui/material/MenuItem'
import Select from '@mui/material/Select'
import Stack from '@mui/material/Stack'
import Typography from '@mui/material/Typography'
import type { Genre } from '../api/types'

const MIN_PHOTOGRAPHER_OPTIONS = [2, 3, 5, 10, 20]

interface Props {
  genres: Genre[]
  minPhotographers: number
  onMinPhotographersChange: (n: number) => void
  genre: string
  onGenreChange: (slug: string) => void
  onNearMe: () => void
}

// "Near me", the two filters, and a note on which genres are hidden.
export default function SpotFilters(props: Props) {
  const { genres, genre } = props
  return (
    <>
      <Stack direction="row" useFlexGap sx={{ flexWrap: 'wrap', gap: 1, alignItems: 'center', my: 1.5 }}>
        <Button variant="contained" size="small" startIcon={<MyLocationIcon />} onClick={props.onNearMe}>
          Near me
        </Button>
        <FormControl size="small" sx={{ minWidth: 130 }}>
          <InputLabel id="minp-label">Min photographers</InputLabel>
          <Select
            labelId="minp-label"
            label="Min photographers"
            value={props.minPhotographers}
            onChange={e => props.onMinPhotographersChange(Number(e.target.value))}
          >
            {MIN_PHOTOGRAPHER_OPTIONS.map(n => (
              <MenuItem key={n} value={n}>
                {n}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
        <FormControl size="small" sx={{ minWidth: 150 }}>
          <InputLabel id="genre-label">Genre</InputLabel>
          <Select labelId="genre-label" label="Genre" value={genre} onChange={e => props.onGenreChange(e.target.value)}>
            <MenuItem value="">All</MenuItem>
            {genres.map(g => (
              <MenuItem key={g.slug} value={g.slug}>
                {g.name} ({g.spots})
              </MenuItem>
            ))}
          </Select>
        </FormControl>
      </Stack>
      {genre === '' && <HiddenGenresNote genres={genres} />}
    </>
  )
}

function HiddenGenresNote({ genres }: { genres: Genre[] }) {
  const hidden = genres.filter(g => g.hidden_by_default)
  if (hidden.length === 0) return null
  return (
    <Typography color="text.secondary">
      Spots that are mostly {hidden.map(g => g.name.toLowerCase()).join(', ')} are hidden; pick that genre to see them.
    </Typography>
  )
}
