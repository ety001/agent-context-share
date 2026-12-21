import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Markdown } from './Markdown'

// Fixed XSS fixtures from the acceptance criteria: none of these may produce
// executable content, and the original markup must stay visible as text.
const xssVectors = [
  '<script>alert(1)</script>',
  '<img src=x onerror=alert(1)>',
  '[x](javascript:alert(1))',
  '[x](data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==)',
  '<a href="javascript:alert(1)">click</a>',
  '<iframe src="https://attacker.example"></iframe>',
]

describe('Markdown XSS vectors', () => {
  it.each(xssVectors)('neutralizes %s', (vector) => {
    const { container } = render(<Markdown content={vector} />)
    expect(container.querySelector('script')).toBeNull()
    expect(container.querySelector('iframe')).toBeNull()
    expect(container.querySelector('img[onerror]')).toBeNull()
    expect(container.querySelector('a[href^="javascript:"]')).toBeNull()
    expect(container.querySelector('a[href^="data:"]')).toBeNull()
    expect(container.querySelector('a[href^="vbscript:"]')).toBeNull()
  })

  it('shows block-level raw HTML as text', () => {
    render(<Markdown content={'<script>alert(1)</script>'} />)
    expect(screen.getByText('<script>alert(1)</script>')).toBeInTheDocument()
  })

  it('shows inline raw HTML as text instead of a link', () => {
    render(<Markdown content={'before <a href="javascript:alert(1)">click</a> after'} />)
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
    expect(screen.getByText(/before .*click.* after/)).toBeInTheDocument()
  })
})

describe('Markdown links and images', () => {
  it('opens external links in a new tab with rel guards', () => {
    render(<Markdown content={'[site](https://example.test/page)'} />)
    const link = screen.getByRole('link', { name: 'site' })
    expect(link).toHaveAttribute('target', '_blank')
    expect(link).toHaveAttribute('rel', 'noopener noreferrer nofollow')
  })

  it('keeps mailto and relative links ordinary', () => {
    render(<Markdown content={'[mail](mailto:hi@example.test) [docs](/docs)'} />)
    expect(screen.getByRole('link', { name: 'mail' })).toHaveAttribute(
      'href',
      'mailto:hi@example.test',
    )
    const relative = screen.getByRole('link', { name: 'docs' })
    expect(relative).not.toHaveAttribute('target')
  })

  it('strips the href from data: links', () => {
    render(<Markdown content={'[x](data:text/html;base64,AAAA)'} />)
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
    expect(screen.getByText('x')).toBeInTheDocument()
  })

  it('renders images lazy and referrer-free', () => {
    render(<Markdown content={'![pic](https://example.test/pic.png)'} />)
    const img = screen.getByRole('img')
    expect(img).toHaveAttribute('loading', 'lazy')
    expect(img).toHaveAttribute('referrerpolicy', 'no-referrer')
  })

  it('keeps data:image sources for images', () => {
    render(<Markdown content={'![pic](data:image/png;base64,AAAA)'} />)
    expect(screen.getByRole('img')).toHaveAttribute('src', 'data:image/png;base64,AAAA')
  })

  it('drops images with disallowed sources', () => {
    render(<Markdown content={'![pic](data:text/html;base64,AAAA)'} />)
    expect(screen.queryByRole('img')).not.toBeInTheDocument()
  })
})

const featureDoc = `# Heading one

A paragraph with **bold**, *italic*, \`inline code\` and ~~strikethrough~~.

## Task list

- [x] done
- [ ] open

1. first
2. second

> quoted text

| col a | col b |
| ----- | ----- |
| 1     | 2     |

\`\`\`go
package main

func main() {}
\`\`\`

\`\`\`typescript
const x: number = 1
\`\`\`

\`\`\`bash
echo hi
\`\`\`

\`\`\`python
print('hi')
\`\`\`

\`\`\`json
{"a": 1}
\`\`\`

\`\`\`diff
+ added
- removed
\`\`\`

\`\`\`yaml
key: value
\`\`\`

\`\`\`unknownlang
plain text
\`\`\`
`

describe('Markdown rendering', () => {
  it('renders the full feature set', () => {
    const { container } = render(<Markdown content={featureDoc} />)
    expect(screen.getByRole('heading', { level: 1, name: 'Heading one' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 2, name: 'Task list' })).toBeInTheDocument()
    expect(container.querySelector('del')).not.toBeNull()
    expect(container.querySelectorAll('input[type="checkbox"]').length).toBe(2)
    expect(container.querySelector('ol')).not.toBeNull()
    expect(container.querySelector('ul')).not.toBeNull()
    expect(container.querySelector('blockquote')).not.toBeNull()

    // Tables sit inside the horizontally scrollable container.
    const table = container.querySelector('table')
    expect(table).not.toBeNull()
    expect(table?.closest('.code-scroll')).not.toBeNull()

    // Every registered fixture language gets its label; the unknown one
    // degrades to a plain text block instead of failing.
    for (const label of ['go', 'typescript', 'bash', 'python', 'json', 'diff', 'yaml']) {
      expect(screen.getByText(label)).toBeInTheDocument()
    }
    expect(screen.getByText('unknownlang')).toBeInTheDocument()
    expect(screen.getByText('plain text')).toBeInTheDocument()
  })
})
