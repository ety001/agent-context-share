import { describe, expect, it } from 'vitest'
import { formatDuration, formatKiB } from './format'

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
