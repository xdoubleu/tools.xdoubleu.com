import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import type { View } from '../lib/library'

type SearchFormProps = { view?: View }

/** Searches the library, on the shelf and in the play mode of the page. */
export function SearchForm({ view }: SearchFormProps) {
  return (
    <form action="/" role="search" className="flex gap-2">
      {view && view.shelf !== 'all' && (
        <Input type="hidden" name="shelf" value={view.shelf} readOnly />
      )}
      {view && view.mode !== 'all' && (
        <Input type="hidden" name="mode" value={view.mode} readOnly />
      )}
      <Input
        type="search"
        name="q"
        aria-label="Search games"
        placeholder="Search games…"
        defaultValue={view?.search}
      />
      <Button type="submit" variant="secondary">
        Search
      </Button>
    </form>
  )
}
