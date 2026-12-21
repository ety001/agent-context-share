import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AppRoot } from './App'

const sitePayload = {
  base_url: 'https://example.test',
  github_url: 'https://github.com/example/example',
  ga_enabled: false,
  limits: {
    daily_max: 100000,
    ip_hourly_max: 5,
    share_ttl_seconds: 86400,
    max_content_bytes: 65536,
  },
}

const sharePayload = {
  id: 'abcd1234',
  title: 'Why pgx',
  content: '# Hello\n\nWorld body.',
  created_at: '2026-12-22T04:00:00Z',
  expires_at: '2026-12-23T04:00:00Z',
  url: 'https://example.test/share/abcd1234',
}

// fetchRouter answers each known URL; unknown URLs fail loudly so tests
// catch unexpected requests instead of silently rendering fallbacks.
function fetchRouter(handlers: Record<string, { status: number; body: unknown }>) {
  return vi.fn().mockImplementation((url: string) => {
    const handler = handlers[url]
    if (!handler) {
      return Promise.reject(new Error(`unexpected request: ${url}`))
    }
    return Promise.resolve(new Response(JSON.stringify(handler.body), { status: handler.status }))
  })
}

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
      fetchRouter({
        '/api/site': { status: 200, body: sitePayload },
        '/api/shares/abcd1234': { status: 200, body: sharePayload },
      }),
    )
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    document.documentElement.className = ''
  })

  it('renders the share page for /share/:id', async () => {
    renderAt('/share/abcd1234')
    expect(await screen.findByRole('heading', { name: 'Why pgx' })).toBeInTheDocument()
    expect(screen.getByText(/World body/)).toBeInTheDocument()
  })

  it('renders the not-found page for unknown paths', () => {
    renderAt('/definitely/not/here')
    expect(screen.getByRole('heading', { name: 'Page not found' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Back to the home page' })).toBeInTheDocument()
  })
})
