import {
  Harness,
  JobStatus,
  TaskPriority,
  TaskStatus,
  WaitKind,
  type Job,
  type ListReposResponse,
  type PullRequest,
  type Repo,
  type Task,
  type TaskJob,
  type TaskSignal
} from '@/lib/gen/factory/v1/factory_pb'
import type {
  AgentAccount,
  ListAgentAccountsResponse
} from '@/lib/gen/factory/v1/agent_accounts_pb'
import type { ListRunnersResponse, Runner } from '@/lib/gen/factory/v1/runners_pb'
import type { WaitFields } from '../hooks/useFactory'
import { formatAge } from '@/lib/offline/formatAge'

type BoardColumn = { status: TaskStatus; label: string }

export const COLUMNS: BoardColumn[] = [
  { status: TaskStatus.BACKLOG, label: 'Backlog' },
  { status: TaskStatus.READY, label: 'Ready' },
  { status: TaskStatus.IN_PROGRESS, label: 'In progress' },
  { status: TaskStatus.IN_REVIEW, label: 'In review' },
  { status: TaskStatus.NEEDS_YOU, label: 'Needs you' },
  { status: TaskStatus.TESTING, label: 'Testing' },
  { status: TaskStatus.DONE, label: 'Done' }
]

type PriorityOption = { priority: TaskPriority; label: string }

export const PRIORITIES: PriorityOption[] = [
  { priority: TaskPriority.P0, label: 'P0' },
  { priority: TaskPriority.P1, label: 'P1' },
  { priority: TaskPriority.P2, label: 'P2' }
]

export function statusLabel(status: TaskStatus): string {
  return COLUMNS.find((c) => c.status === status)?.label ?? 'Unknown'
}

export function priorityLabel(priority: TaskPriority): string {
  return PRIORITIES.find((p) => p.priority === priority)?.label ?? ''
}

type StatusGroup = { status: TaskStatus; label: string; tasks: Task[] }

/**
 * Tasks per column, in column order; the server already orders each by recency.
 * An epic's parent task gets no card (the epic filter still reaches it). Done
 * tasks stay off the board unless `withDone`.
 */
export function groupByStatus(tasks: Task[], withDone = false): StatusGroup[] {
  return COLUMNS.filter((c) => withDone || c.status !== TaskStatus.DONE).map((c) => ({
    ...c,
    tasks: tasks.filter((t) => t.status === c.status && !isEpicParent(t))
  }))
}

/** Splits a comma-separated label field into trimmed, non-empty labels. */
export function parseLabels(input: string): string[] {
  return input
    .split(',')
    .map((l) => l.trim())
    .filter((l) => l !== '')
}

type HarnessOption = { harness: Harness; label: string }

export const HARNESSES: HarnessOption[] = [
  { harness: Harness.CLAUDE_CODE, label: 'Claude Code' },
  { harness: Harness.OPENCODE, label: 'OpenCode' }
]

export function harnessLabel(harness: Harness): string {
  return HARNESSES.find((h) => h.harness === harness)?.label ?? 'Unknown'
}

export function repoLabel(repo: Repo): string {
  return `${repo.owner}/${repo.name}`
}

/** How a dragged card announces its task to the board's drop targets. */
export const TASK_DATA_TYPE = 'text/plain'

/** Tasks of one repo; an empty id keeps them all. */
export function filterByRepo(tasks: Task[], repoId: string): Task[] {
  return repoId === '' ? tasks : tasks.filter((t) => t.repoId === repoId)
}

/** Tasks whose id, title or body contains the query, ignoring case; blank keeps them all. */
export function filterByQuery(tasks: Task[], query: string): Task[] {
  const q = query.trim().toLowerCase()
  if (q === '') return tasks
  return tasks.filter((t) =>
    [t.id, t.title, t.body].some((field) => field.toLowerCase().includes(q))
  )
}

/**
 * The product a task belongs to, from a fixed set so the board can focus on one
 * app at a time. "platform" covers cross-cutting work (auth, deploy, runners).
 * Lower-case; the label check ignores case. Kept alongside free-form labels.
 */
