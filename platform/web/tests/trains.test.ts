import { createRequestHandler } from 'react-router'
import { FakeApi } from './fakeApi'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const north = { id: '1', name: 'Brussel-Noord / Bruxelles-Nord' }
const south = { id: '2', name: 'Brussel-Zuid / Bruxelles-Midi' }
const liege = { id: '3', name: 'Liège-Guillemins' }

const leg = {
  train: 'IC 530',
  headsign: 'Eupen',
  boardStation: north.name,
  boardPlatform: '3',
  boardTime: '2030-01-05T18:00:00Z',
  alightStation: liege.name,
  alightPlatform: '1',
  alightTime: '2030-01-05T19:05:00Z'
}
const journey = {
  id: 'abc',
  departureAt: leg.boardTime,
  arrivalAt: leg.alightTime,
  transfers: 0,
  legs: [leg]
}
const stop = { platform: '', status: 'on_time', delaySeconds: 0 }
const detail = {
  departureAt: leg.boardTime,
  arrivalAt: leg.alightTime,
  legs: [
    {
      train: 'IC 530',
      headsign: 'Eupen',
      cancelled: false,
      alerts: [],
      stops: [
        { ...stop, station: north.name, platform: '3', departureAt: leg.boardTime },
        {
          ...stop,
          station: liege.name,
          arrivalAt: leg.alightTime,
          status: 'delayed',
          delaySeconds: 240
        }
      ]
    }
  ]
}
const commute = { id: 'c1', label: 'To work', origin: north, destination: liege, position: 0 }

const meant = (text: string) => `GET /trains/stations/meant?text=${encodeURIComponent(text)}`
const STATIONS = 'GET /trains/stations'
const COMMUTES = 'GET /trains/commutes'
const SAVE = 'POST /trains/commutes'
const DELETE = 'DELETE /trains/commutes/c1'
const DETAIL = 'GET /trains/journeys/abc'
const search = (from: string, to: string, by = false) =>
  `GET /trains/journeys?from=${from}&to=${to}&time=2030-01-05T17%3A30%3A00Z&arriveBy=${by}`
const WHEN = '&when=2030-01-05T18%3A30'

const headers = { Cookie: 'time_zone=Europe%2FBrussels' }
const get = (path: string) => handle(new Request(site + path, { headers }))
const html = async (path: string) => (await get(path)).text()
const post = (path: string, fields: Record<string, string>) =>
  handle(new Request(site + path, { method: 'POST', body: new URLSearchParams(fields), headers }))
const called = (what: string) => api.calls.filter((c) => c.what === what)

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = createRequestHandler(await import('virtual:react-router/server-build'), 'production')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = {
    [STATIONS]: [north, south, liege],
    [COMMUTES]: [commute],
    [meant('1')]: [north],
    [meant('3')]: [liege],
    [meant('brussel')]: [north, south],
    [meant('nowhere')]: [],
    [search('1', '3')]: [journey],
    [SAVE]: commute,
    [DETAIL]: detail
  }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
})

describe('planning', () => {
  it('starts with the commutes, every station to pick from, and now', async () => {
    const page = await html('/trains')
    expect(page).toContain('href="/trains?from=1&amp;to=3"')
    expect(page).toContain(`<option value="${south.name}">`)
    expect(page).toMatch(/type="datetime-local"[^>]* value="\d{4}-\d\d-\d\dT\d\d:\d\d"/)
    expect(page).toContain('in the Europe/Brussels time zone')
    expect(page).toMatch(/<link rel="icon" href="[^"]*trains\/web\/icon\.svg"/)
    // Nothing here needs a script of its own.
    expect(page.match(/<script[^>]*>/gi)).toHaveLength(2)
  })

  it('finds trains, with their times on the visitor’s clock', async () => {
    const page = await html(`/trains?from=1&to=3${WHEN}`)
    expect(page).toContain('19:00 → 20:05')
    expect(page).toContain('1h 5m')
    expect(page).toContain('Direct · IC 530')
    expect(page).toContain('href="/trains/abc"')
    expect(page).toContain(`value="${north.name}"`)
    expect(page).toContain('5 Jan 2030')
  })

  it('reads and shows times abroad on the clock there', async () => {
    const abroad = { headers: { Cookie: 'time_zone=Asia%2FTokyo' } }
    const see = async (path: string) => (await handle(new Request(site + path, abroad))).text()
    const page = await see('/trains?from=1&to=3&when=2030-01-06T02%3A30')
    expect(page).toContain('03:00 → 04:05')
    expect(page).toContain('6 Jan 2030')
    expect(page).toContain('in the Asia/Tokyo time zone')
    expect(await see('/trains/abc')).toContain('6 Jan 2030, 03:00 → 04:05')
  })

  it('counts the changes, and looks for an arrival', async () => {
    api.answers[search('1', '3', true)] = [
      { ...journey, transfers: 1, arrivalAt: '2030-01-05T18:40:00Z' },
      { ...journey, id: 'x', transfers: 2 }
    ]
    const page = await html(`/trains?from=1&to=3&by=arrive${WHEN}`)
    expect(page).toContain('>40m<')
    expect(page).toContain('1 change ·')
    expect(page).toContain('2 changes ·')
    expect(page).toMatch(/<input[^>]*checked=""[^>]*value="arrive"/)
  })

  it('asks which station is meant, and keeps the rest of the search', async () => {
    const page = await html(`/trains?from=brussel&to=3${WHEN}`)
    expect(page).toContain('Which one do you mean?')
    expect(page).toContain('href="/trains?from=2&amp;to=3&amp;when=2030-01-05T18%3A30"')
    expect(page).toContain('value="brussel"')
    expect(called(search('1', '3'))).toHaveLength(0)
  })

  it('says when there is no such station, time or train', async () => {
    expect(await html('/trains?from=nowhere&to=3')).toContain('No station found for “nowhere”')
    expect(await html('/trains?from=1&to=3&when=soon')).toContain('not a date and time')
    api.answers[search('1', '3')] = []
    expect(await html(`/trains?from=1&to=3${WHEN}`)).toContain('No trains found')
  })

  it('swaps the stations', async () => {
    const res = await get(`/trains?from=1&to=3&by=arrive&swap=yes${WHEN}`)
    expect(res.headers.get('location')).toBe(`/trains?from=3&to=1${WHEN}&by=arrive`)
  })

  it('still has the commutes when iRail is away', async () => {
    api.failures = { [STATIONS]: 503, [meant('1')]: 503 }
    const page = await html('/trains?from=1&to=3')
    expect(page).toContain('To work')
    expect(page).toContain('stations are not available')
    api.failures = { [search('1', '3')]: 500 }
    expect(await html(`/trains?from=1&to=3${WHEN}`)).toMatch(/Failed to load .*journeys/)
  })

  it('has visitors sign in, and turns away who has no access', async () => {
    api.failures[COMMUTES] = 401
    expect((await get('/trains')).headers.get('location')).toBe('/auth/sign-in?next=%2Ftrains')
    api.failures[COMMUTES] = 403
    expect((await get('/trains')).status).toBe(403)
  })
})

