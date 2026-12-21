import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AppRoot } from '../App'

const siteInfo = {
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

function renderHome() {
  return render(
    <MemoryRouter>
      <AppRoot />
    </MemoryRouter>,
  )
}

describe('Home', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify(siteInfo), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        }),
      ),
    )
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    document.documentElement.className = ''
  })

  it('renders the title, install command, steps and limits from /api/site', async () => {
    renderHome()

    expect(screen.getByRole('heading', { level: 1, name: 'Agent Context Share' })).toBeInTheDocument()

    // The install command is built from the runtime base URL, never a
    // hardcoded domain.
    await waitFor(() => {
      expect(
        screen.getByText('curl -fsSL https://example.test/skill/install.sh | sh -s -- ~/.agents/skills'),
      ).toBeInTheDocument()
    })
    expect(screen.getByRole('button', { name: 'Copy' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'How it works' })).toBeInTheDocument()
    expect(screen.getAllByRole('listitem')).toHaveLength(6)
    expect(screen.getByRole('heading', { name: 'Install the skill' })).toBeInTheDocument()

    // Limits come from /api/site, formatted for humans.
    expect(document.body.textContent).toContain('Up to 5 shares per IP address per hour.')
    expect(document.body.textContent).toContain('Every share expires after 24 hours.')
    expect(document.body.textContent).toContain('Each share holds up to 64 KiB of Markdown.')
  })

  it('links to the repository URL served by /api/site', async () => {
    renderHome()
    await waitFor(() => {
      expect(screen.getByRole('link', { name: 'Source on GitHub' })).toHaveAttribute(
        'href',
        'https://github.com/example/example',
      )
    })
  })

  it('falls back to the current origin when /api/site fails', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('offline')))
    renderHome()

    await waitFor(() => {
      expect(
        screen.getByText('curl -fsSL http://localhost:3000/skill/install.sh | sh -s -- ~/.agents/skills'),
      ).toBeInTheDocument()
    })
  })
})
