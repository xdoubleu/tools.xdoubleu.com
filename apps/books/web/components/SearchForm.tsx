import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

interface SearchFormProps {
  /** The page that shows what is found. */
  action: string
  label: string
  query?: string
  autoFocus?: boolean
}

export function SearchForm({ action, label, query, autoFocus }: SearchFormProps) {
  return (
    <form action={action} role="search" className="mb-6 flex gap-2">
      <Input
        type="search"
        name="q"
        aria-label={label}
        placeholder={`${label}…`}
        defaultValue={query}
        autoComplete="off"
        autoFocus={autoFocus}
      />
      <Button type="submit" variant="secondary">
        Search
      </Button>
    </form>
  )
}
