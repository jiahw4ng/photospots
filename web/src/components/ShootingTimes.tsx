import Typography from '@mui/material/Typography'
import type { Spot } from '../api/types'
import Heading from './Heading'
import Histogram from './Histogram'

const HOURS = Array.from({ length: 24 }, (_, h) => `${h}:00`)
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

// Below these counts a histogram says more about chance than the spot.
const MIN_TIMED = 3
const MIN_DATED = 6

const sum = (xs: number[]) => xs.reduce((a, b) => a + b, 0)

// When people photograph the spot: by hour of day, and by month when there
// are enough dated photos.
export default function ShootingTimes({ spot: s }: { spot: Spot }) {
  return (
    <>
      <Heading>When people shoot here</Heading>
      {sum(s.hour_histogram) >= MIN_TIMED ? (
        <Histogram values={s.hour_histogram} labels={HOURS} ticks={['0h', '6h', '12h', '18h', '23h']} />
      ) : (
        <Typography color="text.secondary">Not enough photos with a time of day yet.</Typography>
      )}
      {sum(s.month_histogram) >= MIN_DATED && (
        <>
          <Heading>Time of year</Heading>
          <Histogram
            values={s.month_histogram}
            labels={MONTHS}
            ticks={['Jan', 'Apr', 'Jul', 'Oct', 'Dec']}
            peakCount={3}
          />
        </>
      )}
    </>
  )
}
