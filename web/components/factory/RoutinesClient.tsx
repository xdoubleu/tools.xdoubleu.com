import { useState } from 'react'
import { Code, ConnectError } from '@connectrpc/connect'
import type { Routine } from '@/lib/gen/factory/v1/factory_pb'
import {
  jobActive,
  jobStatusLabel,
  jobStatusVariant,
  ROUTINE_INTERVALS,
  repoLabel,
  reposOf,
  routineIntervalLabel
} from '@/lib/factory/board'
import { formatDateTime } from '@/lib/dates'
import { useFactoryActions, useFactoryRepos, useFactoryRoutines } from '@/hooks/useFactory'
import { useSearchParams } from '@/hooks/navigation'
import AppSections from '@/components/AppSections'
import FactoryConfigNav from '@/components/factory/FactoryConfigNav'
import { ConfirmDialog } from '@/components/ui/dialog'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { Select } from '@/components/ui/select'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'

type RoutineChange = { enabled?: boolean; intervalMinutes?: number }

/** The routines the server runs on a schedule: last run, status, and Run / Stop. */
export default function RoutinesClient() {
  const { data, error, isLoading } = useFactoryRoutines()
  const repos = reposOf(useFactoryRepos().data)
  // Starts from the board's ?repo=<id>, so the same repo stays in focus.
  const [repoFilter, setRepoFilter] = useState(useSearchParams().get('repo') ?? '')
  const { saveRoutine, runRoutine, stopRoutine, deleteRoutine } = useFactoryActions()
  const [failure, setFailure] = useState('')
  const [deleting, setDeleting] = useState<Routine | null>(null)

  const act = async (work: () => Promise<void>) => {
    setFailure('')
    try {
      await work()
    } catch (err) {
      const code = ConnectError.from(err).code
      setFailure(
        code === Code.PermissionDenied
          ? 'Only you, in the browser, can change or run a routine.'
          : code === Code.AlreadyExists
            ? 'That routine has nothing to stop, or already has a job queued or running.'
            : "Couldn't do that. Try again."
      )
    }
  }

  const save = (routine: Routine, change: RoutineChange) =>
    act(() =>
      saveRoutine({
        name: routine.name,
        repoId: routine.repoId,
        enabled: routine.enabled,
        intervalMinutes: routine.intervalMinutes,
        ...change
      })
    )

  const repoName = (id: string) => {
    const repo = repos.find((r) => r.id === id)
    return repo ? repoLabel(repo) : id
  }
  const routines = (data?.routines ?? []).filter(
    (r) => repoFilter === '' || r.repoId === repoFilter
  )
  // A routine exists once per repo, so the list is grouped under its repos.
  const grouped = repos.length > 1
  const groups = [...new Set(routines.map((r) => r.repoId))].map((repoId) => ({
    repoId,
    label: repoName(repoId),
    routines: routines.filter((r) => r.repoId === repoId)
  }))

  return (
    <PageContainer size="narrow">
      <PageHeader title="Routines" />
      <AppSections app="factory" />
      <FactoryConfigNav />
      {failure && (
        <Alert tone="danger" className="mb-4">
          {failure}
        </Alert>
      )}
      {error && !data && <ErrorState what="routines" />}
      {isLoading && !data && <LoadingState label="routines" />}
      {repos.length > 1 && (
        <Select
          aria-label="Repo"
          value={repoFilter}
          onChange={(e) => setRepoFilter(e.target.value)}
          className="mb-4 w-full sm:w-auto"
        >
          <option value="">All repos</option>
          {repos.map((r) => (
            <option key={r.id} value={r.id}>
              {repoLabel(r)}
            </option>
          ))}
        </Select>
      )}
      {data && routines.length === 0 && <EmptyState>No routines yet.</EmptyState>}
      {groups.map((group) => (
        <section key={group.repoId} className="mb-6">
          {grouped && (
            <SectionHeading level="eyebrow" as="h2" className="mb-2">
              {group.label}
            </SectionHeading>
          )}
          <GroupedList aria-label={grouped ? `Routines of ${group.label}` : 'Routines'}>
            {group.routines.map((routine) => {
              const name = grouped ? `${routine.name} in ${group.label}` : routine.name
              return (
                <GroupedListItem key={routine.name}>
                  <div className="min-w-0 flex-1">
                    <p className="break-words font-medium">{routine.name}</p>
                    <p className="text-xs text-muted">
                      {routine.lastJob
                        ? `Last run ${formatDateTime(routine.lastJob.createdAt)}`
                        : 'Never run'}
                    </p>
                  </div>
                  {routine.lastJob && (
                    <Badge variant={jobStatusVariant(routine.lastJob.status)}>
                      {jobStatusLabel(routine.lastJob.status)}
                    </Badge>
                  )}
                  <Select
                    aria-label={`Schedule of ${name}`}
                    value={routine.intervalMinutes}
                    onChange={(e) =>
                      void save(routine, { intervalMinutes: Number(e.target.value) })
                    }
                  >
                    {!ROUTINE_INTERVALS.some((i) => i.minutes === routine.intervalMinutes) && (
                      <option value={routine.intervalMinutes}>
                        {routineIntervalLabel(routine.intervalMinutes)}
                      </option>
                    )}
                    {ROUTINE_INTERVALS.map((i) => (
                      <option key={i.minutes} value={i.minutes}>
                        {i.label}
                      </option>
                    ))}
                  </Select>
                  <Button
                    variant="secondary"
                    aria-label={`${routine.enabled ? 'Disable' : 'Enable'} ${name}`}
                    onClick={() => void save(routine, { enabled: !routine.enabled })}
                  >
                    {routine.enabled ? 'Disable' : 'Enable'}
                  </Button>
                  {jobActive(routine.lastJob) ? (
                    <Button
                      variant="destructive"
                      aria-label={`Stop ${name}`}
                      onClick={() => void act(() => stopRoutine(routine.repoId, routine.name))}
                    >
                      Stop
                    </Button>
                  ) : (
                    <Button
                      aria-label={`Run ${name}`}
                      onClick={() => void act(() => runRoutine(routine.repoId, routine.name))}
                    >
                      Run
                    </Button>
                  )}
                  <Button
                    variant="secondary"
                    aria-label={`Delete ${name}`}
                    onClick={() => setDeleting(routine)}
                  >
                    Delete
                  </Button>
                </GroupedListItem>
              )
            })}
          </GroupedList>
        </section>
      ))}
      {deleting && (
        <ConfirmDialog
          open
          onOpenChange={() => setDeleting(null)}
          title={`Delete ${deleting.name}?`}
          description="Its schedule and any queued or running job are removed. Past jobs stay on the board."
          confirmLabel="Delete routine"
          destructive
          onConfirm={() => {
            setDeleting(null)
            void act(() => deleteRoutine(deleting.repoId, deleting.name))
          }}
        />
      )}
    </PageContainer>
  )
}
