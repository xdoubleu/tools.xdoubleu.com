import { Tag as TagIcon } from 'lucide-react'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import { Link } from '@/components/ui/link'
import { SettingsSection } from '@/components/ui/settings-section'
import { EmptyState } from '@/components/ui/states'
import type { Schemas } from '../lib/api.server'
import { ConfirmDelete } from '@platform/components/ConfirmDelete'

type Tag = Schemas['Tag']

interface TagRowProps {
  kind: 'project' | 'label'
  tag: Tag
  /** What deleting it does to its tasks. */
  deleteNote: string
}

function TagRow({ kind, tag, deleteNote }: TagRowProps) {
  return (
    <GroupedListItem className="py-0">
      <Link
        href={`/${kind}/${tag.id}`}
        className="flex min-h-11 min-w-0 flex-1 items-center break-words font-medium"
      >
        {tag.name}
      </Link>
      {/* Opened, it takes a row of its own below the name. */}
      <details className="open:basis-full open:pb-2">
        <summary
          aria-label={`Edit ${tag.name}`}
          className="inline-flex min-h-11 cursor-pointer items-center px-3 text-sm text-muted"
        >
          Edit
        </summary>
        <form method="post" className="flex gap-2">
          <Input type="hidden" name="kind" value={kind} readOnly />
          <Input type="hidden" name="id" value={tag.id} readOnly />
          <Input type="hidden" name="color" value={tag.color} readOnly />
          <Input
            name="name"
            aria-label={`New name for ${tag.name}`}
            defaultValue={tag.name}
            maxLength={100}
            required
          />
          <Button type="submit" name="intent" value="rename" variant="secondary">
            Rename
          </Button>
        </form>
        {!tag.locked && (
          <ConfirmDelete what={kind} note={deleteNote} fields={{ kind, id: tag.id }} />
        )}
      </details>
    </GroupedListItem>
  )
}

interface TagSectionProps {
  kind: 'project' | 'label'
  title: string
  description: string
  tags: Tag[]
  deleteNote: string
  error?: string
}

/** The projects or the labels: add, open, rename and delete them. */
export function TagSection({ kind, title, description, tags, deleteNote, error }: TagSectionProps) {
  return (
    <SettingsSection title={title} description={description}>
      <form method="post" className="flex gap-2">
        <Input type="hidden" name="kind" value={kind} readOnly />
        <Input
          name="name"
          aria-label={`New ${kind}`}
          placeholder={`New ${kind}`}
          maxLength={100}
          autoComplete="off"
          required
        />
        <Button type="submit" name="intent" value="add">
          Add
        </Button>
      </form>
      {error && <Alert tone="danger">{error}</Alert>}
      {tags.length === 0 ? (
        <EmptyState icon={TagIcon} placement="inline">
          {`No ${kind}s yet.`}
        </EmptyState>
      ) : (
        <GroupedList aria-label={title}>
          {tags.map((tag) => (
            <TagRow key={tag.id} kind={kind} tag={tag} deleteNote={deleteNote} />
          ))}
        </GroupedList>
      )}
    </SettingsSection>
  )
}