export const PRODUCT_LABELS: string[] = [
  'books',
  'games',
  'feeds',
  'recipes',
  'mealplans',
  'shoppinglist',
  'trains',
  'learningpaths',
  'movies',
  'taste',
  'factory',
  'platform'
]

/** Whether a label is one of the predefined products, so it renders distinctly. */
export function isProductLabel(label: string): boolean {
  const l = label.trim().toLowerCase()
  return PRODUCT_LABELS.some((p) => p === l)
}

const normLabel = (label: string) => label.trim().toLowerCase()

/** What kind of work a task is, from a fixed set so cards and the filter read the same. */
export const TYPE_LABELS: string[] = ['feature', 'bug', 'chore', 'documentation']

/** Whether a label is one of the predefined task types. */
export function isTypeLabel(label: string): boolean {
  return TYPE_LABELS.includes(normLabel(label))
}

/** The tasks that carry every one of the labels (AND, ignoring case); none keeps them all. */
export function filterByLabels(tasks: Task[], labels: string[]): Task[] {
  const wanted = labels.map(normLabel).filter((l) => l !== '')
  if (wanted.length === 0) return tasks
  return tasks.filter((t) => {
    const have = t.labels.map(normLabel)
    return wanted.every((l) => have.includes(l))
  })
}

/** `refine-feature` tags an epic's parent and sub-tasks `epic:<slug>`. */
const EPIC_PREFIX = 'epic:'

/** Whether a label names an epic. */
export function isEpicLabel(label: string): boolean {
  return normLabel(label).startsWith(EPIC_PREFIX)
}

/** The epic's slug, "" for a label that isn't an epic. */
export function epicName(label: string): string {
  return isEpicLabel(label) ? label.trim().slice(EPIC_PREFIX.length) : ''
}

/** The plain `epic` label that marks an epic's parent task. */
const EPIC_PARENT_LABEL = 'epic'

/** Whether a task is an epic's parent, not one of its sub-tasks. */
export function isEpicParent(task: Task): boolean {
  return task.labels.some((l) => normLabel(l) === EPIC_PARENT_LABEL)
}

type EpicProgressResult = { done: number; total: number }

/** How many of an epic's sub-tasks (every other task with its `epic:<slug>` label) are Done. */
export function epicProgress(epicLabel: string, tasks: Task[]): EpicProgressResult {
  const children = filterByLabels(tasks, [epicLabel]).filter((t) => !isEpicParent(t))
  return {
    done: children.filter((t) => t.status === TaskStatus.DONE).length,
    total: children.length
  }
}

/** The parent task of an epic label, if there is one. */
export function epicParent(epicLabel: string, tasks: Task[]): Task | undefined {
  return filterByLabels(tasks, [epicLabel]).find((t) => isEpicParent(t))
}

/**
 * Whether the epic can be closed: its parent is open and it has sub-tasks, all Done.
 * `label` picks which of the parent's `epic:<slug>` labels counts; the first by default.
 */
export function canCloseEpic(
  parent: Task,
  tasks: Task[],
  label: string | undefined = parent.labels.find(isEpicLabel)
): boolean {
  if (label === undefined || parent.status === TaskStatus.DONE) return false
  const { done, total } = epicProgress(label, tasks)
  return total > 0 && done === total
}

/**
 * The labels a card shows: its type, product and epic, in that order. Free-form
 * labels stay on the task (detail view, filter) but would drown these three.
 */
export function cardLabels(task: Task): string[] {
  const pick = (inGroup: (l: string) => boolean) => task.labels.filter(inGroup)
  const all = [...pick(isTypeLabel), ...pick(isProductLabel), ...pick(isEpicLabel)]
  return all.filter((l, i) => all.findIndex((o) => normLabel(o) === normLabel(l)) === i)
}

/** The filter labels with one group's pick swapped: the group's labels go, `next` ("" for none) comes. */
export function withGroupLabel(
  labels: string[],
  inGroup: (label: string) => boolean,
  next: string
): string[] {
  const rest = labels.filter((l) => !inGroup(l))
  return next === '' ? rest : [...rest, next]
}

