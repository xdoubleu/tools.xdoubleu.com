import { create, type MessageInitShape } from '@bufbuild/protobuf'
import {
  Harness,
  JobSchema,
  JobStatus,
  ListReposResponseSchema,
  RepoSchema,
  TaskPriority,
  TaskJobSchema,
  TaskSchema,
  TaskSignalSchema,
  TaskStatus,
  WaitKind
} from '@/lib/gen/factory/v1/factory_pb'
import { ListRunnersResponseSchema, RunnerSchema } from '@/lib/gen/factory/v1/runners_pb'
import {
  AgentAccountSchema,
  ListAgentAccountsResponseSchema
} from '@/lib/gen/factory/v1/agent_accounts_pb'
import {
  jobState,
  ordinal,
  runningFor,
  jobStatusVariant,
  routineIntervalLabel,
  COLUMNS,
  cardLabels,
  accountsOf,
  activeRunner,
  actorLabel,
  HARNESSES,
  distinctLabels,
  canCloseEpic,
  epicName,
  epicParent,
  epicProgress,
  isEpicParent,
  isEpicLabel,
  toggleLabel,
  withGroupLabel,
  filterByLabels,
  filterByQuery,
  filterByRepo,
  groupByStatus,
  harnessLabel,
  isProductLabel,
  parseLabels,
  priorityLabel,
  PRODUCT_LABELS,
  repoLabel,
  reposOf,
  runnerJobsOff,
  runnerState,
  jobActive,
  jobRunner,
  formatLimitTime,
  limitNotice,
  jobLimitNote,
  awaitingPickupApproval,
  deployBadge,
  jobStatusLabel,
  prBadge,
  prStatusLine,
  JOB_POLL_MS,
  runnerUpdate,
  shortRelease,
  pullRequestLabel,
  runnersOf,
  signalBadge,
  signalKey,
  signalLabel,
  statusLabel,
  filterByWaitKind,
  waitChip,
  waitParams
} from '@/lib/factory/board'

