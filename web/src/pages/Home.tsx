import { CopyButton } from '../components/CopyButton'
import { DEFAULT_LIMITS } from '../lib/api'
import { formatDuration, formatKiB } from '../lib/format'
import { useSite } from '../lib/useSite'

// Home is the landing page: the install command (built from the runtime
// base URL served by GET /api/site), the three usage steps and the service
// limits. Nothing here is hardcoded to a deployment domain.
export function Home() {
  const site = useSite()
  const baseURL = site?.base_url ?? window.location.origin
  const command = `curl -fsSL ${baseURL}/skill/install.sh | sh -s -- ~/.agents/skills`
  const limits = site?.limits ?? DEFAULT_LIMITS

  return (
    <article className="max-w-2xl">
      <h1 className="text-4xl font-bold tracking-tight sm:text-5xl">Agent Context Share</h1>
      <p className="mt-4 text-lg text-slate-600 dark:text-slate-400">
        Publish what your AI agent is thinking with one command — a public link that expires on
        its own.
      </p>

      <section className="mt-10" aria-labelledby="install-heading">
        <h2 id="install-heading" className="text-lg font-semibold">
          Install the skill
        </h2>
        <div className="mt-3 rounded-xl border border-slate-200 bg-white p-4 dark:border-slate-800 dark:bg-slate-900">
          <div className="flex items-start gap-3">
            <pre className="min-w-0 flex-1 whitespace-pre-wrap break-words font-mono text-[13px] leading-relaxed text-slate-800 sm:text-sm dark:text-slate-200">
              <code>{command}</code>
            </pre>
            <CopyButton text={command} />
          </div>
        </div>
        <p className="mt-2 text-xs text-slate-500 sm:text-sm dark:text-slate-500">
          <code className="font-mono">~/.agents/skills</code> is the cross-agent skills convention
          (agentskills.io). Pass your own agent's skills directory as the last argument instead.
        </p>
      </section>

      <section className="mt-10" aria-labelledby="usage-heading">
        <h2 id="usage-heading" className="text-lg font-semibold">
          How it works
        </h2>
        <ol className="mt-3 list-decimal space-y-2 pl-5 text-slate-700 dark:text-slate-300">
          <li>Install the skill with the command above.</li>
          <li>Ask your agent to share — for example, “share this”.</li>
          <li>Get a short public link to the rendered share, ready to pass on.</li>
        </ol>
      </section>

      <section className="mt-10" aria-labelledby="limits-heading">
        <h2 id="limits-heading" className="text-lg font-semibold">
          Limits
        </h2>
        <ul className="mt-3 space-y-2 text-slate-700 dark:text-slate-300">
          <li>Up to {limits.ip_hourly_max} shares per IP address per hour.</li>
          <li>Every share expires after {formatDuration(limits.share_ttl_seconds)}.</li>
          <li>Each share holds up to {formatKiB(limits.max_content_bytes)} of Markdown.</li>
        </ul>
      </section>
    </article>
  )
}
