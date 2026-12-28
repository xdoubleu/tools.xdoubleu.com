import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const zone = 'Europe/Brussels'
// Already the next day in Brussels, not yet in UTC.
const now = Temporal.Instant.from('2029-12-27T23:30:00Z')
const today = '2029-12-28'

const matrix = {
  id: 't1',
  type: 'movie',
  tmdbId: 603,
  title: 'The Matrix',
  originalTitle: 'The Matrix',
  releaseDate: '1999-03-30',
  posterPath: '/matrix.jpg',
  status: 'watched',
  rating: 4,
  newSeason: false,
  onMyServices: true
}
const netflix = { id: 8, name: 'Netflix', logoPath: '/n.jpg', mine: true }
const appleTV = { id: 350, name: 'Apple TV', logoPath: '', mine: false }
const movie = {
  ...matrix,
  overview: 'Neo learns the truth.',
  genres: ['Action'],
  runtime: 136,
  watches: [{ at: '2029-12-24T12:00:00Z' }, {}],
  seasons: [],
  offers: [
    { ...netflix, type: 'flatrate' },
    { ...appleTV, type: 'rent' },
    { ...netflix, id: 9, name: 'Prime Video', type: 'rent' }
  ],
  watchLink: 'https://www.themoviedb.org/movie/603/watch'
}
const season = { number: 1, name: 'Season 1', airDate: '2008-01-20', aired: true, episodes: 7 }
const show = {
  ...movie,
  id: 't2',
  type: 'series',
  title: 'Breaking Bad',
  status: 'watched',
  rating: undefined,
  seasonCount: 2,
  watches: [],
  seasons: [
    { ...season, number: 0, name: 'Specials', watches: [] },
    { ...season, watches: [{ at: '2029-12-24T12:00:00Z' }] },
    { ...season, number: 2, name: '', watches: [] },
    { ...season, number: 3, name: 'Season 3', aired: false, airDate: undefined, watches: [] }
  ],
  offers: []
}
const stats = {
  months: [{ month: '2029-12', movies: 2, seasons: 1 }],
  genres: [{ name: 'Action', titles: 2 }],
  ratings: [0, 0, 0, 1, 0],
  moviesWatched: 2,
  seriesWatched: 1,
  seasonsWatched: 1
}

const LIST = 'GET /movies/titles?list=mine&sort=added&limit=48&offset=0'
const FAMILY = LIST.replace('mine', 'family')
const MOVIE = 'GET /movies/titles/t1?list=mine'
const SERIES = 'GET /movies/titles/t2?list=mine'
const SEARCH = 'GET /movies/search?list=mine&query=matrix'
const STATS = 'GET /movies/stats?list=mine'
const SERVICES = 'GET /movies/services'

const visitor = { Cookie: `time_zone=${encodeURIComponent(zone)}`, 'X-User-Id': 'u1' }
const get = (path: string) => handle(new Request(site + path, { headers: visitor }))
const page = async (path: string) => (await get(path)).text()
const post = (path: string, form: Record<string, string>) =>
  handle(
    new Request(site + path, {
      method: 'POST',
      body: new URLSearchParams(form),
      headers: visitor
    })
  )
const leadsTo = (res: Response) => res.headers.get('location')
const changes = () =>
  api.calls.filter(({ what }) => !what.startsWith('GET')).map(({ what, body }) => [what, body])

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = await pagesOf('movies')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = {
    [LIST]: { titles: [matrix], more: false },
    [FAMILY]: { titles: [], more: false },
    'GET /movies/titles?list=mine&limit=1': { titles: [], more: false },
    [MOVIE]: movie,
    [SERIES]: show,
    [SEARCH]: [matrix, { ...matrix, type: 'series', tmdbId: 1, title: 'Matrix, the series' }].map(
      ({ status, ...work }, i) => (i === 0 ? { ...work, status } : work)
    ),
    [STATS]: stats,
    [SERVICES]: [netflix, appleTV]
  }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
  vi.spyOn(Temporal.Now, 'plainDateISO').mockImplementation((timeZone = 'UTC') =>
    now.toZonedDateTimeISO(timeZone).toPlainDate()
  )
})

