import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AppRoot } from '../App'

interface FakeResponse {
  status: number
  body?: unknown
  reject?: boolean
}

const sharePayload = {
  id: 'abcd1234',
  title: 'Why pgx',
  content: '# Hello\n\nWorld body.',
  created_at: '2026-12-22T04:00:00Z',
  expires_at: '2026-12-23T04:00:00Z',
  url: 'https://example.test/share/abcd1234',
}

const siteResponse: FakeResponse = {
  status: 200,
  body: {
    base_url: 'https://example.test',
    github_url: 'https://github.com/example/example',
    ga_enabled: false,
    limits: {
      daily_max: 100000,
      ip_hourly_max: 5,
      share_ttl_seconds: 86400,
      max_content_bytes: 65536,
    },
  },
}

function fetchRouter(handlers: Record<string, FakeResponse>) {
  return vi.fn().mockImplementation((url: string) => {
    const handler = handlers[url]
    if (!handler) {
      return Promise.reject(new Error(`unexpected request: ${url}`))
    }
    if (handler.reject) {
      return Promise.reject(new Error('network down'))
    }
    return Promise.resolve(new Response(JSON.stringify(handler.body ?? {}), { status: handler.status }))
  })
}

function renderShare(id: string, handlers: Record<string, FakeResponse>) {
  vi.stubGlobal('fetch', fetchRouter(handlers))
  return render(
    <MemoryRouter initialEntries={[`/share/${id}`]}>
      <AppRoot />
    </MemoryRouter>,
  )
}

function shareHandlers(id: string, share: FakeResponse): Record<string, FakeResponse> {
  return {
    '/api/site': siteResponse,
    [`/api/shares/${id}`]: share,
  }
}

describe('Share page', () => {
  beforeEach(() => {
    localStorage.clear()
    document.title = 'Agent Context Share'
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    Object.defineProperty(navigator, 'share', { configurable: true, value: undefined })
    document.documentElement.className = ''
  })

  it('renders the share with title, meta row and markdown body', async () => {
    renderShare('abcd1234', shareHandlers('abcd1234', { status: 200, body: sharePayload }))

    expect(await screen.findByRole('heading', { name: 'Why pgx' })).toBeInTheDocument()
    expect(screen.getByText(/World body/)).toBeInTheDocument()
    expect(document.title).toBe('Why pgx')
    expect(screen.getByText(/Created/)).toBeInTheDocument()
    expect(screen.getByText(/Expires in/)).toBeInTheDocument()

    // The share link bar is visible and shows the current page address.
    expect(screen.getByText(window.location.href)).toBeInTheDocument()
  })

  it('copies location.href from the share link bar', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    })
    renderShare('abcd1234', shareHandlers('abcd1234', { status: 200, body: sharePayload }))

    fireEvent.click(await screen.findByRole('button', { name: 'Copy' }))
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith(window.location.href)
    })
  })

  it('hides the native share button when navigator.share is missing', async () => {
    renderShare('abcd1234', shareHandlers('abcd1234', { status: 200, body: sharePayload }))
    await screen.findByRole('heading', { name: 'Why pgx' })
    expect(screen.queryByRole('button', { name: 'Share' })).not.toBeInTheDocument()
  })

  it('shows the native share button and passes title and url', async () => {
    const shareFn = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'share', { configurable: true, value: shareFn })
    renderShare('abcd1234', shareHandlers('abcd1234', { status: 200, body: sharePayload }))

    fireEvent.click(await screen.findByRole('button', { name: 'Share' }))
    await waitFor(() => {
      expect(shareFn).toHaveBeenCalledWith({
        title: 'Why pgx',
        url: window.location.href,
      })
    })
  })

  it('renders the not-found copy for missing shares', async () => {
    renderShare('missing0', shareHandlers('missing0', { status: 404, body: { error: 'not_found' } }))

    expect(await screen.findByRole('heading', { name: 'Share not found' })).toBeInTheDocument()
    expect(
      screen.getByText('This share does not exist or has already been removed.'),
    ).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Back to the home page' })).toBeInTheDocument()
    expect(document.title).toBe('Agent Context Share')
  })

  it('renders the expired copy for gone shares', async () => {
    renderShare('expired1', shareHandlers('expired1', { status: 410, body: { error: 'expired' } }))

    expect(await screen.findByRole('heading', { name: 'Share expired' })).toBeInTheDocument()
    expect(screen.getByText(/This share has expired/)).toBeInTheDocument()
    expect(screen.getByText(/24 hours/)).toBeInTheDocument()
  })

  it('renders an error notice when the network fails', async () => {
    renderShare('abcd1234', {
      '/api/site': siteResponse,
      '/api/shares/abcd1234': { status: 500, reject: true },
    })

    expect(await screen.findByRole('heading', { name: 'Something went wrong' })).toBeInTheDocument()
    expect(document.title).toBe('Agent Context Share')
  })
})
