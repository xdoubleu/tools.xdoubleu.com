import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

import { withoutScripts } from './pageHtml'
const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const zone = 'Europe/Brussels'
const now = Temporal.Instant.from('2029-12-27T12:00:00Z')

const item = {
  id: 'i1',
  feed: 'f1',
  title: 'A first post',
  link: 'https://blog.example/posts/first',
  // Already the next day in Brussels.
  publishedAt: '2029-12-24T23:30:00Z',
  arrivedAt: '2029-12-25T10:00:00Z',
  bookmarked: false,
  categories: ['Go']
}
const streamed = {
  ...item,
  source: 'Blog',
  summary: 'How it starts',
  why: 'New from Blog',
  expiresAt: '2029-12-27T17:30:00Z'
}
const bare = { ...streamed, id: 'i2', source: '', summary: '', why: '', expiresAt: undefined }
const blog = {
  id: 'f1',
  kind: 'rss',
  title: 'Blog',
  url: 'https://blog.example/feed',
  fetchedAt: '2029-12-27T11:00:00Z',
  expiryDays: 7
}
const letter = { id: 'f2', kind: 'email', title: '', expiryDays: 5 }
const rule = { id: 'r1', kind: 'title', value: 'sponsored', hidden: 3 }
const suggestion = { feed: 'f1', name: 'Blog', category: 'Ads', items: 10, read: 1 }
const drop = { feed: 'f1', reason: 'failing', failures: 6, items: 9, dismissed: 8 }

const STREAM = 'GET /stream?limit=20&offset=0'
const SAVED = 'GET /items?limit=20&offset=0&view=saved'
const EXPIRED = 'GET /items?limit=20&offset=0&view=expired'
const FILTERED = 'GET /items?limit=20&offset=0&view=filtered'
const ITEM = 'GET /items/i1'
const FEEDS = 'GET /subscriptions'
const STATS = 'GET /stats'
const RULES = 'GET /rules'
const SUGGESTED = 'GET /suggestions/rules'
const DROPS = 'GET /suggestions/drops'
const FAILING = 'GET /unhealthy'
const SETTINGS = 'GET /settings'
const SUBSCRIBE = 'POST /subscriptions'
const ADD_RULE = 'POST /rules'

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
const list = (...items: unknown[]) => ({ items, more: false })

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = await pagesOf('feeds')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = {
    [STREAM]: list(streamed, bare),
    [SAVED]: list({ ...item, bookmarked: true }),
    [EXPIRED]: list({ ...item, expiredAt: '2029-12-26T10:00:00Z' }),
    [FILTERED]: list(),
    [ITEM]: { ...item, contentHtml: '<p>The text</p>' },
    [FEEDS]: [blog, letter],
    [STATS]: [{ feed: 'f1', items: 40, readRate: 0.256, interval: 36 }],
    [RULES]: [rule],
    [SUGGESTED]: [],
    [DROPS]: [],
    [SETTINGS]: { dailyEmail: true, problemEmail: true }
  }
  api.failures = { [FAILING]: 403 }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
  vi.spyOn(Temporal.Now, 'instant').mockReturnValue(now)
})

