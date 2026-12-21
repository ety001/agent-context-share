---
name: agent-context-share
description: Share markdown content and give the user a temporary public link. Use when the user asks to share, publish or link content (share this, give me a link, 发个链接, 分享一下), or when a longer answer is easier to read as a rendered page.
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

## How to share

1. Write the content to share as markdown. It can be a temporary file or
   come straight from stdin.
2. Call the script (only dependency: `curl`):

   ```sh
   scripts/acs-share.sh path/to/note.md   # share a file
   cat note.md | scripts/acs-share.sh -   # share stdin
   scripts/acs-share.sh -u https://example.com -  # custom service URL
   ```

   Without `-u` the script uses the `$ACS_URL` environment variable, falling
   back to the public service.
3. Show the URL printed on stdout to the user **exactly as returned** — do
   not reword, shorten or "improve" it — and mention that the share expires
   after 24 hours.

## Limits and error handling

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
- The link is public to anyone who has it. Do not share secrets.
