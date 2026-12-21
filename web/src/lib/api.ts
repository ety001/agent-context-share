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

// Share is the 200 body of GET /api/shares/{id}.
export interface Share {
  id: string
  title: string
  content: string
  created_at: string
  expires_at: string
  url: string
}

// ShareFetchError carries the HTTP status of a failed share lookup so the
// share page can tell 404 (missing) and 410 (expired) apart from everything
// else (network or server trouble, status 0).
export class ShareFetchError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ShareFetchError'
    this.status = status
  }
}

// fetchShare loads one share for the share page. Every failure surfaces as a
// ShareFetchError: 404/410 keep their status, all other rejections collapse
// to status 0 so callers only branch on the outcome they care about.
export async function fetchShare(id: string, signal?: AbortSignal): Promise<Share> {
  let res: Response
  try {
    res = await fetch(`/api/shares/${encodeURIComponent(id)}`, { signal })
  } catch (err) {
    throw new ShareFetchError(0, err instanceof Error ? err.message : 'network error')
  }
  if (!res.ok) {
    throw new ShareFetchError(res.status, `GET /api/shares failed with status ${res.status}`)
  }
  return (await res.json()) as Share
}
