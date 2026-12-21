import { Link } from 'react-router'

export function NotFound() {
  return (
    <article className="max-w-2xl">
      <h1 className="text-2xl font-semibold">Page not found</h1>
      <p className="mt-4 text-slate-600 dark:text-slate-400">There is nothing at this address.</p>
      <p className="mt-6">
        <Link to="/" className="underline underline-offset-2">
          Back to the home page
        </Link>
      </p>
    </article>
  )
}
