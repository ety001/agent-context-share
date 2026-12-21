import { useState, type ReactNode } from 'react'
import { PrismLight as SyntaxHighlighter } from 'react-syntax-highlighter'
import bash from 'react-syntax-highlighter/dist/esm/languages/prism/bash'
import c from 'react-syntax-highlighter/dist/esm/languages/prism/c'
import cpp from 'react-syntax-highlighter/dist/esm/languages/prism/cpp'
import css from 'react-syntax-highlighter/dist/esm/languages/prism/css'
import diff from 'react-syntax-highlighter/dist/esm/languages/prism/diff'
import go from 'react-syntax-highlighter/dist/esm/languages/prism/go'
import graphql from 'react-syntax-highlighter/dist/esm/languages/prism/graphql'
import ini from 'react-syntax-highlighter/dist/esm/languages/prism/ini'
import java from 'react-syntax-highlighter/dist/esm/languages/prism/java'
import javascript from 'react-syntax-highlighter/dist/esm/languages/prism/javascript'
import json from 'react-syntax-highlighter/dist/esm/languages/prism/json'
import jsx from 'react-syntax-highlighter/dist/esm/languages/prism/jsx'
import kotlin from 'react-syntax-highlighter/dist/esm/languages/prism/kotlin'
import markdown from 'react-syntax-highlighter/dist/esm/languages/prism/markdown'
import markup from 'react-syntax-highlighter/dist/esm/languages/prism/markup'
import python from 'react-syntax-highlighter/dist/esm/languages/prism/python'
import ruby from 'react-syntax-highlighter/dist/esm/languages/prism/ruby'
import rust from 'react-syntax-highlighter/dist/esm/languages/prism/rust'
import sql from 'react-syntax-highlighter/dist/esm/languages/prism/sql'
import toml from 'react-syntax-highlighter/dist/esm/languages/prism/toml'
import tsx from 'react-syntax-highlighter/dist/esm/languages/prism/tsx'
import typescript from 'react-syntax-highlighter/dist/esm/languages/prism/typescript'
import yaml from 'react-syntax-highlighter/dist/esm/languages/prism/yaml'
import { oneDark, oneLight } from 'react-syntax-highlighter/dist/esm/styles/prism'
import { CopyButton } from './CopyButton'
import { useTheme } from '../lib/useTheme'

// The prism-light build ships with no grammars; registering this set (plan
// §8.2) keeps them the only ones bundled. The extra names are aliases for the
// common fence spellings of the same grammar.
const grammars: Array<[string, unknown]> = [
  ['bash', bash],
  ['sh', bash],
  ['shell', bash],
  ['zsh', bash],
  ['c', c],
  ['cpp', cpp],
  ['c++', cpp],
  ['css', css],
  ['diff', diff],
  ['go', go],
  ['golang', go],
  ['graphql', graphql],
  ['ini', ini],
  ['java', java],
  ['javascript', javascript],
  ['js', javascript],
  ['json', json],
  ['jsx', jsx],
  ['kotlin', kotlin],
  ['markdown', markdown],
  ['markup', markup],
  ['html', markup],
  ['xml', markup],
  ['svg', markup],
  ['python', python],
  ['py', python],
  ['ruby', ruby],
  ['rb', ruby],
  ['rust', rust],
  ['rs', rust],
  ['sql', sql],
  ['toml', toml],
  ['tsx', tsx],
  ['typescript', typescript],
  ['ts', typescript],
  ['yaml', yaml],
  ['yml', yaml],
]

const registeredLanguages = new Set<string>()
for (const [name, grammar] of grammars) {
  SyntaxHighlighter.registerLanguage(name, grammar)
  registeredLanguages.add(name)
}

interface CodeBlockProps {
  className?: string
  children?: ReactNode
}

// textOf flattens React children into the raw code text. Markdown entities
// are already decoded by the time the code node reaches this component.
function textOf(node: ReactNode): string {
  if (typeof node === 'string') {
    return node
  }
  if (typeof node === 'number') {
    return String(node)
  }
  if (Array.isArray(node)) {
    return node.map(textOf).join('')
  }
  return ''
}

// CodeBlock is the fenced-code renderer: language label, copy button, wrap
// toggle, line numbers on desktop and light/dark highlighting themes. An
// unregistered language renders as plain text instead of failing.
export function CodeBlock({ className, children }: CodeBlockProps) {
  const [wrap, setWrap] = useState(false)
  const theme = useTheme()
  const match = /language-([\w+#.-]+)/.exec(className ?? '')
  const requested = (match?.[1] ?? '').toLowerCase()
  const language = registeredLanguages.has(requested) ? requested : undefined
  const code = textOf(children)

  return (
    <div className="my-5 overflow-hidden rounded-xl border border-slate-200 bg-slate-50 dark:border-slate-800 dark:bg-slate-900">
      <div className="flex items-center justify-between gap-2 border-b border-slate-200 px-3 py-1.5 dark:border-slate-800">
        <span className="font-mono text-[11px] uppercase tracking-wider text-slate-500">
          {requested || 'text'}
        </span>
        <div className="flex shrink-0 items-center gap-1">
          <button
            type="button"
            onClick={() => setWrap((value) => !value)}
            aria-pressed={wrap}
            className="rounded-md px-2 py-1 text-xs text-slate-600 transition-colors hover:bg-slate-200 dark:text-slate-400 dark:hover:bg-slate-800"
          >
            {wrap ? 'No wrap' : 'Wrap'}
          </button>
          <CopyButton
            text={code}
            className="rounded-md bg-transparent px-2 py-1 text-xs font-medium text-slate-600 transition-colors hover:bg-slate-200 dark:text-slate-400 dark:hover:bg-slate-800"
          />
        </div>
      </div>
      <div className="code-scroll text-[13px] sm:text-sm">
        <SyntaxHighlighter
          language={language}
          style={theme === 'dark' ? oneDark : oneLight}
          showLineNumbers={!wrap}
          wrapLongLines={wrap}
          customStyle={{
            margin: 0,
            padding: '0.75rem',
            background: 'transparent',
            overflow: 'visible',
            fontSize: 'inherit',
          }}
          codeTagProps={{ style: { tabSize: 2, fontSize: 'inherit' } }}
        >
          {code}
        </SyntaxHighlighter>
      </div>
    </div>
  )
}
