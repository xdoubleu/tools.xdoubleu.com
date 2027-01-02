import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const now = Temporal.Instant.from('2029-06-15T12:00:00Z')

const catalog = (id: string, title: string, more = {}) => ({
  id,
  title,
  authors: ['Ursula K. Le Guin'],
  hasContent: false,
  ...more
})
const entry = (id: string, title: string, more = {}, book = {}) => ({
  id: `e-${id}`,
  book: catalog(`c-${id}`, title, book),
  status: 'to-read',
  tags: [],
  formats: [],
  finishedAt: [],
  progressMode: '',
  currentPage: 0,
  progressPercent: 0,
  addedAt: '2029-01-02T10:00:00Z',
  ...more
})

const tombs = entry(
  'tombs',
  'The Tombs of Atuan',
  {
    status: 'currently-reading',
    formats: ['epub', 'pdf'],
    tags: ['own-physical', 'own-digital', 'fantasy', 'kobo-sync'],
    currentPage: 50,
    readSuggestion: { format: 'pdf', figures: 1, pages: 200 }
  },
  {
    pageCount: 200,
    isbn13: '9780140447934',
    cover: '/books/api/cover/c-tombs?v=1',
    description: 'A **young** priestess.',
    series: { name: 'Earthsea', position: 2 }
  }
)
const wizard = entry(
  'wizard',
  'A Wizard of Earthsea',
  {
    status: 'read',
    rating: 5,
    tags: ['favourite', 'own-bol'],
    finishedAt: ['2028-03-01T00:00:00Z', '2029-02-03T00:00:00Z'],
    progressMode: 'percent',
    progressPercent: 100
  },
  { series: { name: 'Earthsea', position: 1 } }
)
const essay = entry(
  'essay',
  'An Essay',
  { status: 'dropped' },
  { authors: [], hasContent: true, sourceUrl: 'https://essays.example/one' }
)
const loose = entry('loose', 'On a Shelf', { status: 'Holiday', formats: ['kepub'] })
const library = {
  reading: [tombs],
  wishlist: [entry('wish', 'Wanted')],
  finished: [wizard],
  shelves: [
    { name: 'dropped', books: [essay] },
    { name: 'Holiday', books: [loose] }
  ]
}

const found = {
  provider: 'hardcover',
  title: 'Tehanu',
  authors: ['Ursula K. Le Guin'],
  isbn13: '9780689845338',
  coverUrl: 'https://covers.example/tehanu.jpg',
  description: 'Later.',
  series: { name: 'Earthsea', position: 4, total: 6 }
}
const bare = { provider: 'unicat', title: 'Unknown', authors: [] }
const earthsea = {
  name: 'Earthsea',
  total: 6,
  incomplete: true,
  notASeries: false,
  volumes: [
    { position: 1, book: wizard },
    { position: 2, book: tombs },
    { position: 3, external: bare, coveredBy: wizard },
    { position: 3.5, external: bare, coveredBy: tombs },
    { position: 4, external: found },
    { external: bare },
    {}
  ]
}
const summary = (name: string, state: string, more = {}) => ({
  name,
  state,
  incomplete: false,
  ...more
})

const LIBRARY = 'GET /books/library'
const SCAN = 'GET /books/catalog/scan'
const SERIES = 'GET /books/series'
const EARTHSEA = 'GET /books/series/Earthsea'
const COPY = 'GET /books/library/c-tombs/copy'
const READING = 'GET /books/library/c-tombs/reading'
const KEPUB = 'GET /books/library/c-tombs/kepub'
const DEVICES = 'GET /books/kobo/devices'
const DUPLICATES = 'GET /books/catalog/duplicates'
const PROPOSALS = 'GET /books/catalog/proposals'
const STATUS = 'PUT /books/library/c-tombs/status'
const ADD = 'POST /books/library'

const visitor = { Cookie: 'time_zone=Europe%2FBrussels', 'X-User-Id': 'u1' }
const get = (path: string) => handle(new Request(site + path, { headers: visitor }))
/** The page as someone reads it: React puts comments between two texts. */
const page = async (path: string) => {
  const res = await get(path)
  expect(res.status).toBe(200)
  return (await res.text()).replaceAll('<!-- -->', '')
}
const send = (path: string, body: BodyInit, headers = {}) =>
  handle(new Request(site + path, { method: 'POST', body, headers: { ...visitor, ...headers } }))
const post = (path: string, form: Record<string, string> | [string, string][]) =>
  send(path, new URLSearchParams(form))
const leadsTo = (res: Response) => res.headers.get('location')
const changes = () =>
  api.calls.filter(({ what }) => !what.startsWith('GET')).map(({ what, body }) => [what, body])

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = await pagesOf('books')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = {
    [LIBRARY]: library,
    [SCAN]: { running: false },
    [SERIES]: [
      summary('Earthsea', 'in-progress', {
        total: 6,
        incomplete: true,
        next: { position: 2, title: 'The Tombs of Atuan', owned: true }
      }),
      summary('Dune', 'wanted', { total: 8, next: { title: 'Dune', owned: false } }),
      summary('Old', 'dropped'),
      summary('Done', 'finished'),
      summary('Penguin Classics', 'not-a-series')
    ],
    [EARTHSEA]: earthsea,
    [COPY]: { anchors: [], chapters: [], hasPrintPages: false, syncable: false },
    [READING]: {},
    [KEPUB]: { hasEpub: true, hasPdf: true, status: 'ready' }
  }
  vi.spyOn(Temporal.Now, 'plainDateISO').mockImplementation((timeZone = 'UTC') =>
    now.toZonedDateTimeISO(timeZone).toPlainDate()
  )
})

