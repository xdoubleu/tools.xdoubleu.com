import { address, readView, select, viewHref, type Book, type View } from './library'

const book = (id: string, more: Partial<Book> = {}): Book => ({
  id,
  book: { id, title: id, authors: [], hasContent: false },
  status: 'to-read',
  tags: [],
  formats: [],
  finishedAt: [],
  progressMode: 'pages',
  currentPage: 0,
  progressPercent: 0,
  addedAt: '2029-01-01T00:00:00Z',
  ...more
})

const view = (more: Partial<View> = {}): View => ({
  shelf: 'all',
  tag: [],
  owned: [],
  format: [],
  kobo: [],
  sort: '',
  desc: false,
  table: false,
  page: 1,
  ...more
})

describe('library view', () => {
  it('reads several values for one filter from the address', () => {
    const got = readView(
      new URLSearchParams(
        'shelf=read&tag=fantasy&tag=sci-fi&owned=physical&owned=digital&format=epub&format=pdf&kobo=yes&sort=title&order=desc&as=table&page=2'
      )
    )
    expect(got).toEqual({
      shelf: 'read',
      tag: ['fantasy', 'sci-fi'],
      owned: ['physical', 'digital'],
      format: ['epub', 'pdf'],
      kobo: ['yes'],
      sort: 'title',
      desc: true,
      table: true,
      page: 2
    })
    expect(readView(new URLSearchParams('')).page).toBe(1)
  })

  it('writes repeated values, skipping empty ones', () => {
    expect(
      address('/library', {
        shelf: '',
        format: ['epub', 'pdf'],
        tag: [],
        q: 'dune'
      })
    ).toBe('/library?format=epub&format=pdf&q=dune')
    expect(address('/library', { q: '' })).toBe('/library')
    expect(viewHref(view({ format: ['epub', 'pdf'], tag: ['fantasy'], page: 2 }))).toBe(
      '/library?tag=fantasy&format=epub&format=pdf&page=2'
    )
  })

  it('filters with several values in each list', () => {
    const books = [
      book('pdf', { formats: ['pdf'], tags: ['fantasy'] }),
      book('epub', { formats: ['epub'], tags: ['sci-fi'] }),
      book('both', { formats: ['epub', 'pdf'], tags: ['fantasy', 'kobo-sync'] })
    ]
    const picked = select(books, view({ format: ['pdf', 'epub'] }))
    expect(picked.count).toBe(3)
    expect(picked.more).toBe(false)
    expect(select(books, view({ format: ['kepub'] })).count).toBe(0)
    expect(select(books, view({ tag: ['sci-fi'] })).count).toBe(1)
    expect(select(books, view({ tag: ['fantasy', 'sci-fi'] })).count).toBe(3)
    expect(select(books, view({ kobo: ['yes'] })).count).toBe(1)
    expect(select(books, view({ kobo: ['no'] })).count).toBe(2)
  })
})
