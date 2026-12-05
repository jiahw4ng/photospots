import Chip from '@mui/material/Chip'
import Stack from '@mui/material/Stack'
import { useGenreName } from '../api/queries'

export default function GenreChips({ slugs, max = 4 }: { slugs: string[] | null; max?: number }) {
  const genreName = useGenreName()
  if (!slugs?.length) return null
  return (
    <Stack direction="row" useFlexGap sx={{ flexWrap: 'wrap', gap: 0.5, mt: 0.5 }}>
      {slugs.slice(0, max).map(slug => (
        <Chip
          key={slug}
          label={genreName(slug)}
          size="small"
          sx={theme => ({
            height: 20,
            fontSize: 11,
            bgcolor: '#f6d9c9',
            ...theme.applyStyles('dark', { bgcolor: '#4a2c1c' }),
          })}
        />
      ))}
    </Stack>
  )
}
