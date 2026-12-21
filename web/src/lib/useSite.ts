import { createContext, useContext } from 'react'
import type { SiteInfo } from './api'

// Site facts (base URL, repository link, limits) are provided once by
// SiteProvider and shared by the home page and the footer. The value is null
// until GET /api/site answers; consumers fall back to window.location.origin
// and the default limits in the meantime.
export const SiteContext = createContext<SiteInfo | null>(null)

export function useSite(): SiteInfo | null {
  return useContext(SiteContext)
}
