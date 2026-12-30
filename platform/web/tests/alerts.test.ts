import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const zone = 'Europe/Brussels'
const visitor = { Cookie: `time_zone=${encodeURIComponent(zone)}`, 'X-User-Id': 'u1' }

const RULES = 'GET /rules'
const HOOKS = 'GET /todos-hooks'
const ADD_RULE = 'POST /rules'
const SAVE_RULE = 'PUT /rules/r1'
const DELETE_RULE = 'DELETE /rules/r1'
const ADD_HOOK = 'POST /todos-hooks'
const SAVE_HOOK = 'PUT /todos-hooks/h1'
const DELETE_HOOK = 'DELETE /todos-hooks/h1'
const SETTINGS = 'GET /settings'
const SAVE_SETTINGS = 'PUT /settings'
const START_INGEST = 'POST /settings/ingest-key'
const FINISH_INGEST = 'POST /settings/ingest-key/finish'
const DELIVERIES = 'GET /deliveries?limit=100'

const hook = {
  id: 'h1',
  name: 'Ops tasks',
  url: 'https://todos.example.com/hooks/abc',
  createdAt: '2029-12-27T10:00:00Z'
}

const rule = {
  id: 'r1',
  name: 'Payments down',
  enabled: true,
  matchSource: 'prometheus',
  matchRule: 'HighErrorRate',
  matchSeverity: 'critical',
  destination: 'both',
  todosHookId: 'h1',
  section: 'Ops',
  labels: ['payments', 'urgent'],
  priority: 4,
  createdAt: '2029-12-27T10:00:00Z',
  updatedAt: '2029-12-27T10:00:00Z'
}

const delivery = {
  id: 'd1',
  receivedAt: '2029-12-27T23:30:00Z',
  source: 'prometheus',
  rule: 'HighErrorRate',
  fingerprint: 'fp1',
  severity: 'critical',
  summary: 'Checkout failing',
  sourceUrl: 'https://grafana.example.com/alert/1',
  labels: { team: 'payments' },
  destination: 'both',
  status: 'sent',
  error: '',
  result: 'Created task TODO-1'
}

const get = (path: string, headers = {}) =>
  handle(new Request(site + path, { headers: { ...visitor, ...headers } }))
const page = async (path: string) => (await get(path)).text()
const post = (path: string, form: Record<string, string> | string[][]) =>
  handle(
    new Request(site + path, {
      method: 'POST',
      body: new URLSearchParams(form),
      headers: visitor
    })
  )
const leadsTo = (res: Response) => res.headers.get('location')
const sent = (what: string) => api.calls.filter((c) => c.what === what).map((c) => c.body)

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = await pagesOf('alerts')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = {
    [RULES]: [rule],
    [HOOKS]: [hook],
    [ADD_RULE]: { ...rule, id: 'r2' },
    [SAVE_RULE]: rule,
    [DELETE_RULE]: undefined,
    [ADD_HOOK]: { ...hook, id: 'h2' },
    [SAVE_HOOK]: hook,
    [DELETE_HOOK]: undefined,
    [SETTINGS]: { slackConfigured: true },
    [SAVE_SETTINGS]: { slackConfigured: true },
    [START_INGEST]: { url: 'https://id.example/authorize?state=s' },
    [FINISH_INGEST]: { token: 'key-123' },
    [DELIVERIES]: [
      delivery,
      {
        ...delivery,
        id: 'd2',
        receivedAt: '2029-12-27T22:00:00Z',
        status: 'failed',
        summary: 'Disk full',
        sourceUrl: '',
        error: 'Slack returned 500',
        result: ''
      }
    ]
  }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
})