describe('the stream', () => {
  it('shows the items on the visitor’s calendar, and asks as the visitor', async () => {
    const html = await page('/')
    expect(html).toContain('data-app="feeds"')
    expect(html).toContain('href="/i1?opened&amp;from=%2F"')
    expect(html).toMatch(/Blog · 25\/12\/2029/)
    expect(html).toContain('How it starts')
    expect(html).toContain('New from Blog')
    expect(html).toContain('Expires in 5h')
    expect(html.match(/Expires/g)).toHaveLength(1)
    // Without a script, dismissing the first lands on the second.
    expect(html).toContain('value="item-i2"')
    expect(html).not.toContain('Load more')
    expect(html).not.toContain('to tidy your stream')
    expect(api.calls.find(({ what }) => what === STREAM)?.headers['x-user-id']).toBe('u1')
  })

  it('says when there is nothing', async () => {
    api.answers[STREAM] = list()
    expect(await page('/')).toContain('Nothing to read right now.')
  })

  it('loads more, in parts the API gives', async () => {
    api.answers[STREAM] = { items: [streamed], more: true }
    // A list that gets no longer ends.
    api.answers['GET /stream?limit=19&offset=1'] = { items: [], more: true }
    expect(await page('/')).not.toContain('Load more')

    const many = (from: number, count: number) =>
      Array.from({ length: count }, (_, i) => ({ ...streamed, id: `n${from + i}` }))
    api.answers[STREAM] = { items: many(0, 20), more: true }
    expect(await page('/')).toContain('href="/?show=40#item-n19"')

    api.answers['GET /stream?limit=100&offset=0'] = { items: many(0, 100), more: true }
    api.answers['GET /stream?limit=20&offset=100'] = { items: many(100, 20), more: false }
    const html = await page('/?show=120')
    expect(html).toContain('id="item-n119"')
    expect(html).not.toContain('Load more')
  })

  it('leads to the suggestions', async () => {
    api.answers[SUGGESTED] = [suggestion]
    api.answers[DROPS] = [drop, { ...drop, feed: 'f2' }]
    const both = await page('/')
    expect(both).toContain('1 suggested filter and 2 feeds worth dropping to tidy your stream.')
    expect(both).toContain('href="/settings#suggestions"')
    expect(both).toMatch(/href="\/manage"[^>]*>Review feeds/)

    api.answers[DROPS] = []
    expect(await page('/')).toContain('>1 suggested filter to tidy')
    api.answers[SUGGESTED] = []
    api.answers[DROPS] = [drop]
    expect(await page('/')).toContain('>1 feed worth dropping to tidy')
  })

  it('dismisses an item, and offers to undo that', async () => {
    const res = await post('/?show=40&read=x', { id: 'i1', intent: 'dismiss', anchor: 'item-i2' })
    expect(leadsTo(res)).toBe('/?show=40&dismissed=i1#item-i2')
    const html = await page('/?dismissed=i1')
    expect(html).toContain('Dismissed')
    expect(html).toContain('value="undismiss"')

    expect(leadsTo(await post('/', { id: 'i1', intent: 'undismiss' }))).toBe('/')
    expect(changes()).toEqual([
      ['PUT /items/i1/dismissal', undefined],
      ['DELETE /items/i1/dismissal', undefined]
    ])
    // A second tap finds it done.
    api.failures['DELETE /items/i1/dismissal'] = 404
    expect(leadsTo(await post('/', { id: 'i1', intent: 'undismiss' }))).toBe('/')
  })

  it('offers to undo reading', async () => {
    const html = await page('/?read=i1')
    expect(html).toContain('Marked as read')
    expect(html).toContain('value="unread"')
  })

  it('bookmarks', async () => {
    api.answers[STREAM] = list({ ...streamed, bookmarked: true })
    expect(await page('/')).toContain('aria-label="Remove bookmark"')
    await post('/', { id: 'i1', intent: 'bookmark' })
    await post('/', { id: 'i1', intent: 'unbookmark' })
    expect(changes()).toEqual([
      ['PUT /items/i1/bookmark', undefined],
      ['DELETE /items/i1/bookmark', undefined]
    ])
  })

  it('refuses what it doesn’t know, and an item of someone else', async () => {
    expect((await post('/', { id: 'i1', intent: 'explode' })).status).toBe(400)
    api.failures['PUT /items/i9/dismissal'] = 404
    expect((await post('/', { id: 'i9', intent: 'dismiss' })).status).toBe(404)
  })

  it('sends someone who isn’t signed in, or has no access, away', async () => {
    api.failures[STREAM] = 401
    expect(leadsTo(await get('/'))).toBe('/auth/sign-in?next=%2F')
    api.failures[STREAM] = 403
    expect((await get('/')).status).toBe(403)
  })

  it('leads old addresses to the page they became', async () => {
    expect(leadsTo(await get('/?sheet=manage'))).toBe('/manage')
    expect(leadsTo(await get('/?sheet=hidden&feed=f1'))).toBe('/hidden?feed=f1')
    expect((await get('/?sheet=other')).status).toBe(200)
  })
})

