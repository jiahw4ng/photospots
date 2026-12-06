import Avatar from '@mui/material/Avatar'
import Box from '@mui/material/Box'
import ListItemButton from '@mui/material/ListItemButton'
import Typography from '@mui/material/Typography'
import type { Spot } from '../api/types'
import { spotLabel } from '../format'
import GenreChips from './GenreChips'

// One spot in the list: cover thumbnail, name, counts and genres.
export default function SpotListItem({ spot: s, onSelect }: { spot: Spot; onSelect: (id: number) => void }) {
  return (
    <ListItemButton onClick={() => onSelect(s.id)} divider sx={{ px: 0, gap: 1.25, alignItems: 'flex-start' }}>
      <Avatar
        variant="rounded"
        src={s.cover_thumb}
        alt=""
        sx={{ width: 64, height: 48 }}
        slotProps={{ img: { loading: 'lazy' } }}
      />
      <Box sx={{ minWidth: 0 }}>
        <Typography
          sx={{
            fontWeight: 600,
            display: '-webkit-box',
            WebkitLineClamp: 2,
            WebkitBoxOrient: 'vertical',
            overflow: 'hidden',
          }}
        >
          {spotLabel(s)}
        </Typography>
        <Typography color="text.secondary">
          {s.photographer_count} photographers · {s.photo_count} photos
        </Typography>
        <GenreChips slugs={s.genres} />
      </Box>
    </ListItemButton>
  )
}
