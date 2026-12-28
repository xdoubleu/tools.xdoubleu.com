import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { listHref } from '@/lib/listScope'
import type { Schemas } from '../lib/api.server'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'

type TitleFormsProps = { title: Schemas['Detail']; shared: boolean; copied: boolean }

/** Puts a title on the other list too, or takes it off this one. */
export function TitleForms({ title, shared, copied }: TitleFormsProps) {
  const other = shared ? 'my' : 'family'
  const { type, tmdbId, status: was } = title
  return (
    <section id="copy" className="scroll-mt-4 space-y-2">
      {copied ? (
        <Alert tone="success">
          {'Added to '}
          <a href={listHref('/', !shared)} className="underline">{`${other} list`}</a>.
        </Alert>
      ) : (
        <KeepPlaceForm anchor="copy" fields={{ type, tmdbId, was }}>
          <Button type="submit" name="intent" value="copy" variant="secondary">
            {`Add to ${other} list`}
          </Button>
        </KeepPlaceForm>
      )}
      <details>
        <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm font-medium text-danger">
          Remove from backlog…
        </summary>
        <form method="post" className="space-y-2">
          <p className="text-sm text-muted">Its status and watch dates are deleted.</p>
          <Button type="submit" name="intent" value="delete" variant="destructive">
            Remove
          </Button>
        </form>
      </details>
    </section>
  )
}