describe('an article', () => {
  const article = (contentHtml: string, more = {}) => {
    api.answers[ITEM] = { ...item, ...more, contentHtml }
    return page('/i1')
  }

  it('counts opening it once', async () => {
    expect(leadsTo(await get('/i1?opened'))).toBe('/i1')
    expect(changes()).toEqual([['POST /items/i1/openings', undefined]])
    expect(leadsTo(await get('/i1?opened&from=%2F%3Fshow%3D40'))).toBe('/i1?from=%2F%3Fshow%3D40')
    expect(changes()).toHaveLength(2)
    const html = await page('/i1')
    expect(html).toContain('<p>The text</p>')
    expect(html).toMatch(/Blog · 25\/12\/2029/)
    expect(html).toContain('>Go<')
    expect(html).toContain('href="https://blog.example/posts/first"')
    expect(changes()).toHaveLength(2)
  })

  it('is safe to show', async () => {
    const html = await article(`
      <p onclick="steal()">Text</p>
      <script>steal()</script>
      <img src="x" onerror="steal()">
      <a href="javascript:steal()">bad</a>
      <a href="java&#10;script:steal()">worse</a>
      <a href="data:text/html,steal()">data</a>
      <a href="mailto:a@b.c">mail</a>
      <noscript><p title="</noscript><img src=x onerror=steal()>"></noscript>
      <svg><style><img src=x onerror=steal()></style></svg>
      <math><mtext><table><mglyph><style><img src=x onerror=steal()></style></table></math>
      <iframe src="https://evil.example"></iframe>
      <style>body { display: none }</style>
      <form action="/manage"><button formaction="/manage" name="intent">Win</button></form>
      <button formaction="/manage" form="x">Win too</button>`)
    const shown = /<article[^>]*>([\s\S]*)<\/article>/.exec(html)?.[1] ?? ''
    expect(shown).toContain('Text')
    expect(shown).not.toMatch(
      /steal|onerror|onclick|javascript|mailto|data:|<script|<iframe|<style|<form|formaction|form=/
    )
  })

  it('has links and pictures that work here', async () => {
    const html = await article(`
      <p>Text <a href="/about">about</a> <a href="#note">note</a> <a href="">none</a></p>
      <img src="../a.png"><img src="data:image/gif;base64,R0lGODlhAQABAAAAACw=">
      <a href="http://[">broken</a>`)
    expect(html).toContain('href="https://blog.example/about"')
    expect(html).toContain('href="#note"')
    expect(html).toContain('src="https://blog.example/a.png"')
    expect(html).toContain('src="data:image/gif')
    expect(html).toContain('<a>broken</a>')
  })

  it('may have no text, no link and an unknown feed', async () => {
    const html = await article('', { link: undefined, feed: 'gone' })
    expect(html).toContain('isn’t stored here')
    expect(html).not.toContain('View original')
    expect(html).toContain('Unknown feed')
    expect(await article('<a href="/x">x</a> text', { link: undefined })).toContain('<a>x</a>')
  })

  it('is read, to the end or not, and goes back to the stream', async () => {
    const shown = await article('<p>Text</p>')
    expect(shown).toContain('name="finished"')
    expect(shown).toContain('name="stay"')
    expect(leadsTo(await post('/i1', { intent: 'read' }))).toBe('/?read=i1')
    expect(leadsTo(await post('/i1?from=%2F%3Fshow%3D40', { intent: 'read' }))).toBe(
      '/?show=40&read=i1'
    )
    expect(leadsTo(await post('/i1', { intent: 'read', from: '/?show=40' }))).toBe(
      '/?show=40&read=i1'
    )
    expect(leadsTo(await post('/i1', { intent: 'dismiss', from: '//evil.example' }))).toBe(
      '/?dismissed=i1'
    )
    expect(await post('/i1', { intent: 'read', finished: '1', stay: '1' }).then(leadsTo)).toBeNull()
    expect(leadsTo(await post('/i1', { intent: 'dismiss' }))).toBe('/?dismissed=i1')
    expect(changes().slice(0, 5)).toEqual([
      ['PUT /items/i1/read', {}],
      ['PUT /items/i1/read', {}],
      ['PUT /items/i1/read', {}],
      ['PUT /items/i1/dismissal', undefined],
      ['PUT /items/i1/read', { progress: 100 }]
    ])
  })

  it('becomes unread again on its own page', async () => {
    const html = await article('<p>Text</p>', { readAt: '2029-12-26T10:00:00Z' })
    expect(html).toContain('Mark unread')
    expect(html).toContain('Marked as read')
    expect(html).not.toContain('name="finished"')
    expect(leadsTo(await post('/i1', { intent: 'unread' }))).toBe('/i1')
    expect(changes()).toEqual([['DELETE /items/i1/read', undefined]])
  })

  it('is not found when it is someone else’s', async () => {
    api.failures[ITEM] = 404
    expect((await get('/i1')).status).toBe(404)
  })
})

