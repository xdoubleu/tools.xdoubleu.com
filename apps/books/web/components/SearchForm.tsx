import { useEffect, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

interface SearchFormProps {
  /** The page that shows what is found. */
  action: string
  label: string
  query?: string
  autoFocus?: boolean
}

const targetOf = (action: string, query: string) => {
  const q = query.trim()
  return q ? `${action}?${new URLSearchParams({ q })}` : action
}

export function SearchForm({ action, label, query, autoFocus }: SearchFormProps) {
  const navigate = useNavigate()
  const [value, setValue] = useState(query ?? '')

  useEffect(() => {
    setValue(query ?? '')
  }, [query])

  useEffect(() => {
    const q = value.trim()
    if (q === (query ?? '')) return
    const timer = setTimeout(() => {
      void navigate(targetOf(action, q), { replace: true, preventScrollReset: true })
    }, 300)
    return () => clearTimeout(timer)
  }, [value, query, action, navigate])

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void navigate(targetOf(action, value), { preventScrollReset: true })
  }

  return (
    <form action={action} role="search" className="mb-6 flex gap-2" onSubmit={onSubmit}>
      <Input
        type="search"
        name="q"
        aria-label={label}
        placeholder={`${label}…`}
        value={value}
        onChange={(event) => setValue(event.target.value)}
        autoComplete="off"
        autoFocus={autoFocus}
      />
      <Button type="submit" variant="secondary">
        Search
      </Button>
    </form>
  )
}