describe('alert rules', () => {
  it('lists rules with their match, destination, hook, section, labels and priority', async () => {
    const html = await page('/')
    expect(html).toContain('Payments down')
    expect(html).toContain('Enabled')
    expect(html).toContain('Source: prometheus · Rule: HighErrorRate · Severity: critical')
    expect(html).toContain('Destination: Todos board and Slack')
    expect(html).toContain('Hook: Ops tasks')
    expect(html).toContain('Section: Ops')
    expect(html).toContain('Priority: P1 · Urgent')
    expect(html).toContain('Labels: payments, urgent')
    expect(html).toMatch(/<input[^>]*name="name"[^>]*value="Payments down"/)
    expect(html).toMatch(/<input[^>]*name="enabled"[^>]*checked=""/)
  })

  it('shows how to start when there are no rules', async () => {
    api.answers[RULES] = []
    const html = await page('/')
    expect(html).toContain('No alert rules yet.')
    expect(html).toMatch(/<input[^>]*name="enabled"[^>]*checked=""/)
  })

  it('adds a rule from the form', async () => {
    const res = await post('/', {
      intent: 'add',
      name: 'Disk full',
      enabled: 'on',
      matchSource: 'node',
      matchRule: 'DiskFull',
      matchSeverity: 'warning',
      destination: 'board',
      todosHookId: 'h1',
      section: 'Infra',
      labels: ' ops, disk , ops ',
      priority: '3'
    })
    expect(sent(ADD_RULE)).toEqual([
      {
        name: 'Disk full',
        enabled: true,
        matchSource: 'node',
        matchRule: 'DiskFull',
        matchSeverity: 'warning',
        destination: 'board',
        todosHookId: 'h1',
        section: 'Infra',
        labels: ['ops', 'disk'],
        priority: 3
      }
    ])
    expect(leadsTo(res)).toBe('/#rule-r2')
  })

  it('sends enabled false when the checkbox is cleared', async () => {
    await post('/', {
      intent: 'add',
      name: 'Paused rule',
      destination: 'slack'
    })
    expect(sent(ADD_RULE)[0]).toEqual({
      name: 'Paused rule',
      enabled: false,
      destination: 'slack',
      labels: [],
      priority: 0
    })
  })

  it('edits a rule and deletes it', async () => {
    const changed = await post('/', {
      intent: 'update',
      id: 'r1',
      name: 'Payments',
      enabled: 'on',
      matchSource: '',
      matchRule: '',
      matchSeverity: '',
      destination: 'slack',
      todosHookId: '',
      section: '',
      labels: 'a, b',
      priority: '2'
    })
    expect(sent(SAVE_RULE)).toEqual([
      {
        name: 'Payments',
        enabled: true,
        destination: 'slack',
        labels: ['a', 'b'],
        priority: 2
      }
    ])
    expect(leadsTo(changed)).toBe('/#rule-r1')

    const removed = await post('/', { intent: 'delete', id: 'r1' })
    expect(sent(DELETE_RULE)).toHaveLength(1)
    expect(leadsTo(removed)).toBe('/')
  })

  it('says why a rule was refused, keeping what was typed', async () => {
    api.failures[ADD_RULE] = 422
    const res = await post('/', {
      intent: 'add',
      name: 'Broken rule',
      destination: 'board',
      labels: 'ops'
    })
    expect(res.status).toBe(400)
    const html = await res.text()
    expect(html).toContain('Could not save the rule.')
    expect(html).toContain('Check that a Todos hook is chosen for board destinations.')
    expect(html).toContain('value="Broken rule"')
    expect(html).toContain('value="ops"')
  })

  it('shows disabled rules without optional details', async () => {
    api.answers[RULES] = [
      { ...rule, enabled: false, todosHookId: '', section: '', labels: [], destination: 'slack' }
    ]
    const html = await page('/')
    expect(html).toContain('Disabled')
    expect(html).toContain('Destination: Slack')
    expect(html).not.toContain('Hook:')
    expect(html).not.toContain('Section:')
    expect(html).not.toContain('Labels:')
  })

  it('shows an update error on the rule and refuses unknown intents', async () => {
    api.failures[SAVE_RULE] = 422
    const res = await post('/', {
      intent: 'update',
      id: 'r1',
      name: 'Bad update',
      destination: 'board',
      labels: 'x'
    })
    expect(res.status).toBe(400)
    const html = await res.text()
    expect(html).toContain('Could not save the rule.')
    expect(html).toContain('value="Bad update"')
    expect((await post('/', { intent: 'nope' })).status).toBe(400)
  })
})

