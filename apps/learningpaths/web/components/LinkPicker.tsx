import { BookOpen, Newspaper } from 'lucide-react'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import type { Schemas } from '../lib/api.server'
import type { Finding } from '../lib/editor.server'
import type { Kind, Target } from '../lib/edits'

/** A button that changes the form and lands the page on the row it is about. */
export interface EditButtonProps {
  intent: string
  at: string
  label: string
  /** Names the button when its label alone doesn't say which row. */
  name?: string
}

export function EditButton({ intent, at, label, name }: EditButtonProps) {
  return (
    <Button
      type="submit"
      name="intent"
      value={intent}
      formAction={`#${at}`}
      formNoValidate
      variant="ghost"
      aria-label={name}
    >
      {label}
    </Button>
  )
}

const WORDS = {
  book: { search: 'Search your library', none: 'No book found.' },
  feed: { search: 'Search your feed items', none: 'No feed item found.' }
}

type ResultsProps = { found: Schemas['Choice'][]; at: Target; none: string }

function Results({ found, at, none }: ResultsProps) {
  if (!found.length) return <p className="text-sm text-muted">{none}</p>
  return (
    <ul className="space-y-1">
      {found.map(({ id, title }) => (
        <li key={id}>
          <Input type="hidden" name={`hit.${id}`} value={title} readOnly />
          <Button
            type="submit"
            name="intent"
            value={`pick:${id}`}
            formAction={`#${at}`}
            formNoValidate
            variant="secondary"
            className="h-auto min-h-11 w-full justify-start whitespace-normal py-2 text-left"
          >
            {title}
          </Button>
        </li>
      ))}
    </ul>
  )
}

type SearchProps = { finding: Finding }

/** The search for something to link to one row. */
function Search({ finding }: SearchProps) {
  const { kind, target, query, found, failed } = finding
  const words = WORDS[kind]
  return (
    <div className="w-full space-y-2">
      <Input type="hidden" name="finding" value={`${kind}:${target}`} readOnly />
      <div className="flex flex-wrap gap-2">
        <Input
          type="search"
          name="query"
          aria-label={words.search}
          placeholder={`${words.search}…`}
          defaultValue={query}
          maxLength={200}
          autoFocus
          className="min-w-0 flex-1"
        />
        <EditButton intent="search" at={target} label="Search" />
        <EditButton intent="close" at={target} label="Cancel" />
      </div>
      {failed && <Alert tone="danger">The search failed. Try again.</Alert>}
      {found && <Results found={found} at={target} none={words.none} />}
    </div>
  )
}

type Linked = { kind: Kind; title: string }

export interface LinkPickerProps {
  target: Target
  /** The title of what is linked, or nothing. */
  linked: Linked | undefined
  /** What can be linked to this row. */
  kinds: Kind[]
  finding?: Finding
  /** The row, for the names of its buttons. */
  row: string
}

/** What a row links to, or the way to link it. */
export function LinkPicker({ target, linked, kinds, finding, row }: LinkPickerProps) {
  if (linked) {
    const Icon = linked.kind === 'book' ? BookOpen : Newspaper
    return (
      <div className="flex flex-wrap items-center gap-2">
        <Badge className="max-w-full gap-1.5 break-words">
          <Icon aria-hidden className="size-3 shrink-0" />
          {linked.title}
        </Badge>
        <EditButton intent={`unlink:${target}`} at={target} label="Unlink" name={`Unlink ${row}`} />
      </div>
    )
  }
  if (finding?.target === target) return <Search finding={finding} />
  return kinds.map((kind) => (
    <EditButton
      key={kind}
      intent={`find:${kind}:${target}`}
      at={target}
      label={kind === 'book' ? 'Link a book' : 'Link a feed item'}
      name={`Link a ${kind === 'book' ? 'book' : 'feed item'} to ${row}`}
    />
  ))
}
