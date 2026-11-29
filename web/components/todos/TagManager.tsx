import { useState, type FormEvent } from 'react'
import { Tag } from 'lucide-react'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/dialog'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import { Link } from '@/components/ui/link'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'

export interface TagItem {
  id: string
  name: string
  color: string
}

interface TagManagerProps {
  /** Singular noun, lowercase: "project" or "label". */
  noun: string
  /** Where a row links to: `${hrefBase}/${id}`. */
  hrefBase: string
  items: TagItem[] | undefined
  error: boolean
  onCreate: (name: string) => Promise<void>
  onRename: (item: TagItem, name: string) => Promise<void>
  onDelete: (id: string) => Promise<void>
  deleteNote: string
}

export default function TagManager({
  noun,
  hrefBase,
  items,
  error,
  onCreate,
  onRename,
  onDelete,
  deleteNote
}: TagManagerProps) {
  const [name, setName] = useState('')
  const [editing, setEditing] = useState<TagItem | null>(null)
  const [editName, setEditName] = useState('')
  const [deleting, setDeleting] = useState<TagItem | null>(null)
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState('')

  const run = async (fn: () => Promise<void>, done: () => void) => {
    setBusy(true)
    setFailure('')
    try {
      await fn()
      done()
    } catch {
      setFailure(`Could not save the ${noun}.`)
    } finally {
      setBusy(false)
    }
  }

  const create = (e: FormEvent) => {
    e.preventDefault()
    const trimmed = name.trim()
    if (trimmed)
      void run(
        () => onCreate(trimmed),
        () => setName('')
      )
  }

  const rename = (e: FormEvent) => {
    e.preventDefault()
    const trimmed = editName.trim()
    if (editing && trimmed)
      void run(
        () => onRename(editing, trimmed),
        () => setEditing(null)
      )
  }

  return (
    <div className="space-y-3">
      <form onSubmit={create} className="flex gap-2">
        <Input
          aria-label={`New ${noun}`}
          placeholder={`New ${noun}`}
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <Button type="submit" disabled={busy || !name.trim()}>
          Add
        </Button>
      </form>
      {failure && <Alert tone="danger">{failure}</Alert>}
      {error && !items && <ErrorState what={`${noun}s`} />}
      {!error && !items && <LoadingState label={`${noun}s`} />}
      {items?.length === 0 && (
        <EmptyState icon={Tag} placement="inline">
          No {noun}s yet.
        </EmptyState>
      )}
      {items && items.length > 0 && (
        <GroupedList aria-label={`${noun}s`}>
          {items.map((item) => (
            <GroupedListItem key={item.id} className="flex-nowrap">
              {editing?.id === item.id ? (
                <form onSubmit={rename} className="flex min-w-0 flex-1 gap-2">
                  <Input
                    aria-label={`Rename ${item.name}`}
                    value={editName}
                    onChange={(e) => setEditName(e.target.value)}
                  />
                  <Button type="submit" disabled={busy || !editName.trim()}>
                    Save
                  </Button>
                </form>
              ) : (
                <>
                  <Link href={`${hrefBase}/${item.id}`} className="min-w-0 flex-1 truncate text-sm">
                    {item.name}
                  </Link>
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => {
                      setEditing(item)
                      setEditName(item.name)
                    }}
                  >
                    Rename
                  </Button>
                  <Button size="sm" variant="secondary" onClick={() => setDeleting(item)}>
                    Delete
                  </Button>
                </>
              )}
            </GroupedListItem>
          ))}
        </GroupedList>
      )}
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => !open && setDeleting(null)}
        title={`Delete ${noun}?`}
        description={`“${deleting?.name ?? ''}” is removed. ${deleteNote}`}
        confirmLabel="Delete"
        pendingLabel="Deleting…"
        destructive
        pending={busy}
        onConfirm={() => {
          if (deleting)
            void run(
              () => onDelete(deleting.id),
              () => setDeleting(null)
            )
        }}
      />
    </div>
  )
}
