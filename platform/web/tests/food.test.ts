import { JSDOM } from 'jsdom'
import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const zone = 'Europe/Brussels'
// Already the next day in Brussels, not yet in UTC.
const now = Temporal.Instant.from('2029-12-27T23:30:00Z')
const today = '2029-12-28'

const pastaSummary = {
  id: 'r1',
  name: 'Pasta',
  baseServings: 2,
  draft: false,
  mealType: 'main_meal',
  effort: 'low'
}
const soupSummary = {
  ...pastaSummary,
  id: 'r2',
  name: 'Soup',
  draft: true,
  mealType: '',
  effort: ''
}
const salt = { name: 'Salt', amount: 0, unit: '' }
const pasta = {
  ...pastaSummary,
  instructions: 'Boil.\nStir <b>well</b>.',
  batchServings: 8,
  servings: 4,
  mine: true,
  ingredients: [
    { name: 'Spaghetti', amount: 66.6667, unit: 'g' },
    { name: 'Basil', amount: 1.5, unit: '', group: 'Sauce', alternative: 'herb' },
    { name: 'Oregano', amount: 0.01, unit: 'g', group: 'Sauce', alternative: 'herb' },
    salt
  ]
}
const soup = { ...soupSummary, instructions: '', servings: 2, mine: false, ingredients: [] }

const meal = {
  id: 'm1',
  day: today,
  slot: 'noon',
  recipeId: 'r1',
  recipeName: 'Pasta',
  servings: 1,
  items: [],
  event: false
}
const bread = {
  ...meal,
  id: 'm2',
  slot: 'evening',
  recipeId: '',
  recipeName: '',
  items: [{ name: 'Bread', amount: 2, unit: 'big' }, salt]
}
const party = {
  ...bread,
  id: 'm3',
  day: '2029-12-29',
  event: true,
  items: [{ name: 'Party', amount: 0, unit: '' }]
}
const draftMeal = { ...meal, id: 'm4', recipeId: 'r2', recipeName: 'Soup', servings: 2 }

const milk = { id: 'aaaaaaaa-1', name: 'Milk', amount: 1.5, unit: 'l' }
const nails = { id: 'bbbbbbbb-2', name: 'Nails', amount: 0, unit: '' }
const name = { name: 'milk', excluded: false, mergedInto: '' }
const names = [
  name,
  { ...name, name: 'nails', categoryId: '' },
  { ...name, name: 'whole milk', mergedInto: 'milk' },
  { ...name, name: 'party', excluded: true }
]
const planned = [
  { name: 'spaghetti', amount: 200, unit: 'g', recipeName: 'Pasta', group: '' },
  { name: 'spaghetti', amount: 1, unit: 'pack', recipeName: 'Soup', group: 'Extra' },
  { name: 'milk', amount: 1, unit: 'l', recipeName: 'Soup', group: '' }
]

const CALENDAR = 'GET /plans/p1/calendar'
const RECIPES = 'GET /recipes?limit=200&offset=0'
const RECIPE = 'GET /recipes/r1'
const WEEK = `GET /plans/p1/meals?from=${today}&to=2030-01-03`
const DAY = `GET /plans/p1/meals?from=${today}&to=${today}`
const NEXT_DAY = 'GET /plans/p1/meals?from=2029-12-29&to=2029-12-29'
const SUGGEST = `GET /plans/p1/suggestions?day=${today}&slot=`
const NEEDED = 'GET /plans/p1/ingredients'
const GROUPS = 'GET /plans/p1/ingredient-groups'

const visitor: Record<string, string> = {
  Cookie: `time_zone=${encodeURIComponent(zone)}`,
  'X-User-Id': 'u1'
}
const get = (path: string, headers = visitor) => handle(new Request(site + path, { headers }))
const page = async (path: string, headers = visitor) => (await get(path, headers)).text()
type Fields = Record<string, string> | [string, string][]
const post = (path: string, form: Fields, headers = visitor) =>
  handle(new Request(site + path, { method: 'POST', body: new URLSearchParams(form), headers }))
const leadsTo = (res: Response) => res.headers.get('location')
const changes = () =>
  api.calls.filter(({ what }) => !what.startsWith('GET')).map(({ what, body }) => [what, body])
