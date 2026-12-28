import type { LucideIcon } from 'lucide-react'
import { ConfirmDelete } from '@platform/components/ConfirmDelete'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import { SettingsSection } from '@/components/ui/settings-section'
import { EmptyState } from '@/components/ui/states'
import type { Schemas } from '../lib/api.server'
import type { NamedKind } from '../lib/named.server'

interface NamedSectionProps {
  kind: NamedKind
  title: string
  description: string
  icon: LucideIcon
  list: Schemas['Named'][]
  /** What deleting one does. */
  deleteNote: string
  /** The page of one, if it has any. */
  hrefOf?: (id: string) => string
  error?: string
}

interface NamedRowProps extends Pick<NamedSectionProps, 'kind' | 'deleteNote' | 'hrefOf'> {
  one: Schemas['Named']
}

function NamedRow({ kind, one, deleteNote, hrefOf }: NamedRowProps) {
  const fields = { kind, id: one.id }
  return (
    <GroupedListItem className="py-0">
      {hrefOf ? (
        <a
          href={hrefOf(one.id)}
          className="flex min-h-11 min-w-0 flex-1 items-center break-words font-medium"
        >
          {one.name}
        </a>
      ) : (
        <span className="min-w-0 flex-1 break-words font-medium">{one.name}</span>
      )}
      {/* Opened, it takes a row of its own below the name. */}
      <details className="open:basis-full open:pb-2">
        <summary
          aria-label={`Edit ${one.name}`}
          className="inline-flex min-h-11 cursor-pointer items-center px-3 text-sm text-muted"
        >
          Edit
        </summary>
        <form method="post" className="flex gap-2">
          {Object.entries(fields).map(([name, value]) => (
            <Input key={name} type="hidden" name={name} value={value} readOnly />
          ))}
          <Input
            name="name"
            aria-label={`New name for ${one.name}`}
            defaultValue={one.name}
            maxLength={200}
            required
          />
          <Button type="submit" name="intent" value="rename" variant="secondary">
            Rename
          </Button>
        </form>
        <ConfirmDelete what={kind} note={deleteNote} fields={fields} />
      </details>
    </GroupedListItem>
  )
}

/** The categories or the stores: add, rename and delete them. */
export function NamedSection({
  kind,
  title,
  description,
  icon,
  list,
  error,
  ...row
}: NamedSectionProps) {
  return (
    <SettingsSection title={title} description={description}>
      <form method="post" className="flex gap-2">
        <Input type="hidden" name="kind" value={kind} readOnly />
        <Input
          name="name"
          aria-label={`New ${kind}`}
          placeholder={`New ${kind}`}
          maxLength={200}
          autoComplete="off"
          required
        />
        <Button type="submit" name="intent" value="add">
          Add
        </Button>
      </form>
      {error && <Alert tone="danger">{error}</Alert>}
      {list.length === 0 ? (
        <EmptyState icon={icon} placement="inline">
          Nothing here yet.
        </EmptyState>
      ) : (
        <GroupedList aria-label={title}>
          {list.map((one) => (
            <NamedRow key={one.id} kind={kind} one={one} {...row} />
          ))}
        </GroupedList>
      )}
    </SettingsSection>
  )
}