/** The filter labels with `label` added (once, ignoring case) or removed. */
export function toggleLabel(labels: string[], label: string, on: boolean): string[] {
  const rest = labels.filter((l) => normLabel(l) !== normLabel(label))
  return on ? [...rest, label] : rest
}

/** The distinct labels across tasks, sorted. */
export function distinctLabels(tasks: Task[]): string[] {
  return [...new Set(tasks.flatMap((t) => t.labels))].sort()
}

/** The repos in a list response, none while it hasn't loaded. */
export function reposOf(data: ListReposResponse | undefined): Repo[] {
  return data?.repos ?? []
}

/** The accounts in a list response, none while it hasn't loaded. */
export function accountsOf(data: ListAgentAccountsResponse | undefined): AgentAccount[] {
  return data?.accounts ?? []
}

const AGENT_ACTOR_PREFIX = 'agent:'

/**
 * An actor ("<kind>:<id>") as shown to people: an agent by its account name.
 * The api appends " (agent of <owner>)" to an agent; it is kept after the name.
 */
export function actorLabel(actor: string, agents: AgentAccount[]): string {
  if (!actor.startsWith(AGENT_ACTOR_PREFIX)) return actor
  const [id, ...owner] = actor.slice(AGENT_ACTOR_PREFIX.length).split(' ')
  const name = agents.find((a) => a.userId === id)?.name
  return name === undefined ? actor : [name, ...owner].join(' ')
}

/** The runners in a list response, none while it hasn't loaded. */
export function runnersOf(data: ListRunnersResponse | undefined): Runner[] {
  return data?.runners ?? []
}

/** The runner that isn't revoked, if any: only one can be active. */
export function activeRunner(runners: Runner[]): Runner | undefined {
  return runners.find((r) => r.revokedAt === '')
}

type RunnerStateResult = { label: string; online: boolean }

/** A runner as people read it; `now` is epoch milliseconds. */
export function runnerState(runner: Runner | undefined, now: number): RunnerStateResult {
  if (!runner) return { label: 'No runner', online: false }
  if (runner.revokedAt !== '') return { label: 'Revoked', online: false }
  if (runner.pairedAt === '') {
    const expired = Date.parse(runner.pairingExpiresAt) <= now
    return { label: expired ? 'Pairing code expired' : 'Waiting to pair', online: false }
  }
  if (runner.online) return { label: 'Online', online: true }
  if (runner.lastSeen === '') return { label: 'Offline', online: false }
  return { label: `Offline · seen ${formatAge(now - Date.parse(runner.lastSeen))}`, online: false }
}

/** Why an online runner takes no jobs (its heartbeat reports it); empty otherwise. */
export function runnerJobsOff(runner: Runner | undefined): string {
  return runner?.online ? runner.jobsOff : ''
}

export const RUNNER_DOWNLOAD_PATH = '/downloads/factory-runner.dmg'

const DEV_RELEASE = 'dev'
const SHORT_RELEASE_LENGTH = 7

/** A release (a commit SHA) as shown to people. */
export function shortRelease(release: string): string {
  return release.slice(0, SHORT_RELEASE_LENGTH)
}

/**
 * Whether the paired runner runs the served release: "current", "pending" (a
 * newer one is served), or "unknown" when either side has no real release.
 */
export function runnerUpdate(
  runner: Runner | undefined,
  latest: string | undefined
): 'current' | 'pending' | 'unknown' {
  const running = runner?.version ?? ''
  if (running === '' || running === DEV_RELEASE || !latest) return 'unknown'
  return running === latest ? 'current' : 'pending'
}

/** How often an open task is refreshed while its job is queued or running. */
export const JOB_POLL_MS = 5_000

const JOB_LABELS = new Map<JobStatus, string>([
  [JobStatus.QUEUED, 'Queued'],
  [JobStatus.RUNNING, 'Running'],
  [JobStatus.SUCCEEDED, 'Succeeded'],
  [JobStatus.FAILED, 'Failed'],
  [JobStatus.CANCELLED, 'Cancelled'],
  [JobStatus.LOST, 'Lost']
])

