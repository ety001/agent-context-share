import { useEffect, useState } from 'react'
import { initialTheme, type Theme } from './theme'

// useTheme returns the current light/dark theme and re-renders when it
// changes. Updates arrive through the `themechange` event that applyTheme
// dispatches for both the manual toggle and the system-preference sync.
export function useTheme(): Theme {
  const [theme, setTheme] = useState<Theme>(() => initialTheme())

  useEffect(() => {
    const onChange = (event: Event) => {
      const detail = (event as CustomEvent<Theme>).detail
      if (detail === 'light' || detail === 'dark') {
        setTheme(detail)
      }
    }
    window.addEventListener('themechange', onChange)
    return () => window.removeEventListener('themechange', onChange)
  }, [])

  return theme
}
