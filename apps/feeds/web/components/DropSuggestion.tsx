import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import type { Schemas } from '../lib/api.server'

type DropSuggestionProps = { drop: Schemas['SuggestedDrop'] }

/** Says why a feed may as well go. Deleting it is a button of the feed itself. */
export function DropSuggestion({ drop }: DropSuggestionProps) {
  const { feed, reason, failures, items, dismissed } = drop
  return (
    <Alert tone="warn">
      <p>
        {reason === 'failing'
          ? `Worth dropping: it failed ${failures} times in a row.`
          : `Worth dropping: you dismissed ${dismissed} of its ${items} recent items.`}
      </p>
      <KeepPlaceForm anchor={`feed-${feed}`} fields={{ id: feed }}>
        <Button type="submit" name="intent" value="keep" variant="link">
          Keep it
        </Button>
      </KeepPlaceForm>
    </Alert>
  )
}