describe('items outside the stream', () => {
  it('shows the saved ones', async () => {
    const html = await page('/saved')
    expect(html).toContain('href="/i1"')
    expect(html).toMatch(/Blog · 25\/12\/2029/)
    expect(leadsTo(await post('/saved', { id: 'i1', intent: 'unbookmark' }))).toBe('/saved')
    api.answers[SAVED] = list()
    expect(await page('/saved')).toContain('No saved items.')
  })

  it('shows the hidden ones, the last first, with why', async () => {
    const filtered = { ...item, filteredAt: '2029-12-27T10:00:00Z' }
    api.answers[FILTERED] = list(
      { ...filtered, id: 'i2', title: 'By title', rule },
      { ...filtered, id: 'i3', rule: { kind: 'category', value: 'Ads', feed: 'f2' } },
      { ...filtered, id: 'i4' }
    )
    const html = await page('/hidden')
    expect(html).toContain('Title contains “sponsored” · All feeds')
    expect(html).toContain('Category is “Ads” · Email newsletter')
    expect(html).toContain('Rule deleted')
    expect(html).toMatch(/Filtered 27\/12\/2029/)
    expect(html).toMatch(/Arrived 25\/12\/2029[ 0-9]* · expired 26\/12\/2029/)
    expect(html.indexOf('By title')).toBeLessThan(html.indexOf('A first post'))
  })

  it('shows those of one feed, and restores them', async () => {
    api.answers[`${EXPIRED}&feed=f1`] = { items: Array(20).fill(item), more: true }
    api.answers[`${FILTERED}&feed=f1`] = list()
    const html = await page('/hidden?feed=f1')
    expect(html).toMatch(/<option value="f1" selected="">Blog/)
    expect(html).toContain('href="/hidden?show=40&amp;feed=f1#item-i1"')

    const restore = { id: 'i1', intent: 'restore' }
    expect(leadsTo(await post('/hidden?feed=f1', restore))).toBe('/hidden?feed=f1&restored=i1')
    expect(changes()).toEqual([['POST /items/i1/restore', undefined]])
    api.failures['POST /items/i1/restore'] = 409
    expect(leadsTo(await post('/hidden', restore))).toBe('/hidden?restored=i1')

    api.answers[EXPIRED] = list()
    const empty = await page('/hidden?restored=i1')
    expect(empty).toContain('Restored to the stream.')
    expect(empty).toContain('No hidden items.')
  })
})

describe('the feeds', () => {
  it('shows them with how they do', async () => {
    const html = await page('/manage')
    expect(html).toContain('40 items · 26% read · every ~1.5d')
    expect(html).toMatch(/Last checked 27\/12\/2029[ 0-9]*, 12:00/)
    expect(html).toContain('Waiting for the first email.')
    expect(html).toContain('5 days')
    // Only the blog can be asked for more.
    expect(html.match(/value="refresh"/g)).toHaveLength(1)
    expect(html).not.toContain('Failing feeds')
    expect(html).not.toContain('Worth dropping')
  })

  it('shows what goes wrong, and other rhythms', async () => {
    api.answers[FEEDS] = [
      { ...blog, lastError: 'it was down' },
      { ...letter, lastError: 'no text' },
      { ...letter, id: 'f3', title: 'Weekly', fetchedAt: '2029-12-27T11:00:00Z' },
      { ...blog, id: 'f4', title: '', fetchedAt: undefined }
    ]
    api.answers[STATS] = [
      { feed: 'f1', items: 1, readRate: 0, interval: 0 },
      { feed: 'f2', items: 9, readRate: 1, interval: 5.4 }
    ]
    api.answers[DROPS] = [drop, { ...drop, feed: 'f2', reason: 'dismissed' }]
    const html = await page('/manage')
    expect(html).toContain('Last check failed: it was down')
    expect(html).toContain('Last email failed: no text')
    expect(html).toContain('Last email received 27/12/2029')
    expect(html).toContain('Not checked yet.')
    expect(html).toContain('cadence unknown')
    expect(html).toContain('every ~5h')
    expect(html).toContain('it failed 6 times in a row')
    expect(html).toContain('you dismissed 8 of its 9 recent items')
  })

  it('changes, refreshes, keeps and deletes one', async () => {
    const send = async (intent: string, more = {}) =>
      leadsTo(await post('/manage', { id: 'f1', anchor: 'feed-f1', intent, ...more }))
    expect(await send('save', { title: 'Mine', expiryDays: '0' })).toBe('/manage#feed-f1')
    expect(await send('refresh')).toBe('/manage?refreshing')
    expect(await send('keep')).toBe('/manage#feed-f1')
    expect(await send('delete', { anchor: '' })).toBe('/manage')
    expect(changes()).toEqual([
      ['PUT /subscriptions/f1', { title: 'Mine', expiryDays: 0 }],
      ['POST /subscriptions/f1/refresh', undefined],
      ['DELETE /suggestions/drops/f1', undefined],
      ['DELETE /subscriptions/f1', undefined]
    ])
    expect((await post('/manage', { id: 'f1' })).status).toBe(400)
    expect(await page('/manage?refreshing')).toContain('Looking for new items.')
  })

  it('leads to adding one when there are none', async () => {
    api.answers[FEEDS] = []
    expect(await page('/manage')).toContain('No feed subscriptions yet.')
  })

  it('shows an admin everyone’s that fail', async () => {
    api.failures = {}
    api.answers[FAILING] = [
      { title: 'Broken', url: 'https://x.example/feed', lastError: 'gone', failures: 4 },
      { title: '', lastError: 'gone', failures: 1 }
    ]
    const html = await page('/manage')
    expect(html).toContain('Broken')
    expect(html).toContain('4 failures')
    expect(html).toContain('1 failure<')
    api.answers[FAILING] = []
    expect(await page('/manage')).toContain('All feeds are healthy.')
  })
})

