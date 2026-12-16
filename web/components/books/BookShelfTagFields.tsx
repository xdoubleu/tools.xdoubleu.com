import { useId, useState } from 'react'
import { swrKeys } from '@/lib/swrKeys'
import { mutate } from 'swr'
import { useUpdateBookStatus, useSetBookTag } from '@/hooks/useBooks'
import type { UserBook } from '@/lib/gen/books/v1/library_pb'
import { Label } from '@/components/ui/label'
import { Combobox } from '@/components/ui/combobox'
import { Button } from '@/components/ui/button'
import { TogglePill } from '@/components/ui/toggle-pill'
import { FieldError } from '@/components/ui/field-error'
import {
  SPECIAL_TAGS,
  BOOK_STATUSES,
  BUILT_IN_STATUSES,
  displayTags
} from '@/lib/books/bookShelves'
import { EmptyState } from '@/components/ui/states'

interface BookShelfTagFieldsProps {
  userBook: UserBook
  knownShelves: string[]
  knownTags: string[]
  onSaved?: () => void
  /** Leave the shelf pills out; the page header owns the status control. */
  hideStatus?: boolean
}

/**
 * Inline shelf/tag editor: single-select shelf and multi-select tag pills,
 * with an "Add" combobox. Renames/deletes live in the sidebar Manage dialog.
 */
export default function BookShelfTagFields({
  userBook,
  knownShelves,
  knownTags,
  onSaved,
  hideStatus
}: BookShelfTagFieldsProps) {
  const [localStatus, setStatus] = useState(userBook.status)
  const status = hideStatus ? userBook.status : localStatus
  const [tags, setTags] = useState<string[]>(displayTags(userBook.tags))
  const [newTag, setNewTag] = useState('')
  const [newShelf, setNewShelf] = useState('')
  const shelfLabelId = useId()
  const tagsLabelId = useId()
  const [showTagInput, setShowTagInput] = useState(false)
  const [showShelfInput, setShowShelfInput] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const updateBookStatus = useUpdateBookStatus()
  const setBookTag = useSetBookTag()

  const customShelves = knownShelves.filter((s) => !BUILT_IN_STATUSES.has(s))

  const handleStatusChange = async (newStatus: string) => {
    const prev = status
    setStatus(newStatus)
    setError(null)
    try {
      await updateBookStatus({
        bookId: userBook.bookId,
        status: newStatus,
        favourite: userBook.tags.includes('favourite'),
        rating: String(userBook.rating)
      })
      mutate(swrKeys.books)
      onSaved?.()
    } catch {
      setStatus(prev)
      setError('Failed to update status.')
    }
  }

  const handleTagToggle = async (tag: string, checked: boolean) => {
    const prev = [...tags]
    setTags(checked ? [...tags, tag] : tags.filter((t) => t !== tag))
    setError(null)
    try {
      await setBookTag(userBook.bookId, tag, checked)
      mutate(swrKeys.books)
      onSaved?.()
    } catch {
      setTags(prev)
      setError('Failed to update tag.')
    }
  }

  const handleAddTag = async (tag: string) => {
    setNewTag('')
    if (!tag || tags.includes(tag)) return
    await handleTagToggle(tag, true)
  }

  const handleAddShelf = async (shelf: string) => {
    setNewShelf('')
    setShowShelfInput(false)
    if (!shelf || shelf === status) return
    await handleStatusChange(shelf)
  }

  const visibleKnownTags = knownTags.filter((t) => !SPECIAL_TAGS.has(t))
  const allTags = [...new Set([...visibleKnownTags, ...tags])]
  const addableTags = knownTags.filter((t) => !SPECIAL_TAGS.has(t) && !tags.includes(t))
  const addableShelves = customShelves.filter((s) => s !== status)

  return (
    <div className="space-y-4">
      <div role="group" aria-labelledby={shelfLabelId} className="space-y-2 sm:space-y-1.5">
        <Label
          id={shelfLabelId}
          className="text-xs font-semibold text-muted uppercase tracking-wide"
        >
          Shelf
        </Label>
        <div className="flex flex-wrap items-center gap-2 sm:gap-1.5">
          {!hideStatus &&
            BOOK_STATUSES.map(({ value, label }) => (
              <TogglePill
                key={value}
                label={label}
                active={status === value}
                onClick={() => void handleStatusChange(value)}
              />
            ))}
          {!hideStatus &&
            customShelves.map((s) => (
              <TogglePill
                key={s}
                label={s}
                active={status === s}
                onClick={() => void handleStatusChange(s)}
              />
            ))}
          {!showShelfInput && (
            <Button type="button" variant="ghost" size="sm" onClick={() => setShowShelfInput(true)}>
              + Add shelf
            </Button>
          )}
        </div>
        {showShelfInput && (
          <Combobox
            value={newShelf}
            onChange={setNewShelf}
            onSelect={(shelf) => void handleAddShelf(shelf)}
            onEnter={() => void handleAddShelf(newShelf)}
            suggestions={addableShelves}
            placeholder="New or existing shelf…"
            aria-label="Add a shelf"
            className="mt-1 max-w-56"
            autoFocus
          />
        )}
      </div>

      <div role="group" aria-labelledby={tagsLabelId} className="space-y-2 sm:space-y-1.5">
        <Label
          id={tagsLabelId}
          className="text-xs font-semibold text-muted uppercase tracking-wide"
        >
          Tags
        </Label>
        {allTags.length === 0 ? (
          <EmptyState placement="inline">No tags yet.</EmptyState>
        ) : (
          <div className="flex flex-wrap gap-2 sm:gap-1.5">
            {allTags.map((tag) => {
              const active = tags.includes(tag)
              return (
                <TogglePill
                  key={tag}
                  label={tag}
                  active={active}
                  onClick={() => void handleTagToggle(tag, !active)}
                />
              )
            })}
          </div>
        )}
        {showTagInput ? (
          <Combobox
            value={newTag}
            onChange={setNewTag}
            onSelect={(tag) => void handleAddTag(tag)}
            onEnter={() => void handleAddTag(newTag)}
            suggestions={addableTags}
            placeholder="Add a tag…"
            aria-label="Add a tag"
            className="mt-1 max-w-56"
            autoFocus
          />
        ) : (
          <Button type="button" variant="ghost" size="sm" onClick={() => setShowTagInput(true)}>
            + Add tag
          </Button>
        )}
      </div>

      <FieldError>{error}</FieldError>
    </div>
  )
}
