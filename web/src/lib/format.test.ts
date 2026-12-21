import { describe, expect, it } from 'vitest'
import { formatDuration, formatKiB, formatRemaining, formatTimestamp } from './format'

describe('formatKiB', () => {
  it('renders byte counts as KiB', () => {
    expect(formatKiB(65536)).toBe('64 KiB')
    expect(formatKiB(1024)).toBe('1 KiB')
    expect(formatKiB(1500)).toBe('1 KiB')
  })
})

describe('formatDuration', () => {
  it('prefers whole days, then hours, then minutes', () => {
    expect(formatDuration(86400)).toBe('24 hours')
    expect(formatDuration(172800)).toBe('48 hours')
    expect(formatDuration(3600)).toBe('1 hour')
    expect(formatDuration(7200)).toBe('2 hours')
    expect(formatDuration(90 * 60)).toBe('90 minutes')
    expect(formatDuration(59)).toBe('1 minute')
  })
})

describe('formatRemaining', () => {
  const now = Date.parse('2026-12-22T04:00:00Z')

  it('renders the compact time left', () => {
    expect(formatRemaining(now + 24 * 3600_000, now)).toBe('1d')
    expect(formatRemaining(now + 23.7 * 3600_000, now)).toBe('23h 42m')
    expect(formatRemaining(now + 12 * 60_000, now)).toBe('12m')
    expect(formatRemaining(now + 30_000, now)).toBe('less than a minute')
  })

  it('is null once the deadline has passed', () => {
    expect(formatRemaining(now - 1, now)).toBeNull()
    expect(formatRemaining(now, now)).toBeNull()
  })
})

describe('formatTimestamp', () => {
  it('renders a display date for valid input', () => {
    expect(formatTimestamp('2026-12-22T04:00:00Z')).toContain('2026')
  })

  it('passes unparsable input through', () => {
    expect(formatTimestamp('not-a-date')).toBe('not-a-date')
  })
})