describe('the list', () => {
  it('shows the titles, and asks as the visitor', async () => {
    const html = await page('/')
    expect(html).toContain('Movie · 1999')
    expect(html).toContain('href="/t1"')
    expect(html).toContain('4 out of 5 stars')
    expect(html).toContain('not endorsed, certified')
    expect(api.calls.find(({ what }) => what === LIST)?.headers['x-user-id']).toBe('u1')
  })

  it('is the family’s too, and stays on it', async () => {
    const html = await page('/?list=shared')
    expect(html).toContain('Nothing here yet.')
    expect(html).toContain('href="/add?list=shared"')
    expect(html).toContain('href="/stats?list=shared"')
    // Searching keeps it too.
    api.answers[FAMILY] = { titles: [matrix], more: false }
    expect(await page('/?list=shared')).toMatch(/<input[^>]*name="list"[^>]*value="shared"/)
  })

  it('shows a new season, and a title without a date', async () => {
    const title = { ...matrix, type: 'series', releaseDate: undefined, newSeason: true }
    api.answers[LIST] = { titles: [title], more: false }
    const html = await page('/')
    expect(html).toContain('New season')
    expect(html).not.toContain('1999')
  })

  it('narrows, sorts and has pages', async () => {
    const asked =
      'GET /movies/titles?list=mine&search=matrix&type=movie&newSeason=true&onMyServices=true&sort=title&limit=48&offset=48'
    api.answers[asked] = { titles: [matrix], more: true }
    const query = 'q=matrix&type=movie&status=new&services=on&sort=title'
    const html = await page(`/?${query}&page=2`)
    expect(html).toContain('Page 2')
    expect(html).toContain(`href="/?${query.replaceAll('&', '&amp;')}"`)
    expect(html).toContain('page=3"')
  })

  it('says when nothing matches', async () => {
    api.answers['GET /movies/titles?list=mine&status=dropped&sort=added&limit=48&offset=0'] = {
      titles: [],
      more: false
    }
    expect(await page('/?status=dropped')).toContain('No titles match.')
  })

  it('needs a session and access', async () => {
    api.failures[LIST] = 401
    expect(leadsTo(await get('/'))).toBe('/auth/sign-in?next=%2F')
    api.failures[LIST] = 403
    expect((await get('/')).status).toBe(403)
  })
})

describe('adding a title', () => {
  it('searches, and offers what is not on the list yet', async () => {
    const html = await page('/add?q=matrix')
    expect(html).toContain('Want Matrix, the series')
    expect(html).toContain('Watched Matrix, the series a while ago')
    expect(html).not.toContain('Want The Matrix')
  })

  it('asks when a series was watched, not a movie', async () => {
    const movieWithoutDate = {
      type: 'movie',
      tmdbId: 2,
      title: 'Matrix 5',
      originalTitle: 'Matrix 5'
    }
    api.answers[SEARCH] = [movieWithoutDate]
    const html = await page('/add?q=matrix')
    expect(html).toContain('Watched Matrix 5 today')
    expect(html).not.toContain('a while ago')
  })

  it('asks for a longer search, and says when nothing was found', async () => {
    expect(await page('/add')).not.toContain('at least two characters')
    expect(await page('/add?q=m')).toContain('at least two characters')
    api.answers['GET /movies/search?list=mine&query=zz'] = []
    expect(await page('/add?q=zz')).toContain('No movies or series match “zz”.')
  })

  it('says that TMDB is missing or away', async () => {
    api.failures[SEARCH] = 503
    expect(await page('/add?q=matrix')).toContain('TMDB is not configured yet')
    api.failures[SEARCH] = 500
    expect(await page('/add?q=matrix')).toContain('Search failed. Try again.')
  })

  it.each([
    ['want', { status: 'want', unknownDate: false }],
    ['watched', { status: 'watched', unknownDate: false }],
    ['long-ago', { status: 'watched', unknownDate: true }]
  ])('adds it as %s', async (add, body) => {
    const form = { type: 'series', tmdbId: '1', add, anchor: 'series-1' }
    expect(leadsTo(await post('/add?q=matrix', form))).toBe('/add?q=matrix#series-1')
    expect(changes()).toEqual([
      ['POST /movies/titles?list=mine', { type: 'series', tmdbId: 1, ...body }]
    ])
  })
})

