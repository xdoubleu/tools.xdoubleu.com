import { useEffect, useRef, useState } from 'react'
import { EpubNavigator, EpubPreferences } from '@readium/navigator'
import { Link, type Locator, type Publication, type TimelineItem } from '@readium/shared'
import { useLocalStorage } from '@/hooks/useLocalStorage'
import {
  loadPublication,
  locatorToPosition,
  overallFraction,
  readiumPreferences,
  resumeLocator,
  sectionIndex,
  sectionStartEntry,
  tocItems
} from '../../lib/readium'
import type { ReaderLocation, ReaderResume, ReaderTocItem } from '../../lib/readerPosition'
import {
  READER_FONT_SIZE_DEFAULT,
  tapDirection,
  type PageTurn,
  type ReaderTheme
} from '../../lib/readerSettings'
import ReaderControls from './ReaderControls'
import ReaderShell, { type ReaderStatus } from './ReaderShell'

interface ReadiumBookReaderProps {
  bookId: string
  /** Where its pages are, if not at the API. */
  pages?: string
  title: string
  onClose: () => void
  /** Fires on every page change after the book opens. */
  onRelocate?: (location: ReaderLocation) => void
  /** Where to open; read once. Defaults to the start. */
  initialPosition?: ReaderResume
}

function appTheme(): ReaderTheme {
  return document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light'
}

const noop = () => {}

/**
 * Runs a navigator call, swallowing a library-internal throw (sync or async) so a race with the
 * iframe's init or teardown degrades to a no-op instead of an unhandled error.
 */
function guarded(call: () => unknown) {
  try {
    const result = call()
    if (result instanceof Promise) result.catch(noop)
  } catch {
    // intentionally ignored
  }
}

/** A navigator that hasn't opened by then never will (a frame it can't reach never settles). */
export const READIUM_LOAD_TIMEOUT_MS = 30_000

type TocEntry = { label?: string; href?: string }