export function jobStatusLabel(status: JobStatus): string {
  return JOB_LABELS.get(status) ?? 'Unknown'
}

/** Whether the job is still waiting for or on the runner. */
export function jobActive(job: Job | undefined): boolean {
  return job?.status === JobStatus.QUEUED || job?.status === JobStatus.RUNNING
}

/** The badge a routine's newest job gets; none until it has run. */
export function jobStatusVariant(status: JobStatus): 'success' | 'danger' | 'warn' | 'secondary' {
  if (status === JobStatus.SUCCEEDED) return 'success'
  if (status === JobStatus.FAILED || status === JobStatus.LOST) return 'danger'
  if (status === JobStatus.QUEUED || status === JobStatus.RUNNING) return 'warn'
  return 'secondary'
}

/** The schedules a routine can be given, in minutes between runs. */
export const ROUTINE_INTERVALS = [
  { minutes: 0, label: 'Manual only' },
  { minutes: 60, label: 'Hourly' },
  { minutes: 1440, label: 'Daily' },
  { minutes: 10080, label: 'Weekly' }
] as const

/** A routine's schedule in words; an interval off the presets reads as minutes. */
export function routineIntervalLabel(minutes: number): string {
  return ROUTINE_INTERVALS.find((i) => i.minutes === minutes)?.label ?? `Every ${minutes} minutes`
}

/** The pull request status a Job or a Task carries. */
type PullRequestFields = Pick<Job, 'prState' | 'prCi' | 'prReview'>

const PR_STATES = new Map([
  ['open', 'open'],
  ['merged', 'merged'],
  ['closed', 'closed']
])
const PR_CI = new Map([
  ['pending', 'CI running'],
  ['passing', 'CI passing'],
  ['failing', 'CI failing']
])
const PR_REVIEW = new Map([
  ['approved', 'approved'],
  ['changes_requested', 'changes requested']
])

/** The job's pull request as a short line, "" while it has none or no status yet. */
export function prStatusLine(job: PullRequestFields | undefined): string {
  if (!job) return ''
  const state = PR_STATES.get(job.prState)
  if (!state) return ''
  const parts = [`PR ${state}`]
  // CI and review only matter while the PR can still change.
  if (state === 'open') {
    const ci = PR_CI.get(job.prCi)
    const review = PR_REVIEW.get(job.prReview)
    if (ci) parts.push(ci)
    if (review) parts.push(review)
  }
  return parts.join(' · ')
}

/** A pull request of a task as a short line, "" while it has no status yet. */
export function pullRequestLine(pr: PullRequest): string {
  return prStatusLine({ prState: pr.state, prCi: pr.ci, prReview: pr.review })
}

/** "#7" for a GitHub pull request address, else the address itself. */
export function pullRequestLabel(url: string): string {
  const m = /\/pull\/(\d+)\/?$/.exec(url)
  return m ? `#${m[1]}` : url
}

/** One source event signal as a short label, e.g. "sentry 42". */
export function signalLabel(signal: TaskSignal): string {
  return `${signal.source} ${signal.externalId}`
}

/** A signal's stable identity: its source and external id. */
export function signalKey(signal: TaskSignal): string {
  return `${signal.source}:${signal.externalId}`
}

type SignalBadgeResult = {
  label: string
  variant: 'warn' | 'secondary'
}

/** What a board card says about a signal's source event, open or closed. */
export function signalBadge(signal: TaskSignal): SignalBadgeResult {
  if (signal.state === 'closed') return { label: 'Source closed', variant: 'secondary' }
  return { label: 'Source open', variant: 'warn' }
}

/** 1 → "1st", 2 → "2nd", 11 → "11th". */
export function ordinal(n: number): string {
  const rest = n % 100
  if (rest >= 11 && rest <= 13) return `${n}th`
  return `${n}${['th', 'st', 'nd', 'rd'][n % 10] ?? 'th'}`
}

/** How long a job has run, as "<1m", "12m" or "1h 5m". */
export function runningFor(startedAt: string, now: number): string {
  const started = Date.parse(startedAt)
  const minutes = Number.isNaN(started) ? 0 : Math.max(0, Math.floor((now - started) / 60_000))
  if (minutes < 1) return '<1m'
  if (minutes < 60) return `${minutes}m`
  return `${Math.floor(minutes / 60)}h ${minutes % 60}m`
}

