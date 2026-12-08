import { create } from '@bufbuild/protobuf'
import {
  BookSchema,
  UserBookSchema,
  GetSeriesResponseSchema,
  LibraryResponseSchema,
  SeriesState,
  SeriesSummarySchema,
  NextSeriesVolumeSchema,
  type GetSeriesResponse
} from '@/lib/gen/books/v1/library_pb'
import {
  buildSeriesSummaries,
  seriesNudge,
  groupSeries,
  formatSeriesPosition,
  parseSeriesPosition,
  parseSeriesPositionEnd,
  volumeCount,
  seriesDescription,
  seriesHref,
  inProgressSeries,
  nextVolumeLabel,
  seriesBacklogLine,
  seriesLabel,
  seriesStateLabel
} from '@/lib/books/series'

const ub = (id: string, status: string, seriesName: string, seriesTotal = 0) => ({
  id,
  bookId: id,
  status,
  book: { id, title: id, seriesName, seriesTotal }
})

describe('series helpers', () => {
  it('formats labels and links', () => {
    expect(seriesHref('Discworld: Death')).toBe('/books/series/Discworld%3A%20Death')
    expect(formatSeriesPosition(undefined)).toBe('')
    expect(formatSeriesPosition(0)).toBe('#0')
    expect(formatSeriesPosition(1.5)).toBe('#1.5')
    expect(seriesLabel({ seriesName: '', seriesPosition: 1 })).toBe('')
    expect(seriesLabel({ seriesName: 'Discworld', seriesPosition: 4 })).toBe('Discworld #4')
    expect(seriesLabel({ seriesName: 'Discworld', seriesPosition: undefined })).toBe('Discworld')
  })

  it('summarizes each series across the library', () => {
    const library = create(LibraryResponseSchema, {
      reading: [ub('a', 'currently-reading', 'Saga')],
      finished: [ub('b', 'read', 'Saga', 7), ub('c', 'read', 'Alpha')],
      wishlist: [ub('d', 'to-read', '')],
      shelves: [{ name: 'zines', books: [ub('e', 'zines', 'Alpha')] }]
    })
    expect(buildSeriesSummaries(library)).toEqual([
      { name: 'Alpha', owned: 2, read: 1, total: 2 },
      { name: 'Saga', owned: 2, read: 1, total: 7 }
    ])
    expect(buildSeriesSummaries(null)).toEqual([])
  })

  it('parses the edit form position', () => {
    expect(parseSeriesPosition('', '3')).toBeUndefined()
    expect(parseSeriesPosition('  ', '3')).toBeUndefined()
    expect(parseSeriesPosition('Saga', ' ')).toBeUndefined()
    expect(parseSeriesPosition('Saga', '-1')).toBeUndefined()
    expect(parseSeriesPosition('Saga', 'abc')).toBeUndefined()
    expect(parseSeriesPosition('Saga', '0')).toBe(0)
    expect(parseSeriesPosition('Saga', '2.5')).toBe(2.5)
  })

  it('parses the edit form covered range', () => {
    expect(parseSeriesPositionEnd('Saga', '1', '5')).toBe(5)
    expect(parseSeriesPositionEnd('Saga', '1', '')).toBeUndefined()
    expect(parseSeriesPositionEnd('Saga', '1', '1')).toBeUndefined()
    expect(parseSeriesPositionEnd('Saga', '3', '2')).toBeUndefined()
    expect(parseSeriesPositionEnd('Saga', '', '5')).toBeUndefined()
    expect(parseSeriesPositionEnd('', '1', '5')).toBeUndefined()
    expect(parseSeriesPositionEnd('Saga', '1', 'x')).toBeUndefined()
  })

  it('counts every volume an omnibus covers', () => {
    expect(volumeCount({ seriesPosition: 1, seriesPositionEnd: 5 })).toBe(5)
    expect(volumeCount({ seriesPosition: 1, seriesPositionEnd: undefined })).toBe(1)
    expect(volumeCount({ seriesPosition: undefined, seriesPositionEnd: 5 })).toBe(1)
    expect(volumeCount({ seriesPosition: 2, seriesPositionEnd: 2 })).toBe(1)

    const omnibus = {
      id: 'o',
      bookId: 'o',
      status: 'read',
      book: { id: 'o', title: 'o', seriesName: 'Saga', seriesPosition: 1, seriesPositionEnd: 5 }
    }
    const library = create(LibraryResponseSchema, { finished: [omnibus] })
    expect(buildSeriesSummaries(library)).toEqual([
      { name: 'Saga', owned: 5, read: 5, total: 5 }
    ])
  })

  it('counts omnibus volumes as read on a series page', () => {
    const series = create(GetSeriesResponseSchema, {
      name: 'Saga',
      total: 6,
      entries: [
        {
          position: 1,
          userBook: {
            id: 'o',
            status: 'read',
            book: { title: 'o', seriesPosition: 1, seriesPositionEnd: 5 }
          }
        },
        { position: 2, external: { title: 'two' }, coveredBy: { id: 'o', status: 'read' } },
        { position: 6, external: { title: 'six' } }
      ]
    })
    expect(seriesDescription(series)).toBe('5 of 6 read · 5 in your library · 1 missing')
  })

  it('describes a series page', () => {
    const series = (total: number, statuses: (string | null)[]): GetSeriesResponse =>
      create(GetSeriesResponseSchema, {
        name: 'Saga',
        total,
        entries: statuses.map((s, i) =>
          s === null
            ? { position: i, external: { title: `x${i}` } }
            : { position: i, userBook: { id: `u${i}`, status: s } }
        )
      })
    expect(seriesDescription(series(7, ['read', 'to-read', null]))).toBe(
      '1 of 7 read · 2 in your library · 1 missing'
    )
    expect(seriesDescription(series(0, ['read']))).toBe('1 of 1 read · 1 in your library')
  })
})

