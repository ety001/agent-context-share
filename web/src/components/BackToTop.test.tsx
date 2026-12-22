import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { BackToTop } from './BackToTop'

const innerHeight = 800
const threshold = innerHeight * 0.75

// jsdom exposes scrollY/innerHeight as read-only prototype getters; the tests
// shadow them with configurable own properties so a scroll can be simulated.
function setScroll(scrollY: number, height = innerHeight) {
  Object.defineProperty(window, 'scrollY', { configurable: true, value: scrollY })
  Object.defineProperty(window, 'innerHeight', { configurable: true, value: height })
}

// Scroll events are dispatched inside act so the visibility update flushes
// before the assertion runs.
function dispatchScroll() {
  act(() => {
    window.dispatchEvent(new Event('scroll'))
  })
}

function stubScrollTo() {
  const spy = vi.fn()
  Object.defineProperty(window, 'scrollTo', { configurable: true, value: spy })
  return spy
}

// jsdom (without pretendToBeVisual) has no requestAnimationFrame; run the
// scheduled callbacks synchronously so dispatching a scroll updates state in
// the same act() batch.
function stubRequestAnimationFrame() {
  Object.defineProperty(window, 'requestAnimationFrame', {
    configurable: true,
    value: (cb: FrameRequestCallback) => {
      cb(0)
      return 0
    },
  })
  Object.defineProperty(window, 'cancelAnimationFrame', { configurable: true, value: vi.fn() })
}

describe('BackToTop', () => {
  beforeEach(() => {
    stubRequestAnimationFrame()
    setScroll(0)
  })

  afterEach(() => {
    Reflect.deleteProperty(window, 'requestAnimationFrame')
    Reflect.deleteProperty(window, 'cancelAnimationFrame')
    Reflect.deleteProperty(window, 'scrollY')
    Reflect.deleteProperty(window, 'innerHeight')
    Reflect.deleteProperty(window, 'scrollTo')
    vi.restoreAllMocks()
  })

  it('stays hidden while the page is near the top', () => {
    render(<BackToTop />)

    expect(screen.queryByRole('button', { name: 'Back to top' })).not.toBeInTheDocument()
  })

  it('appears only after scrolling past one screen', () => {
    render(<BackToTop />)

    // Exactly one screen minus a hair: still below the threshold.
    setScroll(Math.floor(threshold))
    dispatchScroll()
    expect(screen.queryByRole('button', { name: 'Back to top' })).not.toBeInTheDocument()

    setScroll(Math.floor(threshold) + 1)
    dispatchScroll()
    expect(screen.getByRole('button', { name: 'Back to top' })).toBeInTheDocument()
  })

  it('scrolls back to the top smoothly when clicked', () => {
    const scrollTo = stubScrollTo()
    render(<BackToTop />)

    setScroll(threshold + 1)
    dispatchScroll()
    fireEvent.click(screen.getByRole('button', { name: 'Back to top' }))

    expect(scrollTo).toHaveBeenCalledExactlyOnceWith({ top: 0, behavior: 'smooth' })
  })

  it('jumps instead of animating when the user prefers reduced motion', () => {
    const matchMedia = vi.fn().mockImplementation((query: string) => ({
      matches: query === '(prefers-reduced-motion: reduce)',
      media: query,
    }))
    Object.defineProperty(window, 'matchMedia', { configurable: true, value: matchMedia })
    const scrollTo = stubScrollTo()
    render(<BackToTop />)

    setScroll(threshold + 1)
    dispatchScroll()
    fireEvent.click(screen.getByRole('button', { name: 'Back to top' }))

    expect(scrollTo).toHaveBeenCalledExactlyOnceWith({ top: 0, behavior: 'auto' })
  })

  it('hides again after the page is back near the top', () => {
    render(<BackToTop />)

    setScroll(threshold + 1)
    dispatchScroll()
    expect(screen.getByRole('button', { name: 'Back to top' })).toBeInTheDocument()

    setScroll(0)
    dispatchScroll()
    expect(screen.queryByRole('button', { name: 'Back to top' })).not.toBeInTheDocument()
  })

  it('removes its scroll listener on unmount', () => {
    const { unmount } = render(<BackToTop />)
    const removeSpy = vi.spyOn(window, 'removeEventListener')

    unmount()

    expect(removeSpy).toHaveBeenCalledWith('scroll', expect.any(Function))
    removeSpy.mockRestore()

    // A scroll after unmount must not bring the button back.
    setScroll(threshold + 1)
    dispatchScroll()
    expect(screen.queryByRole('button', { name: 'Back to top' })).not.toBeInTheDocument()
  })
})