type JobStateResult = { kind: 'running' | 'queued' | 'nobody'; label: string }

/**
 * Who is on a task, from the board's job data: its running job, its place in the
 * queue, or nobody when it has a red pull request and no job and isn't waiting on
 * something. An In progress task without a job is a person's own interactive
 * session, so it gets no state; a task waiting on CI, a merge or a wait overlay
 * gets none either: the card's chips already say so.
 */
export function jobState(
  task: Task,
  jobs: TaskJob[],
  now: number,
  waiting: boolean
): JobStateResult | undefined {
  const job = jobs.find((j) => j.taskId === task.id)
  if (job?.state === 'running') {
    const runner = job.runner ? ` on ${job.runner}` : ''
    return { kind: 'running', label: `Running ${runningFor(job.startedAt, now)}${runner}` }
  }
  if (job?.state === 'queued') {
    return { kind: 'queued', label: `${ordinal(job.queuePosition)} in queue` }
  }
  if (waiting) return undefined
  const open = task.prState === 'open'
  const red = open && (task.prCi === 'failing' || task.prMergeable === 'conflicting')
  if (red) {
    return { kind: 'nobody', label: 'Nobody is on this task' }
  }
  return undefined
}

type PrBadgeResult = { label: string; variant: 'danger' | 'warn' | 'success' | 'secondary' }

/** What a board card says about the task's pull request, most pressing first. */
export function prBadge(
  task: PullRequestFields & Partial<Pick<Task, 'prMergeable'>>
): PrBadgeResult | undefined {
  switch (task.prState) {
    case 'merged':
      return { label: 'PR merged', variant: 'secondary' }
    case 'closed':
      return { label: 'PR closed', variant: 'secondary' }
    case 'open':
      break
    default:
      return undefined
  }
  if (task.prMergeable === 'conflicting') return { label: 'Conflicting', variant: 'danger' }
  if (task.prCi === 'failing') return { label: 'CI failing', variant: 'danger' }
  if (task.prMergeable === 'behind') return { label: 'Behind main', variant: 'warn' }
  if (task.prReview === 'changes_requested') {
    return { label: 'Changes requested', variant: 'warn' }
  }
  if (task.prCi === 'pending') return { label: 'CI running', variant: 'warn' }
  if (task.prReview === 'approved') return { label: 'Approved', variant: 'success' }
  if (task.prCi === 'passing') return { label: 'CI passing', variant: 'success' }
  return { label: 'PR open', variant: 'secondary' }
}

type DeployedTask = {
  deployState: string
  deployReason?: string
}

type DeployBadgeResult = { label: string; variant: 'success' | 'warn' }

/** Whether a merged task's change is live, or why that is unknown; nothing when not merged. */
export function deployBadge(task: DeployedTask): DeployBadgeResult | undefined {
  switch (task.deployState) {
    case 'deployed':
      return { label: 'Deployed', variant: 'success' }
    case 'pending':
      return { label: 'Deploying…', variant: 'warn' }
    case 'unknown':
      return {
        label: task.deployReason ? `Unknown: ${task.deployReason}` : 'Unknown',
        variant: 'warn'
      }
    default:
      return undefined
  }
}

/** A reset time as "Fri 07/11/2026, 14:30" in the viewer's zone; "" for an empty or bad one. */
export function formatLimitTime(iso: string, timeZone?: string, locale?: string): string {
  const ms = Date.parse(iso)
  if (Number.isNaN(ms)) return ''
  const weekday = new Intl.DateTimeFormat(locale, { weekday: 'short', timeZone }).format(ms)
  const parts = new Intl.DateTimeFormat('en-GB', {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
    timeZone
  }).formatToParts(ms)
  const part = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((p) => p.type === type)?.value ?? ''
  return `${weekday} ${part('day')}/${part('month')}/${part('year')}, ${part('hour')}:${part('minute')}`
}