/** The text of a page, without its tags. */
function words(html: string) {
  const { document, NodeFilter } = new JSDOM(html).window
  document.querySelectorAll('script').forEach((script) => script.remove())
  const texts = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
  const found: (string | null)[] = []
  while (texts.nextNode()) found.push(texts.currentNode.textContent)
  return found.join(' ').replace(/\s+/g, ' ')
}

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = await pagesOf('food')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = {
    [RECIPES]: { recipes: [pastaSummary, soupSummary], more: false },
    [RECIPE]: pasta,
    [`${RECIPE}?servings=4`]: pasta,
    'GET /recipes/r2': soup,
    'POST /recipes': { id: 'r3' },
    'GET /plans': [{ id: 'p1', name: 'My Meal Plan' }],
    [CALENDAR]: { hideSlots: ['noon'], hidePast: false },
    [WEEK]: [meal, bread, party, draftMeal],
    [DAY]: [meal, bread],
    [NEXT_DAY]: [party],
    [`${SUGGEST}noon`]: [
      { recipeId: 'r1', servings: 3, fresh: true },
      { recipeId: 'r2', servings: 1, fresh: false },
      { recipeId: 'gone', servings: 1, fresh: false }
    ],
    [`${SUGGEST}evening`]: [],
    [NEEDED]: planned,
    [`${NEEDED}?without=Extra`]: [planned[0]],
    [GROUPS]: [
      { recipeName: 'Soup', name: 'Extra' },
      { recipeName: 'Stew', name: 'Extra' }
    ],
    'GET /shopping': [milk, nails],
    'POST /shopping': milk,
    'PUT /shopping/aaaaaaaa-1': milk,
    'GET /item-names': names,
    'GET /ingredient-units': [
      { name: 'basil', unit: 'leaves', recipeIds: ['r2'] },
      { name: 'salt', unit: 'g', recipeIds: ['r2'] },
      { name: 'oregano', unit: '', recipeIds: ['r2'] }
    ]
  }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
  vi.spyOn(Temporal.Now, 'plainDateISO').mockImplementation((timeZone = 'UTC') =>
    now.toZonedDateTimeISO(timeZone).toPlainDate()
  )
})