describe('the first page', () => {
  it('shows what is being read, how far, and the numbers', async () => {
    const html = await page('/')
    expect(html).toContain('The Tombs of Atuan')
    expect(html).toContain('50 of 200 pages')
    expect(html).toContain('href="/e-tombs/read"')
    expect(html).toContain('src="/cover/c-tombs?v=1"')
    // Finished this year: only the one of 2029.
    expect(html).toMatch(/Finished this year.*?>1</s)
  })

  it('tells when nothing is being read', async () => {
    api.answers[LIBRARY] = { ...library, reading: [] }
    expect(await page('/')).toContain('You’re not reading a book now.')
  })

  it('marks a book completed with stars and a favourite in one form', async () => {
    const html = await page('/')
    expect(html).toContain('Mark as completed…')
    expect(html).toContain('aria-label="Rate 4 stars"')
    expect(html).toContain('name="rating" value="4"')
    expect(html).toContain('name="favourite"')
    expect(html).not.toContain('<select name="rating"')
  })

  it('keeps progress in pages or percent', async () => {
    const form = { intent: 'progress', book: 'c-tombs' }
    const res = await post('/', { ...form, mode: 'pages', amount: '60', anchor: 'book-e-tombs' })
    expect(leadsTo(res)).toBe('/#book-e-tombs')
    await post('/', { ...form, mode: 'percent', amount: '140' })
    const what = 'PUT /books/library/c-tombs/progress'
    expect(changes()).toEqual([
      [what, { mode: 'pages', page: 60 }],
      [what, { mode: 'percent', percent: 100 }]
    ])
  })

  it('completes a book with a rating', async () => {
    const form = { intent: 'status', book: 'c-tombs', status: 'read', rating: '4', favourite: '1' }
    await post('/', form)
    expect(changes()).toEqual([[STATUS, { status: 'read', rating: 4, favourite: true }]])
  })

  it('shows what the API refused', async () => {
    api.failures[STATUS] = 422
    const res = await post('/', { intent: 'status', book: 'c-tombs', status: 'read' })
    expect(res.status).toBe(422)
    expect(await res.text()).toContain('That could not be saved.')
  })

  it('refuses a form that no page has', async () => {
    expect((await post('/', { intent: 'nonsense' })).status).toBe(400)
  })

  it('sends someone who is not signed in to sign in', async () => {
    api.failures[LIBRARY] = 401
    expect(leadsTo(await get('/'))).toBe('/auth/sign-in?next=%2F')
  })
})

describe('the library', () => {
  it('shows every book, and each shelf with its number', async () => {
    const html = await page('/library')
    for (const title of ['The Tombs of Atuan', 'Wanted', 'A Wizard of Earthsea', 'On a Shelf']) {
      expect(html).toContain(title)
    }
    expect(html).toContain('5 books')
    expect(html).toContain('href="/library?shelf=Holiday"')
  })

  it('shows each card’s progress, series, tags and favourite', async () => {
    const html = await page('/library')
    expect(html).toContain('Earthsea #2')
    expect(html).toContain('fantasy')
    expect(html).toContain('50 of 200 pages')
    expect(html).toContain('aria-valuetext="50 of 200 pages"')
    expect(html).toContain('aria-label="Remove from favourites"')
    expect(html).toContain('aria-label="Add to favourites"')
  })

  it('favourites a book from its card, and on an author page', async () => {
    const form = { intent: 'status', book: 'c-tombs', status: 'currently-reading', favourite: '1' }
    const res = await post('/library', { ...form, rating: '0' })
    expect(leadsTo(res)).toBe('/library')
    expect(changes()).toEqual([
      [
        'PUT /books/library/c-tombs/status',
        { status: 'currently-reading', favourite: true, rating: 0 }
      ]
    ])
    api.calls = []
    const author = await post('/author/Ursula%20K.%20Le%20Guin', {
      ...form,
      status: 'read',
      rating: '4'
    })
    expect(leadsTo(author)).toBe('/author/Ursula%20K.%20Le%20Guin')
    expect(changes()[0][0]).toBe('PUT /books/library/c-tombs/status')
  })

  it.each([
    ['shelf=read', 'A Wizard of Earthsea'],
    ['shelf=favourite', 'A Wizard of Earthsea'],
    ['tag=fantasy', 'The Tombs of Atuan'],
    ['owned=physical', 'The Tombs of Atuan'],
    ['owned=store', 'A Wizard of Earthsea'],
    ['format=kepub', 'On a Shelf'],
    ['kobo=yes', 'The Tombs of Atuan']
  ])('filters with %s', async (query, title) => {
    const html = await page(`/library?${query}`)
    expect(html).toContain('1 book<')
    expect(html).toContain(title)
  })

  it('knows books someone does not have', async () => {
    expect(await page('/library?owned=none')).toContain('3 books')
    expect(await page('/library?owned=digital')).toContain('2 books')
    expect(await page('/library?kobo=no')).toContain('4 books')
  })

  it('filters on several values in the same list', async () => {
    const formats = await page('/library?format=epub&format=pdf')
    expect(formats).toContain('1 book<')
    expect(formats).toContain('The Tombs of Atuan')
    expect(await page('/library?format=epub&format=kepub')).toContain('2 books')
    expect(await page('/library?owned=store&owned=physical')).toContain('2 books')
  })

  it.each(['title', 'author', 'pages', 'rating', 'shelf', 'added', 'read'])(
    'sorts the table by %s',
    async (sort) => {
      const html = await page(`/library?as=table&sort=${sort}&order=desc`)
      expect(html).toContain('aria-sort="descending"')
      expect(html).toContain('50 of 200 pages')
    }
  )

  it('sorts by title', async () => {
    const html = await page('/library?as=table&sort=title')
    expect(html.indexOf('A Wizard of')).toBeLessThan(html.indexOf('The Tombs of'))
    expect(html).toContain('href="/library?sort=title&amp;order=desc&amp;as=table"')
  })

  it('has more pages', async () => {
    const many = Array.from({ length: 30 }, (_, i) => entry(`b${i}`, `Book ${i}`))
    api.answers[LIBRARY] = { ...library, wishlist: many }
    expect(await page('/library')).toContain('href="/library?page=2"')
    expect(await page('/library?page=2')).toContain('Previous')
  })

  it('tells when a shelf is empty', async () => {
    expect(await page('/library?shelf=nothing')).toContain('No books here.')
  })

  it('shows series by how far they are', async () => {
    const html = await page('/library?shelf=series')
    expect(html).toContain('In progress (1)')
    expect(html).toContain('1 of 6 read · may miss volumes')
    expect(html).toContain('Next: #2 The Tombs of Atuan')
    expect(html).toContain('8 volumes')
    expect(html).toContain('Dropped (1)')
    expect(html).not.toContain('Penguin Classics')
  })

  it('tells when there are no series', async () => {
    api.failures[SERIES] = 500
    expect(await page('/library?shelf=series')).toContain('No series yet.')
  })

  it('drops a series and takes it back', async () => {
    await post('/library?shelf=series', { intent: 'drop', series: 'Earthsea' })
    await post('/library?shelf=series', { intent: 'undrop', series: 'Old' })
    expect(changes().map(([what]) => what)).toEqual([
      'PUT /books/series/Earthsea/drop',
      'DELETE /books/series/Old/drop'
    ])
  })
})

describe('searching', () => {
  const asked = (q: string, at = 1) => `GET /books/search?q=${q}&page=${at}`

  it('looks in the library first', async () => {
    api.answers[asked('tombs')] = { books: [tombs], more: true }
    const html = await page('/library?q=tombs')
    expect(html).toContain('href="/library?q=tombs&amp;page=2"')
    expect(html).toContain('href="/add?q=tombs"')
    expect(api.calls.some(({ what }) => what.includes('/external'))).toBe(false)
  })

  it('looks at other sites when the library has nothing', async () => {
    api.answers[asked('tehanu')] = { books: [], more: false }
    api.answers['GET /books/external?q=tehanu'] = [found]
    const html = await page('/library?q=tehanu')
    expect(html).toContain('Not in your library')
    expect(html).toContain('href="/external/hardcover/9780689845338"')
  })

  it('tells when other sites fail', async () => {
    api.answers[asked('x')] = { books: [], more: false }
    api.failures['GET /books/external?q=x'] = 500
    expect(await page('/library?q=x')).toContain('Nothing in your library matches “x”.')
  })
})