describe('board', () => {
  it('lists the columns in board order', () => {
    expect(COLUMNS.map((c) => c.label)).toEqual([
      'Backlog',
      'Ready',
      'In progress',
      'In review',
      'Needs you',
      'Testing',
      'Done'
    ])
  })

  it('labels statuses and priorities, with a fallback for unknown ones', () => {
    expect(statusLabel(TaskStatus.NEEDS_YOU)).toBe('Needs you')
    expect(statusLabel(TaskStatus.UNSPECIFIED)).toBe('Unknown')
    expect(priorityLabel(TaskPriority.P0)).toBe('P0')
    expect(priorityLabel(TaskPriority.P1)).toBe('P1')
    expect(priorityLabel(TaskPriority.P2)).toBe('P2')
    expect(priorityLabel(TaskPriority.UNSPECIFIED)).toBe('')
  })

  it('groups tasks by column, keeping empty columns and the given order', () => {
    const tasks = [
      create(TaskSchema, { id: 'a', status: TaskStatus.DONE }),
      create(TaskSchema, { id: 'b', status: TaskStatus.BACKLOG }),
      create(TaskSchema, { id: 'c', status: TaskStatus.DONE })
    ]
    const groups = groupByStatus(tasks, true)
    expect(groups).toHaveLength(7)
    expect(groups[0].tasks.map((t) => t.id)).toEqual(['b'])
    expect(groups[1].tasks).toEqual([])
    expect(groups[6].tasks.map((t) => t.id)).toEqual(['a', 'c'])
  })

  it('leaves the Done column off by default', () => {
    const groups = groupByStatus([create(TaskSchema, { id: 'a', status: TaskStatus.DONE })])
    expect(groups.map((g) => g.label)).not.toContain('Done')
    expect(groups.flatMap((g) => g.tasks)).toEqual([])
  })

  it('gives an epic parent no card in any column', () => {
    const parent = create(TaskSchema, { id: 'p', labels: ['epic'], status: TaskStatus.BACKLOG })
    const child = create(TaskSchema, {
      id: 'c',
      labels: ['epic:reader'],
      status: TaskStatus.BACKLOG
    })
    const groups = groupByStatus([parent, child], true)
    expect(groups.flatMap((g) => g.tasks).map((t) => t.id)).toEqual(['c'])
  })

  it('counts an epic through its parent and sub-tasks, and closes only when all are Done', () => {
    const parent = create(TaskSchema, {
      id: 'p',
      labels: ['Epic', 'epic:reader'],
      status: TaskStatus.IN_PROGRESS
    })
    const done = create(TaskSchema, { id: 'a', labels: ['epic:reader'], status: TaskStatus.DONE })
    const open = create(TaskSchema, {
      id: 'b',
      labels: ['epic:reader'],
      status: TaskStatus.TESTING
    })
    const other = create(TaskSchema, {
      id: 'c',
      labels: ['epic:shelf'],
      status: TaskStatus.BACKLOG
    })
    expect(isEpicParent(parent)).toBe(true)
    expect(isEpicParent(done)).toBe(false)
    expect(epicParent('epic:reader', [done, parent, other])).toBe(parent)
    expect(epicParent('epic:none', [done, parent])).toBeUndefined()
    expect(epicProgress('epic:reader', [parent, done, open, other])).toEqual({ done: 1, total: 2 })
    expect(canCloseEpic(parent, [parent, done, open])).toBe(false)
    expect(canCloseEpic(parent, [parent, done])).toBe(true)
    expect(canCloseEpic(parent, [parent])).toBe(false)
    const twoEpics = create(TaskSchema, { id: 'q', labels: ['epic', 'epic:reader', 'epic:shelf'] })
    expect(canCloseEpic(twoEpics, [twoEpics, done, other], 'epic:reader')).toBe(true)
    expect(canCloseEpic(twoEpics, [twoEpics, done, other], 'epic:shelf')).toBe(false)
    expect(canCloseEpic({ ...parent, status: TaskStatus.DONE }, [parent, done])).toBe(false)
    expect(canCloseEpic(create(TaskSchema, { id: 'x', labels: ['epic'] }), [done])).toBe(false)
  })

  it('splits labels on commas, trimming and dropping blanks', () => {
    expect(parseLabels(' bug, ui ,, ')).toEqual(['bug', 'ui'])
    expect(parseLabels('')).toEqual([])
  })

  it('labels harnesses, with a fallback for unknown ones', () => {
    expect(HARNESSES.map((h) => h.label)).toEqual(['Claude Code', 'OpenCode'])
    expect(harnessLabel(Harness.CLAUDE_CODE)).toBe('Claude Code')
    expect(harnessLabel(Harness.OPENCODE)).toBe('OpenCode')
    expect(harnessLabel(Harness.UNSPECIFIED)).toBe('Unknown')
  })

  it('names a repo owner/name', () => {
    expect(repoLabel(create(RepoSchema, { owner: 'octo', name: 'cat' }))).toBe('octo/cat')
  })

  it('filters tasks by repo, keeping all for an empty id', () => {
    const tasks = [
      create(TaskSchema, { id: 'a', repoId: 'r1' }),
      create(TaskSchema, { id: 'b', repoId: 'r2' })
    ]
    expect(filterByRepo(tasks, '')).toBe(tasks)
    expect(filterByRepo(tasks, 'r2').map((t) => t.id)).toEqual(['b'])
    expect(filterByRepo(tasks, 'nope')).toEqual([])
  })

  it('filters tasks by query over id, title and body', () => {
    const tasks = [
      create(TaskSchema, { id: 'T-828', title: 'Alpha', body: 'users get signed out' }),
      create(TaskSchema, { id: 'T-9', title: 'Beta', body: '' })
    ]
    expect(filterByQuery(tasks, '  ')).toBe(tasks)
    expect(filterByQuery(tasks, 'SIGNED OUT').map((t) => t.id)).toEqual(['T-828'])
    expect(filterByQuery(tasks, 'beta').map((t) => t.id)).toEqual(['T-9'])
    expect(filterByQuery(tasks, 't-828').map((t) => t.id)).toEqual(['T-828'])
    expect(filterByQuery(tasks, 'nope')).toEqual([])
  })

  it('filters tasks by label, and lists the distinct labels across them sorted', () => {
    const tasks = [
      create(TaskSchema, { id: 'a', labels: ['ui', 'bug'] }),
      create(TaskSchema, { id: 'b', labels: ['bug'] }),
      create(TaskSchema, { id: 'c', labels: [] })
    ]
    expect(distinctLabels(tasks)).toEqual(['bug', 'ui'])
    expect(distinctLabels([])).toEqual([])
    expect(filterByLabels(tasks, [])).toBe(tasks)
    expect(filterByLabels(tasks, ['bug']).map((t) => t.id)).toEqual(['a', 'b'])
    expect(filterByLabels(tasks, ['nope'])).toEqual([])
  })

  it('requires every filter label (AND, ignoring case and blanks)', () => {
    const tasks = [
      create(TaskSchema, { id: 'a', labels: ['books', 'epic:reader', 'bug'] }),
      create(TaskSchema, { id: 'b', labels: ['books'] })
    ]
    expect(filterByLabels(tasks, ['Books', ' EPIC:reader ']).map((t) => t.id)).toEqual(['a'])
    expect(filterByLabels(tasks, ['books', 'bug', 'nope'])).toEqual([])
    expect(filterByLabels(tasks, ['', ' '])).toBe(tasks)
  })

  it('reads epic labels and swaps one filter group at a time', () => {
    expect(isEpicLabel('epic:reader')).toBe(true)
    expect(isEpicLabel('Epic:Reader')).toBe(true)
    expect(isEpicLabel('epic')).toBe(false)
    expect(epicName('epic:reader')).toBe('reader')
    expect(epicName('bug')).toBe('')
    expect(withGroupLabel(['books', 'epic:a', 'bug'], isEpicLabel, 'epic:b')).toEqual([
      'books',
      'bug',
      'epic:b'
    ])
    expect(withGroupLabel(['epic:a', 'bug'], isEpicLabel, '')).toEqual(['bug'])
    expect(toggleLabel(['bug'], 'Bug', true)).toEqual(['Bug'])
    expect(toggleLabel(['bug', 'ui'], 'bug', false)).toEqual(['ui'])
  })

  it('reads the repos of a response, and none before it loads', () => {
    const repo = create(RepoSchema, { id: 'r1' })
    expect(reposOf(create(ListReposResponseSchema, { repos: [repo] }))).toEqual([repo])
    expect(reposOf(undefined)).toEqual([])
  })

  it('reads the accounts of a response, and none before it loads', () => {
    const account = create(AgentAccountSchema, { id: 'a1' })
    expect(accountsOf(create(ListAgentAccountsResponseSchema, { accounts: [account] }))).toEqual([
      account
    ])
    expect(accountsOf(undefined)).toEqual([])
  })

  it('shows an agent actor by its account name and leaves other actors alone', () => {
    const agents = [create(AgentAccountSchema, { userId: 'u-1', name: 'Reviewer' })]
    expect(actorLabel('agent:u-1', agents)).toBe('Reviewer')
    expect(actorLabel('agent:u-1 (agent of Ada)', agents)).toBe('Reviewer (agent of Ada)')
    expect(actorLabel('agent:u-9 (agent of Ada)', agents)).toBe('agent:u-9 (agent of Ada)')
    expect(actorLabel('agent:u-9', agents)).toBe('agent:u-9')
    expect(actorLabel('human:u-1', agents)).toBe('human:u-1')
    expect(actorLabel('human:agent:u-1', agents)).toBe('human:agent:u-1')
    expect(actorLabel('agent:u-1', [])).toBe('agent:u-1')
  })

  it('reads the runners of a response, and none before it loads', () => {
    const runner = create(RunnerSchema, { id: 'r1' })
    expect(runnersOf(create(ListRunnersResponseSchema, { runners: [runner] }))).toEqual([runner])
    expect(runnersOf(undefined)).toEqual([])
  })

  it('finds the one runner that is not revoked', () => {
    const revoked = create(RunnerSchema, { id: 'old', revokedAt: '2026-10-01T00:00:00Z' })
    const active = create(RunnerSchema, { id: 'new' })
    expect(activeRunner([revoked, active])).toBe(active)
    expect(activeRunner([revoked])).toBeUndefined()
    expect(activeRunner([])).toBeUndefined()
  })

  it('describes a runner in words', () => {
    const now = Date.parse('2026-11-01T12:00:00Z')
    const paired = { pairedAt: '2026-11-01T10:00:00Z' }

    expect(runnerState(undefined, now)).toEqual({ label: 'No runner', online: false })
    expect(runnerState(create(RunnerSchema, { revokedAt: 'x', ...paired }), now)).toEqual({
      label: 'Revoked',
      online: false
    })
    expect(runnerState(create(RunnerSchema, {}), now)).toEqual({
      label: 'Waiting to pair',
      online: false
    })
    expect(
      runnerState(create(RunnerSchema, { pairingExpiresAt: '2026-11-01T11:00:00Z' }), now)
    ).toEqual({ label: 'Pairing code expired', online: false })
    expect(
      runnerState(create(RunnerSchema, { pairingExpiresAt: '2026-11-01T13:00:00Z' }), now)
    ).toEqual({ label: 'Waiting to pair', online: false })
    expect(
      runnerState(create(RunnerSchema, { ...paired, online: true, lastSeen: 'x' }), now)
    ).toEqual({ label: 'Online', online: true })
    expect(runnerState(create(RunnerSchema, paired), now)).toEqual({
      label: 'Offline',
      online: false
    })
    expect(
      runnerState(create(RunnerSchema, { ...paired, lastSeen: '2026-11-01T11:55:00Z' }), now)
    ).toEqual({ label: 'Offline · seen 5 min ago', online: false })
  })

  it('shortens a release for people', () => {
    expect(shortRelease('0123456789abcdef')).toBe('0123456')
    expect(shortRelease('dev')).toBe('dev')
    expect(shortRelease('')).toBe('')
  })

  it('compares the running runner with the served release', () => {
    const at = (version: string) => create(RunnerSchema, { version })
    expect(runnerUpdate(at('a'), 'a')).toBe('current')
    expect(runnerUpdate(at('a'), 'b')).toBe('pending')
    expect(runnerUpdate(at('dev'), 'b')).toBe('unknown')
    expect(runnerUpdate(at(''), 'b')).toBe('unknown')
    expect(runnerUpdate(at('a'), '')).toBe('unknown')
    expect(runnerUpdate(at('a'), undefined)).toBe('unknown')
    expect(runnerUpdate(undefined, 'b')).toBe('unknown')
  })

  it('names every job status and flags the ones still on the way', () => {
    expect([1, 2, 3, 4, 5, 6, 0].map((n) => jobStatusLabel(n))).toEqual([
      'Queued',
      'Running',
      'Succeeded',
      'Failed',
      'Cancelled',
      'Lost',
      'Unknown'
    ])
    const at = (status: number) => create(JobSchema, { status })
    expect(jobActive(at(1))).toBe(true)
    expect(jobActive(at(2))).toBe(true)
    expect(jobActive(at(3))).toBe(false)
    expect(jobActive(at(6))).toBe(false)
    expect(jobActive(undefined)).toBe(false)
    expect(JOB_POLL_MS).toBe(5000)
  })

  it("words the status of a job's pull request", () => {
    const pr = (prState: string, prCi = '', prReview = '') =>
      prStatusLine(create(JobSchema, { prState, prCi, prReview }))
    expect(prStatusLine(undefined)).toBe('')
    expect(pr('')).toBe('')
    expect(pr('open')).toBe('PR open')
    expect(pr('open', 'failing', 'changes_requested')).toBe(
      'PR open · CI failing · changes requested'
    )
    expect(pr('open', 'pending', 'approved')).toBe('PR open · CI running · approved')
    expect(pr('open', 'passing')).toBe('PR open · CI passing')
    expect(pr('merged', 'passing', 'approved')).toBe('PR merged')
    expect(pr('closed', 'failing')).toBe('PR closed')
    expect(pr('weird')).toBe('')
  })

  it('says whether a merged change is live, and nothing when unknown', () => {
    expect(deployBadge({ deployState: 'deployed' })).toEqual({
      label: 'Deployed',
      variant: 'success'
    })
    expect(deployBadge({ deployState: 'pending' })).toEqual({
      label: 'Deploying…',
      variant: 'warn'
    })
    expect(deployBadge({ deployState: '' })).toBeUndefined()
    expect(
      deployBadge({ deployState: 'unknown', deployReason: 'no merge commit recorded' })
    ).toEqual({ label: 'Unknown: no merge commit recorded', variant: 'warn' })
    expect(deployBadge({ deployState: 'unknown' })?.label).toBe('Unknown')
  })

  it('picks the most pressing thing to say about a pull request', () => {
    const badge = (prState: string, prCi = '', prReview = '') =>
      prBadge(create(JobSchema, { prState, prCi, prReview }))
    expect(badge('')).toBeUndefined()
    expect(badge('weird', 'failing')).toBeUndefined()
    expect(badge('merged', 'failing')).toEqual({ label: 'PR merged', variant: 'secondary' })
    expect(badge('closed')).toEqual({ label: 'PR closed', variant: 'secondary' })
    expect(badge('open', 'failing', 'changes_requested')).toEqual({
      label: 'CI failing',
      variant: 'danger'
    })
    expect(badge('open', 'pending', 'changes_requested')).toEqual({
      label: 'Changes requested',
      variant: 'warn'
    })
    expect(badge('open', 'pending', 'approved')).toEqual({
      label: 'CI running',
      variant: 'warn'
    })
    expect(badge('open', 'passing', 'approved')).toEqual({
      label: 'Approved',
      variant: 'success'
    })
    expect(badge('open', 'passing')).toEqual({ label: 'CI passing', variant: 'success' })
    expect(badge('open', '', 'approved')).toEqual({ label: 'Approved', variant: 'success' })
    expect(badge('open')).toEqual({ label: 'PR open', variant: 'secondary' })
  })

  it('says when an armed pull request cannot merge', () => {
    const badge = (prMergeable: string, prState = 'open') =>
      prBadge({ prState, prCi: 'passing', prReview: '', prMergeable })
    expect(badge('conflicting')).toEqual({ label: 'Conflicting', variant: 'danger' })
    expect(badge('behind')).toEqual({ label: 'Behind main', variant: 'warn' })
    expect(badge('conflicting', 'merged')).toEqual({
      label: 'PR merged',
      variant: 'secondary'
    })
  })

  it('says what ran a job', () => {
    const ran = (harness: number, model = '') => jobRunner(create(JobSchema, { harness, model }))
    expect(ran(0)).toBe('')
    expect(ran(1)).toBe('Claude Code')
    expect(ran(2, 'vendor/model')).toBe('OpenCode · vendor/model')
    expect(ran(2)).toBe('OpenCode')
  })

  it('says what finished a job that continued on the fallback', () => {
    const job = create(JobSchema, {
      harness: 1,
      finishedHarness: 2,
      finishedModel: 'vendor/model'
    })
    expect(jobRunner(job)).toBe('Claude Code → OpenCode · vendor/model')
  })

  it('flags only an unapproved Ready task of a repo with auto pickup on', () => {
    const repos = [
      create(RepoSchema, { id: 'on', autoPickup: true }),
      create(RepoSchema, { id: 'off', autoPickup: false })
    ]
    const task = (repoId: string, status: TaskStatus, pickupApproved: boolean) =>
      create(TaskSchema, { repoId, status, pickupApproved })

    expect(awaitingPickupApproval(task('on', TaskStatus.READY, false), repos)).toBe(true)
    expect(awaitingPickupApproval(task('on', TaskStatus.READY, true), repos)).toBe(false)
    expect(awaitingPickupApproval(task('on', TaskStatus.BACKLOG, false), repos)).toBe(false)
    expect(awaitingPickupApproval(task('off', TaskStatus.READY, false), repos)).toBe(false)
    expect(awaitingPickupApproval(task('gone', TaskStatus.READY, false), repos)).toBe(false)
  })

  it('recognises the fixed product labels and filters tasks by them', () => {
    expect(PRODUCT_LABELS).toContain('books')
    expect(PRODUCT_LABELS).toContain('platform')
    expect(isProductLabel('books')).toBe(true)
    expect(isProductLabel('Books')).toBe(true)
    expect(isProductLabel('platform')).toBe(true)
    expect(isProductLabel('bug')).toBe(false)
    expect(isProductLabel('')).toBe(false)

    const tasks = [
      create(TaskSchema, { id: 'a', labels: ['books', 'bug'] }),
      create(TaskSchema, { id: 'b', labels: ['platform'] }),
      create(TaskSchema, { id: 'c', labels: [] })
    ]
    expect(filterByLabels(tasks, ['books']).map((t) => t.id)).toEqual(['a'])
    expect(filterByLabels(tasks, ['platform']).map((t) => t.id)).toEqual(['b'])
  })
})

