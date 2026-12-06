import Box from '@mui/material/Box'
import ImageList from '@mui/material/ImageList'
import ImageListItem from '@mui/material/ImageListItem'
import Tooltip from '@mui/material/Tooltip'
import { useGenreName } from '../api/queries'
import type { Photo } from '../api/types'

export default function PhotoGrid({ photos }: { photos: Photo[] }) {
  const genreName = useGenreName()
  return (
    <ImageList cols={3} gap={4} sx={{ m: 0 }}>
      {photos.map(p => (
        <Tooltip
          key={p.page_url}
          title={
            <>
              {p.title} — {p.photographer} ({p.license})
              {p.quality != null && (
                <>
                  <br />
                  Quality {p.quality.toFixed(1)}/10
                </>
              )}
              {(p.genres?.length ?? 0) > 0 && (
                <>
                  <br />
                  {p.genres.map(genreName).join(', ')}
                </>
              )}
            </>
          }
        >
          <ImageListItem
            component="a"
            href={p.page_url}
            target="_blank"
            rel="noopener"
            sx={{ aspectRatio: '1', overflow: 'hidden', borderRadius: 1, bgcolor: 'action.hover' }}
          >
            <img src={p.thumb_url} alt={p.title} loading="lazy" style={{ height: '100%', objectFit: 'cover' }} />
            {p.quality != null && (
              <Box
                component="span"
                sx={{
                  position: 'absolute',
                  right: 3,
                  bottom: 3,
                  px: 0.5,
                  borderRadius: 0.5,
                  fontSize: 10,
                  bgcolor: 'rgba(0,0,0,.6)',
                  color: '#fff',
                }}
              >
                {p.quality.toFixed(1)}
              </Box>
            )}
          </ImageListItem>
        </Tooltip>
      ))}
    </ImageList>
  )
}