describe('adding a book', () => {
  it('finds books to add', async () => {
    api.answers['GET /books/external?q=le+guin'] = [found, bare]
    api.answers['GET /books/external?q=le%20guin'] = [found, bare]
    const html = await page('/add?q=le+guin')
    expect(html).toContain('Tehanu')
    expect(html).toContain('Earthsea #4')
    expect(html).toContain('UniCat')
  })

  it('tells when nothing is found or the search fails', async () => {
    api.answers['GET /books/external?q=zz'] = []
    expect(await page('/add?q=zz')).toContain('No books match “zz”.')
    api.failures['GET /books/external?q=zz'] = 500
    expect(await page('/add?q=zz')).not.toContain('No books match')
    expect(await page('/add')).toContain('Type it in yourself')
  })

  it('adds a found book as it was found', async () => {
    const form = {
      provider: 'hardcover',
      title: 'Tehanu',
      author: 'Ursula K. Le Guin',
      isbn13: '9780689845338',
      series: 'Earthsea',
      position: '4',
      total: '6',
      status: 'to-read'
    }
    expect(leadsTo(await post('/add', form))).toBe('/library?q=Tehanu')
    expect(changes()).toEqual([
      [
        ADD,
        {
          provider: 'hardcover',
          title: 'Tehanu',
          author: 'Ursula K. Le Guin',
          isbn13: '9780689845338',
          coverUrl: '',
          description: '',
          status: 'to-read',
          series: { name: 'Earthsea', position: 4, total: 6 }
        }
      ]
    ])
  })

  it('wants a title', async () => {
    const res = await post('/add', { title: ' ' })
    expect(res.status).toBe(422)
    expect(await res.text()).toContain('Type a title first.')
    expect(changes()).toEqual([])
  })
})

describe('a book', () => {
  it('shows everything there is to know and do', async () => {
    api.answers[COPY] = {
      pageCount: 210,
      textStartPage: 5,
      anchors: [{ page: 9, href: 'gone.xhtml', offset: 3 }],
      chapters: [{ title: 'The Eaten One', position: { href: 'c1.xhtml', offset: 0 } }],
      hasPrintPages: false,
      syncable: true
    }
    api.answers[READING] = {
      reading: { source: 'kobo', percent: 30, physicalPage: 63, physicalExcerpt: 'In the dark' }
    }
    const html = await page('/e-tombs')
    expect(html).toContain('<strong>young</strong>')
    expect(html).toContain('href="/author/Ursula%20K.%20Le%20Guin"')
    expect(html).toContain('href="/e-tombs/read?format=epub"')
    expect(html).toContain('href="/e-tombs/file?format=pdf"')
    expect(html).toContain('Continue on page ~63')
    expect(html).toContain('In the dark')
    expect(html).toContain('The Eaten One')
    expect(html).toContain('value="gone.xhtml#3" selected')
    expect(html).toContain('Ready to sync')
    expect(html).toContain('✓ On your Kobo')
    expect(html).toContain('iPad/laptop (PDF): 1 figure in 200 pages')
    expect(html).toContain('Earthsea #2')
    expect(html).toContain('Read in omnibus')
    expect(html).toContain('Not in library')
    expect(html).toContain('href="/e-tombs/edit"')
    // Already followed, and itself not among the other volumes.
    expect(html).not.toContain('Add series')
    // The breadcrumb leads back to the author and the series.
    const start = html.indexOf('aria-label="Breadcrumb"')
    const breadcrumb = html.slice(start, html.indexOf('</nav>', start))
    expect(breadcrumb).toContain('href="/author/Ursula%20K.%20Le%20Guin"')
    expect(breadcrumb).toContain('href="/series/Earthsea"')
    // Shelves are one tap, not a select and Move.
    expect(html).toContain('value="read"')
    expect(html).toContain('value="currently-reading" aria-pressed="true"')
    expect(html).not.toContain('<select aria-label="Shelf"')
  })

  it('leaves out what does not go for a book', async () => {
    api.failures[SCAN] = 403
    const html = await page('/e-essay')
    expect(html).toContain('href="/e-essay/article"')
    expect(html).toContain('href="https://essays.example/one"')
    expect(html).toContain('No description.')
    expect(html).not.toContain('/edit"')
    expect(html).not.toContain('Send to Kobo')
    expect(html).not.toContain('Progress')
  })

  it('has stars, a heart and the days it was finished', async () => {
    const html = await page('/e-wizard')
    expect(html).toContain('Remove the rating')
    expect(html).toContain('Rate 4 stars')
    expect(html).toContain('Remove from favourites')
    expect(html).toContain('name="day" value="2028-03-01"')
    expect(html).toContain('From the Kobo store')
  })

  it('has empty stars and an empty heart for a book without an opinion', async () => {
    const plain = {
      status: 'read',
      tags: [],
      readSuggestion: { format: 'epub', figures: 2, pages: 1 }
    }
    api.answers[LIBRARY] = { ...library, finished: [entry('plain', 'Plain', plain)] }
    const html = await page('/e-plain')
    expect(html).toContain('Rate 1 star"')
    expect(html).toContain('Add to favourites')
    expect(html).toContain('phone/Kobo (EPUB): 2 figures in ~1 page<')
  })

  it('counts in percent when someone does, or only has the ebook', async () => {
    const reading = {
      status: 'currently-reading',
      tags: ['own-digital'],
      progressPercent: 35,
      readSuggestion: { format: 'pdf', figures: 9, pages: 90 }
    }
    api.answers[LIBRARY] = { ...library, reading: [entry('digital', 'Digital', reading)] }
    const html = await page('/e-digital')
    expect(html).toContain('35%')
    expect(html).toContain('name="amount" value="35"')
    expect(html).toContain('iPad/laptop: 9 figures in ~90 pages')
  })

  it('knows a page without knowing how many there are', async () => {
    const reading = { status: 'currently-reading', progressMode: 'pages', currentPage: 12 }
    api.answers[LIBRARY] = { ...library, reading: [entry('short', 'Short', reading)] }
    expect(await page('/e-short')).toContain('Page 12')
  })

  it('has no part about a series of one loose book', async () => {
    api.answers[EARTHSEA] = { ...earthsea, volumes: [{ book: wizard }] }
    expect(await page('/e-wizard')).not.toContain('href="/series/Earthsea"')
  })

  it('uses printed page numbers when the ebook has them, and says when Kobo fails', async () => {
    const copy = { anchors: [], chapters: [], hasPrintPages: true, syncable: true }
    api.answers[COPY] = copy
    api.answers[KEPUB] = { hasEpub: true, hasPdf: false, status: 'failed' }
    api.answers[SERIES] = []
    const html = await page('/e-tombs')
    expect(html).toContain('pages match exactly')
    expect(html).toContain('Try again')
    expect(html).toContain('Add series')
  })

  it('is not found when it is not in the library', async () => {
    expect((await get('/e-nobody')).status).toBe(404)
  })

  it.each([
    [{ intent: 'status', 'new-shelf': 'Beach', status: 'read' }, 'PUT', '/status'],
    [{ intent: 'tag', tag: 'dragons' }, 'PUT', '/tags/dragons'],
    [{ intent: 'untag', tag: 'fantasy' }, 'DELETE', '/tags/fantasy'],
    [{ intent: 'kobo-on' }, 'PUT', '/kobo-sync'],
    [{ intent: 'kobo-off' }, 'DELETE', '/kobo-sync'],
    [{ intent: 'convert' }, 'POST', '/kepub'],
    [{ intent: 'copy', pages: '210' }, 'PUT', '/copy']
  ])('changes with %o', async (form, method, path) => {
    const res = await post('/e-tombs', { ...form, book: 'c-tombs' })
    expect(leadsTo(res)).toBe('/e-tombs')
    expect(changes()[0][0]).toBe(`${method} /books/library/c-tombs${path}`)
  })

  it('moves to a new shelf by its name', async () => {
    const form = { intent: 'status', book: 'c-tombs', status: 'read', 'new-shelf': 'Beach' }
    await post('/e-tombs', { ...form, favourite: '' })
    expect(changes()[0][1]).toEqual({ status: 'Beach', favourite: false, rating: 0 })
  })

  it('wants a tag to add', async () => {
    const res = await post('/e-tombs', { intent: 'tag', book: 'c-tombs', tag: '' })
    expect(await res.text()).toContain('Type a tag first.')
  })

  it('sends every day it was finished, once and in order', async () => {
    await post('/e-wizard', [
      ['intent', 'finished'],
      ['book', 'c-wizard'],
      ['day', '2029-02-03'],
      ['day', '2028-03-01'],
      ['day', '2029-02-03'],
      ['day', 'nonsense']
    ])
    expect(changes()).toEqual([
      ['PUT /books/library/c-wizard/finished', { days: ['2028-03-01', '2029-02-03'] }]
    ])
  })

  it('pins chapters to pages, and leaves out rows that are not filled in', async () => {
    await post('/e-tombs', [
      ['intent', 'copy'],
      ['book', 'c-tombs'],
      ['pages', '210'],
      ['text-start', '5'],
      ['anchor-chapter', 'c1.xhtml#12'],
      ['anchor-page', '9'],
      ['anchor-chapter', ''],
      ['anchor-page', '4'],
      ['anchor-chapter', 'c2.xhtml#0'],
      ['anchor-page', '']
    ])
    const anchors = [{ page: 9, href: 'c1.xhtml', offset: 12 }]
    expect(changes()[0][1]).toEqual({ pageCount: 210, textStartPage: 5, anchors })
  })

  it('leaves the library', async () => {
    const res = await post('/e-tombs', { intent: 'delete', book: 'c-tombs' })
    expect(leadsTo(res)).toBe('/library')
    expect(changes()).toEqual([['DELETE /books/library/c-tombs', undefined]])
  })

  it('follows its series', async () => {
    await post('/e-tombs', { intent: 'follow', series: 'Earthsea' })
    expect(changes()[0][0]).toBe('PUT /books/series/Earthsea')
  })
})