describe('the Claude usage limit', () => {
  it('formats a reset time in the given zone, and says nothing for a bad one', () => {
    expect(formatLimitTime('2030-01-02T14:30:00Z', 'UTC', 'en-GB')).toBe('Wed 2 Jan, 14:30')
    expect(formatLimitTime('2030-01-02T14:30:00Z', 'Asia/Tokyo', 'en-GB')).toBe('Wed 2 Jan, 23:30')
    expect(formatLimitTime('', 'UTC')).toBe('')
    expect(formatLimitTime('tomorrow-ish', 'UTC')).toBe('')
  })

  it('shows the board notice only while the limit is still to lift', () => {
    const now = Date.parse('2030-01-02T12:00:00Z')
    expect(limitNotice('2030-01-02T14:30:00Z', now, 'UTC', 'en-GB')).toBe(
      'Limited until Wed 2 Jan, 14:30'
    )
    expect(limitNotice('2030-01-02T11:00:00Z', now, 'UTC')).toBe('')
    expect(limitNotice('2030-01-02T12:00:00Z', now, 'UTC')).toBe('')
    expect(limitNotice('', now)).toBe('')
    expect(limitNotice('not a time', now)).toBe('')
  })

  it('explains a stopped job, with the reset time when known', () => {
    expect(jobLimitNote({ limited: false, limitResetsAt: '2030-01-02T14:30:00Z' })).toBe('')
    expect(jobLimitNote({ limited: true, limitResetsAt: '' })).toBe('stopped by the Claude limit')
    expect(jobLimitNote({ limited: true, limitResetsAt: '2030-01-02T14:30:00Z' })).toMatch(
      /^stopped by the Claude limit, resets \w{3},? /
    )
  })
})