describe('adding a feed', () => {
  it('asks what each kind needs', async () => {
    expect(await page('/add')).toContain('https://example.com/feed.xml')
    expect(await page('/add?kind=site')).toContain('https://example.com/blog')
    expect(await page('/add?kind=email')).toContain('Newsletter name')
    expect(await page('/add?kind=arxiv')).toContain('name="categories"')
    api.failures[FEEDS] = 403
    expect((await get('/add')).status).toBe(403)
  })

  it('follows a feed, a site and a search on arXiv', async () => {
    api.answers[SUBSCRIBE] = blog
    const url = 'https://blog.example/feed'
    expect(leadsTo(await post('/add', { kind: 'rss', url }))).toBe('/manage?added')
    await post('/add?kind=site', { kind: 'site', url })
    await post('/add?kind=arxiv', { kind: 'arxiv', categories: 'cs.AI', keywords: 'agents' })
    expect(changes()).toEqual([
      [SUBSCRIBE, { kind: 'rss', url }],
      [SUBSCRIBE, { kind: 'site', url }],
      [
        SUBSCRIBE,
        {
          kind: 'rss',
          title: 'arXiv: agents · cs.AI',
          url: expect.stringContaining('https://export.arxiv.org/api/query?')
        }
      ]
    ])
    expect(await page('/manage?added')).toContain('Subscribed.')
  })

  it('shows the address for a newsletter once, and not in a link', async () => {
    api.answers[SUBSCRIBE] = { ...letter, address: 'reading@mail.example' }
    const res = await post('/add?kind=email', { kind: 'email', title: 'Weekly' })
    expect(res.status).toBe(200)
    const html = await res.text()
    expect(html).toContain('value="reading@mail.example"')
    expect(html).toContain('data-copy-target="address"')
    expect(changes()).toEqual([[SUBSCRIBE, { kind: 'email', title: 'Weekly' }]])
  })

  it('says what is wrong, and keeps what was typed', async () => {
    const wrong = await post('/add?kind=arxiv', { kind: 'arxiv', categories: '1', author: 'Ada' })
    expect(wrong.status).toBe(400)
    const html = await wrong.text()
    expect(html).toContain('Fill in arXiv categories')
    expect(html).toContain('value="Ada"')

    const url = 'https://none.example'
    for (const [status, problem] of [
      [409, 'You already follow this feed.'],
      [422, 'That address did not work.'],
      [503, 'not set up on this server']
    ] as const) {
      api.failures[SUBSCRIBE] = status
      const res = await (await post('/add', { kind: 'rss', url })).text()
      expect(res).toContain(problem)
      expect(res).toContain(`value="${url}"`)
    }
    api.failures[SUBSCRIBE] = 500
    expect((await post('/add', { kind: 'rss', url })).status).toBe(500)
  })
})

