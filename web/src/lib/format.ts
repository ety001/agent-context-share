// formatKiB renders a byte count in kibibytes, e.g. 65536 -> "64 KiB".
export function formatKiB(bytes: number): string {
  return `${Math.round(bytes / 1024)} KiB`
}

// formatDuration renders a number of seconds as a human-readable duration,
// preferring hours over days so a 24-hour share reads as "24 hours".
export function formatDuration(totalSeconds: number): string {
  if (totalSeconds % 3600 === 0) {
    return plural(totalSeconds / 3600, 'hour')
  }
  return plural(Math.max(1, Math.round(totalSeconds / 60)), 'minute')
}

function plural(count: number, unit: string): string {
  return `${count} ${unit}${count === 1 ? '' : 's'}`
}

// formatTimestamp renders an ISO timestamp for the share meta row, e.g.
// "Dec 22, 2026, 10:30 AM" in a US-locale browser.
export function formatTimestamp(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) {
    return iso
  }
  return date.toLocaleString(undefined, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

// formatRemaining renders the time left until expiresAtMs relative to nowMs
// in a compact form ("24h", "23h 42m", "12m"); null once the deadline has
// passed, so callers can switch to an expired label.
export function formatRemaining(expiresAtMs: number, nowMs: number): string | null {
  const diffMs = expiresAtMs - nowMs
  if (!Number.isFinite(diffMs) || diffMs <= 0) {
    return null
  }
  const diffMinutes = Math.floor(diffMs / 60_000)
  if (diffMinutes < 1) {
    return 'less than a minute'
  }
  const days = Math.floor(diffMinutes / 1440)
  const hours = Math.floor((diffMinutes % 1440) / 60)
  const minutes = diffMinutes % 60
  if (days > 0) {
    return hours > 0 ? `${days}d ${hours}h` : `${days}d`
  }
  if (hours > 0) {
    return `${hours}h ${minutes}m`
  }
  return `${minutes}m`
}
