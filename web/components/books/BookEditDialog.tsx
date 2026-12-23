import { useState } from 'react'
import { useFormFields } from '@/hooks/useFormFields'
import { mutate } from 'swr'
import type { Book } from '@/lib/gen/books/v1/library_pb'
import { useUpdateBook } from '@/hooks/useBooks'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'
import { Alert } from '@/components/ui/alert'
import { Field } from '@/components/ui/field'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { swrKeys } from '@/lib/swrKeys'
import { parseSeriesPosition, parseSeriesPositionEnd } from '@/lib/books/series'

interface BookEditDialogProps {
  book: Book
  open: boolean
  onOpenChange: (open: boolean) => void
  onSaved: () => void
}

export default function BookEditDialog({ book, open, onOpenChange, onSaved }: BookEditDialogProps) {
  const updateBook = useUpdateBook()
  const [form, set] = useFormFields(() => ({
    title: book.title,
    authors: book.authors.join(', '),
    isbn13: book.isbn13,
    description: book.description,
    pageCount: String(book.pageCount || ''),
    coverUrl: book.coverUrl,
    seriesName: book.seriesName,
    seriesPosition: book.seriesPosition === undefined ? '' : String(book.seriesPosition),
    seriesPositionEnd: book.seriesPositionEnd === undefined ? '' : String(book.seriesPositionEnd)
  }))
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  function handleOpenChange(next: boolean) {
    if (!next) setError('')
    onOpenChange(next)
  }

  async function handleSave() {
    setSaving(true)
    setError('')
    try {
      const { seriesName, seriesPosition, seriesPositionEnd } = form
      await updateBook(book.id, {
        title: form.title,
        authors: form.authors
          .split(',')
          .map((a) => a.trim())
          .filter(Boolean),
        isbn13: form.isbn13,
        description: form.description,
        pageCount: Number(form.pageCount) || 0,
        coverUrl: form.coverUrl,
        seriesName: seriesName.trim(),
        seriesPosition: parseSeriesPosition(seriesName, seriesPosition),
        seriesPositionEnd: parseSeriesPositionEnd(seriesName, seriesPosition, seriesPositionEnd)
      })
      await mutate(swrKeys.books)
      onOpenChange(false)
      onSaved()
    } catch {
      setError('Failed to save changes. Please try again.')
      setSaving(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent side="sheet">
        <DialogHeader>
          <DialogTitle>Edit book</DialogTitle>
        </DialogHeader>

        <div className="flex flex-col gap-4">
          <Field label="Title" htmlFor="edit-book-title">
            <Input
              id="edit-book-title"
              value={form.title}
              onChange={(e) => set('title')(e.target.value)}
            />
          </Field>

          <Field label="Authors (comma-separated)" htmlFor="edit-book-authors">
            <Input
              id="edit-book-authors"
              value={form.authors}
              onChange={(e) => set('authors')(e.target.value)}
            />
          </Field>

          <Field label="ISBN-13" htmlFor="edit-book-isbn">
            <Input
              id="edit-book-isbn"
              inputMode="numeric"
              value={form.isbn13}
              onChange={(e) => set('isbn13')(e.target.value)}
            />
          </Field>

          <Field label="Description" htmlFor="edit-book-description">
            <Textarea
              id="edit-book-description"
              rows={4}
              value={form.description}
              onChange={(e) => set('description')(e.target.value)}
            />
          </Field>

          <Field label="Page count" htmlFor="edit-book-pages">
            <Input
              id="edit-book-pages"
              type="number"
              inputMode="numeric"
              min={0}
              value={form.pageCount}
              onChange={(e) => set('pageCount')(e.target.value)}
            />
          </Field>

          <div className="flex gap-3">
            <Field label="Series" htmlFor="edit-book-series" className="min-w-0 flex-1">
              <Input
                id="edit-book-series"
                value={form.seriesName}
                onChange={(e) => set('seriesName')(e.target.value)}
                placeholder="Not in a series"
              />
            </Field>
            <Field label="Number" htmlFor="edit-book-series-position" className="w-24">
              <Input
                id="edit-book-series-position"
                type="number"
                inputMode="decimal"
                step="any"
                min={0}
                disabled={!form.seriesName.trim()}
                value={form.seriesPosition}
                onChange={(e) => set('seriesPosition')(e.target.value)}
              />
            </Field>
            <Field label="Through" htmlFor="edit-book-series-position-end" className="w-24">
              <Input
                id="edit-book-series-position-end"
                type="number"
                inputMode="decimal"
                step="any"
                min={0}
                placeholder="Omnibus"
                disabled={!form.seriesName.trim() || form.seriesPosition.trim() === ''}
                value={form.seriesPositionEnd}
                onChange={(e) => set('seriesPositionEnd')(e.target.value)}
              />
            </Field>
          </div>

          <Field label="Cover URL" htmlFor="edit-book-cover">
            <div className="flex gap-2">
              <Input
                id="edit-book-cover"
                type="url"
                className="min-w-0 flex-1"
                value={form.coverUrl}
                onChange={(e) => set('coverUrl')(e.target.value)}
                placeholder="No cover"
              />
              <Button
                type="button"
                variant="secondary"
                size="sm"
                disabled={!form.coverUrl}
                onClick={() => set('coverUrl')('')}
              >
                Remove
              </Button>
            </div>
          </Field>
        </div>

        {error && (
          <Alert tone="danger" className="mt-2" data-testid="edit-book-error">
            {error}
          </Alert>
        )}

        <DialogFooter>
          <Button variant="ghost" disabled={saving} onClick={() => handleOpenChange(false)}>
            Cancel
          </Button>
          <Button onClick={handleSave} disabled={saving} data-testid="edit-book-save-btn">
            {saving ? 'Saving…' : 'Save'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