describe('reading', () => {
  const told = async (path: string) => {
    const html = await page(path)
    const raw = /data-book="([^"]*)"/.exec(html)?.[1] ?? ''
    return JSON.parse(raw.replaceAll('&quot;', '"'))
  }

  it('opens the EPUB where someone was', async () => {
    api.answers[READING] = {
      reading: { percent: 40, position: { href: 'c1.xhtml', offset: 7 }, source: 'web' }
    }
    expect(await told('/e-tombs/read')).toEqual({
      format: 'epub',
      book: 'c-tombs',
      title: 'The Tombs of Atuan',
      resume: { position: { href: 'c1.xhtml', offset: 7 }, percent: 40 },
      back: '/e-tombs',
      position: '/e-tombs/position'
    })
  })

  it('opens the PDF for a page that only it has', async () => {
    api.answers[READING] = { reading: { percent: 40, position: { page: 12 }, source: 'physical' } }
    const file = { url: 'https://x.r2.cloudflarestorage.com/f', format: 'pdf' }
    api.answers['GET /books/library/c-tombs/file?format=pdf'] = file
    expect(await told('/e-tombs/read')).toMatchObject({ format: 'pdf', file: file.url })
  })

  it('may use more than other pages, and only there', async () => {
    const policy = async (path: string) =>
      (await get(path)).headers.get('content-security-policy') ?? ''
    const reader = await policy('/e-tombs/read')
    expect(reader).toContain("frame-src 'self' blob:")
    expect(reader).toContain("frame-ancestors 'self'")
    expect(reader).toContain('https://*.r2.cloudflarestorage.com')
    expect(await policy('/')).not.toContain('r2.cloudflarestorage')
    expect(await policy('/')).toContain("frame-ancestors 'none'")
  })

  it('offers the file without a script', async () => {
    expect(await page('/e-tombs/read')).toContain('href="/e-tombs/file?format=epub"')
  })

  it('has nothing to open without a file', async () => {
    api.answers['GET /books/library/c-wish/reading'] = {}
    expect((await get('/e-wish/read')).status).toBe(404)
  })

  it('leads to a file', async () => {
    const url = 'https://x.r2.cloudflarestorage.com/f'
    api.answers['GET /books/library/c-tombs/file?format=epub'] = { url, format: 'epub' }
    expect(leadsTo(await get('/e-tombs/file?format=epub'))).toBe(url)
    expect((await get('/e-tombs/file?format=exe')).status).toBe(404)
  })

  it('keeps where someone is', async () => {
    const at = {
      percent: 41,
      position: { href: 'c1.xhtml', offset: 9 },
      readAt: '2029-06-15T12:00:00Z'
    }
    const json = { 'Content-Type': 'application/json' }
    const res = await send('/e-tombs/position', JSON.stringify(at), json)
    expect(res.status).toBe(204)
    expect(changes()).toEqual([['PUT /books/library/c-tombs/reading', { ...at, source: 'web' }]])
  })

  it('shows a stored article, without its scripts', async () => {
    const ARTICLE = 'GET /books/library/c-essay/content'
    api.answers[ARTICLE] = { html: '<p>Words</p><script>alert(1)</script>' }
    const html = await page('/e-essay/article')
    expect(html).toContain('<p>Words</p>')
    expect(html).not.toContain('alert(1)')
    api.answers[ARTICLE] = { html: '' }
    expect(await page('/e-essay/article')).toContain('isn’t stored here')
  })

  it('passes on covers and pages of books, which may do nothing on their own', async () => {
    api.answers['GET /books/api/cover/c-tombs?v=1'] = 'picture'
    const cover = await get('/cover/c-tombs?v=1')
    expect(await cover.text()).toBe('"picture"')
    expect(cover.headers.get('content-security-policy')).toBe('sandbox')
    api.answers['GET /books/api/book/c-tombs/webpub/res/OEBPS/a%20b.xhtml'] = 'text'
    const part = await get('/pages/c-tombs/res/OEBPS/a%20b.xhtml')
    expect(part.status).toBe(200)
    api.failures['GET /books/api/cover/none'] = 404
    expect((await get('/cover/none')).status).toBe(404)
  })
})

