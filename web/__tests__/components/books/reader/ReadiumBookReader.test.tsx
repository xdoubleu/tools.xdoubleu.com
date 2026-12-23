import type React from 'react'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'

type TimelineItem = { references: string[] }

type LocatorEvent = { x: number; y: number }
type Listeners = {
  positionChanged: (locator: unknown) => void
  timelineItemChanged: (item: TimelineItem | undefined) => void
  tap: (e: LocatorEvent) => boolean
}

const mockLoadPublication = vi.fn()
const mockResumeLocator = vi.fn()
const mockLocatorToPosition = vi.fn()
let nav: FakeNavigator | null = null
let loadError: Error | null = null
let loadHangs = false
let prefsFail = false

/** What EpubNavigator is constructed with; the fake keeps the third and fifth. */
type NavigatorArgs = [HTMLElement, unknown, Listeners, unknown, unknown]

class FakeNavigator {
  listeners: Listeners
  initial: unknown
  load = vi.fn(async () => {
    if (loadError) throw loadError
    if (loadHangs) await new Promise(() => {})
  })
  destroy = vi.fn(async () => {})
  submitPreferences = vi.fn(async () => {
    if (prefsFail) throw new Error('late')
  })
  goBackward = vi.fn()
  goForward = vi.fn()
  goLink = vi.fn()
  timeline = {
    tocEntryFor: (item: TimelineItem) => {
      const href = item.references[0]
      const title = { 'res/ch1.xhtml#top': 'Chapter 1', 'res/part.xhtml': 'Part' }[href!]
      return title ? { link: { href, title } } : undefined
    }
  }
  constructor(...[, , listeners, , initial]: NavigatorArgs) {
    this.listeners = listeners
    this.initial = initial
    // eslint-disable-next-line @typescript-eslint/no-this-alias -- exposes the instance to tests
    nav = this
  }
}

vi.mock('@readium/navigator', () => ({
  EpubNavigator: function (...args: ConstructorParameters<typeof FakeNavigator>) {
    return new FakeNavigator(...args)
  },
  EpubPreferences: function (prefs: unknown) {
    return { prefs }
  }
}))
vi.mock('@readium/shared', () => ({
  Link: function (values: unknown) {
    return { values }
  }
}))
vi.mock('@/lib/books/readium', () => ({
  loadPublication: (...a: unknown[]) => mockLoadPublication(...a),
  resumeLocator: (...a: unknown[]) => mockResumeLocator(...a),
  locatorToPosition: (...a: unknown[]) => mockLocatorToPosition(...a),
  overallFraction: () => 0.25,
  sectionIndex: () => 1,
  sectionStartEntry: (_items: unknown, href: string) =>
    href === 'res/part.xhtml' ? { href, title: 'Part' } : undefined,
  tocItems: (items: unknown[] | undefined) => items ?? [],
  readiumPreferences: (theme: string, size: number) => ({ theme, size })
}))

import ReadiumBookReader, {
  READIUM_LOAD_TIMEOUT_MS
} from '@/components/books/reader/ReadiumBookReader'

const positions = [{ href: 'res/ch2.xhtml', locations: { position: 1 } }]

const toc = [
  {
    label: 'Part',
    href: 'res/part.xhtml',
    subitems: [{ label: 'Chapter 1', href: 'res/ch1.xhtml#top' }]
  },
  { label: 'Group' }
]

async function renderReader(props: Partial<React.ComponentProps<typeof ReadiumBookReader>> = {}) {
  const onClose = vi.fn()
  const onRelocate = vi.fn()
  render(
    <ReadiumBookReader
      bookId="b1"
      title="Dune"
      onClose={onClose}
      onRelocate={onRelocate}
      {...props}
    />
  )
  await waitFor(() => expect(nav?.load).toHaveBeenCalled())
  return { onClose, onRelocate }
}

beforeEach(() => {
  nav = null
  loadError = null
  loadHangs = false
  prefsFail = false
  localStorage.clear()
  mockLoadPublication.mockResolvedValue({
    manifest: { toc: { items: toc } },
    positionsFromManifest: () => Promise.resolve(positions)
  })
  mockResumeLocator.mockResolvedValue({ href: 'res/ch2.xhtml' })
  mockLocatorToPosition.mockResolvedValue({ href: 'ch2.xhtml', offset: 7 })
  // eslint-disable-next-line @typescript-eslint/no-unsafe-type-assertion -- only left/width are read
  Element.prototype.getBoundingClientRect = () => ({ left: 0, width: 300 }) as DOMRect
})

