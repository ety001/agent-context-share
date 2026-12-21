import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { CodeBlock } from './CodeBlock'

describe('CodeBlock', () => {
  beforeEach(() => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    })
  })

  it('renders the language label and copies the exact code', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    })
    render(<CodeBlock className="language-go">{'package main\n\nfunc main() {}'}</CodeBlock>)
    expect(screen.getByText('go')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Copy' }))
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith('package main\n\nfunc main() {}')
    })
  })

  it('toggles wrapping', () => {
    render(<CodeBlock className="language-json">{'{"a": 1}'}</CodeBlock>)
    const toggle = screen.getByRole('button', { name: 'Wrap' })
    expect(toggle).toHaveAttribute('aria-pressed', 'false')
    fireEvent.click(toggle)
    expect(screen.getByRole('button', { name: 'No wrap' })).toHaveAttribute('aria-pressed', 'true')
  })

  it('renders unregistered languages as plain text', () => {
    render(<CodeBlock className="language-notagrammar">SELECT 1</CodeBlock>)
    expect(screen.getByText('notagrammar')).toBeInTheDocument()
    expect(screen.getByText('SELECT 1')).toBeInTheDocument()
  })

  it('labels unlabeled blocks as text', () => {
    render(<CodeBlock>{'plain'}</CodeBlock>)
    expect(screen.getByText('text')).toBeInTheDocument()
    expect(screen.getByText('plain')).toBeInTheDocument()
  })
})
