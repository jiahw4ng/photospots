import { createTheme } from '@mui/material/styles'

// Light and dark follow the OS setting (prefers-color-scheme), like the old page.
export const theme = createTheme({
  cssVariables: true,
  colorSchemes: {
    light: { palette: { primary: { main: '#d9622b', contrastText: '#fff' } } },
    dark: {
      palette: {
        primary: { main: '#f08a4b', contrastText: '#fff' },
        background: { default: '#121212', paper: '#1b1b1b' },
      },
    },
  },
  typography: {
    fontFamily: 'system-ui, -apple-system, "Segoe UI", sans-serif',
    fontSize: 14,
    h1: { fontSize: 18, fontWeight: 700 },
    h2: { fontSize: 16, fontWeight: 700 },
  },
  shape: { borderRadius: 6 },
})
