import { Link, useParams } from 'react-router'

// SharePlaceholder stands in for the real share page, which is built in the
// next milestone. The server already falls back to the SPA for /share/{id},
// so this route exists to show something coherent in the meantime.
export function SharePlaceholder() {
  const { id } = useParams()
  return (
    <article className="max-w-2xl">
      <h1 className="text-2xl font-semibold">Share page</h1>
      <p className="mt-4 text-slate-600 dark:text-slate-400">
        Rendered share pages are not available yet
        {id ? (
          <>
            {' '}
            — the share you asked for is <code className="font-mono">{id}</code>
          </>
        ) : null}
        .
      </p>
      <p className="mt-6">
        <Link to="/" className="underline underline-offset-2">
          Back to the home page
        </Link>
      </p>
    </article>
  )
}
