import { Link } from 'react-router'

interface NotFoundProps {
  title?: string
  message?: string
}

// NotFound is the friendly dead-end page: an unknown route gets the defaults,
// while the share route reuses it for the "share does not exist" (404) and
// "share has expired" (410) notices.
export function NotFound({
  title = 'Page not found',
  message = 'There is nothing at this address.',
}: NotFoundProps) {
  return (
    <article className="max-w-2xl">
      <h1 className="text-2xl font-semibold">{title}</h1>
      <p className="mt-4 text-slate-600 dark:text-slate-400">{message}</p>
      <p className="mt-6">
        <Link to="/" className="underline underline-offset-2">
          Back to the home page
        </Link>
      </p>
    </article>
  )
}
