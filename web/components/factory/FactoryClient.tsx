import AppSections from '@/components/AppSections'
import { useEffect, useRef, useState, type DragEvent } from 'react'
import { usePathname, useRouter, useSearchParams } from '@/hooks/navigation'
import {
  activeRunner,
  awaitingPickupApproval,
  canCloseEpic,
  distinctLabels,
  epicName,
  epicParent,
  epicProgress,
  filterByLabels,
  filterByQuery,
  filterByRepo,
  filterByWaitKind,
  groupByStatus,
  isEpicLabel,
  isProductLabel,
  isTypeLabel,
  limitNotice,
  PRODUCT_LABELS,
  TYPE_LABELS,
  repoLabel,
  reposOf,
  runnersOf,
  runnerJobsOff,
  runnerState,
  TASK_DATA_TYPE,
  toggleLabel,
  WAIT_KINDS,
  waitChip,
  withGroupLabel
} from '@/lib/factory/board'
import {
  useFactoryActions,
  useFactoryRepos,
  useFactoryRunners,
  useFactoryTasks
} from '@/hooks/useFactory'
import { TaskStatus, WaitKind, type Task } from '@/lib/gen/factory/v1/factory_pb'
import LocalGitHubApp from '@/components/factory/LocalGitHubApp'
import TaskCard from '@/components/factory/TaskCard'
import TaskDetail from '@/components/factory/TaskDetail'
import TaskDialog from '@/components/factory/TaskDialog'
import { Code, ConnectError } from '@connectrpc/connect'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import { TogglePill } from '@/components/ui/toggle-pill'
import { Toolbar } from '@/components/ui/toolbar'
import { cn } from '@/lib/cn'

const LIMIT_TICK_MS = 30_000
const REPO_PARAM = 'repo'
const LABEL_PARAM = 'label'
const QUERY_PARAM = 'q'
const SEARCH_DEBOUNCE_MS = 300
const WAIT_PARAM = 'wait'

/** The task board, shared by the hosted app and the embedded Wardkeep one (`showSections` is off there: its sibling pages are hosted only). Collapsible sections per state on a phone, columns side by side on a wide screen. */
const HANDLERS: Record<string, string> = {
  fix_job: 'a fix job is queued or running',
  task_job: "the task's job is running",
  routine_off: 'the repair routine is off'
}

function handlerText(handler: string): string {
  return HANDLERS[handler] ?? 'nothing is handling it yet'
}

