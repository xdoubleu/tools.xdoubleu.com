import { Button } from '@/components/ui/button'
import { TogglePill } from '@/components/ui/toggle-pill'
import type { Schemas } from '../lib/api.server'
import { STATUSES, STATUS_LABELS, type Status } from '../lib/format'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'

type StatusPillProps = { value: Status; active: boolean }

function StatusPill({ value, active }: StatusPillProps) {
  return (
    <TogglePill
      type="submit"
      name="status"
      value={value}
      label={STATUS_LABELS[value]}
      active={active}
      className="text-fg"
    />
  )
}

type StatusFormProps = { title: Schemas['Detail'] }

/**
 * The status of a title. Marking a series with several seasons watched asks when, so an
 * old binge doesn't get today's date.
 */
export function StatusForm({ title }: StatusFormProps) {
  const asks = title.seasons.filter(({ number, aired }) => number > 0 && aired).length > 1
  const pillOf = (value: Status) => (
    <StatusPill key={value} value={value} active={title.status === value} />
  )
  return (
    <KeepPlaceForm anchor="" fields={{ intent: 'status' }}>
      <div role="group" aria-label="Status" className="flex flex-wrap items-start gap-2">
        {STATUSES.filter((value) => value !== 'watched' || !asks || title.status === value).map(
          pillOf
        )}
        {asks && title.status !== 'watched' && (
          <details className="open:basis-full">
            <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm font-medium sm:min-h-9">
              Watched…
            </summary>
            <p className="mb-2 text-sm text-muted">
              When did you watch it? Every season that is out gets this date.
            </p>
            <div className="flex flex-wrap gap-2">
              <Button type="submit" name="status" value="long-ago" variant="secondary">
                A while ago
              </Button>
              <Button type="submit" name="status" value="watched" variant="secondary">
                Today
              </Button>
            </div>
          </details>
        )}
      </div>
    </KeepPlaceForm>
  )
}