describe('Todos hooks', () => {
  it('lists hooks with their URL and no token field', async () => {
    const html = await page('/hooks')
    expect(html).toContain('Ops tasks')
    expect(html).toContain('https://todos.example.com/hooks/abc')
    expect(html).toContain('Created 27 Dec 2029, 11:00')
    expect(html).not.toContain('New token')
    expect(html).not.toContain('name="token"')
  })

  it('shows an empty state', async () => {
    api.answers[HOOKS] = []
    expect(await page('/hooks')).toContain('No Todos hooks yet.')
  })

  it('adds, edits and deletes a hook', async () => {
    const added = await post('/hooks', {
      intent: 'add',
      name: 'New hook',
      url: 'https://todos.example.com/new'
    })
    expect(sent(ADD_HOOK)).toEqual([{ name: 'New hook', url: 'https://todos.example.com/new' }])
    expect(leadsTo(added)).toBe('/hooks#hook-h2')

    const edited = await post('/hooks', {
      intent: 'update',
      id: 'h1',
      name: 'Ops',
      url: 'https://todos.example.com/hooks/def'
    })
    expect(sent(SAVE_HOOK)).toEqual([{ name: 'Ops', url: 'https://todos.example.com/hooks/def' }])
    expect(leadsTo(edited)).toBe('/hooks#hook-h1')

    const removed = await post('/hooks', { intent: 'delete', id: 'h1' })
    expect(sent(DELETE_HOOK)).toHaveLength(1)
    expect(leadsTo(removed)).toBe('/hooks')
  })

  it('says why a hook was refused, keeping what was typed', async () => {
    api.failures[ADD_HOOK] = 422
    const res = await post('/hooks', {
      intent: 'add',
      name: 'Bad hook',
      url: 'not-a-url'
    })
    expect(res.status).toBe(400)
    const html = await res.text()
    expect(html).toContain('Could not save the hook. Check the name and URL.')
    expect(html).toContain('value="Bad hook"')
    expect(html).toContain('value="not-a-url"')
  })

  it('shows an update error on the hook and refuses unknown intents', async () => {
    api.failures[SAVE_HOOK] = 422
    const res = await post('/hooks', {
      intent: 'update',
      id: 'h1',
      name: 'Bad edit',
      url: 'https://todos.example.com/x'
    })
    expect(res.status).toBe(400)
    const html = await res.text()
    expect(html).toContain('Could not save the hook.')
    expect(html).toContain('value="Bad edit"')
    expect((await post('/hooks', { intent: 'nope' })).status).toBe(400)
  })
})

describe('deliveries', () => {
  it('shows the latest deliveries with status, result, error, link and local time', async () => {
    const html = await page('/deliveries')
    expect(api.calls.some((c) => c.what === DELIVERIES)).toBe(true)
    expect(html).toContain('Checkout failing')
    expect(html).toContain('28 Dec 2029, 00:30')
    expect(html).toContain('prometheus')
    expect(html).toContain('Rule: HighErrorRate')
    expect(html).toContain('Severity: critical')
    expect(html).toContain('Destination: both')
    expect(html).toContain('>Sent</span>')
    expect(html).toContain('Result: Created task TODO-1')
    expect(html).toContain('href="https://grafana.example.com/alert/1"')
    expect(html).toContain('Labels: team=payments')
    expect(html).toContain('Disk full')
  })

  it('shows failed and ignored deliveries and an empty state', async () => {
    api.answers[DELIVERIES] = [
      { ...delivery, id: 'd2', status: 'failed', error: 'Slack returned 500', result: '' },
      { ...delivery, id: 'd3', status: 'ignored', result: '', sourceUrl: '' }
    ]
    const html = await page('/deliveries')
    expect(html).toContain('>Failed</span>')
    expect(html).toContain('Error: Slack returned 500')
    expect(html).toContain('>Ignored</span>')
    api.answers[DELIVERIES] = []
    expect(await page('/deliveries')).toContain('No deliveries yet.')
  })
})

