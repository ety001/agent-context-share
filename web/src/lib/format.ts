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
