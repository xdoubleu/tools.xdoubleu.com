import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { TogglePill } from '@/components/ui/toggle-pill'
import type { Schemas } from '../lib/api.server'
import { FEEDBACK } from '../lib/format'

type PickProps = { pick: Schemas['Pick'] }

/** Says which pick a form is about, and brings the visitor back to it. */
const about = (id: string) => ({ anchor: `pick-${id}`, fields: { id } })

/** Logs a pick as read or watched in its own app, with a rating. */
function SeenForm({ pick }: PickProps) {
  const book = pick.domain === 'books'
  return (
    <details className="open:basis-full">
      <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm font-medium">
        {book ? 'Already read…' : 'Already seen…'}
      </summary>
      <KeepPlaceForm
        anchor={`pick-${pick.id}`}
        fields={{ id: pick.id, intent: 'seen' }}
        className="space-y-2"
      >
        <p className="text-sm text-muted">
          {`It goes to your ${book ? 'read shelf' : 'watched list'}, and the pick leaves this page.`}
        </p>
        {pick.domain === 'series' && <Checkbox name="longAgo" label="A while ago, not today" />}
        <div className="flex flex-wrap gap-2">
          {[1, 2, 3, 4, 5].map((stars) => (
            <Button
              key={stars}
              type="submit"
              name="rating"
              value={stars}
              variant="secondary"
              aria-label={`Rate ${pick.title} ${stars} star${stars > 1 ? 's' : ''}`}
            >
              {stars}
              <span aria-hidden className="ml-1 text-star">
                ★
              </span>
            </Button>
          ))}
          <Button type="submit" name="rating" value="0" variant="secondary">
            No rating
          </Button>
        </div>
      </KeepPlaceForm>
    </details>
  )
}

/** How a pick landed; pressing the current answer takes it away. */
function FeedbackForm({ pick }: PickProps) {
  return (
    <KeepPlaceForm {...about(pick.id)}>
      <div
        role="group"
        aria-label={`How did ${pick.title} land?`}
        className="flex flex-wrap items-center gap-2"
      >
        {FEEDBACK.map(({ value, label }) => (
          <TogglePill
            key={value}
            type="submit"
            name="feedback"
            value={value === pick.feedback ? 'none' : value}
            label={label}
            active={value === pick.feedback}
          />
        ))}
      </div>
    </KeepPlaceForm>
  )
}

/** Everything to do with a pick: say how it landed, save it, or send it to its own app. */
export function PickForms({ pick }: PickProps) {
  const { title, saved, accepted, canAccept, canMarkSeen } = pick
  return (
    <div className="mt-2 space-y-2">
      <FeedbackForm pick={pick} />
      <div className="flex flex-wrap items-center gap-2">
        <KeepPlaceForm {...about(pick.id)} className="flex flex-wrap items-center gap-2">
          <Button
            type="submit"
            name="intent"
            value={saved ? 'unsave' : 'save'}
            variant="secondary"
            aria-label={`${saved ? 'Unsave' : 'Save'} ${title}`}
          >
            {saved ? 'Unsave' : 'Save'}
          </Button>
          {accepted && <Badge variant="success">In your backlog</Badge>}
          {canAccept && !accepted && (
            <Button type="submit" name="intent" value="accept" variant="secondary">
              Add to backlog
            </Button>
          )}
        </KeepPlaceForm>
        {canMarkSeen && <SeenForm pick={pick} />}
      </div>
    </div>
  )
}
