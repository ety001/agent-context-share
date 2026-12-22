import { useEffect, useState } from 'react'
import { useParams } from 'react-router'
import { BackToTop } from '../components/BackToTop'
import { Markdown } from '../components/Markdown'
import { ShareBar } from '../components/ShareBar'
import { DEFAULT_LIMITS, fetchShare, ShareFetchError, type Share } from '../lib/api'
import { formatDuration, formatRemaining, formatTimestamp } from '../lib/format'
import { useSite } from '../lib/useSite'
import { NotFound } from './NotFound'

// defaultTitle restores the site title on every non-share view of this route.
const defaultTitle = 'Agent Context Share'

type ShareState =
  | { status: 'loading' }
  | { status: 'ready'; share: Share }
  | { status: 'not_found' }
  | { status: 'expired' }
  | { status: 'error' }

// useNow ticks the current wall-clock time so the remaining-validity label
// stays fresh without a rerender-per-frame timer.
function useNow(intervalMs: number): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), intervalMs)
    return () => window.clearInterval(timer)
  }, [intervalMs])
  return now
}

// Share renders one share: the always-visible share link bar, the title,
// the meta row (creation time and remaining validity) and the markdown body.
// The server never redirects unknown or expired ids — this page owns all
// four outcomes (loading, ready, missing, expired) and renders them itself.
// BackToTop belongs to the route shell so it also covers the 404/410 states;
// those pages are too short to scroll, so it simply never appears there.
export function Share() {
  const { id } = useParams()
  return (
    <>
      <BackToTop />
      {/* Keying on the id remounts the view per share, so every lookup starts
          in its own loading state instead of reusing the previous share's
          data. */}
      {id ? (
        <LoadedShare key={id} id={id} />
      ) : (
        <NotFound
          title="Share not found"
          message="This share does not exist or has already been removed."
        />
      )}
    </>
  )
}

// LoadedShare fetches and renders one share. All state transitions happen in
// the fetch callbacks; the component remounts per id, so there is nothing to
// reset in the effect body.
function LoadedShare({ id }: { id: string }) {
  const site = useSite()
  const [state, setState] = useState<ShareState>({ status: 'loading' })

  useEffect(() => {
    const controller = new AbortController()
    fetchShare(id, controller.signal)
      .then((share) => setState({ status: 'ready', share }))
      .catch((err: unknown) => {
        if (controller.signal.aborted) {
          return
        }
        if (err instanceof ShareFetchError && err.status === 404) {
          setState({ status: 'not_found' })
        } else if (err instanceof ShareFetchError && err.status === 410) {
          setState({ status: 'expired' })
        } else {
          setState({ status: 'error' })
        }
      })
    return () => controller.abort()
  }, [id])

  useEffect(() => {
    document.title = state.status === 'ready' ? state.share.title : defaultTitle
    return () => {
      document.title = defaultTitle
    }
  }, [state])

  const ttlSeconds = site?.limits.share_ttl_seconds ?? DEFAULT_LIMITS.share_ttl_seconds

  if (state.status === 'loading') {
    return (
      <p aria-live="polite" className="text-slate-600 dark:text-slate-400">
        Loading…
      </p>
    )
  }
  if (state.status === 'not_found') {
    return (
      <NotFound
        title="Share not found"
        message="This share does not exist or has already been removed."
      />
    )
  }
  if (state.status === 'expired') {
    return (
      <NotFound
        title="Share expired"
        message={`This share has expired. Shares automatically expire after ${formatDuration(ttlSeconds)}.`}
      />
    )
  }
  if (state.status === 'error') {
    return (
      <NotFound
        title="Something went wrong"
        message="This share could not be loaded. Try again in a moment."
      />
    )
  }
  return <ShareView share={state.share} />
}

// ShareView is the ready state: the ticked remaining-validity label updates
// every 30 seconds while the page is open.
function ShareView({ share }: { share: Share }) {
  const now = useNow(30_000)
  const remaining = formatRemaining(Date.parse(share.expires_at), now)

  return (
    <article className="max-w-2xl">
      <ShareBar title={share.title} />
      <h1 className="mt-8 text-2xl font-bold tracking-tight sm:text-3xl">{share.title}</h1>
      <p className="mt-3 text-sm text-slate-600 dark:text-slate-400">
        Created{' '}
        <time dateTime={share.created_at}>{formatTimestamp(share.created_at)}</time>
        {' · '}
        {remaining ? (
          <>
            Expires in <span className="tabular-nums">{remaining}</span>
          </>
        ) : (
          'Expired'
        )}
      </p>
      <div className="markdown-body mt-8">
        <Markdown content={share.content} />
      </div>
    </article>
  )
}
