import Box from '@mui/material/Box'
import Typography from '@mui/material/Typography'
import type { SunDay, TimeWindow } from '../api/types'
import { fmtTime } from '../format'

export default function SunTimes({ sun }: { sun: SunDay }) {
  const rows: [string, TimeWindow][] = [
    ['Blue hour', sun.morning_blue_hour],
    ['Golden hour', sun.morning_golden_hour],
    ['Golden hour', sun.evening_golden_hour],
    ['Blue hour', sun.evening_blue_hour],
  ]
  return (
    <Box sx={{ display: 'grid', gridTemplateColumns: 'auto 1fr', columnGap: 1.5, rowGap: 0.25 }}>
      {rows.map(([name, w], i) => (
        <Box key={i} sx={{ display: 'contents' }}>
          <Typography color="text.secondary">{name}</Typography>
          <Typography>
            {fmtTime(w.start, sun.time_zone)}–{fmtTime(w.end, sun.time_zone)}
          </Typography>
        </Box>
      ))}
    </Box>
  )
}