describe('settings', () => {
  it('shows Slack status and how to create an ingest key', async () => {
    const html = await page('/settings')
    expect(html).toContain('Configured')
    expect(html).toContain('Remove webhook')
    expect(html).toContain('Create ingest key')
    expect(html).toContain('personal ingest key from Pocket ID')
    expect(html).not.toContain(`${site}/ingest/alertmanager`)
    expect(api.calls.some((c) => c.what === SETTINGS)).toBe(true)
  })

  it('shows not configured when Slack has no webhook', async () => {
    api.answers[SETTINGS] = { slackConfigured: false }
    const html = await page('/settings')
    expect(html).toContain('Not configured')
    expect(html).not.toContain('Remove webhook')
  })

  it('saves and clears the Slack webhook', async () => {
    const saved = await post('/settings', {
      intent: 'save',
      slackWebhookUrl: ' https://hooks.slack.com/services/T/B/X '
    })
    expect(sent(SAVE_SETTINGS)).toEqual([
      { slackWebhookUrl: 'https://hooks.slack.com/services/T/B/X' }
    ])
    expect(leadsTo(saved)).toBe('/settings?saved=slack')
    expect(await page('/settings?saved=slack')).toContain('Slack webhook saved.')

    const cleared = await post('/settings', { intent: 'clear' })
    expect(sent(SAVE_SETTINGS)[1]).toEqual({ slackWebhookUrl: '' })
    expect(leadsTo(cleared)).toBe('/settings?saved=cleared')
  })

  it('says why a webhook was refused, keeping what was typed', async () => {
    api.failures[SAVE_SETTINGS] = 422
    const res = await post('/settings', {
      intent: 'save',
      slackWebhookUrl: 'http://insecure.example/hook'
    })
    expect(res.status).toBe(400)
    const html = await res.text()
    expect(html).toContain('Could not save the Slack webhook. It must be an https:// address.')
    expect(html).toContain('value="http://insecure.example/hook"')
  })
})

describe('ingest keys', () => {
  it('sends the visitor to Pocket ID to make one', async () => {
    expect(leadsTo(await get('/settings/ingest/connect'))).toBe('/settings')
    const res = await post('/settings/ingest/connect', {})
    expect(leadsTo(res)).toBe('https://id.example/authorize?state=s')
    expect(sent(START_INGEST)).toEqual([undefined])
  })

  it('shows the three addresses once and says Pocket ID owns the key', async () => {
    const html = await page('/settings/ingest/callback?state=s&code=good')
    expect(html).toContain(`${site}/ingest/key-123/alertmanager`)
    expect(html).toContain(`${site}/ingest/key-123/sentry`)
    expect(html).toContain(`${site}/ingest/key-123/posthog`)
    expect(html).toContain('shown once and is not stored here')
    expect(html).toContain('Pocket ID owns it')
    expect(html).toContain('remove the person from the alerts group')
    expect(sent(FINISH_INGEST)).toEqual([{ state: 's', code: 'good' }])
  })

  it('shows why an ingest key could not be made', async () => {
    api.reset()
    const missing = await page('/settings/ingest/callback')
    expect(missing).toContain('That ingest key could not be made.')
    expect(sent(FINISH_INGEST)).toEqual([])

    api.failures[FINISH_INGEST] = 422
    const refused = await page('/settings/ingest/callback?state=s&code=bad')
    expect(refused).toContain('That ingest key could not be made.')
    expect(refused).toContain('Back to settings')
  })

  it.each(['alertmanager', 'sentry', 'posthog'])(
    'passes a %s webhook body on with who Pocket ID says sent it',
    async (source) => {
      const body = `{"source":  "${source}"}`
      const what = `POST /ingest/${source}`
      api.reset()
      api.answers[what] = { processed: 1, failed: 0 }
      const res = await handle(
        new Request(`${site}/ingest/${source}`, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'X-User-Id': 'u1',
            'X-User-Groups': 'alerts',
            'X-Other': 'not passed'
          },
          body
        })
      )
      expect(res.status).toBe(200)
      expect(await res.text()).toBe('{"processed":1,"failed":0}')
      const [{ what: called, body: sentBody, headers }] = api.calls
      expect(called).toBe(what)
      expect(sentBody).toEqual(JSON.parse(body))
      expect(headers['content-length']).toBe(String(body.length))
      expect(headers).toMatchObject({ 'x-user-id': 'u1', 'x-user-groups': 'alerts' })
      expect(headers).not.toHaveProperty('x-other')
    }
  )
})

describe('someone else', () => {
  it.each(['/', '/hooks', '/deliveries', '/settings'])(
    'without access is told so on %s',
    async (path) => {
      for (const what of Object.keys(api.answers)) api.failures[what] = 403
      const res = await get(path)
      expect(res.status).toBe(403)
      expect(await res.text()).toContain('No access')
    }
  )
})
