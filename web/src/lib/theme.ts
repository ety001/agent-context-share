export type Theme = 'light' | 'dark'

const STORAGE_KEY = 'theme'

// storedTheme returns the persisted manual choice, or null when the user has
// not picked one and the system preference applies.
export function storedTheme(): Theme | null {
  const value = localStorage.getItem(STORAGE_KEY)
  return value === 'light' || value === 'dark' ? value : null
}

export function systemTheme(): Theme {
  return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

export function initialTheme(): Theme {
  return storedTheme() ?? systemTheme()
}

// applyTheme switches the document to the requested theme. The Tailwind
// `dark` variant keys on the `dark` class; `theme-light` marks an explicit
// light choice so the CSS system-preference fallback stops applying. A
// `themechange` event lets subscribers (e.g. syntax highlight colors) follow
// without polling the class list.
export function applyTheme(theme: Theme): void {
  const root = document.documentElement
  root.classList.toggle('dark', theme === 'dark')
  root.classList.toggle('theme-light', theme === 'light')
  window.dispatchEvent(new CustomEvent<Theme>('themechange', { detail: theme }))
}

export function storeTheme(theme: Theme): void {
  localStorage.setItem(STORAGE_KEY, theme)
}
