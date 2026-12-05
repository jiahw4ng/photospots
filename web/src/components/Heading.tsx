import Typography from '@mui/material/Typography'

// A small section title in the side panel.
export default function Heading({ children }: { children: React.ReactNode }) {
  return (
    <Typography
      variant="overline"
      component="h3"
      color="text.secondary"
      sx={{ display: 'block', fontSize: 12, lineHeight: 1.4, mt: 2.25, mb: 0.75 }}
    >
      {children}
    </Typography>
  )
}