/** Full-screen Readium reader for an original EPUB served as a WebPub. */
export default function ReadiumBookReader({
  bookId,
  pages,
  title,
  onClose,
  onRelocate,
  initialPosition
}: ReadiumBookReaderProps) {
  const containerRef = useRef<HTMLDivElement>(null)
  const [navigator, setNavigator] = useState<EpubNavigator | null>(null)
  const [toc, setToc] = useState<ReaderTocItem[]>([])
  const [status, setStatus] = useState<ReaderStatus>('loading')
  const [location, setLocation] = useState<ReaderLocation | null>(null)
  const [tocEntry, setTocEntry] = useState<TocEntry>({})
  const [startEntry, setStartEntry] = useState<TocEntry>()
  const [storedTheme, setTheme] = useLocalStorage<ReaderTheme | null>('books:reader-theme', null)
  const [fontSize, setFontSize] = useLocalStorage(
    'books:reader-font-size',
    READER_FONT_SIZE_DEFAULT
  )
  const [defaultTheme] = useState(appTheme)
  const theme = storedTheme ?? defaultTheme
  const prefsRef = useRef(readiumPreferences(theme, fontSize))
  // The navigator, only while it is open and not destroyed; every call into it goes through this.
  const liveRef = useRef<EpubNavigator | null>(null)
  const onRelocateRef = useRef(onRelocate)
  const initialPositionRef = useRef(initialPosition)
  useEffect(() => {
    onRelocateRef.current = onRelocate
  }, [onRelocate])

  useEffect(() => {
    let cancelled = false
    let created: EpubNavigator | null = null
    let opened = false
    let loadTimer: ReturnType<typeof setTimeout> | undefined
    let onKey: (e: KeyboardEvent) => void = noop

    const handleLocator = async (pub: Publication, locator: Locator) => {
      const next: ReaderLocation = {
        fraction: overallFraction(pub, locator),
        section: Math.max(0, sectionIndex(pub, locator.href))
      }
      // On a section's first page its own entry wins over a subsection heading further down
      // the screen.
      const start =
        (locator.locations.progression ?? 0) === 0
          ? sectionStartEntry(pub.manifest.toc?.items, locator.href)
          : undefined
      if (!cancelled) {
        setLocation(next)
        setStartEntry(start && { label: start.title, href: start.href })
      }
      if (!opened) return
      const position = await locatorToPosition(pub, locator)
      if (!cancelled) onRelocateRef.current?.({ ...next, position })
    }

    // Readium picks the TOC fragment that has started on screen from the rendered layout.
    const handleTimelineItem = (item: TimelineItem | undefined) => {
      const link = item && created?.timeline.tocEntryFor(item)?.link
      if (!cancelled) setTocEntry({ label: link?.title, href: link?.href })
    }

    void (async () => {
      try {
        const pub = await loadPublication(bookId, pages)
        const items = tocItems(pub.manifest.toc?.items)
        const [initial, positions] = await Promise.all([
          resumeLocator(pub, initialPositionRef.current),
          pub.positionsFromManifest().catch(() => [])
        ])
        // The navigator can't place any locator without positions and renders nothing.
        if (positions.length === 0) throw new Error('no positions')
        if (cancelled) return
        const turn = (direction: PageTurn | null) => {
          const live = liveRef.current
          if (!live) return
          if (direction === 'left') guarded(() => live.goBackward(false, noop))
          if (direction === 'right') guarded(() => live.goForward(false, noop))
        }
        const container = containerRef.current!
        const nav = new EpubNavigator(
          container,
          pub,
          {
            frameLoaded: noop,
            positionChanged: (locator) => void handleLocator(pub, locator),
            viewportChanged: noop,
            timelineItemChanged: handleTimelineItem,
            tap: (e) => {
              const area = container.getBoundingClientRect()
              const direction = tapDirection(e.x, area.left, area.width)
              turn(direction)
              return direction !== null
            },
            click: () => false,
            zoom: noop,
            miscPointer: noop,
            scroll: noop,
            customEvent: noop,
            handleLocator: () => false,
            textSelected: noop,
            contentProtection: noop,
            contextMenu: noop,
            peripheral: noop
          },
          positions,
          initial,
          { preferences: prefsRef.current, defaults: {} }
        )
        created = nav
        await Promise.race([
          nav.load(),
          new Promise((_, reject) => {
            loadTimer = setTimeout(
              () => reject(new Error('navigator load timed out')),
              READIUM_LOAD_TIMEOUT_MS
            )
          })
        ])
        clearTimeout(loadTimer)
        if (cancelled) return
        onKey = (e) => {
          if (e.target instanceof Element && e.target.closest('[role="dialog"]')) return
          if (e.key === 'ArrowLeft') turn('left')
          if (e.key === 'ArrowRight') turn('right')
        }
        window.addEventListener('keydown', onKey)
        setToc(items)
        setNavigator(nav)
        setStatus('ready')
        opened = true
        liveRef.current = nav
      } catch {
        if (!cancelled) setStatus('error')
      }
    })()

    return () => {
      cancelled = true
      liveRef.current = null
      clearTimeout(loadTimer)
      window.removeEventListener('keydown', onKey)
      guarded(() => created?.destroy())
    }
  }, [bookId, pages])

  useEffect(() => {
    prefsRef.current = readiumPreferences(theme, fontSize)
    const live = liveRef.current
    if (live) guarded(() => live.submitPreferences(new EpubPreferences(prefsRef.current)))
  }, [navigator, theme, fontSize])

  return (
    <ReaderShell
      title={title}
      onClose={onClose}
      containerRef={containerRef}
      status={status}
      theme={theme}
      fraction={location?.fraction ?? 0}
      tocLabel={(startEntry ?? tocEntry).label}
      controls={
        navigator && (
          <ReaderControls
            toc={toc}
            onGoTo={(href) => {
              const live = liveRef.current
              if (live) guarded(() => live.goLink(new Link({ href }), false, noop))
            }}
            reflowable
            currentHref={(startEntry ?? tocEntry).href}
            theme={theme}
            onThemeChange={setTheme}
            fontSize={fontSize}
            onFontSizeChange={setFontSize}
          />
        )
      }
    />
  )
}
