import { useCallback, useState } from 'react'
import { CopyButton } from './CopyButton'

interface ShareBarProps {
  title: string
}

// ShareBar shows the full share URL on a single line (horizontally
// scrollable on narrow screens) with an always-visible copy button and, when
// the browser supports it, a native share button. Both actions use the
// current page address, so a re-share works from whatever origin the page is
// opened on. The address is read once at mount; the URL bar of a share page
// never changes while it is open.
export function ShareBar({ title }: ShareBarProps) {
  const [pageUrl] = useState(() => window.location.href)
  const [canShare] = useState(() => typeof navigator.share === 'function')

  const onShare = useCallback(async () => {
    try {
      await navigator.share({ title, url: pageUrl })
    } catch {
      // A dismissed native share sheet rejects; nothing to surface.
    }
  }, [title, pageUrl])

  return (
    <section
      aria-label="Share link"
      className="flex items-center gap-2 rounded-xl border border-slate-200 bg-white p-2.5 dark:border-slate-800 dark:bg-slate-900 sm:gap-3 sm:p-3"
    >
      <div className="code-scroll min-w-0 flex-1 whitespace-nowrap font-mono text-[13px] text-slate-700 sm:text-sm dark:text-slate-300">
        {pageUrl}
      </div>
      <CopyButton text={pageUrl} />
      {canShare ? (
        <button
          type="button"
          onClick={onShare}
          className="shrink-0 rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 transition-colors hover:bg-slate-100 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
        >
          Share
        </button>
      ) : null}
    </section>
  )
}