describe('a movie', () => {
  it('shows everything about it', async () => {
    const html = await page('/t1')
    expect(html).toContain('Movie · 1999 · 136 min')
    expect(html).toContain('Neo learns the truth.')
    expect(html).toContain('value="2029-12-24"')
    expect(html).toContain('Date unknown')
    expect(html.match(/>Rent</g)).toHaveLength(1)
    expect(html).toContain('>Yours<')
    expect(html).toContain('See all on TMDB')
  })

  it.each<[Record<string, string>, string, string, unknown]>([
    [{ intent: 'status', status: 'dropped' }, 'PUT', 'status', { status: 'dropped' }],
    [{ intent: 'status', status: 'long-ago' }, 'PUT', 'status', { status: 'watched' }],
    [{ intent: 'rate', rating: '5' }, 'PUT', 'rating', { rating: 5 }],
    [{ intent: 'rate', rating: '0' }, 'DELETE', 'rating', undefined],
    [{ intent: 'watched-today' }, 'POST', 'watches', { day: today }],
    [{ intent: 'add-watch' }, 'POST', 'watches', {}],
    [
      { intent: 'edit-watch', index: '1', day: '2029-01-02' },
      'PUT',
      'watches/1',
      { day: '2029-01-02' }
    ],
    [{ intent: 'edit-watch', index: '1', day: '' }, 'PUT', 'watches/1', {}],
    [{ intent: 'remove-watch', index: '1' }, 'DELETE', 'watches/1', undefined]
  ])('changes with %j', async (form, method, path, body) => {
    const res = await post('/t1', { ...form, anchor: 'rating' })
    expect(leadsTo(res)).toBe('/t1#rating')
    const unknownDate = form.intent === 'status' && { unknownDate: form.status === 'long-ago' }
    expect(changes()).toEqual([
      [
        `${method} /movies/titles/t1/${path}?list=mine`,
        body && Object.assign({}, body, unknownDate)
      ]
    ])
  })

  it('goes to the other list too, with its status', async () => {
    const form = { intent: 'copy', type: 'movie', tmdbId: '603', was: 'dropped' }
    expect(leadsTo(await post('/t1', form))).toBe('/t1?copied#copy')
    expect(leadsTo(await post('/t1?list=shared', { ...form, was: 'watched' }))).toBe(
      '/t1?list=shared&copied#copy'
    )
    const body = { type: 'movie', tmdbId: 603, unknownDate: true }
    expect(changes()).toEqual([
      ['POST /movies/titles?list=family', { ...body, status: 'want' }],
      ['POST /movies/titles?list=mine', { ...body, status: 'watched' }]
    ])
    expect(await page('/t1?copied')).toContain('family list</a>')
    expect(await page('/t1')).toContain('Add to family list')
    api.answers['GET /movies/titles/t1?list=family'] = movie
    expect(await page('/t1?list=shared')).toContain('Add to my list')
  })

  it('goes away', async () => {
    expect(leadsTo(await post('/t1?list=shared', { intent: 'delete' }))).toBe('/?list=shared')
    expect(changes()).toEqual([['DELETE /movies/titles/t1?list=family', undefined]])
  })

  it('refuses anything else', async () => {
    const forms: Record<string, string>[] = [
      { intent: 'other' },
      { intent: 'status', status: 'seen' },
      { intent: 'edit-watch', day: 'soon' }
    ]
    for (const form of forms) {
      expect((await post('/t1', form)).status).toBe(400)
    }
    api.failures['GET /movies/titles/none?list=mine'] = 404
    expect((await get('/none')).status).toBe(404)
  })
})

describe('a series', () => {
  it('shows its seasons, and which are new', async () => {
    const html = await page('/t2')
    expect(html).toContain('2 seasons')
    expect(html).toContain('Watched Season 2')
    expect(html.match(/>New</g)).toHaveLength(1)
    expect(html).toContain('7 episodes · Not aired yet')
    expect(html).toContain('Watch dates (1)')
    expect(html).toContain('Not available to stream in Belgium')
  })

  it('asks when it was watched', async () => {
    expect(await page('/t2')).not.toContain('When did you watch it?')
    api.answers[SERIES] = { ...show, status: 'want' }
    expect(await page('/t2')).toContain('When did you watch it?')
  })

  it.each([
    [{ intent: 'tick-season' }, 'PUT', 'watched', { watched: true }],
    [{ intent: 'untick-season' }, 'PUT', 'watched', { watched: false }],
    [{ intent: 'watched-today' }, 'POST', 'watches', { day: today }],
    [{ intent: 'edit-watch', index: '0', day: '' }, 'PUT', 'watches/0', {}],
    [{ intent: 'remove-watch', index: '0' }, 'DELETE', 'watches/0', undefined]
  ])('changes a season with %j', async (form, method, path, body) => {
    await post('/t2', { ...form, season: '1' })
    expect(changes()).toEqual([[`${method} /movies/titles/t2/seasons/1/${path}?list=mine`, body]])
  })
})

describe('the stats', () => {
  it('show what was watched', async () => {
    const html = await page('/stats')
    expect(html).toContain('2 + 1')
    expect(html).toContain('Top genres')
    expect(html).toContain('4 out of 5 stars')
  })

  it('are empty at first', async () => {
    api.answers[STATS] = {
      ...stats,
      ratings: [0, 0, 0, 0, 0],
      moviesWatched: 0,
      seriesWatched: 0,
      seasonsWatched: 0
    }
    expect(await page('/stats')).toContain('Nothing watched yet.')
  })
})

describe('the settings', () => {
  it('turn a streaming service on and off', async () => {
    expect(await page('/settings')).toContain('Netflix')
    expect(leadsTo(await post('/settings', { id: '350', intent: 'add' }))).toBe('/settings')
    await post('/settings?list=shared', { id: '8', intent: 'remove' })
    expect(changes()).toEqual([
      ['PUT /movies/services/350', undefined],
      ['DELETE /movies/services/8', undefined]
    ])
  })

  it('say when TMDB is away', async () => {
    api.failures[SERVICES] = 503
    expect(await page('/settings')).toContain('services')
  })
})