describe('the plan', () => {
  it('starts today, on the clock of the visitor, and asks as them', async () => {
    const html = await page('/')
    expect(words(html)).toContain('Today, Fri 28/12/2029')
    expect(html).toContain('href="/recipes/r1?servings=1"')
    expect(words(html)).toMatch(/1 serving .*2 servings .*Draft/)
    expect(words(html)).toContain('2 big Bread, Salt')
    expect(words(html)).toContain('Party Event')
    expect(html).toContain(`href="/plan/meals/m1?plan=p1&amp;from=${today}&amp;day=${today}"`)
    expect(html).not.toContain('aria-label="Meal plans"')
    expect(html).toMatch(/<a [^>]*href="\/shoppinglist\?add"/)
    expect(api.calls.every(({ headers }) => headers['x-user-id'] === 'u1')).toBe(true)
  })

  it('shows the week as a grid on a computer, and a card per day on a phone', async () => {
    const { document } = new JSDOM(await page('/')).window
    const cards = document.querySelector('[data-week-cards]')
    expect(cards?.classList.contains('grid')).toBe(true)
    expect(cards?.classList.contains('sm:hidden')).toBe(true)
    expect(cards?.querySelector(`#day-${today}`)).not.toBeNull()
    const grid = document.querySelector('[data-week-grid]')
    expect(grid?.classList.contains('hidden')).toBe(true)
    expect(grid?.classList.contains('sm:block')).toBe(true)
    expect(grid?.querySelectorAll('[data-day]')).toHaveLength(21)
    const cell = grid?.querySelector(`[data-day="${today}"][data-slot="noon"]`)
    expect(cell?.textContent).toContain('Pasta')
    expect(
      grid?.querySelector(`a[aria-label="Add to Fri 28/12/2029, noon"]`)?.getAttribute('href')
    ).toBe(`/plan/add?plan=p1&from=${today}&day=${today}&slot=noon`)
  })

  it('moves a dragged meal to another moment', async () => {
    const res = await post('/', {
      plan: 'p1',
      from: today,
      intent: 'move',
      meal: 'm1',
      day: '2029-12-29',
      slot: 'evening'
    })
    expect(leadsTo(res)).toBe(`/?plan=p1&from=${today}`)
    expect(changes()).toEqual([
      ['PUT /plans/p1/meals/m1/moment', { day: '2029-12-29', slot: 'evening' }]
    ])
    expect(
      (await post('/', { plan: 'p1', intent: 'move', meal: 'm1', day: 'soon', slot: 'noon' }))
        .status
    ).toBe(400)
    expect(
      (await post('/', { plan: 'p1', intent: 'move', meal: 'm1', day: '2029-12-29', slot: 'x' }))
        .status
    ).toBe(404)
    expect(
      (await post('/', { plan: 'p1', intent: 'move', day: '2029-12-29', slot: 'noon' })).status
    ).toBe(400)
    expect(
      leadsTo(
        await post('/?from=2030-01-01', {
          plan: 'p1',
          intent: 'move',
          meal: 'm1',
          day: '2029-12-29',
          slot: 'noon'
        })
      )
    ).toBe('/?plan=p1&from=2030-01-01')
    expect(
      leadsTo(
        await post('/', {
          plan: 'p1',
          intent: 'move',
          meal: 'm1',
          day: '2029-12-29',
          slot: 'noon'
        })
      )
    ).toBe('/?plan=p1&from=2029-12-29')
  })

  it('shows another week, with a way back', async () => {
    api.answers['GET /plans/p1/meals?from=2030-01-04&to=2030-01-10'] = []
    const html = await page('/?plan=p1&from=2030-01-04')
    expect(html).toMatch(/from=2029-12-28"[^>]*>Today</)
    expect(html).toMatch(/from=2030-01-11"[^>]*>Later</)
    expect(words(html)).toContain('Fri 04/01/2030')
  })

  it('takes a wrong day for today', async () => {
    expect(words(await page('/?from=2029-02-31'))).toContain('Today, Fri 28/12/2029')
    expect(words(await page('/?from=soon'))).toContain('Today, Fri 28/12/2029')
  })

  it('has tabs when there is more than one, and does not find one of someone else', async () => {
    api.answers['GET /plans'] = [
      { id: 'p0', name: 'Old' },
      { id: 'p1', name: 'New' }
    ]
    expect(await page('/?plan=p1')).toMatch(/aria-current="page"[^>]*>New</)
    expect((await get('/?plan=p9')).status).toBe(404)
  })

  it('gets another name', async () => {
    expect(leadsTo(await post('/', { plan: 'p1', name: 'Ours' }))).toBe('/?plan=p1')
    expect(changes()).toEqual([['PUT /plans/p1/name', { name: 'Ours' }]])
  })

  it('offers a calendar link by Pocket ID, with what it leaves out', async () => {
    const { document } = new JSDOM(await page('/')).window
    const connect = document.querySelector('form[action="/calendar/connect"]')
    expect(connect?.querySelector('input[name="plan"]')?.getAttribute('value')).toBe('p1')
    expect(connect?.textContent).toContain('Make a calendar link')
    const checked = [...document.querySelectorAll('input[type="checkbox"]:checked')]
    expect(checked.map((box) => box.getAttribute('value'))).toEqual(['noon'])
    expect(connect?.closest('details')?.open).toBe(false)
    expect(words(document.body.innerHTML)).toContain('It works for you only')
  })

  it('sends the visitor to Pocket ID for a calendar key', async () => {
    api.answers['POST /plans/p1/calendar/key'] = {
      url: 'https://id.example/authorize?client_id=calendar'
    }
    const res = await post('/calendar/connect', { plan: 'p1' })
    expect(leadsTo(res)).toBe('https://id.example/authorize?client_id=calendar')
    expect(changes()).toEqual([['POST /plans/p1/calendar/key', undefined]])
    expect(leadsTo(await get('/calendar/connect'))).toBe('/')
  })

  it('shows the calendar link Pocket ID made, never recorded, over https', async () => {
    api.answers['POST /calendar/key'] = { token: 'secret.key', plan: 'p1' }
    vi.stubEnv('NODE_ENV', 'production')
    const { document } = new JSDOM(await page('/calendar/callback?state=s1&code=c1')).window
    vi.stubEnv('NODE_ENV', 'test')
    const link = document.querySelector('#calendar-link')
    expect(link?.getAttribute('value')).toBe('https://localhost/mealplans/ical/secret.key/p1.ics')
    expect(link?.hasAttribute('readonly')).toBe(true)
    expect(link?.classList.contains('ph-no-capture')).toBe(true)
    expect(document.querySelector('[data-copy-target="calendar-link"]')?.textContent).toBe('Copy')
    expect(words(document.body.innerHTML)).toContain('Back to the meal plan')
    expect(api.calls.map(({ what }) => what)).toContain('POST /calendar/key')
  })

  it('says when a calendar key could not be made', async () => {
    api.failures['POST /calendar/key'] = 422
    const html = await page('/calendar/callback?state=s1&code=c1')
    expect(words(html)).toContain('That calendar link could not be made.')
    expect(html).not.toContain('id="calendar-link"')
    api.calls = []
    expect(words(await page('/calendar/callback'))).toContain(
      'That calendar link could not be made.'
    )
    expect(api.calls.length).toBe(0)
  })

  it('saves what the calendar leaves out', async () => {
    const res = await post('/?plan=p1', [
      ['plan', 'p1'],
      ['intent', 'calendar'],
      ['hide', 'breakfast'],
      ['hide', 'evening'],
      ['hidePast', 'on']
    ])
    expect(leadsTo(res)).toBe('/?plan=p1&calendar=')
    expect(changes()).toEqual([
      ['PUT /plans/p1/calendar', { hideSlots: ['breakfast', 'evening'], hidePast: true }]
    ])
  })

  it('can show everything in the calendar again', async () => {
    await post('/', { plan: 'p1', intent: 'calendar' })
    expect(changes()).toEqual([['PUT /plans/p1/calendar', { hideSlots: [], hidePast: false }]])
  })

  it('refuses a form that no page makes', async () => {
    expect((await post('/', { plan: 'p1', intent: 'other' })).status).toBe(400)
    expect(changes()).toEqual([])
  })

  it.each([
    ['/recipes/list', '/recipes'],
    ['/mealplans', '/'],
    ['/mealplans/p1', '/?plan=p1']
  ])('sends %s to %s', async (old, to) => {
    expect(leadsTo(await get(old))).toBe(to)
  })

  it('gives a calendar to the person the gateway let in', async () => {
    const link = '/mealplans/ical/4001e9cf-3fbe-4b09-863f-bd1654cfbf76.ics'
    api.answers[`GET ${link}`] = 'BEGIN:VCALENDAR'
    const res = await get(link)
    expect(res.status).toBe(200)
    expect(await res.text()).toContain('BEGIN:VCALENDAR')
    expect(res.headers.get('Cache-Control')).toBe('private, no-store')
    const call = api.calls.find(({ what }) => what === `GET ${link}`)
    expect(call?.headers['x-user-id']).toBe('u1')
    api.failures[`GET ${link}`] = 404
    expect((await get(link)).status).toBe(404)
  })

  it.each(['none.ics', '4001e9cf-3fbe-4b09-863f-bd1654cfbf76', '..%2F..%2Ffood%2Fplans'])(
    'asks the API for no other address than a calendar: %s',
    async (file) => {
      api.calls = []
      expect((await get(`/mealplans/ical/${file}`)).status).toBe(404)
      expect(api.calls).toEqual([])
    }
  )
})

describe('adding a meal', () => {
  const at = (slot: string, kind = 'recipe') =>
    `/plan/add?plan=p1&from=${today}&day=${today}&slot=${slot}&kind=${kind}`
  const plan = `/?plan=p1&from=${today}#day-${today}`
  const planned1 = { recipeId: 'r1', servings: 3, items: [], event: false }

  it('suggests recipes', async () => {
    const text = words(await page(at('noon')))
    expect(text).toContain('Noon, Fri 28/12/2029')
    expect(text).toContain('Suggestions Pasta not had lately Soup')
    expect(words(await page(at('evening')))).not.toContain('Suggestions')
  })

  it.each(['Pasta', 'pas'])('finds a recipe by the name %s', async (recipe) => {
    expect(leadsTo(await post(at('noon'), { recipe, servings: '3' }))).toBe(plan)
    expect(changes()).toEqual([['POST /plans/p1/meals', { ...planned1, day: today, slot: 'noon' }]])
  })

  it.each([
    ['', 'Pick a recipe.'],
    ['Pizza', 'No recipe is called “Pizza”'],
    // Both have it.
    ['s', 'No recipe is called “s”']
  ])('refuses the name "%s"', async (recipe, error) => {
    const res = await post(at('noon'), { recipe, servings: '3' })
    expect(res.status).toBe(400)
    expect(words(await res.text())).toContain(error)
    expect(changes()).toEqual([])
  })

  it('tells what the API refuses', async () => {
    api.failures['POST /plans/p1/meals'] = 422
    const res = await post(at('noon'), { recipe: 'Pasta', servings: '0' })
    expect(res.status).toBe(400)
    expect(await res.text()).toContain('Could not save the meal.')
  })

  it('can add another at the same moment', async () => {
    const res = await post(at('noon'), { recipe: 'Pasta', servings: '3', intent: 'another' })
    expect(leadsTo(res)).toBe(at('noon'))
  })

  it('takes items, without the empty lines', async () => {
    const res = await post(at('evening', 'items'), [
      ['item', 'Milk'],
      ['amount', '1,5'],
      ['unit', 'l'],
      ['item', ''],
      ['amount', ''],
      ['unit', ''],
      ['item', 'Rolls'],
      ['amount', ''],
      ['unit', '']
    ])
    expect(leadsTo(res)).toBe(plan)
    const items = [
      { name: 'Milk', amount: 1.5, unit: 'l' },
      { name: 'Rolls', amount: 0, unit: '' }
    ]
    expect(changes()).toEqual([
      [
        'POST /plans/p1/meals',
        { recipeId: '', servings: 1, items, event: false, day: today, slot: 'evening' }
      ]
    ])
  })

  it('needs at least one line', async () => {
    const res = await post(at('noon', 'event'), { event: ' \n ' })
    expect(await res.text()).toContain('Fill in at least one line.')
  })

  it('keeps what is filled in when someone asks for more lines', async () => {
    const res = await post(at('noon', 'items'), { item: 'Bread', amount: '2', intent: 'more' })
    const html = await res.text()
    expect(html).toContain('value="Bread"')
    expect(html).toContain('Name of item 5')
    expect(changes()).toEqual([])
  })

  it('fills a day with an event, and only then removes what was there', async () => {
    const html = await page(at('day', 'event'))
    expect(words(html)).toContain('This replaces everything planned on that day.')
    expect(html).not.toContain('Save and add another')
    const res = await post(at('day', 'event'), { event: 'Out all day\r\nFerry' })
    expect(leadsTo(res)).toBe(plan)
    expect(changes().map(([what]) => what)).toEqual([
      ...Array<string>(3).fill('POST /plans/p1/meals'),
      'DELETE /plans/p1/meals/m1',
      'DELETE /plans/p1/meals/m2'
    ])
    expect(changes()[0][1]).toMatchObject({ slot: 'breakfast', event: true })
  })

  it('leaves the day alone when filling it fails', async () => {
    api.failures['POST /plans/p1/meals'] = 422
    expect((await post(at('day'), { recipe: 'Pasta', servings: '1' })).status).toBe(400)
    expect(changes()).toHaveLength(1)
  })

  it.each([
    `/plan/add?plan=p1&day=${today}`,
    '/plan/add?plan=p1&day=x&slot=noon',
    `/plan/add?day=${today}&slot=noon`
  ])('does not find %s', async (path) => {
    expect((await get(path)).status).toBe(404)
  })
})

describe('a meal', () => {
  const at = (id: string, more = '') =>
    `/plan/meals/${id}?plan=p1&from=${today}&day=${today}${more}`
  const plan = `/?plan=p1&from=${today}#day-${today}`

  it('shows what is planned', async () => {
    expect(await page(at('m1'))).toMatch(/value="Pasta"/)
    const html = await page(at('m2'))
    expect(html).toContain('value="Bread"')
    expect(html).toContain('Name of item 6')
    api.answers[DAY] = [{ ...party, day: today }]
    expect(await page(`/plan/meals/m3?plan=p1&day=${today}`)).toContain('>Party</textarea>')
    expect((await get(at('m9'))).status).toBe(404)
  })

  it('keeps its recipe when two have the same name', async () => {
    const twins = [{ ...pastaSummary, id: 'r0' }, pastaSummary]
    api.answers[RECIPES] = { recipes: twins, more: false }
    const fields = { recipeId: 'r1', recipe: 'Pasta', servings: '2' }
    expect(leadsTo(await post(at('m1'), fields))).toBe(plan)
    expect(changes()).toEqual([
      ['PUT /plans/p1/meals/m1', { recipeId: 'r1', servings: 2, items: [], event: false }]
    ])
  })

  it('can become something else', async () => {
    await post(at('m1', '&kind=event'), { event: 'Out' })
    expect(changes()[0][1]).toMatchObject({ recipeId: '', event: true })
    const more = await post(at('m2'), { item: 'Jam', intent: 'more' })
    expect(await more.text()).toContain('value="Jam"')
    expect((await post(at('m1'), { recipe: '' })).status).toBe(400)
  })

  it('moves, and the plan opens there', async () => {
    const res = await post(at('m1'), { intent: 'move', day: '2029-12-29', slot: 'evening' })
    expect(leadsTo(res)).toBe(`/?plan=p1&from=${today}#day-2029-12-29`)
    expect(changes()).toEqual([
      ['PUT /plans/p1/meals/m1/moment', { day: '2029-12-29', slot: 'evening' }]
    ])
    expect((await post(at('m1'), { intent: 'move', day: '', slot: 'noon' })).status).toBe(400)
  })

  it('swaps with everything at the other moment', async () => {
    await post(at('m1'), { intent: 'swap', day: '2029-12-29', slot: 'evening' })
    expect(changes()).toEqual([
      ['PUT /plans/p1/meals/m1/moment', { day: '2029-12-29', slot: 'evening' }],
      ['PUT /plans/p1/meals/m3/moment', { day: today, slot: 'noon' }]
    ])
  })

  it('does nothing when swapped with itself', async () => {
    await post(at('m1'), { intent: 'swap', day: today, slot: 'noon' })
    expect(changes()).toEqual([])
    await post(at('m1'), { intent: 'swap', day: today, slot: 'evening' })
    expect(changes()).toHaveLength(2)
  })

  it('warns while planning a draft recipe', async () => {
    api.answers[DAY] = [meal, bread, draftMeal]
    const html = await page(at('m4'))
    expect(words(html)).toContain(
      'Soup is a draft. Double-check its ingredients and steps before planning it.'
    )
    expect(html).toContain('href="/recipes/r2"')
  })

  it('can go', async () => {
    expect(leadsTo(await post(at('m1'), { intent: 'delete' }))).toBe(plan)
    expect(changes()).toEqual([['DELETE /plans/p1/meals/m1', undefined]])
  })
})

describe('the recipes', () => {
  it('lists every one, also past the first page', async () => {
    api.answers[RECIPES] = { recipes: [pastaSummary], more: true }
    api.answers['GET /recipes?limit=200&offset=1'] = { recipes: [soupSummary], more: false }
    const text = words(await page('/recipes'))
    expect(text).toContain('Pasta 2 servings · Main meal · Low effort')
    expect(text).toContain('Soup 2 servings Draft')
  })

  it.each([
    ['?q=PAS', 'r1', 'r2'],
    ['?drafts=1', 'r2', 'r1'],
    ['?type=main_meal', 'r1', 'r2'],
    ['?effort=low', 'r1', 'r2']
  ])('filters with %s', async (query, shown, hidden) => {
    const html = await page(`/recipes${query}`)
    expect(html).toContain(`href="/recipes/${shown}"`)
    expect(html).not.toContain(`href="/recipes/${hidden}"`)
  })

  it('says how many recipes were found', async () => {
    expect(words(await page('/recipes'))).toContain('2 recipes')
    expect(words(await page('/recipes?q=PAS'))).toContain('1 recipe')
  })

  it('keeps the other filters', async () => {
    const html = await page('/recipes?type=main_meal&effort=low&q=x')
    expect(html).toContain('No recipes match.')
    expect(html).toContain('href="/recipes?q=x&amp;effort=low"')
    expect(html).toContain('href="/recipes?q=x&amp;drafts=1&amp;type=main_meal&amp;effort=low"')
    expect(html).toMatch(/type="hidden"[^>]*name="type"[^>]*value="main_meal"/)
    expect(await page('/recipes?drafts=1')).toContain('href="/recipes"')
  })

  it('says when there are none', async () => {
    api.answers[RECIPES] = { recipes: [], more: false }
    expect(await page('/recipes')).toContain('No recipes yet.')
  })
})

describe('a recipe', () => {
  it('shows the amounts for as many people as asked', async () => {
    const html = await page('/recipes/r1?servings=4')
    const text = words(html)
    expect(text).toContain('66⅔ g Spaghetti')
    expect(text).toContain('Sauce 1½ Basil or 0.01 g Oregano')
    expect(text).toContain('Back to 2')
    expect(text).toContain('Cooked for 8 at once')
    expect(text).toContain('Main meal · Low effort')
    // Someone else in the family wrote it, so it is only ever text.
    expect(html).toContain('Stir &lt;b&gt;well&lt;/b&gt;.')
    expect(html).toContain('Delete recipe…')
  })

  it('leaves out what it does not have', async () => {
    const html = await page('/recipes/r2?servings=many')
    expect(html).not.toContain('Ingredients')
    expect(html).not.toContain('Instructions')
    expect(html).not.toContain('Back to')
    expect(html).not.toContain('Delete recipe')
    expect(words(html)).toContain('Draft')
  })

  it('is not found when it is of another family', async () => {
    api.failures[RECIPE] = 404
    expect((await get('/recipes/r1')).status).toBe(404)
  })

  it('can go, unless a plan has it', async () => {
    expect(leadsTo(await post('/recipes/r1', { intent: 'delete' }))).toBe('/recipes')
    api.failures['DELETE /recipes/r1'] = 409
    const res = await post('/recipes/r1', { intent: 'delete' })
    expect(res.status).toBe(409)
    expect(await res.text()).toContain('used in a meal plan')
  })
})

describe('writing a recipe', () => {
  const filled: [string, string][] = [
    ['name', 'Pesto'],
    ['baseServings', '2'],
    ['batchServings', ''],
    ['mealType', 'light_meal'],
    ['effort', 'huge'],
    ['instructions', 'Mix.\r\nEat.'],
    ['item', 'Basil'],
    ['amount', '1/2'],
    ['unit', 'bunch'],
    ['group', 'Green'],
    ['alternative', '']
  ]
  const body = {
    name: 'Pesto',
    instructions: 'Mix.\nEat.',
    baseServings: 2,
    draft: false,
    mealType: 'light_meal',
    effort: '',
    ingredients: [{ name: 'Basil', amount: 0.5, unit: 'bunch', group: 'Green', alternative: '' }]
  }

  it('starts empty and saves a new one', async () => {
    expect(await page('/recipes/new')).toContain('Name of ingredient 4')
    expect(leadsTo(await post('/recipes/new', filled))).toBe('/recipes/r3')
    expect(changes()).toEqual([['POST /recipes', body]])
  })

  it('shows what there is, and which units other recipes use', async () => {
    const html = await page('/recipes/r1/edit')
    expect(html).toContain('value="1½"')
    expect(html).toContain('value="66⅔"')
    expect(html).toMatch(/Sauce · or: herb/)
    expect(html).toContain('Other recipes use leaves.')
    expect(html).toContain('Other recipes use no unit.')
    expect(await page('/recipes/r2/edit')).toMatch(/name="draft"[^>]*checked/)
  })

  it('looks up units under the name that an ingredient is merged into', async () => {
    api.answers['GET /item-names'] = [{ ...name, name: 'salt', mergedInto: 'basil' }]
    expect((await page('/recipes/r1/edit')).match(/Other recipes use leaves/g)).toHaveLength(2)
  })

  it('saves over an old one, and keeps everything when that is refused', async () => {
    const all: [string, string][] = [
      ...filled.map(([key, value]): [string, string] =>
        key === 'batchServings' ? [key, '6'] : [key, value]
      ),
      ['draft', 'on']
    ]
    expect(leadsTo(await post('/recipes/r1/edit', all))).toBe('/recipes/r1')
    expect(changes()[0]).toEqual(['PUT /recipes/r1', { ...body, batchServings: 6, draft: true }])
    api.failures['PUT /recipes/r1'] = 422
    const res = await post('/recipes/r1/edit', all)
    expect(res.status).toBe(400)
    const html = await res.text()
    expect(html).toContain('Could not save the recipe.')
    expect(html).toContain('value="Pesto"')
  })

  it('gives more lines', async () => {
    const html = await (await post('/recipes/new', [...filled, ['intent', 'more']])).text()
    expect(html).toContain('Name of ingredient 5')
    expect(changes()).toEqual([])
  })
})

describe('the shopping list', () => {
  it('shows what is added, and adds up what the plan needs', async () => {
    const html = await page('/shoppinglist')
    const text = words(html)
    expect(text).toMatch(/1\.5 l Milk .*Nails/)
    expect(text).toContain('200 g + 1 pack spaghetti (Pasta: 200 g, Soup [Extra]: 1 pack)')
    expect(text).toContain('Extra (Soup, Stew)')
    expect(html).toContain('href="/shoppinglist?without=Extra"')
    expect(html).not.toContain('autofocus')
    expect(await page('/shoppinglist?add')).toMatch(/<input[^>]*autofocus/i)
  })

  it('leaves out what someone turned off, and tells the export', async () => {
    const html = await page('/shoppinglist?without=Extra')
    expect(words(html)).not.toContain('pack')
    expect(html).toContain('href="/shoppinglist/export?without=Extra"')
    expect(html).toMatch(/href="\/shoppinglist"[^>]*>Extra/)
    api.answers[`${NEEDED}?without=Extra`] = []
    expect(words(await page('/shoppinglist?without=Extra'))).toContain('From the meal plan')
  })

  it('says when it is empty', async () => {
    api.answers['GET /shopping'] = [nails]
    api.answers[NEEDED] = []
    api.answers[GROUPS] = []
    const html = await page('/shoppinglist')
    expect(html).not.toContain('From the meal plan')
    api.answers['GET /shopping'] = []
    expect(await page('/shoppinglist')).toContain('Nothing added yet.')
  })

  it('adds an item, and is ready for the next', async () => {
    const res = await post('/shoppinglist', { intent: 'add', item: 'Milk', amount: '1½' })
    expect(leadsTo(res)).toBe('/shoppinglist?add')
    expect(changes()).toEqual([['POST /shopping', { name: 'Milk', amount: 1.5, unit: '' }]])
  })

  it('keeps what is wrong in the form', async () => {
    api.failures['POST /shopping'] = 422
    const res = await post('/shoppinglist', { intent: 'add', item: 'Milk', amount: '-1' })
    expect(res.status).toBe(400)
    const html = await res.text()
    expect(html).toContain('An item needs a name')
    expect(html).toContain('value="-1"')
    expect((await post('/shoppinglist', { intent: 'add', item: '' })).status).toBe(400)
  })

  it('changes and removes an item, and stays where it was', async () => {
    const fields = { id: 'aaaaaaaa-1', item: 'Milk', amount: '2', unit: 'l' }
    const saved = { ...fields, intent: 'change', anchor: 'item-aaaaaaaa' }
    expect(leadsTo(await post('/shoppinglist?without=Extra&add', saved))).toBe(
      '/shoppinglist?without=Extra#item-aaaaaaaa'
    )
    expect(leadsTo(await post('/shoppinglist', { ...fields, intent: 'remove' }))).toBe(
      '/shoppinglist'
    )
    expect(changes().map(([what]) => what)).toEqual([
      'PUT /shopping/aaaaaaaa-1',
      'DELETE /shopping/aaaaaaaa-1'
    ])
    api.failures['PUT /shopping/aaaaaaaa-1'] = 422
    const refused = await post('/shoppinglist', saved)
    expect(refused.status).toBe(400)
    // The form that adds stays empty.
    expect(await refused.text()).not.toMatch(/<details open/)
  })

  it('ticks things off on this phone only', async () => {
    const tick = { intent: 'tick', key: 'aaaaaaaa' }
    const first = await post('/shoppinglist', tick)
    expect(leadsTo(first)).toBe('/shoppinglist#item-aaaaaaaa')
    expect(first.headers.get('set-cookie')).toMatch(/^food_ticks=aaaaaaaa;/)
    const withoutCookies = { 'X-User-Id': visitor['X-User-Id'] }
    expect(await page('/shoppinglist', withoutCookies)).not.toContain('aria-pressed="true"')
    const ticked = { ...visitor, Cookie: `${visitor.Cookie}; food_ticks=aaaaaaaa.cccccccc` }
    expect(await page('/shoppinglist', ticked)).toMatch(/value="aaaaaaaa"[^>]*aria-pressed="true"/)
    const second = await post('/shoppinglist', tick, ticked)
    expect(second.headers.get('set-cookie')).toMatch(/^food_ticks=cccccccc;/)
    expect((await post('/shoppinglist', { intent: 'tick', key: 'a;b' })).status).toBe(400)
    expect(changes()).toEqual([])
  })
})

describe('the export', () => {
  it('adds everything up, under the name it is bought as', async () => {
    api.answers['GET /shopping'] = [milk, { ...milk, id: 'x', name: 'Whole milk' }]
    const html = await page('/shoppinglist/export')
    expect(words(html)).toContain('4 l Milk')
    expect(html).toContain('href="/shoppinglist/export.txt"')
    expect(html).toContain('data-share="Shopping list 28/12/2029')
  })

  it('keeps what is left out, and says when there is nothing', async () => {
    const html = await page('/shoppinglist/export?without=Extra')
    expect(html).toContain('href="/shoppinglist/export.txt?without=Extra"')
    api.answers = { ...api.answers, 'GET /shopping': [], [NEEDED]: [] }
    const empty = await page('/shoppinglist/export')
    expect(empty).toContain('There is nothing to buy.')
    expect(empty).not.toContain('Download')
  })

  it('downloads as text', async () => {
    const res = await get('/shoppinglist/export.txt')
    expect(res.headers.get('content-type')).toBe('text/plain; charset=utf-8')
    expect(res.headers.get('content-disposition')).toContain('attachment')
    expect(await res.text()).toContain('Nails')
  })
})

describe('all items', () => {
  const at = '/shoppinglist/settings'

  it('starts with what is on the list', async () => {
    const html = await page(at)
    expect(html).toContain('More for nails')
    expect(html).not.toContain('More for whole milk')
  })

  it('shows what is merged or left out', async () => {
    expect(words(await page(`${at}?group=merged`))).toContain('whole milk bought as milk')
    expect(await page(`${at}?group=left-out`)).toContain('Put party back')
  })

  it('says when there are none', async () => {
    api.answers['GET /item-names'] = []
    expect(await page(at)).toContain('Nothing here yet.')
  })

  it.each([
    ['leave-out', 'excluded', { name: 'milk', excluded: true }],
    ['put-back', 'excluded', { name: 'milk', excluded: false }],
    ['split', 'merged', { name: 'milk', into: '' }],
    ['merge', 'merged', { name: 'milk', into: 'cream' }]
  ])('can %s', async (intent, address, body) => {
    await post(at, { intent, name: 'milk', into: intent === 'merge' ? 'cream' : '' })
    expect(changes()).toEqual([[`PUT /item-names/${address}`, body]])
  })

  it('refuses a merge into nothing or itself, and anything unknown', async () => {
    const res = await post(at, { intent: 'merge', name: 'milk' })
    expect(await res.text()).toContain('Say as what to buy milk.')
    api.failures['PUT /item-names/merged'] = 422
    const itself = await post(at, { intent: 'merge', name: 'milk', into: 'milk' })
    expect(await itself.text()).toContain('milk can’t be bought as itself.')
    expect((await post(at, { intent: 'explode' })).status).toBe(400)
  })
})