describe('ReadiumBookReader', () => {
  it('opens at the resume locator and shows the title and controls', async () => {
    await renderReader({ initialPosition: { percent: 40 } })
    expect(mockLoadPublication).toHaveBeenCalledWith('b1')
    expect(mockResumeLocator).toHaveBeenCalledWith(expect.anything(), { percent: 40 })
    expect(nav?.initial).toEqual({ href: 'res/ch2.xhtml' })
    expect(screen.getByText('Dune')).toBeInTheDocument()
    expect(await screen.findByRole('button', { name: 'Contents' })).toBeInTheDocument()
  })

  it('reports page turns with the neutral position, but not the opening location', async () => {
    const { onRelocate } = await renderReader()
    await screen.findByRole('button', { name: 'Contents' })
    act(() => nav!.listeners.positionChanged({ href: 'res/ch2.xhtml', locations: {} }))
    await waitFor(() => expect(onRelocate).toHaveBeenCalledTimes(1))
    expect(onRelocate).toHaveBeenCalledWith(
      expect.objectContaining({
        fraction: 0.25,
        section: 1,
        position: { href: 'ch2.xhtml', offset: 7 }
      })
    )
    expect(screen.getByRole('progressbar')).toHaveAttribute('aria-valuenow', '25')
  })

  it('turns pages on edge taps and arrow keys', async () => {
    await renderReader()
    await screen.findByRole('button', { name: 'Contents' })
    expect(nav!.listeners.tap({ x: 10, y: 0 })).toBe(true)
    expect(nav!.goBackward).toHaveBeenCalledTimes(1)
    expect(nav!.listeners.tap({ x: 290, y: 0 })).toBe(true)
    expect(nav!.goForward).toHaveBeenCalledTimes(1)
    expect(nav!.listeners.tap({ x: 150, y: 0 })).toBe(false)

    fireEvent.keyDown(window, { key: 'ArrowLeft' })
    fireEvent.keyDown(window, { key: 'ArrowRight' })
    expect(nav!.goBackward).toHaveBeenCalledTimes(2)
    expect(nav!.goForward).toHaveBeenCalledTimes(2)
  })

  it('navigates from the contents drawer', async () => {
    await renderReader()
    fireEvent.click(await screen.findByRole('button', { name: 'Contents' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Chapter 1' }))
    expect(nav!.goLink).toHaveBeenCalledWith(
      expect.objectContaining({ values: { href: 'res/ch1.xhtml#top' } }),
      false,
      expect.any(Function)
    )
  })

  it('applies reader settings as navigator preferences', async () => {
    await renderReader()
    await screen.findByRole('button', { name: 'Contents' })
    await waitFor(() => expect(nav!.submitPreferences).toHaveBeenCalled())
  })

  it('shows an error when the book fails to open', async () => {
    loadError = new Error('boom')
    render(<ReadiumBookReader bookId="b1" title="Dune" onClose={vi.fn()} />)
    expect(await screen.findByText(/couldn.t load|failed|error/i)).toBeInTheDocument()
  })

  it('shows an error instead of spinning when the navigator never finishes loading', async () => {
    loadHangs = true
    vi.useFakeTimers()
    try {
      render(<ReadiumBookReader bookId="b1" title="Dune" onClose={vi.fn()} />)
      await waitFor(() => expect(nav?.load).toHaveBeenCalled())
      expect(screen.getByText('Loading book…')).toBeInTheDocument()
      await act(async () => {
        vi.advanceTimersByTime(READIUM_LOAD_TIMEOUT_MS)
      })
      expect(screen.getByText(/couldn.t load|failed|error/i)).toBeInTheDocument()
      expect(screen.queryByText('Loading book…')).not.toBeInTheDocument()
    } finally {
      vi.useRealTimers()
    }
  })

  it('shows an error instead of a blank page when the book has no positions', async () => {
    mockLoadPublication.mockResolvedValue({
      manifest: {},
      positionsFromManifest: () => Promise.resolve([])
    })
    render(<ReadiumBookReader bookId="b1" title="Dune" onClose={vi.fn()} />)
    expect(await screen.findByText(/couldn.t load|failed|error/i)).toBeInTheDocument()
    expect(nav).toBeNull()
  })

  it('closes and destroys the navigator on unmount', async () => {
    const onClose = vi.fn()
    const { unmount } = render(<ReadiumBookReader bookId="b1" title="Dune" onClose={onClose} />)
    await waitFor(() => expect(nav?.load).toHaveBeenCalled())
    fireEvent.click(screen.getByRole('button', { name: 'Close reader' }))
    expect(onClose).toHaveBeenCalled()
    unmount()
    expect(nav!.destroy).toHaveBeenCalled()
  })

  it('labels the section Readium reports on screen and highlights it in the contents', async () => {
    await renderReader()
    await screen.findByRole('button', { name: 'Contents' })
    act(() => nav!.listeners.timelineItemChanged({ references: ['res/part.xhtml'] }))
    expect(await screen.findByText('Part')).toBeInTheDocument()
    act(() => nav!.listeners.timelineItemChanged({ references: ['res/ch1.xhtml#top'] }))
    expect(await screen.findByText('Chapter 1')).toBeInTheDocument()
    expect(screen.queryByText('Part')).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Contents' }))
    expect(await screen.findByRole('button', { name: 'Chapter 1' })).toHaveAttribute(
      'aria-current',
      'location'
    )
  })

  it('labels a section start with the section entry, not a subsection on the same screen', async () => {
    await renderReader()
    await screen.findByRole('button', { name: 'Contents' })
    act(() => nav!.listeners.timelineItemChanged({ references: ['res/ch1.xhtml#top'] }))
    expect(await screen.findByText('Chapter 1')).toBeInTheDocument()
    act(() =>
      nav!.listeners.positionChanged({
        href: 'res/part.xhtml',
        locations: { progression: 0 }
      })
    )
    expect(await screen.findByText('Part')).toBeInTheDocument()
    expect(screen.queryByText('Chapter 1')).not.toBeInTheDocument()
    act(() =>
      nav!.listeners.positionChanged({
        href: 'res/part.xhtml',
        locations: { progression: 0.4 }
      })
    )
    expect(await screen.findByText('Chapter 1')).toBeInTheDocument()
  })

  it('clears the section label when no contents entry covers the page', async () => {
    await renderReader()
    await screen.findByRole('button', { name: 'Contents' })
    act(() => nav!.listeners.timelineItemChanged({ references: ['res/ch1.xhtml#top'] }))
    expect(await screen.findByText('Chapter 1')).toBeInTheDocument()
    act(() => nav!.listeners.timelineItemChanged({ references: ['res/other.xhtml'] }))
    await waitFor(() => expect(screen.queryByText('Chapter 1')).not.toBeInTheDocument())
    act(() => nav!.listeners.timelineItemChanged(undefined))
    expect(screen.queryByText('Chapter 1')).not.toBeInTheDocument()
  })

  it('ignores arrow keys while a dialog is open', async () => {
    await renderReader()
    fireEvent.click(await screen.findByRole('button', { name: 'Contents' }))
    const dialog = await screen.findByRole('dialog')
    fireEvent.keyDown(dialog, { key: 'ArrowRight' })
    expect(nav!.goForward).not.toHaveBeenCalled()
  })

  it('ignores page changes before the book has opened', async () => {
    const { onRelocate } = await renderReader()
    act(() => nav!.listeners.positionChanged({ href: 'res/ch2.xhtml', locations: {} }))
    expect(onRelocate).not.toHaveBeenCalled()
  })

  it('does not build a navigator when unmounted while loading', async () => {
    let resolve: (pub: unknown) => void = () => {}
    mockLoadPublication.mockReturnValue(new Promise((r) => (resolve = r)))
    const { unmount } = render(<ReadiumBookReader bookId="b1" title="Dune" onClose={vi.fn()} />)
    unmount()
    await act(async () => {
      resolve({ manifest: {}, positionsFromManifest: () => Promise.resolve(positions) })
    })
    expect(nav).toBeNull()
  })

  describe('navigator calls that throw', () => {
    it('swallows sync and async throws from turns, preferences and goLink', async () => {
      prefsFail = true
      await renderReader()
      await screen.findByRole('button', { name: 'Contents' })
      const boom = () => {
        throw new TypeError('_readium_cssSelectorGenerator')
      }
      nav!.goForward.mockImplementation(boom)
      nav!.goBackward.mockImplementation(() => Promise.reject(new Error('late')))
      nav!.goLink.mockImplementation(boom)
      expect(() => fireEvent.keyDown(window, { key: 'ArrowRight' })).not.toThrow()
      expect(() => fireEvent.keyDown(window, { key: 'ArrowLeft' })).not.toThrow()
      fireEvent.click(screen.getByRole('button', { name: 'Contents' }))
      expect(() => fireEvent.click(screen.getByRole('button', { name: 'Chapter 1' }))).not.toThrow()
      expect(nav!.goForward).toHaveBeenCalled()
      expect(nav!.goLink).toHaveBeenCalled()
      expect(nav!.submitPreferences).toHaveBeenCalled()
    })

    it('does not touch the navigator after unmount, and survives a throwing destroy', async () => {
      const { unmount } = render(<ReadiumBookReader bookId="b1" title="Dune" onClose={vi.fn()} />)
      await screen.findByRole('button', { name: 'Contents' })
      const n = nav!
      n.destroy.mockImplementation(() => {
        throw new Error('destroy')
      })
      const tap = n.listeners.tap
      expect(() => unmount()).not.toThrow()
      tap({ x: 290, y: 0 })
      fireEvent.keyDown(window, { key: 'ArrowRight' })
      expect(n.goForward).not.toHaveBeenCalled()
    })

    it('does not call the navigator before it has opened', async () => {
      loadHangs = true
      render(<ReadiumBookReader bookId="b1" title="Dune" onClose={vi.fn()} />)
      await waitFor(() => expect(nav?.load).toHaveBeenCalled())
      nav!.listeners.tap({ x: 290, y: 0 })
      expect(nav!.goForward).not.toHaveBeenCalled()
    })
  })
})