describe('pullRequestLabel', () => {
  it('shortens a GitHub pull request address to its number', () => {
    expect(pullRequestLabel('https://github.com/o/n/pull/7')).toBe('#7')
    expect(pullRequestLabel('https://example.com/x')).toBe('https://example.com/x')
  })
})

describe('source signals', () => {
  it('labels a signal by its source and id', () => {
    const signal = create(TaskSignalSchema, { source: 'sentry', externalId: '4501' })
    expect(signalLabel(signal)).toBe('sentry 4501')
    expect(signalKey(signal)).toBe('sentry:4501')
  })

  it('says whether the source event is still open', () => {
    const open = create(TaskSignalSchema, { source: 'sentry', externalId: '1', state: 'open' })
    expect(signalBadge(open)).toEqual({ label: 'Source open', variant: 'warn' })
    const closed = create(TaskSignalSchema, {
      source: 'sentry',
      externalId: '1',
      state: 'closed'
    })
    expect(signalBadge(closed)).toEqual({ label: 'Source closed', variant: 'secondary' })
  })
})

describe('cardLabels', () => {
  it('keeps type, product and epic in that order and drops the rest', () => {
    const task = create(TaskSchema, {
      labels: ['github-import', 'epic:x', 'books', 'Bug', 'needs-priority-review']
    })
    expect(cardLabels(task)).toEqual(['Bug', 'books', 'epic:x'])
  })

  it('shows a label once however it is cased', () => {
    const task = create(TaskSchema, { labels: ['bug', 'Bug', 'books'] })
    expect(cardLabels(task)).toEqual(['bug', 'books'])
  })
})

