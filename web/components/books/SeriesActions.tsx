import { useState } from 'react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { FieldError } from '@/components/ui/field-error'
import { useSeriesActions, useSeriesList } from '@/hooks/useSeriesList'
import { SeriesState } from '@/lib/gen/books/v1/library_pb'
import { seriesStateLabel } from '@/lib/books/series'

/** Runs a series action, tracking its pending and failed state. */
function useAction() {
  const [pending, setPending] = useState(false)
  const [error, setError] = useState(false)
  const run = async (fn: () => Promise<unknown>) => {
    setPending(true)
    setError(false)
    try {
      await fn()
    } catch {
      setError(true)
    } finally {
      setPending(false)
    }
  }
  return { pending, error, run }
}

type SeriesActionsProps = { name: string }

/** The series page's state with Add, Drop, Not a series and Undo; books are never touched. */
export default function SeriesActions({ name }: SeriesActionsProps) {
  const { data } = useSeriesList()
  const actions = useSeriesActions()
  const { pending, error, run } = useAction()
  if (!data) return null

  const summary = data.find((s) => s.name === name)
  const state = summary?.state
  if (state === SeriesState.NOT_A_SERIES) {
    return (
      <div className="flex flex-wrap items-center gap-2" data-testid="series-actions">
        <Badge variant="secondary">Not treated as a series</Badge>
        <Button
          size="sm"
          variant="secondary"
          disabled={pending}
          onClick={() => run(() => actions.setNotASeries(name, false))}
        >
          {pending ? 'Restoring…' : 'Undo'}
        </Button>
        {error && <FieldError>Something went wrong. Try again.</FieldError>}
      </div>
    )
  }
  return (
    <div className="flex flex-wrap items-center gap-2" data-testid="series-actions">
      {state !== undefined && <Badge variant="secondary">{seriesStateLabel(state)}</Badge>}
      {state === undefined && (
        <Button size="sm" disabled={pending} onClick={() => run(() => actions.add(name))}>
          {pending ? 'Adding…' : 'Add series'}
        </Button>
      )}
      {state === SeriesState.DROPPED && (
        <Button
          size="sm"
          variant="secondary"
          disabled={pending}
          onClick={() => run(() => actions.undoDrop(name))}
        >
          {pending ? 'Restoring…' : 'Undo'}
        </Button>
      )}
      {state !== undefined && state !== SeriesState.DROPPED && (
        <Button
          size="sm"
          variant="secondary"
          disabled={pending}
          onClick={() => run(() => actions.drop(name))}
        >
          {pending ? 'Dropping…' : 'Drop series'}
        </Button>
      )}
      <Button
        size="sm"
        variant="secondary"
        disabled={pending}
        onClick={() => run(() => actions.setNotASeries(name, true))}
      >
        Not a reading series
      </Button>
      {error && <FieldError>Something went wrong. Try again.</FieldError>}
    </div>
  )
}

/** Adds a whole series to the backlog; hidden once the series is tracked. */
export function AddSeriesButton({ name }: SeriesActionsProps) {
  const { data } = useSeriesList()
  const actions = useSeriesActions()
  const { pending, error, run } = useAction()
  if (!name || !data || data.some((s) => s.name === name)) return null

  return (
    <span className="inline-flex items-center gap-2">
      <Button
        type="button"
        size="sm"
        variant="secondary"
        disabled={pending}
        onClick={() => run(() => actions.add(name))}
      >
        {pending ? 'Adding…' : 'Add series'}
      </Button>
      {error && <FieldError>Failed to add. Try again.</FieldError>}
    </span>
  )
}
