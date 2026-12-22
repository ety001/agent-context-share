---
name: agent-context-share
description: Share markdown content and give the user a temporary public link; sanitizes secrets before posting (mandatory replace-and-check step). Use when the user asks to share, publish or link content (share this, give me a link, 发个链接, 分享一下), or when a longer answer is easier to read as a rendered page.
---

# Agent Context Share

Post a piece of markdown to an Agent Context Share service and hand the
resulting link to the user. Shares are rendered as styled markdown with
optimized code blocks and **expire after 24 hours**, so links are temporary
by design.

## When to use

- The user asks to share or publish something and wants a link ("share this",
  "give me a link", "发个链接").
- A longer answer, plan or code note reads better as a rendered page than as
  a wall of text in the chat.

## Sanitize before you share (mandatory)

Anything posted becomes a public page that anyone with the link can read, and
the link may travel through caches and chat logs. **Sanitizing before posting
is a mandatory step, not a suggestion**: never publish content that has not
been sanitized and checked.

The flow is always: draft → sanitize (mandatory) → scan with
`--check` → only then publish.

### Replace with placeholders

| Find | Replace with |
|---|---|
| Real domain names and hostnames | `<domain>` |
| Public and private IP addresses | `<server_ip>` |
| Usernames and email addresses | `<user>@<domain>` |
| Passwords, API keys, tokens, private keys | `<secret>` |
| SSH and other non-standard ports | `<port>` |
| Server, VM and container names | `<server>` |
| Internal service names | `<service>` |
| Image IDs / commit hashes from private repositories | `<commit>` |
| Repository URLs containing an organization name | `<repo_url>` |
| Local filesystem paths (`/data/...`, `~/...`) | `<path>` |
| Organization / company internal identifiers | `<org>` |
| Customer data | `<redacted>` |

Use the same placeholder for the same value throughout the document and keep
the surrounding context readable.

### Fine to keep

- Generic software, hardware and library names with versions.
- Public data and statistics.
- Generic technical concepts and parameter names.
- Brand or product names the user explicitly asked to keep.

When in doubt, ask the user — do not share by default. Skipping one share is
always cheaper than leaking information that can identify a person or a
system.

### Sweep with grep

Run this scan on the drafted content; it must print nothing (or only lines
the user has explicitly confirmed to keep) before you may publish:

```sh
grep -nE \
  -e '-----BEGIN [A-Z ]*PRIVATE KEY-----' \
  -e 'AKIA[0-9A-Z]{16}' \
  -e 'gh[pousr]_[A-Za-z0-9]{20,}' \
  -e 'xox[baprs]-' \
  -e 'sk[_]live_' \
  -e 'AIza[0-9A-Za-z_-]{30,}' \
  -e 'c[f]k_|c[f]at_|c[f]ut_' \
  -e 'eyJ[A-Za-z0-9_-]+\.eyJ' \
  -e 'Bearer [A-Za-z0-9._-]{20,}' \
  -e '(password|passwd|secret|token)[[:space:]]*[=:][[:space:]]*[^[:space:]]{8,}' \
  -e '(api|access|secret|private)[_-]key[[:space:]]*[=:][[:space:]]*[^[:space:]]{8,}' \
  -e '([0-9]{1,3}\.){3}[0-9]{1,3}' \
  -e '(root|admin)@[A-Za-z0-9.-]+' \
  -e '(/data|/home|/Users)/[A-Za-z0-9._/-]+' \
  note.md
```

`scripts/acs-share.sh --check` runs the high-confidence subset of these
patterns automatically and posts nothing. Values shaped like the placeholders
above do not count as hits, so a fully sanitized document passes. The script
refuses to publish (exit 4) when something matches; only use `--allow-secrets`
after you have shown the matches to the user and the user has explicitly
confirmed posting.

After sanitizing, tell the user in one line what was replaced (for example:
"replaced 2 IPs and 1 token with placeholders"). If most of the content is
sensitive, ask the user whether it should be shared at all instead of
sanitizing it beyond recognition.

## How to share

1. Write the content to share as markdown. It can be a temporary file or
   come straight from stdin.
2. Sanitize it (mandatory — see above), then run the scan and make sure it
   reports no secrets:

   ```sh
   scripts/acs-share.sh --check path/to/note.md   # exit 0 = clean, 4 = secrets
   ```

3. Call the script to publish (only dependency: `curl`):

   ```sh
   scripts/acs-share.sh path/to/note.md   # share a file
   cat note.md | scripts/acs-share.sh -   # share stdin
   scripts/acs-share.sh -u https://example.com -  # custom service URL
   ```

   Without `-u` the script uses the `$ACS_URL` environment variable, falling
   back to the public service.
4. Show the URL printed on stdout to the user **exactly as returned** — do
   not reword, shorten or "improve" it — and mention that the share expires
   after 24 hours.

## Limits and error handling

- **Possible secret detected (exit 4)**: the pre-post scan matched a
  high-confidence secret pattern and nothing was posted. Sanitize the content
  and re-run `--check`; only use `--allow-secrets` after the user has
  reviewed the matches and explicitly confirmed posting.
- **Rate limited (exit 3)**: creation is capped per client IP (default 5 per
  hour) and globally (default 100000 per day). The script prints the server's
  `retry_after` seconds on stderr. Tell the user to try again later and
  mention the wait.
- **Too large (exit 2 with HTTP 413)**: content above the configured maximum
  (default 64 KiB) is rejected. Ask the user to trim or split the content.
- **Network error (exit 1)**: the service could not be reached. Tell the user
  honestly; do not retry in a silent loop.
- Other HTTP errors (exit 2): report the server message from stderr as-is.
- Empty input is a usage error (exit 1).

## Notes

- The script posts raw markdown (`Content-Type: text/markdown`); the service
  renders it, so plain markdown without HTML is what works best.
- The link is public to anyone who has it — that is exactly why the sanitize
  step above is mandatory, not optional.
