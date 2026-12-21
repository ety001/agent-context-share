type GtagFn = (...args: unknown[]) => void

declare global {
  interface Window {
    dataLayer?: unknown[]
    gtag?: GtagFn
  }
}

// pageview reports a page view for the current location. It is safe to call
// before the analytics bootstrap (window.gtag) has loaded — the gtag queue
// buffers the event — and it is a no-op when analytics is disabled, because
// the bootstrap is then an empty script.
export function pageview(): void {
  window.gtag?.('event', 'page_view', {
    page_location: window.location.href,
    page_path: window.location.pathname,
    page_title: document.title,
  })
}