describe('inProgressSeries', () => {
  const library = create(LibraryResponseSchema, {
    finished: [ub('a', 'read', 'Zeta', 3)]
  })
  it('keeps only in-progress series, sorted, with read counts', () => {
    const out = inProgressSeries(library, [
      create(SeriesSummarySchema, { name: 'Zeta', state: SeriesState.IN_PROGRESS, total: 0 }),
      create(SeriesSummarySchema, { name: 'Alpha', state: SeriesState.IN_PROGRESS, total: 5 }),
      create(SeriesSummarySchema, { name: 'Gone', state: SeriesState.DROPPED, total: 2 })
    ])
    expect(out.map((s) => s.name)).toEqual(['Alpha', 'Zeta'])
    expect(out[0]).toMatchObject({ read: 0, total: 5 })
    expect(out[1]).toMatchObject({ read: 1, total: 1 })
  })

  it('is empty before the series load', () => {
    expect(inProgressSeries(library, undefined)).toEqual([])
  })

  it('labels the next volume', () => {
    expect(nextVolumeLabel(create(NextSeriesVolumeSchema, { position: 4, title: 'Mort' }))).toBe(
      '#4 Mort'
    )
    expect(nextVolumeLabel(create(NextSeriesVolumeSchema, { title: 'Mort' }))).toBe('Mort')
  })
})

describe('groupSeries', () => {
  it('maps states to groups with read counts, skipping unspecified', () => {
    const listed = [
      create(SeriesSummarySchema, { name: 'A', state: SeriesState.IN_PROGRESS, total: 5 }),
      create(SeriesSummarySchema, { name: 'B', state: SeriesState.WANTED, total: 3 }),
      create(SeriesSummarySchema, { name: 'C', state: SeriesState.UNSPECIFIED })
    ]
    const library = [{ name: 'A', owned: 6, read: 2, total: 6 }]
    expect(groupSeries(listed, library)).toEqual([
      { name: 'A', owned: 6, read: 2, total: 6, group: 'in-progress' },
      { name: 'B', owned: 0, read: 0, total: 3, group: 'wanted' }
    ])
  })
})

describe('seriesBacklogLine / seriesStateLabel', () => {
  it('summarises the count and next volume', () => {
    const s = (o: object) => create(SeriesSummarySchema, o)
    expect(seriesBacklogLine(s({ total: 5, next: { position: 1, title: 'A' } }))).toBe(
      '5 volumes, next #1'
    )
    expect(seriesBacklogLine(s({ total: 1, next: { title: 'A' } }))).toBe('1 volume, next A')
    expect(seriesBacklogLine(s({ total: 0, next: { position: 2.5, title: 'A' } }))).toBe(
      'next #2.5'
    )
    expect(seriesBacklogLine(s({ total: 3 }))).toBe('3 volumes, all read')
  })

  it('labels each state', () => {
    expect(seriesStateLabel(SeriesState.WANTED)).toBe('Wanted')
    expect(seriesStateLabel(SeriesState.UNSPECIFIED)).toBe('')
  })
})

describe('seriesNudge', () => {
  const ub = (name: string, updatedAt: string) =>
    create(UserBookSchema, {
      status: 'read',
      updatedAt,
      book: create(BookSchema, { title: 't', seriesName: name })
    })
  const lib = create(LibraryResponseSchema, {
    finished: [ub('Old', '2026-01-01T00:00:00Z'), ub('Recent', '2026-05-01T00:00:00Z')]
  })
  const s = (name: string, state: SeriesState, position = 2) =>
    create(SeriesSummarySchema, {
      name,
      state,
      next: create(NextSeriesVolumeSchema, { position, title: `${name} 2` })
    })
  const unrelated = { title: 'Other', seriesName: '', seriesPosition: undefined }

  it('points an unrelated book at the most recently read in-progress series', () => {
    const listed = [s('Old', SeriesState.IN_PROGRESS), s('Recent', SeriesState.IN_PROGRESS)]
    expect(seriesNudge(lib, listed, unrelated)?.name).toBe('Recent')
  })

  it('stays quiet for the next volume itself', () => {
    const listed = [s('Old', SeriesState.IN_PROGRESS), s('Recent', SeriesState.IN_PROGRESS)]
    const next = { title: 'x', seriesName: 'Old', seriesPosition: 2 }
    expect(seriesNudge(lib, listed, next)).toBeUndefined()
  })

  it('matches an unordered next volume by title', () => {
    const listed = [
      create(SeriesSummarySchema, {
        name: 'Old',
        state: SeriesState.IN_PROGRESS,
        next: create(NextSeriesVolumeSchema, { title: 'Mort' })
      })
    ]
    expect(seriesNudge(lib, listed, { title: 'Mort', seriesName: 'Old' })).toBeUndefined()
    expect(seriesNudge(lib, listed, { title: 'Other', seriesName: 'Old' })?.name).toBe('Old')
  })

  it('ignores dropped, finished and wanted series', () => {
    const listed = [
      s('Recent', SeriesState.DROPPED),
      s('Old', SeriesState.WANTED),
      s('Done', SeriesState.FINISHED)
    ]
    expect(seriesNudge(lib, listed, unrelated)).toBeUndefined()
    expect(seriesNudge(lib, undefined, unrelated)).toBeUndefined()
  })
})
