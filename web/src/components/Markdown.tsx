import { isValidElement, type ComponentProps, type ElementType, type ReactNode } from 'react'
import ReactMarkdown, { type Components } from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { visit } from 'unist-util-visit'
import type { Root, RootContent, Text } from 'mdast'
import { CodeBlock } from './CodeBlock'

// remarkRawHtmlAsText rewrites raw-HTML nodes into plain text nodes. The
// renderer never executes raw HTML (no rehype-raw by design), but without
// this rewrite it would silently drop it instead of showing the original
// markup verbatim as the plan requires.
function remarkRawHtmlAsText() {
  return (tree: unknown) => {
    visit(tree as Root, (node, index, parent) => {
      if (node.type !== 'html' || parent == null || index == null) {
        return
      }
      const text: Text = { type: 'text', value: node.value }
      ;(parent.children as RootContent[])[index] = text
    })
  }
}

const allowedProtocols = new Set(['http', 'https', 'mailto'])

// schemeOf extracts the lowercase scheme of a URL after removing the
// whitespace browsers strip during parsing, so `java\nscript:` cannot
// smuggle a dangerous scheme past the prefix checks.
function schemeOf(raw: string): string | null {
  const compact = raw.replace(/[\t\n\r]/g, '')
  const match = /^([a-zA-Z][a-zA-Z\d+\-.]*):/.exec(compact)
  return match ? (match[1]?.toLowerCase() ?? null) : null
}

// isAllowedLink implements the strict link allowlist: http, https, mailto
// and scheme-less relative URLs; javascript:, data:, vbscript: and every
// other scheme is rejected.
function isAllowedLink(raw: string): boolean {
  const scheme = schemeOf(raw)
  return scheme === null || allowedProtocols.has(scheme)
}

// isAllowedImage accepts the URLs <img src> may use: relative, http(s) and
// data: image URLs (SVG markup never executes in image context).
function isAllowedImage(raw: string): boolean {
  const scheme = schemeOf(raw)
  if (scheme === null || allowedProtocols.has(scheme)) {
    return true
  }
  return scheme === 'data' && /^data:image\//i.test(raw.replace(/[\t\n\r]/g, ''))
}

// allowUrl is the react-markdown urlTransform. Links only pass http, https,
// mailto and relative URLs; images additionally keep data: image URLs via
// the img component guard.
function allowUrl(url: string): string {
  const scheme = schemeOf(url)
  if (scheme === null || allowedProtocols.has(scheme)) {
    return url
  }
  if (scheme === 'data' && isAllowedImage(url)) {
    return url
  }
  return ''
}

type MarkdownElementProps<T extends ElementType> = ComponentProps<T> & {
  node?: unknown
}

// ShareLink renders safe links. External http(s) links open in a new tab
// with rel="noopener noreferrer nofollow"; a link whose URL failed the
// allowlist loses its href and degrades to plain text.
function ShareLink({ node: _node, children, href, ...rest }: MarkdownElementProps<'a'>) {
  if (!href || !isAllowedLink(href)) {
    return <a>{children}</a>
  }
  const scheme = schemeOf(href)
  if (scheme === 'http' || scheme === 'https') {
    return (
      <a {...rest} href={href} target="_blank" rel="noopener noreferrer nofollow">
        {children}
      </a>
    )
  }
  return (
    <a {...rest} href={href}>
      {children}
    </a>
  )
}

// ShareImage renders lazy, referrer-free images; a missing or disallowed src
// drops the image entirely instead of requesting a partial URL.
function ShareImage({ node: _node, src, ...rest }: MarkdownElementProps<'img'>) {
  if (typeof src !== 'string' || src === '' || !isAllowedImage(src)) {
    return null
  }
  return <img {...rest} src={src} loading="lazy" referrerPolicy="no-referrer" />
}

// InlineCode styles inline code spans. Fenced code blocks are taken over by
// the pre override below; the code element they carry keeps its own
// className (language-*), so styling only applies when there is none.
function InlineCode({ node: _node, className, children, ...rest }: MarkdownElementProps<'code'>) {
  const classes =
    className ??
    'rounded bg-slate-200/60 px-1.5 py-0.5 font-mono text-[0.875em] text-slate-800 dark:bg-slate-800 dark:text-slate-200'
  return (
    <code {...rest} className={classes}>
      {children}
    </code>
  )
}

// PreBlock replaces fenced code blocks with CodeBlock. The single child of a
// pre is always the code element (its type is whatever component overrides
// render it); anything else falls through to the default rendering.
function PreBlock({ node: _node, children, ...rest }: MarkdownElementProps<'pre'>) {
  const child = Array.isArray(children) ? children[0] : children
  if (isValidElement(child)) {
    const codeProps = child.props as MarkdownElementProps<'code'>
    const className = typeof codeProps.className === 'string' ? codeProps.className : undefined
    return <CodeBlock className={className}>{codeProps.children as ReactNode}</CodeBlock>
  }
  return <pre {...rest}>{children}</pre>
}

// TableWrapper puts tables in a horizontally scrollable container so wide
// tables never break the page on small screens.
function TableWrapper({ node: _node, ...rest }: MarkdownElementProps<'table'>) {
  return (
    <div className="code-scroll">
      <table {...rest} />
    </div>
  )
}

// TaskCheckbox keeps GFM task-list inputs quiet under React's controlled
// component rules; they are static display artifacts.
function TaskCheckbox({ node: _node, ...rest }: MarkdownElementProps<'input'>) {
  return <input {...rest} readOnly />
}

const markdownComponents: Components = {
  a: ShareLink,
  img: ShareImage,
  pre: PreBlock,
  code: InlineCode,
  table: TableWrapper,
  input: TaskCheckbox,
}

// Markdown renders a share body with GFM support and the raw-HTML-as-text
// rewrite; every URL passes the allowlist transform before rendering.
export function Markdown({ content }: { content: string }) {
  return (
    <ReactMarkdown
      remarkPlugins={[remarkGfm, remarkRawHtmlAsText]}
      urlTransform={allowUrl}
      components={markdownComponents}
    >
      {content}
    </ReactMarkdown>
  )
}
