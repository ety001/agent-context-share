export interface SiteLimits {
  daily_max: number
  ip_hourly_max: number
  share_ttl_seconds: number
  max_content_bytes: number
}

export interface SiteInfo {
  base_url: string
  github_url: string
  ga_enabled: boolean
  limits: SiteLimits
}

// DEFAULT_LIMITS mirrors the server defaults (plan §7). They are only used
// before GET /api/site answers or when it fails, so the page degrades
// gracefully instead of hiding its content.
export const DEFAULT_LIMITS: SiteLimits = {
  daily_max: 100000,
  ip_hourly_max: 5,
  share_ttl_seconds: 86400,
  max_content_bytes: 65536,
}

// fetchSiteInfo loads the site facts the front page is rendered from. The
// frontend never hardcodes the public base URL or the repository link.
export async function fetchSiteInfo(signal?: AbortSignal): Promise<SiteInfo> {
  const res = await fetch('/api/site', { signal })
  if (!res.ok) {
    throw new Error(`GET /api/site failed with status ${res.status}`)
  }
  return (await res.json()) as SiteInfo
}