export default function FactoryClient({ showSections = true }: { showSections?: boolean }) {
  const { data, error, isLoading } = useFactoryTasks()
  const repos = reposOf(useFactoryRepos().data)
  const activeRunnerNow = activeRunner(runnersOf(useFactoryRunners().data))
  const runner = runnerState(activeRunnerNow, Date.now())
  const jobsOff = runnerJobsOff(activeRunnerNow)
  const searchParams = useSearchParams()
  const router = useRouter()
  const pathname = usePathname()
  // The filter lives in the URL (?repo=<id>&label=a&label=b), so a refresh or a shared link keeps it.
  const [repoFilter, setRepoFilter] = useState(searchParams.get('repo') ?? '')
  const [labelFilter, setLabelFilter] = useState(searchParams.getAll(LABEL_PARAM))
  // The box shows what is typed; the board and the URL follow after a pause.
  const [search, setSearch] = useState(searchParams.get(QUERY_PARAM) ?? '')
  const [query, setQuery] = useState(search)
  const [waitFilter, setWaitFilter] = useState<WaitKind>(
    WAIT_KINDS.find((k) => k.slug === searchParams.get(WAIT_PARAM))?.kind ?? WaitKind.UNSPECIFIED
  )
  // A link such as /factory?task=<id> (from a Slack message) opens that task.
  const [openId, setOpenId] = useState<string | null>(searchParams.get('task'))
  const [creating, setCreating] = useState(false)
  const [settingsOpen, setSettingsOpen] = useState(false)
  const { setPickupPaused, move } = useFactoryActions()
  const [pickupError, setPickupError] = useState('')
  const [moveError, setMoveError] = useState('')
  const [showDone, setShowDone] = useState(false)
  // Phones keep the selects behind one Filters button; from sm they sit inline.
  const [filtersOpen, setFiltersOpen] = useState(false)
  const [draggingId, setDraggingId] = useState<string | null>(null)
  const [dragOverStatus, setDragOverStatus] = useState<number | null>(null)
  // Phone sections: a state the user hasn't toggled is open only when it has tasks.
  const [sectionOpen, setSectionOpen] = useState<Record<number, boolean>>({})
  const isOpen = (column: { status: number; tasks: unknown[] }) =>
    sectionOpen[column.status] ?? column.tasks.length > 0
  const paused = data?.pickupPaused === true
  const lingering = data?.lingeringPullRequests ?? 0
  const lingeringPulls = data?.lingeringPulls ?? []
  // Ticks, so the notice goes away by itself when the limit lifts.
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), LIMIT_TICK_MS)
    return () => clearInterval(id)
  }, [])
  const limit = limitNotice(data?.claudeLimitedUntil ?? '', now)

  // Latest values for the debounced callback below.
  const latest = useRef({ searchParams })
  latest.current = { searchParams }

  useEffect(() => {
    const id = setTimeout(() => {
      const text = search.trim()
      setQuery(text)
      const next = new URLSearchParams(latest.current.searchParams)
      if (text === '') next.delete(QUERY_PARAM)
      else next.set(QUERY_PARAM, text)
      if (next.toString() !== latest.current.searchParams.toString()) {
        const url = next.toString()
        router.replace(url === '' ? pathname : `${pathname}?${url}`)
      }
    }, SEARCH_DEBOUNCE_MS)
    return () => clearTimeout(id)
  }, [search])

  const applyFilter = (repo: string, labels: string[]) => {
    setRepoFilter(repo)
    setLabelFilter(labels)
    const next = new URLSearchParams(searchParams)
    next.delete(REPO_PARAM)
    next.delete(LABEL_PARAM)
    if (repo !== '') next.set(REPO_PARAM, repo)
    labels.forEach((l) => next.append(LABEL_PARAM, l))
    const query = next.toString()
    router.replace(query === '' ? pathname : `${pathname}?${query}`)
  }

  const applyWaitFilter = (kind: WaitKind) => {
    setWaitFilter(kind)
    const next = new URLSearchParams(searchParams)
    next.delete(WAIT_PARAM)
    const slug = WAIT_KINDS.find((k) => k.kind === kind)?.slug
    if (slug) next.set(WAIT_PARAM, slug)
    const query = next.toString()
    router.replace(query === '' ? pathname : `${pathname}?${query}`)
  }

  const togglePickup = async () => {
    setPickupError('')
    try {
      await setPickupPaused(!paused)
    } catch (err) {
      setPickupError(
        err instanceof Error ? err.message : 'Couldn\u2019t change auto pickup. Try again.'
      )
    }
  }

  const filtered = data
    ? filterByQuery(
        filterByWaitKind(
          filterByLabels(filterByRepo(data.tasks, repoFilter), labelFilter),
          waitFilter
        ),
        query
      )
    : []
  const lower = (l: string) => l.trim().toLowerCase()
  const picked = (inGroup: (l: string) => boolean) => labelFilter.find(inGroup) ?? ''
  const isOther = (l: string) => !isProductLabel(l) && !isEpicLabel(l) && !isTypeLabel(l)
  const allTasks = data?.tasks ?? []
  const allLabels = distinctLabels(allTasks)
  // An epic drops out of the select unless Done is shown once every task in it is
  // Done. A stale or selected epic from the URL stays selectable, so the select
  // never shows a blank.
  const isClosedEpic = (l: string) =>
    filterByLabels(allTasks, [l]).every((t) => t.status === TaskStatus.DONE)
  // Only the picked product's epics are offered.
  const productTasks = filterByLabels(allTasks, labelFilter.filter(isProductLabel))
  const epics = [
    ...new Set([
      ...distinctLabels(productTasks).filter(
        (l) => isEpicLabel(l) && (showDone || !isClosedEpic(l))
      ),
      ...labelFilter.filter(isEpicLabel)
    ])
  ].sort()
  // Tasks the board would show with `label` picked in its group, other filters kept.
  const countWith = (inGroup: (l: string) => boolean, label: string) =>
    filterByLabels(
      filterByRepo(allTasks, repoFilter),
      withGroupLabel(labelFilter, inGroup, label)
    ).filter((t) => showDone || t.status !== TaskStatus.DONE).length
  const addable = allLabels.filter(
    (l) => isOther(l) && !labelFilter.some((f) => lower(f) === lower(l))
  )

  const activeFilters =
    labelFilter.filter((l) => !isOther(l)).length +
    (repoFilter === '' ? 0 : 1) +
    (waitFilter === WaitKind.UNSPECIFIED ? 0 : 1)
  const epicLabel = picked(isEpicLabel)
  const parent = epicLabel === '' ? undefined : epicParent(epicLabel, allTasks)
  const progress = epicLabel === '' ? undefined : epicProgress(epicLabel, allTasks)

  const closeEpic = async (task: Task) => {
    setMoveError('')
    try {
      await move(task.id, TaskStatus.DONE)
    } catch {
      setMoveError('Couldn\u2019t close the epic. Try again.')
    }
  }

  const dropTask = async (task: Task, status: number) => {
    setMoveError('')
    if (task.status === status) return
    try {
      await move(task.id, status)
    } catch (err) {
      setMoveError(
        ConnectError.from(err).code === Code.PermissionDenied
          ? 'Only you, in the browser, can mark a task Ready.'
          : 'Couldn\u2019t move the task. Try again.'
      )
    }
  }

  const onDrop = (status: number) => (event: DragEvent<HTMLElement>) => {
    event.preventDefault()
    setDragOverStatus(null)
    const id = event.dataTransfer.getData(TASK_DATA_TYPE)
    const task = data?.tasks.find((t) => t.id === id)
    setDraggingId(null)
    if (task) void dropTask(task, status)
  }

  return (
    <PageContainer size="wide" className="flex h-dvh flex-col lg:h-[calc(100dvh-9rem)]">
      <PageHeader
        title="Factory"
        actions={
          <>
            {!showSections && (
              <Button variant="ghost" onClick={() => setSettingsOpen(true)}>
                Settings
              </Button>
            )}
            <Button onClick={() => setCreating(true)}>New task</Button>
          </>
        }
      />
      {showSections && <AppSections app="factory" />}
      <div className="mb-2 flex flex-wrap items-center gap-x-4 gap-y-2 text-sm text-muted sm:mb-4">
        <span className="flex items-center gap-2">
          Runner <Badge variant={runner.online ? 'success' : 'secondary'}>{runner.label}</Badge>
        </span>
        {jobsOff && (
          <span className="flex items-center gap-2" data-testid="runner-jobs-off">
            Jobs <Badge variant="warn">Off</Badge> {jobsOff}
          </span>
        )}
        {limit && (
          <span className="flex items-center gap-2">
            Claude <Badge variant="warn">{limit}</Badge>
          </span>
        )}
        {data && repos.some((r) => r.autoPickup) && (
          <span className="flex items-center gap-2">
            Auto pickup{' '}
            <Badge variant={paused ? 'warn' : 'success'}>{paused ? 'Paused' : 'On'}</Badge>
            <Button variant="secondary" size="sm" onClick={() => void togglePickup()}>
              {paused ? 'Resume' : 'Pause'}
            </Button>
          </span>
        )}
      </div>
      {data?.queueStalled && (
        <Alert tone="warn" className="mb-4">
          Work is waiting but nothing is running. Check the runner.
        </Alert>
      )}
      {lingering > 0 && (
        <Alert tone="warn" className="mb-4">
          <p>
            Paused: {lingering} lingering {lingering === 1 ? 'PR' : 'PRs'}
          </p>
          {lingeringPulls.length > 0 && (
            <ul className="mt-1 list-disc pl-5">
              {lingeringPulls.map((p) => (
                <li key={p.url}>
                  <a href={p.url} target="_blank" rel="noreferrer" className="underline">
                    #{p.number}
                  </a>{' '}
                  {p.reason === 'conflicting' ? 'conflicts' : 'fails checks'}:{' '}
                  {handlerText(p.handler)}
                </li>
              ))}
            </ul>
          )}
        </Alert>
      )}
      {pickupError && (
        <Alert tone="danger" className="mb-4">
          {pickupError}
        </Alert>
      )}
      <Toolbar
        aria-label="Filter tasks"
        search={
          <Input
            type="search"
            aria-label="Search tasks"
            placeholder="Search tasks…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        }
      >
        <Button
          variant="secondary"
          aria-expanded={filtersOpen}
          aria-controls="factory-filters"
          className="sm:hidden"
          onClick={() => setFiltersOpen(!filtersOpen)}
        >
          {activeFilters > 0 ? `Filters (${activeFilters})` : 'Filters'}
        </Button>
        <div
          id="factory-filters"
          className={cn(
            'grid-cols-1 gap-2 min-[480px]:grid-cols-2 sm:contents',
            filtersOpen ? 'order-last grid basis-full' : 'hidden'
          )}
        >
          <Select
            aria-label="Product"
            value={picked(isProductLabel)}
            onChange={(e) =>
              applyFilter(repoFilter, withGroupLabel(labelFilter, isProductLabel, e.target.value))
            }
            className="w-full sm:w-auto"
          >
            <option value="">All products</option>
            {PRODUCT_LABELS.map((p) => (
              <option key={p} value={p}>
                {p} ({countWith(isProductLabel, p)})
              </option>
            ))}
          </Select>
          <Select
            aria-label="Type"
            value={picked(isTypeLabel)}
            onChange={(e) =>
              applyFilter(repoFilter, withGroupLabel(labelFilter, isTypeLabel, e.target.value))
            }
            className="w-full sm:w-auto"
          >
            <option value="">All types</option>
            {TYPE_LABELS.map((t) => (
              <option key={t} value={t}>
                {t} ({countWith(isTypeLabel, t)})
              </option>
            ))}
          </Select>
          <Select
            aria-label="Waiting on"
            value={waitFilter}
            onChange={(e) => applyWaitFilter(Number(e.target.value))}
            className="w-full sm:w-auto"
          >
            <option value={WaitKind.UNSPECIFIED}>Any wait</option>
            {WAIT_KINDS.map((k) => (
              <option key={k.kind} value={k.kind}>
                Waiting on {k.label.toLowerCase()}
              </option>
            ))}
          </Select>
          {repos.length > 1 && (
            <Select
              aria-label="Repo"
              value={repoFilter}
              onChange={(e) => applyFilter(e.target.value, labelFilter)}
              className="w-full sm:w-auto"
            >
              <option value="">All repos</option>
              {repos.map((r) => (
                <option key={r.id} value={r.id}>
                  {repoLabel(r)}
                </option>
              ))}
            </Select>
          )}
          {epics.length > 0 && (
            <Select
              aria-label="Epic"
              value={picked(isEpicLabel)}
              onChange={(e) =>
                applyFilter(repoFilter, withGroupLabel(labelFilter, isEpicLabel, e.target.value))
              }
              className="w-full sm:w-auto"
            >
              <option value="">All epics</option>
              {epics.map((l) => (
                <option key={l} value={l}>
                  {epicName(l)} ({countWith(isEpicLabel, l)})
                </option>
              ))}
            </Select>
          )}
          {addable.length > 0 && (
            <Select
              aria-label="Add label filter"
              value=""
              onChange={(e) =>
                e.target.value !== '' &&
                applyFilter(repoFilter, toggleLabel(labelFilter, e.target.value, true))
              }
              className="w-full sm:w-auto"
            >
              <option value="">Add label…</option>
              {addable.map((l) => (
                <option key={l} value={l}>
                  {l}
                </option>
              ))}
            </Select>
          )}
        </div>
        <TogglePill
          active={showDone}
          label={`Done ${allTasks.filter((t) => t.status === TaskStatus.DONE).length}`}
          aria-label="Show done tasks"
          onClick={() => setShowDone(!showDone)}
        />
        {parent && (
          <Button
            variant="secondary"
            size="sm"
            className="max-w-full truncate"
            onClick={() => setOpenId(parent.id)}
          >
            Epic: {epicName(epicLabel)}
          </Button>
        )}
        {progress && progress.total > 0 && (
          <span className="flex items-center gap-2 text-sm text-muted">
            {progress.done} of {progress.total} done
            {parent && canCloseEpic(parent, allTasks, epicLabel) && (
              <Button size="sm" onClick={() => void closeEpic(parent)}>
                Close epic
              </Button>
            )}
          </span>
        )}
        {labelFilter.filter(isOther).map((l) => (
          <TogglePill
            key={l}
            active
            className="max-w-full truncate"
            label={`${l} ×`}
            aria-label={`Remove label filter ${l}`}
            onClick={() => applyFilter(repoFilter, toggleLabel(labelFilter, l, false))}
          />
        ))}
      </Toolbar>
      {moveError && (
        <Alert tone="danger" className="mb-4">
          {moveError}
        </Alert>
      )}
      {error && !data && <ErrorState what="the board" />}
      {isLoading && !data && <LoadingState label="board" />}
      {data && (
        <div
          className={cn(
            'grid min-h-0 flex-1 auto-rows-min grid-cols-1 gap-3 overflow-y-auto md:auto-rows-auto md:grid-cols-3 lg:grid-cols-5 md:overflow-visible',
            showDone ? 'xl:grid-cols-8' : 'xl:grid-cols-7'
          )}
        >
          {groupByStatus(filtered, showDone).map((column) => (
            <section
              key={column.status}
              aria-label={column.label}
              className={cn(
                'flex min-w-0 flex-col space-y-2 rounded-2xl md:min-h-0',
                dragOverStatus === column.status && 'ring-2 ring-accent/60'
              )}
              onDragOver={(e) => {
                e.preventDefault()
                setDragOverStatus(column.status)
              }}
              onDragLeave={() => setDragOverStatus(null)}
              onDrop={onDrop(column.status)}
            >
              <SectionHeading level="eyebrow" as="h2">
                <Button
                  type="button"
                  variant="ghost"
                  aria-expanded={isOpen(column)}
                  onClick={() =>
                    setSectionOpen({ ...sectionOpen, [column.status]: !isOpen(column) })
                  }
                  className="h-auto min-h-11 w-full justify-start gap-2 px-0 text-left md:pointer-events-none md:min-h-0"
                >
                  <span aria-hidden className={cn('md:hidden', isOpen(column) && 'rotate-90')}>
                    ▸
                  </span>
                  {column.label} <span className="font-normal">{column.tasks.length}</span>
                </Button>
              </SectionHeading>
              <div
                className={cn(
                  'space-y-2 md:block md:min-h-0 md:flex-1 md:overflow-y-auto',
                  !isOpen(column) && 'hidden'
                )}
              >
                {column.tasks.length === 0 ? (
                  <EmptyState placement="inline">Nothing here.</EmptyState>
                ) : (
                  column.tasks.map((task) => (
                    <TaskCard
                      key={task.id}
                      task={task}
                      repo={repos.length > 1 ? repos.find((r) => r.id === task.repoId) : undefined}
                      awaitingApproval={awaitingPickupApproval(task, repos)}
                      waitLabel={waitChip(task, allTasks)}
                      dragging={draggingId === task.id}
                      onOpen={setOpenId}
                      onDragStart={(e, t) => {
                        e.dataTransfer.setData(TASK_DATA_TYPE, t.id)
                        e.dataTransfer.effectAllowed = 'move'
                        setDraggingId(t.id)
                      }}
                      onDragEnd={() => {
                        setDraggingId(null)
                        setDragOverStatus(null)
                      }}
                    />
                  ))
                )}
              </div>
            </section>
          ))}
        </div>
      )}
      {settingsOpen && <LocalGitHubApp onClose={() => setSettingsOpen(false)} />}
      {openId && <TaskDetail id={openId} onClose={() => setOpenId(null)} />}
      {creating && (
        <TaskDialog
          defaultRepoId={repoFilter}
          onClose={() => setCreating(false)}
          onSaved={setOpenId}
        />
      )}
    </PageContainer>
  )
}