describe('series, authors and books elsewhere', () => {
  it('shows a series with what is missing', async () => {
    const html = await page('/series/Earthsea')
    expect(html).toContain('1 of 6 read · 2 in your library · 3 missing')
    expect(html).toContain('missing volumes aren’t shown')
    expect(html).toContain('Drop series')
  })

  it.each([
    ['wanted', 'Drop series'],
    ['dropped', 'Dropped'],
    [undefined, 'Add series']
  ])('offers what goes for one that is %s', async (state, label) => {
    api.answers[SERIES] = state ? [summary('Earthsea', state)] : []
    expect(await page('/series/Earthsea')).toContain(label)
  })

  it('knows a publisher’s line is no series', async () => {
    api.answers[EARTHSEA] = { ...earthsea, incomplete: false, notASeries: true, volumes: [] }
    const html = await page('/series/Earthsea')
    expect(html).toContain('Not treated as a series')
    expect(html).toContain('No books in this series yet.')
  })

  it('changes a series', async () => {
    await post('/series/Earthsea', { intent: 'not-a-series' })
    await post('/series/Earthsea', { intent: 'a-series' })
    expect(changes().map(([what]) => what)).toEqual([
      'PUT /books/series/Earthsea/not-a-series',
      'DELETE /books/series/Earthsea/not-a-series'
    ])
    expect((await post('/series/Earthsea', { intent: 'x' })).status).toBe(400)
  })

  it('counts an omnibus as all it holds', async () => {
    const omnibus = entry(
      'o',
      'Three in one',
      { status: 'read' },
      {
        series: { name: 'Earthsea', position: 1, positionEnd: 3 }
      }
    )
    api.answers[EARTHSEA] = { ...earthsea, total: 3, volumes: [{ position: 1, book: omnibus }] }
    expect(await page('/series/Earthsea')).toContain('3 of 3 read · 3 in your library')
  })

  it('shows an author’s books', async () => {
    expect(await page('/author/Ursula%20K.%20Le%20Guin')).toContain('4 books in your library')
    expect(await page('/author/Nobody')).toContain('0 books in your library')
  })

  it('shows a book of another site', async () => {
    api.answers['GET /books/external/hardcover/9780689845338'] = found
    api.answers['GET /books/external/unicat/1'] = bare
    api.answers[SERIES] = []
    const html = await page('/external/hardcover/9780689845338')
    expect(html).toContain('ISBN 9780689845338')
    expect(html).toContain('Add series')
    expect(await page('/external/unicat/1')).toContain('No description.')
    await post('/external/hardcover/9780689845338', { series: 'Earthsea' })
    expect(changes()[0][0]).toBe('PUT /books/series/Earthsea')
  })
})

describe('shelves and tags', () => {
  it('lists them with their books', async () => {
    const html = await page('/shelves')
    expect(html).toContain('Holiday · 1 book')
    expect(html).toContain('fantasy · 1 book')
    api.answers[LIBRARY] = { reading: [], wishlist: [], finished: [], shelves: [] }
    expect(await page('/shelves')).toContain('No shelves of your own yet.')
  })

  it.each([
    [{ intent: 'create', 'new-name': 'Beach' }, 'POST /books/shelves'],
    [
      { intent: 'rename-shelf', name: 'Holiday', 'new-name': 'Beach' },
      'PUT /books/shelves/Holiday'
    ],
    [
      { intent: 'delete-shelf', name: 'Holiday', target: 'read' },
      'DELETE /books/shelves/Holiday?target=read'
    ],
    [{ intent: 'rename-tag', name: 'fantasy', 'new-name': 'magic' }, 'PUT /books/tags/fantasy'],
    [{ intent: 'delete-tag', name: 'fantasy' }, 'DELETE /books/tags/fantasy']
  ])('changes them with %o', async (form, what) => {
    expect(leadsTo(await post('/shelves', form))).toBe('/shelves')
    expect(changes()[0][0]).toBe(what)
  })

  it('wants a name', async () => {
    expect((await post('/shelves', { intent: 'create', 'new-name': '' })).status).toBe(422)
    expect((await post('/shelves', { intent: 'x', 'new-name': 'y' })).status).toBe(400)
  })
})

describe('stats', () => {
  it('draws what was finished', async () => {
    const days = [
      { day: '2028-03-01', total: '1' },
      { day: '2029-02-03', total: '2' }
    ]
    api.answers['GET /books/progress'] = { from: '2028-03-01', to: '2029-06-15', days }
    const html = await page('/stats')
    expect(html).toContain('1 book finished by')
    expect(html).toContain('2 books finished by')
    expect(html).toContain('data-chart-grid')
    expect(html).toContain('data-chart-dates')
    expect(html).toContain('01/01/2029')
    expect(html).toContain('15/06/2029')
  })

  it('shows a part of it', async () => {
    const WHAT = 'GET /books/progress?from=2029-01-01&to=2029-01-31'
    api.answers[WHAT] = { from: '2029-01-01', to: '2029-01-31', days: [] }
    api.answers[LIBRARY] = { ...library, finished: [] }
    const html = await page('/stats?from=2029-01-01&to=2029-01-31')
    expect(html).toContain('No books finished in this time.')
    expect(html).toContain('No book finished this year yet.')
  })
})

