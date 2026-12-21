import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AppRoot } from './App'

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppRoot />
    </MemoryRouter>,
  )
}

describe('App routing', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            base_url: 'https://example.test',
            github_url: 'https://github.com/example/example',
            ga_enabled: false,
            limits: {
              daily_max: 100000,
              ip_hourly_max: 5,
              share_ttl_seconds: 86400,
              max_content_bytes: 65536,
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        ),
      ),
    )
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    document.documentElement.className = ''
  })

  it('renders the share placeholder with the requested id', () => {
    renderAt('/share/abcd1234')
    expect(screen.getByRole('heading', { name: 'Share page' })).toBeInTheDocument()
    expect(screen.getByText('abcd1234')).toBeInTheDocument()
  })

  it('renders the not-found page for unknown paths', () => {
    renderAt('/definitely/not/here')
    expect(screen.getByRole('heading', { name: 'Page not found' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Back to the home page' })).toBeInTheDocument()
  })
})
