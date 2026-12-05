import Box from '@mui/material/Box'
import Stack from '@mui/material/Stack'
import Typography from '@mui/material/Typography'

interface Props {
  values: number[]
  labels: string[] // one per bar, shown on hover
  ticks: string[] // a few labels spread under the axis
  peakCount?: number // the busiest bars are highlighted
}

export default function Histogram({ values, labels, ticks, peakCount = 2 }: Props) {
  const max = Math.max(1, ...values)
  const peaks = values
    .map((v, i) => [v, i] as const)
    .sort((a, b) => b[0] - a[0])
    .slice(0, peakCount)
    .filter(([v]) => v > 0)
    .map(([, i]) => i)
  return (
    <>
      <Stack direction="row" sx={{ alignItems: 'flex-end', gap: '2px', height: 56 }}>
        {values.map((v, i) => (
          <Box
            key={i}
            title={`${labels[i]}: ${v}`}
            sx={theme => ({
              flex: 1,
              minHeight: '1px',
              height: `${(100 * v) / max}%`,
              borderRadius: '2px 2px 0 0',
              bgcolor: peaks.includes(i) ? 'primary.main' : '#c9c9c9',
              ...(!peaks.includes(i) && theme.applyStyles('dark', { bgcolor: '#444' })),
            })}
          />
        ))}
      </Stack>
      <Stack direction="row" sx={{ justifyContent: 'space-between' }}>
        {ticks.map(t => (
          <Typography key={t} variant="caption" color="text.secondary" sx={{ fontSize: 11 }}>
            {t}
          </Typography>
        ))}
      </Stack>
    </>
  )
}