describe('the log of a Kobo', () => {
  const LOG = 'GET /books/kobo/devices/d1/log'
  const kobo = { id: 'd1', name: 'Libra', createdAt: '2029-01-01T00:00:00Z', logging: true }
  const asked = { time: '2029-06-14T23:30:00Z', method: 'GET', path: '/first', status: 200 }

  beforeEach(() => {
    api.answers[DEVICES] = [kobo]
    api.answers[LOG] = []
  })

  it('shows what it asked, the latest first', async () => {
    api.answers[LOG] = [
      asked,
      {
        ...asked,
        method: 'PUT',
        path: '/second',
        query: 'a=1',
        notes: 'upstream: 500',
        requestBody: '{"sent":1}',
        responseBody: '{"got":2}',
        requestHeaders: { 'x-kobo-synctoken': 'page2' },
        responseHeaders: { 'x-kobo-sync': 'continue' },
        upstreamHeaders: { 'x-kobo-sync-mode': 'delta' }
      }
    ]
    const html = await page('/settings/kobos/d1/log')
    expect(html).toContain('Log of Libra')
    expect(html).toContain('Clear')
    expect(html.indexOf('/second')).toBeLessThan(html.indexOf('/first'))
    // Already the next day in Brussels.
    expect(html).toContain('15/06/2029')
    for (const part of ['?a=1', 'upstream: 500', 'Request body', 'Response body']) {
      expect(html).toContain(part)
    }
    for (const value of ['page2', 'continue', 'delta']) expect(html).toContain(value)
  })

  it('says why there is nothing', async () => {
    expect(await page('/settings/kobos/d1/log')).toContain('Nothing logged yet.')
    api.answers[DEVICES] = [{ ...kobo, logging: false }]
    expect(await page('/settings/kobos/d1/log')).toContain('Debug logging is off.')
  })

  it('clears the log, and refuses another form', async () => {
    const res = await post('/settings/kobos/d1/log', { intent: 'clear' })
    expect(leadsTo(res)).toBe('/settings/kobos/d1/log')
    expect(changes()).toEqual([['DELETE /books/kobo/devices/d1/log', undefined]])
    expect((await post('/settings/kobos/d1/log', { intent: 'x' })).status).toBe(400)
  })

  it('is not found for a Kobo of someone else', async () => {
    api.failures[LOG] = 404
    expect((await get('/settings/kobos/d1/log')).status).toBe(404)
  })

  it('is not found for a Kobo that is just gone', async () => {
    api.answers[DEVICES] = []
    expect((await get('/settings/kobos/d1/log')).status).toBe(404)
  })
})

describe('settings', () => {
  const kobo = { id: 'd1', name: 'Libra', createdAt: '2029-01-01T00:00:00Z' }

  beforeEach(() => {
    api.answers[DEVICES] = [
      { ...kobo, serial: 'N1', lastSeenAt: '2029-06-14T23:30:00Z' },
      { ...kobo, id: 'd2', name: 'Clara' }
    ]
  })

  it('has devices, uploading and the catalogue for its admins', async () => {
    const html = await page('/settings?imported=3')
    // Already the next day in Brussels.
    expect(html).toMatch(/Serial N1 · Last synced 15\/06\/2029/)
    expect(html).toContain('Never synced')
    expect(html).toContain('id="upload-books"')
    expect(html).toContain('Imported 3 books.')
    expect(html).toContain('href="/admin"')
  })

  it('has less for others', async () => {
    api.failures[SCAN] = 403
    api.answers[DEVICES] = []
    const html = await page('/settings')
    expect(html).not.toContain('href="/admin"')
    expect(html).toContain('No Kobo connected yet.')
  })

  it('disconnects a Kobo', async () => {
    await post('/settings', { intent: 'disconnect', device: 'd1' })
    expect(changes()).toEqual([['DELETE /books/kobo/devices/d1', undefined]])
  })

  it('switches the log of a Kobo on and off, and stays at it', async () => {
    api.answers[DEVICES] = [kobo, { ...kobo, id: 'd2', name: 'Clara', logging: true }]
    const html = await page('/settings')
    expect(html).toContain('Turn logging on')
    expect(html).toContain('Turn logging off')
    expect(html).toContain('href="/settings/kobos/d1/log"')

    const on = { intent: 'logging-on', device: 'd1', anchor: 'kobo-d1' }
    expect(leadsTo(await post('/settings', on))).toBe('/settings#kobo-d1')
    await post('/settings', { intent: 'logging-off', device: 'd2' })
    expect(changes()).toEqual([
      ['PUT /books/kobo/devices/d1/logging', undefined],
      ['DELETE /books/kobo/devices/d2/logging', undefined]
    ])
  })

  it('says when a Kobo to log is gone', async () => {
    api.failures['PUT /books/kobo/devices/d9/logging'] = 404
    expect((await post('/settings', { intent: 'logging-on', device: 'd9' })).status).toBe(404)
  })

  it('imports a file', async () => {
    const form = new FormData()
    form.set('csv', new File(['Title\nTehanu'], 'books.csv', { type: 'text/csv' }))
    api.answers['POST /books/import'] = { books: 1 }
    expect(leadsTo(await send('/settings', form))).toBe('/settings?imported=1')
    expect(changes()).toEqual([['POST /books/import', { csv: 'Title\nTehanu' }]])
    api.failures['POST /books/import'] = 413
    expect((await send('/settings', form)).status).toBe(422)
  })

  it('wants a file to import', async () => {
    expect(await (await post('/settings', {})).text()).toContain('Choose a CSV file first.')
  })

  it('makes a place to connect a Kobo, and says how that went', async () => {
    const html = await page('/settings?kobo=connected')
    expect(html).toContain('id="connect-kobo"')
    expect(html).toContain('Eject your Kobo safely')
    const { headers } = await get('/settings')
    expect(headers.get('Content-Security-Policy')).toContain('https://127.0.0.1:41132')
  })

  it('connects a Kobo through Pocket ID, and forgets one', async () => {
    api.answers['POST /books/kobo/key'] = { url: 'https://id.example/authorize?client_id=kobo' }
    const res = await post('/kobo/connect', { name: 'Kobo (…1234)', serial: 'N1' })
    expect(leadsTo(res)).toBe('https://id.example/authorize?client_id=kobo')
    expect(leadsTo(await get('/kobo/connect'))).toBe('/settings')
    expect(changes()).toEqual([['POST /books/kobo/key', { name: 'Kobo (…1234)', serial: 'N1' }]])

    api.answers['POST /books/kobo/key/finish'] = {
      id: 'd3',
      serial: 'N1',
      path: '/books/kobo/secret'
    }
    const html = await page('/kobo/callback?state=s1&code=c1')
    expect(html).toContain('data-sync-url="http://localhost/books/kobo/secret"')
    expect(html).toContain('data-serial="N1"')
    api.failures['POST /books/kobo/key/finish'] = 422
    const failed = await page('/kobo/callback?state=s1&code=c1')
    expect(failed).toContain('That Kobo could not be connected.')
    expect(await page('/kobo/callback')).toContain('That Kobo could not be connected.')

    api.calls = []
    const step = (sent: unknown) => send('/settings/kobos', JSON.stringify(sent))
    await step({ step: 'forget', serial: 'N1' })
    expect(changes()).toEqual([['DELETE /books/kobo/devices/d1', undefined]])
    // One without a serial number could be any Kobo.
    api.calls = []
    await step({ step: 'forget', serial: '' })
    expect(changes()).toEqual([])
    expect((await step({ step: 'x' })).status).toBe(400)
  })

  it('streams Kobo Gateway release assets behind Books auth', async () => {
    api.answers['GET /books/kobo-gateway/downloads/kobo-gateway.dmg'] = 'dmg-bytes'
    const dmg = await get('/downloads/kobo-gateway.dmg')
    expect(await dmg.text()).toBe('"dmg-bytes"')
    expect(dmg.headers.get('content-security-policy')).toBe('sandbox')
    expect(api.calls.map(({ what }) => what)).toContain(
      'GET /books/kobo-gateway/downloads/kobo-gateway.dmg'
    )

    api.answers['GET /books/kobo-gateway/downloads/appcast.xml'] = '<rss/>'
    expect(await (await get('/downloads/kobo-gateway/appcast.xml')).text()).toBe('"<rss/>"')

    api.answers['GET /books/kobo-gateway/downloads/KoboGateway-42.zip'] = 'zip-bytes'
    expect(await (await get('/downloads/kobo-gateway/KoboGateway-42.zip')).text()).toBe(
      '"zip-bytes"'
    )

    api.failures['GET /books/kobo-gateway/downloads/missing.zip'] = 404
    expect((await get('/downloads/kobo-gateway/missing.zip')).status).toBe(404)
    expect((await get('/downloads/kobo-gateway/nested/file.zip')).status).toBe(404)
  })

  it('makes a key for the Kobo Gateway through Pocket ID', async () => {
    api.answers['POST /books/kobo-gateway/key'] = {
      url: 'https://id.example/authorize?client_id=kobo-gateway'
    }
    const res = await post('/kobo-gateway/connect', {})
    expect(leadsTo(res)).toBe('https://id.example/authorize?client_id=kobo-gateway')
    expect(leadsTo(await get('/kobo-gateway/connect'))).toBe('/settings')
    expect(changes()).toEqual([['POST /books/kobo-gateway/key', undefined]])

    api.answers['POST /books/kobo-gateway/key/finish'] = { token: 'gateway-key' }
    const html = await page('/kobo-gateway/callback?state=s1&code=c1')
    expect(html).toContain('id="connect-kobo-gateway"')
    expect(html).toContain('data-token="gateway-key"')
    const { headers } = await get('/kobo-gateway/callback?state=s1&code=c1')
    expect(headers.get('Cache-Control')).toBe('no-store')
    expect(headers.get('Content-Security-Policy')).toContain('https://127.0.0.1:41132')

    api.failures['POST /books/kobo-gateway/key/finish'] = 422
    expect(await page('/kobo-gateway/callback?state=s1&code=c1')).toContain(
      'That Kobo Gateway key could not be made.'
    )
    expect(await page('/kobo-gateway/callback')).toContain(
      'That Kobo Gateway key could not be made.'
    )
  })

  it('passes on the steps of an upload', async () => {
    const about = { filename: 'a.epub', contentType: 'application/epub+zip' }
    const step = (sent: unknown) => send('/settings/upload', JSON.stringify(sent))
    api.answers['POST /books/uploads'] = { id: 'u1', url: 'https://x', alreadyThere: false }
    const started = await step({ step: 'start', about: { ...about, size: 3 } })
    expect(await started.json()).toMatchObject({ id: 'u1' })
    const FINISHED = 'POST /books/uploads/finished'
    api.failures[FINISHED] = 409
    const missing = await step({ step: 'finish', about: { ...about, id: 'u1' } })
    expect(missing.status).toBe(409)
    expect(await missing.json()).toEqual({ error: 'That could not be saved.' })
    api.failures[FINISHED] = 429
    expect((await step({ step: 'finish', about })).status).toBe(429)
    expect((await step({ step: 'x' })).status).toBe(400)
  })
})

