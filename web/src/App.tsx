import { useEffect } from 'react'
import { Link, Route, Routes, useLocation } from 'react-router'
import { ThemeToggle } from './components/ThemeToggle'
import { pageview } from './lib/ga'
import { SiteProvider } from './lib/SiteProvider'
import { useSite } from './lib/useSite'
import { applyTheme, storedTheme } from './lib/theme'
import { Home } from './pages/Home'
import { NotFound } from './pages/NotFound'
import { SharePlaceholder } from './pages/SharePlaceholder'

// RouteAnalytics reports a page view whenever the client-side route changes.
function RouteAnalytics() {
  const location = useLocation()
  useEffect(() => {
    pageview()
  }, [location.pathname])
  return null
}

// SystemThemeSync keeps the applied theme in sync with the system preference
// until the user makes an explicit choice; after that the stored choice wins.
function SystemThemeSync() {
  useEffect(() => {
    if (storedTheme()) {
      return
    }
    const media = window.matchMedia('(prefers-color-scheme: dark)')
    const sync = () => applyTheme(media.matches ? 'dark' : 'light')
    media.addEventListener('change', sync)
    sync()
    return () => media.removeEventListener('change', sync)
  }, [])
  return null
}

// Footer links to the repository URL served by GET /api/site; it renders as
// plain text until the site facts arrive.
function Footer() {
  const site = useSite()
  return (
    <footer className="border-t border-slate-200 dark:border-slate-800">
      <div className="mx-auto w-full max-w-3xl px-4 py-6 text-sm text-slate-600 dark:text-slate-400">
        <a
          href={site?.github_url}
          rel="noopener noreferrer"
          className="underline underline-offset-2 hover:text-slate-900 dark:hover:text-slate-100"
        >
          Source on GitHub
        </a>
      </div>
    </footer>
  )
}

// AppRoot is the router-free application shell. main.tsx mounts it inside
// BrowserRouter; tests mount it inside MemoryRouter.
export function AppRoot() {
  return (
    <>
      <SystemThemeSync />
      <RouteAnalytics />
      <SiteProvider>
        <div className="flex min-h-dvh flex-col bg-slate-100 text-slate-900 dark:bg-slate-950 dark:text-slate-100">
          <header className="border-b border-slate-200 dark:border-slate-800">
            <div className="mx-auto flex w-full max-w-3xl items-center justify-between px-4 py-4">
              <Link to="/" className="text-sm font-semibold tracking-wide">
                Agent Context Share
              </Link>
              <ThemeToggle />
            </div>
          </header>
          <main className="mx-auto w-full max-w-3xl flex-1 px-4 py-10 sm:py-14">
            <Routes>
              <Route path="/" element={<Home />} />
              <Route path="/share/:id" element={<SharePlaceholder />} />
              <Route path="*" element={<NotFound />} />
            </Routes>
          </main>
          <Footer />
        </div>
      </SiteProvider>
    </>
  )
}
