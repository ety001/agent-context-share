import { useEffect, useState, type ReactNode } from 'react'
import { fetchSiteInfo, type SiteInfo } from './api'
import { SiteContext } from './useSite'

// SiteProvider loads the site facts once and shares them through
// SiteContext. A failed fetch is intentionally silent: consumers render
// their own fallbacks while the value stays null.
export function SiteProvider({ children }: { children: ReactNode }) {
  const [site, setSite] = useState<SiteInfo | null>(null)

  useEffect(() => {
    const controller = new AbortController()
    fetchSiteInfo(controller.signal)
      .then(setSite)
      .catch(() => {
        // Keep the fallbacks; there is nothing to surface for a fact
        // provider that failed.
      })
    return () => controller.abort()
  }, [])

  return <SiteContext.Provider value={site}>{children}</SiteContext.Provider>
}