describe('the catalogue, for its admins', () => {
  it('is closed to others', async () => {
    api.failures[SCAN] = 403
    api.answers['GET /books/catalog/stats'] = {}
    expect((await get('/admin')).status).toBe(403)
    expect((await get('/e-tombs/edit')).status).toBe(403)
  })

  it('shows what other sites know', async () => {
    api.answers['GET /books/catalog/stats'] = {
      books: 10,
      sources: [
        { source: 'unicat', found: 7, unique: 0, missed: 3 },
        { source: 'hardcover', found: 8, unique: 2, missed: 1 }
      ],
      both: 5,
      missedBoth: 1,
      nowhere: 1,
      unscanned: 0,
      series: { agree: 1, disagree: 2, hardcoverOnly: 3, wikidataOnly: 4, unchecked: 5 }
    }
    api.answers[SCAN] = { running: false, lastRun: '2029-06-14T10:00:00Z' }
    const html = await page('/admin')
    expect(html).toContain('href="/admin/books?source=hardcover"')
    expect(html).toContain('href="/admin/books?source=unicat&amp;source=hardcover"')
    expect(html).toContain('Last done 14/06/2029')
    api.answers[SCAN] = { running: true }
    expect(await page('/admin')).toContain('Busy now.')
  })

  it.each([
    ['scan', 'POST /books/catalog/scan', { everything: false }],
    ['scan-all', 'POST /books/catalog/scan', { everything: true }],
    ['stop', 'DELETE /books/catalog/scan', undefined],
    ['storage-scan', 'POST /books/storage/scan', undefined]
  ])('does %s', async (intent, what, body) => {
    expect(leadsTo(await post('/admin', { intent }))).toBe('/admin')
    expect(changes()).toEqual([[what, body]])
  })

  it('shows live progress of looking books up', async () => {
    api.answers[SCAN] = { running: true, processed: 3, total: 10 }
    api.answers['GET /books/catalog/stats'] = {
      books: 1,
      sources: [],
      both: 0,
      missedBoth: 0,
      nowhere: 0,
      unscanned: 0,
      series: { agree: 0, disagree: 0, hardcoverOnly: 0, wikidataOnly: 0, unchecked: 0 }
    }
    const html = await page('/admin')
    expect(html).toContain('Looking books up… 3 of 10 books.')
    expect(html).toContain('aria-valuenow="3"')
    expect(html).toContain('aria-valuemax="10"')
    expect(html).toContain('aria-valuetext="3 of 10 books"')
  })

  it('offers to look for files without a book now', async () => {
    api.answers[SCAN] = { running: false }
    api.answers['GET /books/catalog/stats'] = {
      books: 1,
      sources: [],
      both: 0,
      missedBoth: 0,
      nowhere: 0,
      unscanned: 0,
      series: { agree: 0, disagree: 0, hardcoverOnly: 0, wikidataOnly: 0, unchecked: 0 }
    }
    const html = await page('/admin')
    expect(html).toContain('Files without a book')
    expect(html).toContain('Look for files now')
    expect(html).toContain('This also runs every day.')
  })

  it('refuses another step', async () => {
    expect((await post('/admin', { intent: 'x' })).status).toBe(400)
  })

  it('lists the books that some sites know', async () => {
    const both = 'GET /books/catalog/books?sources=unicat%2Chardcover'
    api.answers[both] = [catalog('c1', 'Known'), catalog('c2', 'Nameless', { authors: [] })]
    const html = await page('/admin/books?source=unicat&source=hardcover')
    expect(html).toContain('Only known by UniCat and Hardcover')
    expect(html).toContain('Nameless')
    api.answers['GET /books/catalog/books?sources=unicat'] = []
    expect(await page('/admin/books?source=unicat')).toContain('No books here.')
  })

  const ours = { source: '', index: 0, title: 'Tombs', authors: ['U'], differs: [] }
  const theirs = {
    source: 'hardcover',
    index: 1,
    title: 'The Tombs of Atuan',
    authors: ['U'],
    pageCount: 180,
    series: { name: 'Earthsea', position: 2 },
    differs: ['title', 'page_count']
  }
  const wiki = { ...theirs, source: 'wikidata', index: 0, differs: [] }

  it('reviews what was found, one book at a time', async () => {
    api.answers[PROPOSALS] = [
      { book: 'c-tombs', library: ours, sources: [theirs, wiki] },
      { book: 'c-wish', library: ours, sources: [] }
    ]
    const html = await page('/admin/review')
    expect(html).toContain('Title (different)')
    // Ours, and the one of Hardcover: what Wikidata says is only to compare.
    expect(html.match(/Use this/g)).toHaveLength(1)
    expect(html).toContain('href="/admin/review?page=2"')
    expect(await page('/admin/review?show=missing&page=9')).toContain('value="c-wish"')
    api.answers[PROPOSALS] = []
    expect(await page('/admin/review')).toContain('Nothing to review.')
  })

  it('takes over what a site says', async () => {
    const res = await post('/admin/review?page=2', { book: 'c-tombs', source: 'hardcover' })
    expect(leadsTo(res)).toBe('/admin/review?page=2')
    const what = 'POST /books/catalog/books/c-tombs/choice'
    expect(changes()).toEqual([[what, { source: 'hardcover' }]])
  })

  it('asks other sites about one book', async () => {
    const SOURCES = 'GET /books/catalog/books/c-tombs/sources'
    api.answers[SOURCES] = { book: 'c-tombs', library: ours, sources: [] }
    expect(await page('/e-tombs/sources')).toContain('No other site knows this book')
    api.answers[`${SOURCES}?title=Tombs`] = { book: 'c-tombs', library: ours, sources: [theirs] }
    expect(await page('/e-tombs/sources?title=Tombs')).toContain('name="title" value="Tombs"')
    const pick = { source: 'hardcover', index: '1', title: 'Tombs', author: 'U' }
    expect(leadsTo(await post('/e-tombs/sources', pick))).toBe('/e-tombs')
    expect(changes()[0][1]).toEqual({ ...pick, index: 1 })
    api.failures['POST /books/catalog/books/c-tombs/sources'] = 409
    expect((await post('/e-tombs/sources', pick)).status).toBe(422)
  })

  it('edits a book', async () => {
    expect(await page('/e-tombs/edit')).toContain('value="9780140447934"')
    const form = {
      title: 'Tombs',
      authors: 'One, Two,',
      isbn13: '',
      pages: '180',
      series: 'Earthsea',
      position: '2',
      'position-end': ''
    }
    expect(leadsTo(await post('/e-tombs/edit', form))).toBe('/e-tombs')
    const EDIT = 'PUT /books/catalog/books/c-tombs'
    expect(changes()).toEqual([
      [
        EDIT,
        {
          title: 'Tombs',
          authors: ['One', 'Two'],
          isbn13: '',
          description: '',
          pageCount: 180,
          coverUrl: '',
          series: { name: 'Earthsea', position: 2 }
        }
      ]
    ])
    api.failures[EDIT] = 409
    expect((await post('/e-tombs/edit', { title: 'Tombs' })).status).toBe(422)
  })
})

