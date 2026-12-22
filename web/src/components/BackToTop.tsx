import { useCallback, useEffect, useState } from 'react'

// The button appears once the page is scrolled past this fraction of the
// viewport height (about one screen) and hides again near the top.
const SHOW_AFTER_SCROLL_RATIO = 0.75

// BackToTop is a floating shortcut that scrolls the page back to the top. It
// serves the share page, where long documents make the trip back painful on
// mobile. Until the reader is past the first screen the button stays out of
// the way entirely: invisible, inert to clicks, and removed from the tab
// order and the accessibility tree.
export function BackToTop() {
  const [visible, setVisible] = useState(false)

  useEffect(() => {
    let frame = 0

    const update = () => {
      frame = 0
      setVisible(window.scrollY > window.innerHeight * SHOW_AFTER_SCROLL_RATIO)
    }

    // Passive listener plus one requestAnimationFrame per scroll burst keeps
    // the handler cheap while the page is being scrolled.
    const onScroll = () => {
      if (frame) {
        return
      }
      frame = window.requestAnimationFrame(update)
    }

    // Evaluate once at mount so a page restored mid-scroll starts correct.
    update()
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => {
      window.removeEventListener('scroll', onScroll)
      if (frame) {
        window.cancelAnimationFrame(frame)
      }
    }
  }, [])

  const onClick = useCallback(() => {
    const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    window.scrollTo({ top: 0, behavior: reduceMotion ? 'auto' : 'smooth' })
  }, [])

  return (
    <button
      type="button"
      onClick={onClick}
      aria-label="Back to top"
      title="Back to top"
      aria-hidden={!visible}
      tabIndex={visible ? 0 : -1}
      className={[
        // Fixed at the bottom-right corner, above the article and the code
        // block copy buttons. The safe-area offset keeps it clear of home-indicator
        // style overlays on notched phones, and 44px meets the touch target
        // guideline. Fixed positioning never widens the document, so small
        // screens stay free of horizontal overflow.
        'fixed right-4 bottom-[calc(16px_+_env(safe-area-inset-bottom))] z-50 flex h-11 w-11 items-center justify-center rounded-full bg-slate-900 text-white shadow-lg',
        'transition-[opacity,transform] duration-200 motion-reduce:transition-none',
        'hover:bg-slate-700 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-slate-400 dark:bg-slate-100 dark:text-slate-900 dark:hover:bg-white dark:focus-visible:outline-slate-300',
        visible ? 'translate-y-0 opacity-100' : 'pointer-events-none translate-y-2 opacity-0',
      ].join(' ')}
    >
      <svg
        aria-hidden="true"
        className="h-5 w-5"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth={2}
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="M12 19V5" />
        <path d="m5 12 7-7 7 7" />
      </svg>
    </button>
  )
}