describe('routines', () => {
  it('colours the last run by how it ended', () => {
    expect(jobStatusVariant(JobStatus.SUCCEEDED)).toBe('success')
    expect(jobStatusVariant(JobStatus.FAILED)).toBe('danger')
    expect(jobStatusVariant(JobStatus.LOST)).toBe('danger')
    expect(jobStatusVariant(JobStatus.QUEUED)).toBe('warn')
    expect(jobStatusVariant(JobStatus.RUNNING)).toBe('warn')
    expect(jobStatusVariant(JobStatus.CANCELLED)).toBe('secondary')
  })

  it('names a schedule, or counts minutes off the presets', () => {
    expect(routineIntervalLabel(0)).toBe('Manual only')
    expect(routineIntervalLabel(1440)).toBe('Daily')
    expect(routineIntervalLabel(45)).toBe('Every 45 minutes')
  })
})

describe('runnerJobsOff', () => {
  it('reports the reason only for an online runner', () => {
    const off = { jobsOff: 'container too old' }
    expect(runnerJobsOff(create(RunnerSchema, { ...off, online: true }))).toBe('container too old')
    expect(runnerJobsOff(create(RunnerSchema, off))).toBe('')
    expect(runnerJobsOff(undefined)).toBe('')
  })
})

describe('waiting', () => {
  const waiting = (id: string, wait: object) =>
    create(TaskSchema, { id, status: TaskStatus.IN_PROGRESS, wait })

  it('filters tasks by the kind of wait they carry, in any column', () => {
    const tasks = [
      waiting('a', { kind: WaitKind.OWNER }),
      waiting('b', { kind: WaitKind.DEPLOY }),
      create(TaskSchema, { id: 'c', status: TaskStatus.READY })
    ]
    expect(filterByWaitKind(tasks, WaitKind.OWNER).map((t) => t.id)).toEqual(['a'])
    expect(filterByWaitKind(tasks, WaitKind.UNSPECIFIED)).toHaveLength(3)
  })

  it('words a chip per kind', () => {
    const blocker = create(TaskSchema, { id: 'T-935', status: TaskStatus.IN_PROGRESS })
    const byTask = waiting('a', { kind: WaitKind.TASKS, taskIds: ['T-935', 'T-1'] })
    expect(waitChip(byTask, [blocker])).toBe('T-935 · in progress, T-1')
    const owner = waiting('b', { kind: WaitKind.OWNER, text: 'after runner is stable' })
    expect(waitChip(owner, [])).toBe('you: after runner is stable')
    const deploy = waiting('c', {
      kind: WaitKind.DEPLOY,
      text: 'api',
      reviewAt: '2026-12-12T12:00:00Z'
    })
    expect(waitChip(deploy, [])).toMatch(/^deploy: api · review .*12/)
    const pr = waiting('d', {
      kind: WaitKind.PULL_REQUEST,
      text: 'Pull request https://github.com/x/y/pull/7 waits to merge.'
    })
    expect(waitChip(pr, [])).toBe('Pull request https://github.com/x/y/pull/7 waits to merge.')
    expect(waitChip(waiting('e', { kind: WaitKind.OWNER, text: 'x', reviewAt: 'bad' }), [])).toBe(
      'you: x'
    )
    expect(waitChip(create(TaskSchema, { id: 'e', status: TaskStatus.READY }), [])).toBe('')
  })

  it('builds wait params from the form', () => {
    expect(waitParams(WaitKind.TASKS, 'T-1, T-2  T-3', ' why ', '')).toEqual({
      kind: WaitKind.TASKS,
      taskIds: ['T-1', 'T-2', 'T-3'],
      text: 'why',
      reviewAt: ''
    })
    const owner = waitParams(WaitKind.OWNER, 'T-1', 'why', '2026-12-12')
    expect(owner.taskIds).toEqual([])
    expect(Date.parse(owner.reviewAt)).not.toBeNaN()
  })
})