describe('commutes', () => {
  const pair = { intent: 'save', origin: '3', destination: '1' }

  it('offers to save a pair that isn’t yet, and the way back of one that is', async () => {
    expect(await html(`/trains?from=1&to=3${WHEN}`)).not.toContain('Save commute')
    expect(await html('/trains')).toContain('Save the reverse of To work')
    api.answers[COMMUTES] = [commute, { ...commute, id: 'c2', origin: liege, destination: north }]
    expect(await html('/trains')).not.toContain('Save the reverse')
    api.answers[COMMUTES] = []
    expect(await html(`/trains?from=1&to=3${WHEN}`)).toContain('Save commute')
  })

  it('saves one, by its own name or that of the stations', async () => {
    const res = await post('/trains?from=1', { ...pair, label: ' Home ' })
    expect(res.headers.get('location')).toBe('/trains?from=1')
    await post('/trains', pair)
    expect(called(SAVE).map((c) => c.body)).toEqual([
      { label: 'Home', originId: '3', destinationId: '1' },
      { label: `${liege.name} → ${north.name}`, originId: '3', destinationId: '1' }
    ])
  })

  it('takes one that is saved already for saved, and says when it could not', async () => {
    api.failures[SAVE] = 409
    expect((await post('/trains', pair)).status).toBe(302)
    api.failures[SAVE] = 422
    const refused = await post('/trains', pair)
    expect(refused.status).toBe(400)
    expect(await refused.text()).toContain('Could not save the commute')
    api.failures[SAVE] = 500
    expect((await post('/trains', pair)).status).toBe(500)
  })

  it('deletes one, also when it is gone already', async () => {
    const gone = { intent: 'delete', id: 'c1' }
    expect((await post('/trains', gone)).headers.get('location')).toBe('/trains')
    expect(called(DELETE)).toHaveLength(1)
    api.failures[DELETE] = 404
    expect((await post('/trains', gone)).status).toBe(302)
    api.failures[DELETE] = 500
    expect((await post('/trains', gone)).status).toBe(500)
  })
})

describe('a journey', () => {
  it('shows its live state, and a script keeps it so', async () => {
    const page = await html('/trains/abc')
    expect(page).toContain(`${north.name} → ${liege.name}</h1>`)
    expect(page).toContain('5 Jan 2030, 19:00 → 20:05')
    expect(page).toContain('19:00 · Platform 3')
    expect(page).toContain('On time')
    expect(page).toContain('Delayed 4m')
    expect(page).toContain('data-live="true"')
    expect(page).toContain('<script src="/trains-journey.js" defer="">')
    expect(page).toMatch(/<a href="\/trains\/abc"[^>]*>Refresh</)
  })

  it('is left alone once it is over', async () => {
    api.answers[DETAIL] = { ...detail, arrivalAt: '2020-01-05T19:05:00Z' }
    const page = await html('/trains/abc')
    expect(page).not.toContain('data-live')
    expect(page).not.toContain('trains-journey.js')
  })

  it('shows notices, a cancelled train, and one iRail knows nothing of', async () => {
    const alerts = [
      { title: 'Strike', description: 'Fewer trains' },
      { title: 'Works', description: '' }
    ]
    api.answers[DETAIL] = {
      ...detail,
      legs: [{ train: 'S1 9', headsign: '', cancelled: true, alerts, stops: [] }]
    }
    const page = await html('/trains/abc')
    expect(page).toContain('Journey</h1>')
    expect(page).toContain('Fewer trains')
    expect(page).toContain('>Cancelled</span>')
    expect(page).toContain('No live data for this train')
  })

  it('leads to another way when it breaks', async () => {
    const alternative = { reason: 'You will miss the connection', fromStation: 'Leuven' }
    api.answers[DETAIL] = { ...detail, alternative: { ...alternative, journey } }
    expect(await html('/trains/abc')).toMatch(
      /miss the connection.*from Leuven.*href="\/trains\/abc"/s
    )
    api.answers[DETAIL] = { ...detail, alternative }
    expect(await html('/trains/abc')).toContain('No other way found from Leuven')
  })

  it('does not exist at an address that holds none', async () => {
    api.failures[DETAIL] = 422
    expect((await get('/trains/abc')).status).toBe(404)
    api.failures[DETAIL] = 503
    expect((await get('/trains/abc')).status).toBe(500)
  })
})