describe('duplicates', () => {
  const MERGE = 'POST /books/catalog/merges'
  const second = entry(
    'second',
    'Tombs',
    { status: 'read' },
    { description: 'x'.repeat(100), pageCount: 190, cover: '/books/api/cover/c-second' }
  )
  const plain = entry('plain', 'Tombs')
  const groups = [
    { reason: 'isbn13', books: [plain, second] },
    { reason: 'title+author', books: [second, loose] }
  ]

  beforeEach(() => {
    api.answers[DUPLICATES] = groups
  })

  it('shows what differs', async () => {
    const html = await page('/admin/duplicates')
    expect(html).toContain('Same ISBN')
    expect(html).toContain('Same title and author')
    expect(html).toContain('Merge all 2…')
    expect(html).toContain('Has a cover')
    expect(html).toContain(`${'x'.repeat(80)}…`)
    api.answers[DUPLICATES] = []
    expect(await page('/admin/duplicates')).toContain('No duplicates.')
  })

  it('merges into the kept book, with what was chosen from the other', async () => {
    api.answers[MERGE] = { deletedFiles: 0 }
    const form = { group: 'c-plain c-second', winner: 'c-plain' }
    const res = await post('/admin/duplicates', {
      ...form,
      cover: 'c-second',
      pageCount: 'c-second'
    })
    expect(leadsTo(res)).toBe('/admin/duplicates')
    expect(changes()).toEqual([
      [
        MERGE,
        {
          winner: 'c-plain',
          losers: ['c-second'],
          metadata: { title: 'Tombs', authors: ['Ursula K. Le Guin'], pageCount: 190 },
          coverFrom: 'c-second',
          status: 'read'
        }
      ]
    ])
  })

  it('merges nothing that the page did not show', async () => {
    const form = { group: 'c-plain c-other', winner: 'c-plain' }
    expect((await post('/admin/duplicates', form)).status).toBe(409)
    expect(changes()).toEqual([])
  })

  it('merges all, and passes over a book that is gone already', async () => {
    api.answers[MERGE] = { deletedFiles: 0 }
    await post('/admin/duplicates', { intent: 'all' })
    expect(changes()).toHaveLength(1)
    api.failures[MERGE] = 422
    const res = await post('/admin/duplicates', { intent: 'all' })
    expect(await res.text()).toContain('“Tombs” could not be merged')
  })

  it('keeps a shelf of their own above how far someone got', async () => {
    api.answers[MERGE] = { deletedFiles: 0 }
    await post('/admin/duplicates', { group: 'c-second c-loose', winner: 'c-second' })
    expect(changes()[0][1]).toMatchObject({ status: 'Holiday' })
  })
})