describe('the settings', () => {
  it('shows the daily email and the rules', async () => {
    api.answers[RULES] = [rule, { ...rule, id: 'r2', kind: 'category', value: 'Ads', feed: 'f1' }]
    const html = await page('/settings')
    expect(html).toMatch(/<input[^>]*type="checkbox"[^>]*checked=""/)
    expect(html).toContain('Title contains · All feeds')
    expect(html).toContain('Category · Blog')
    expect(html).toContain('href="/hidden?feed=f1"')
    expect(html).toMatch(/href="\/hidden"[^>]*>3 filtered/)
    expect(html).not.toContain('Suggested filters')

    api.answers[RULES] = []
    api.answers[SETTINGS] = { dailyEmail: false, problemEmail: false }
    const other = await page('/settings?saved')
    expect(other).toContain('No filter rules yet.')
    expect(other).toContain('Saved.')
    expect(other).not.toContain('checked=""')
  })

  it('saves the email settings', async () => {
    const saved = await post('/settings', { intent: 'save', dailyEmail: 'on', problemEmail: 'on' })
    expect(leadsTo(saved)).toBe('/settings?saved')
    await post('/settings', { intent: 'save' })
    await post('/settings', { intent: 'save', problemEmail: 'on' })
    expect(changes()).toEqual([
      ['PUT /settings', { dailyEmail: true, problemEmail: true }],
      ['PUT /settings', { dailyEmail: false, problemEmail: false }],
      ['PUT /settings', { dailyEmail: false, problemEmail: true }]
    ])
  })

  it('adds a rule, also from a suggestion', async () => {
    api.answers[ADD_RULE] = rule
    api.answers[SUGGESTED] = [suggestion]
    expect(await page('/settings')).toContain('Blog · Ads · read 1 of 10')

    const mine = { intent: 'add-rule', feed: '', kind: 'title', value: 'sponsored' }
    expect(leadsTo(await post('/settings', mine))).toBe('/settings?hid=3')
    const suggested = { intent: 'add-rule', feed: 'f1', kind: 'category', value: 'Ads' }
    await post('/settings', suggested)
    await post('/settings', { ...suggested, intent: 'dismiss', anchor: 'suggestions' })
    expect(changes()).toEqual([
      [ADD_RULE, { kind: 'title', value: 'sponsored' }],
      [ADD_RULE, { feed: 'f1', kind: 'category', value: 'Ads' }],
      ['DELETE /suggestions/rules?feed=f1&category=Ads', undefined]
    ])
    expect(await page('/settings?hid=3')).toContain('Filtered 3 existing items.')
    expect(await page('/settings?hid=1')).toContain('Filtered 1 existing item.')
    expect(await page('/settings?hid=0')).toContain('No existing items matched.')
  })

  it('says why a rule was refused', async () => {
    const again = { intent: 'add-rule', feed: 'f1', kind: 'category', value: 'Ads' }
    api.failures[ADD_RULE] = 409
    const res = await post('/settings?saved', again)
    expect(res.status).toBe(400)
    const html = await res.text()
    expect(html).toContain('That rule already exists.')
    expect(html).toContain('value="Ads"')
    expect(withoutScripts(html)).not.toContain('Saved.')
    api.failures[ADD_RULE] = 422
    expect(await (await post('/settings', again)).text()).toContain('Fill in what to match')
  })

  it('deletes a rule, and refuses what it doesn’t know', async () => {
    expect(leadsTo(await post('/settings', { intent: 'delete', id: 'r1' }))).toBe('/settings')
    expect(changes()).toEqual([['DELETE /rules/r1', undefined]])
    expect((await post('/settings', {})).status).toBe(400)
  })
})

describe('a newsletter that comes in', () => {
  it('reaches the API as it came, with its signature and nothing about a visitor', async () => {
    const body = '{"type":  "email.received"}'
    const inbound = 'POST /email/inbound'
    const send = () =>
      handle(
        new Request(`${site}/email/inbound`, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'Svix-Id': 'msg_1',
            'Svix-Timestamp': '17',
            'Svix-Signature': 'v1,x',
            'X-User-Id': 'someone'
          },
          body
        })
      )
    api.reset()
    api.answers[inbound] = 'ok'
    expect((await send()).status).toBe(200)
    const [{ what, headers }] = api.calls
    expect(what).toBe(inbound)
    expect(headers['content-length']).toBe(String(body.length))
    expect(headers).toMatchObject({
      'svix-id': 'msg_1',
      'svix-timestamp': '17',
      'svix-signature': 'v1,x'
    })
    expect(headers).not.toHaveProperty('x-user-id')
    api.failures = { [inbound]: 401 }
    expect((await send()).status).toBe(401)
  })
})