/**
 * The board notice while the Claude usage limit is still to lift ("Limited until Fri
 * 07/11/2026, 14:30"); "" when there is none or it has already lifted.
 */
export function limitNotice(
  until: string,
  now: number,
  timeZone?: string,
  locale?: string
): string {
  const ms = Date.parse(until)
  if (!until || Number.isNaN(ms) || ms <= now) return ''
  return `Limited until ${formatLimitTime(until, timeZone, locale)}`
}

/** Why a job stopped, when the Claude usage limit did it; "" otherwise. */
export function jobLimitNote(job: Pick<Job, 'limited' | 'limitResetsAt'>): string {
  if (!job.limited) return ''
  const when = formatLimitTime(job.limitResetsAt)
  return when ? `stopped by the Claude limit, resets ${when}` : 'stopped by the Claude limit'
}

/**
 * What ran a job, "OpenCode · vendor/model"; "" while the server didn't say. A job
 * that continued on the fallback adds what finished it: "Claude Code → OpenCode · m".
 */
export function jobRunner(
  job: Pick<Job, 'harness' | 'model' | 'finishedHarness' | 'finishedModel'>
): string {
  if (job.harness === Harness.UNSPECIFIED) return ''
  const named = (harness: Harness, model: string) => {
    const label = harnessLabel(harness)
    return model ? `${label} · ${model}` : label
  }
  const first = named(job.harness, job.model)
  if (job.finishedHarness === Harness.UNSPECIFIED) return first
  return `${first} → ${named(job.finishedHarness, job.finishedModel)}`
}

type WaitKindOption = { kind: WaitKind; slug: string; label: string }

/** `slug` names the kind in the board's URL. */
export const WAIT_KINDS: WaitKindOption[] = [
  { kind: WaitKind.TASKS, slug: 'tasks', label: 'Other tasks' },
  { kind: WaitKind.DEPLOY, slug: 'deploy', label: 'A deploy' },
  { kind: WaitKind.OWNER, slug: 'owner', label: 'You' }
]

/** Tasks waiting on one kind, in any column; none keeps them all. */
export function filterByWaitKind(tasks: Task[], kind: WaitKind): Task[] {
  if (kind === WaitKind.UNSPECIFIED) return tasks
  return tasks.filter((t) => t.wait?.kind === kind)
}

/** "12/12/2026" for a review time; "" for an empty or bad one. */
function reviewDate(iso: string): string {
  const ms = Date.parse(iso)
  if (Number.isNaN(ms)) return ''
  const d = new Date(ms)
  return `${String(d.getDate()).padStart(2, '0')}/${String(d.getMonth() + 1).padStart(2, '0')}/${d.getFullYear()}`
}

/**
 * What a task waits on, as a card chip: "T-935 · in progress" for tasks
 * (each with its status), "you: <reason> · review 12/12/2026" for the owner, "deploy: <reason>",
 * and the wait's own text for a pull request.
 */
export function waitChip(task: Task, all: Task[]): string {
  const wait = task.wait
  if (!wait) return ''
  let head: string
  if (wait.kind === WaitKind.TASKS) {
    head = wait.taskIds
      .map((id) => {
        const status = all.find((t) => t.id === id)?.status
        return status === undefined ? id : `${id} · ${statusLabel(status).toLowerCase()}`
      })
      .join(', ')
  } else if (wait.kind === WaitKind.PULL_REQUEST) {
    head = wait.text
  } else {
    head = `${wait.kind === WaitKind.OWNER ? 'you' : 'deploy'}: ${wait.text}`
  }
  const review = reviewDate(wait.reviewAt)
  return review ? `${head} · review ${review}` : head
}

/** The wait a dialog form describes; task ids are comma- or space-separated. */
export function waitParams(
  kind: WaitKind,
  taskIds: string,
  text: string,
  reviewAt: string
): WaitFields {
  return {
    kind,
    taskIds: kind === WaitKind.TASKS ? taskIds.split(/[\s,]+/).filter((i) => i !== '') : [],
    text: text.trim(),
    reviewAt: reviewAt === '' ? '' : new Date(`${reviewAt}T00:00:00`).toISOString()
  }
}
