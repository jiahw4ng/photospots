import Box from '@mui/material/Box'
import Stack from '@mui/material/Stack'
import Typography from '@mui/material/Typography'
import type { Spot } from '../api/types'

// Photographers, photos and spread, as big numbers.
export default function SpotStats({ spot: s }: { spot: Spot }) {
  const stats: [string | number, string][] = [
    [s.photographer_count, 'photographers'],
    [s.photo_count, 'photos'],
    [`${Math.round(s.radius_m)} m`, 'spread'],
  ]
  return (
    <Stack direction="row" sx={{ gap: 2, my: 1 }}>
      {stats.map(([value, name]) => (
        <Box key={name}>
          <Typography sx={{ fontSize: 18, fontWeight: 700 }}>{value}</Typography>
          <Typography color="text.secondary">{name}</Typography>
        </Box>
      ))}
    </Stack>
  )
}