describe('job state', () => {
  const now = Date.parse('2026-12-16T12:00:00Z')
  const task = (fields: MessageInitShape<typeof TaskSchema> = {}) =>
    create(TaskSchema, { id: 't-1', status: TaskStatus.IN_PROGRESS, ...fields })

  it('writes ordinals', () => {
    expect([1, 2, 3, 4, 11, 12, 13, 21, 22, 112].map(ordinal)).toEqual([
      '1st',
      '2nd',
      '3rd',
      '4th',
      '11th',
      '12th',
      '13th',
      '21st',
      '22nd',
      '112th'
    ])
  })

  it('writes how long a job ran', () => {
    expect(runningFor('2026-12-16T11:59:40Z', now)).toBe('<1m')
    expect(runningFor('2026-12-16T11:48:00Z', now)).toBe('12m')
    expect(runningFor('2026-12-16T10:55:00Z', now)).toBe('1h 5m')
    expect(runningFor('', now)).toBe('<1m')
  })

  it('shows a running job with its runner', () => {
    const job = create(TaskJobSchema, {
      taskId: 't-1',
      state: 'running',
      startedAt: '2026-12-16T11:48:00Z',
      runner: 'mac-1'
    })
    expect(jobState(task(), [job], now, false)).toEqual({
      kind: 'running',
      label: 'Running 12m on mac-1'
    })
  })

  it('shows the queue position of a queued job', () => {
    const job = create(TaskJobSchema, { taskId: 't-1', state: 'queued', queuePosition: 2 })
    const other = create(TaskJobSchema, { taskId: 't-2', state: 'queued', queuePosition: 1 })
    expect(jobState(task(), [other, job], now, false)).toEqual({
      kind: 'queued',
      label: '2nd in queue'
    })
  })

  it('says nobody is on an in-progress task with no job', () => {
    expect(jobState(task(), [], now, false)?.kind).toBe('nobody')
  })

  it('says nobody is on a red pull request, whatever the column', () => {
    const red = task({ status: TaskStatus.IN_REVIEW, prState: 'open', prCi: 'failing' })
    expect(jobState(red, [], now, false)?.kind).toBe('nobody')
    const conflicting = task({
      status: TaskStatus.IN_REVIEW,
      prState: 'open',
      prMergeable: 'conflicting'
    })
    expect(jobState(conflicting, [], now, false)?.kind).toBe('nobody')
  })

  it('stays quiet while waiting on CI, a merge or a wait overlay', () => {
    expect(jobState(task({ prState: 'open', prCi: 'pending' }), [], now, false)).toBeUndefined()
    expect(jobState(task(), [], now, true)).toBeUndefined()
    expect(jobState(task({ status: TaskStatus.BACKLOG }), [], now, false)).toBeUndefined()
  })
})
