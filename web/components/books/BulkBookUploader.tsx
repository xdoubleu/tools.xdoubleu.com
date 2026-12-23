import { useState, type DragEvent } from 'react'
import { useUploadBookFile } from '@/hooks/useBooks'
import type { UploadBookFileResult } from '@/hooks/useBooks'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/cn'
import { isBookFile, filesFromDataTransfer, MAX_UPLOAD_BYTES } from '@/lib/books/zipFiles'
import { runPool } from '@/lib/books/pool'

// Unrecognized-metadata failures can be retried with a typed title/author.
// Matched by text: every FinalizeBookUpload failure is InvalidArgument.
const UNRECOGNIZED_BOOK_TEXT = 'could not be recognized from metadata'

type FailedUpload = {
  file: File
  message: string
}

type UploadProgress = {
  processed: number
  failed: number
  total: number
  linked: number
  added: number
  errors: FailedUpload[]
}

type IdleUploadPhase = { kind: 'idle' }

type UploadingUploadPhase = { kind: 'uploading'; progress: UploadProgress }

type DoneUploadPhase = { kind: 'done'; progress: UploadProgress }

type ErrorUploadPhase = { kind: 'error'; message: string }

type UploadPhase = IdleUploadPhase | UploadingUploadPhase | DoneUploadPhase | ErrorUploadPhase

export default function BulkBookUploader() {
  const uploadBookFile = useUploadBookFile()
  const [phase, setPhase] = useState<UploadPhase>({ kind: 'idle' })
  const [dragging, setDragging] = useState(false)

  const UPLOAD_CONCURRENCY = 4

  async function processFiles(files: File[]) {
    const books = files.filter(isBookFile)
    if (books.length === 0) return

    const progress: UploadProgress = {
      processed: 0,
      failed: 0,
      total: books.length,
      linked: 0,
      added: 0,
      errors: []
    }
    setPhase({ kind: 'uploading', progress: { ...progress } })

    await runPool(books, UPLOAD_CONCURRENCY, async (file) => {
      if (file.size > MAX_UPLOAD_BYTES) {
        progress.failed++
        const limitMB = Math.round(MAX_UPLOAD_BYTES / (1024 * 1024))
        progress.errors = [
          ...progress.errors,
          { file, message: `file is too large (max ${limitMB} MB)` }
        ]
        setPhase({ kind: 'uploading', progress: { ...progress } })
        return
      }
      try {
        const result: UploadBookFileResult = await uploadBookFile(file)
        progress.processed++
        if (result.matchedExisting) {
          progress.linked++
        } else {
          progress.added++
        }
      } catch (err) {
        progress.failed++
        const msg = err instanceof Error ? err.message : 'Upload failed'
        progress.errors = [...progress.errors, { file, message: msg }]
      }
      setPhase({ kind: 'uploading', progress: { ...progress } })
    })

    setPhase({ kind: 'done', progress: { ...progress } })
  }

  async function retryFailedUpload(item: FailedUpload, title: string, author: string) {
    try {
      const result = await uploadBookFile(item.file, {
        titleOverride: title,
        authorOverride: author
      })
      setPhase((prev) => {
        if (prev.kind !== 'done') return prev
        return {
          kind: 'done',
          progress: {
            ...prev.progress,
            failed: prev.progress.failed - 1,
            processed: prev.progress.processed + 1,
            linked: prev.progress.linked + (result.matchedExisting ? 1 : 0),
            added: prev.progress.added + (result.matchedExisting ? 0 : 1),
            errors: prev.progress.errors.filter((e) => e !== item)
          }
        }
      })
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Upload failed'
      setPhase((prev) => {
        if (prev.kind !== 'done') return prev
        return {
          kind: 'done',
          progress: {
            ...prev.progress,
            errors: prev.progress.errors.map((e) =>
              e === item ? { file: item.file, message: msg } : e
            )
          }
        }
      })
    }
  }

  async function handleDrop(e: DragEvent<HTMLDivElement>) {
    e.preventDefault()
    setDragging(false)
    const files = await filesFromDataTransfer(e.dataTransfer)
    processFiles(files)
  }

  function handleDragOver(e: DragEvent<HTMLDivElement>) {
    e.preventDefault()
    setDragging(true)
  }

  function handleDragLeave() {
    setDragging(false)
  }

  function handleInputChange(e: React.ChangeEvent<HTMLInputElement>) {
    processFiles(Array.from(e.target.files ?? []))
    e.target.value = ''
  }

  function handleReset() {
    setPhase({ kind: 'idle' })
  }

  const busy = phase.kind === 'uploading'

  return (
    <div className="space-y-3">
      <div
        onDrop={handleDrop}
        onDragOver={handleDragOver}
        onDragLeave={handleDragLeave}
        data-testid="drop-zone"
        className={cn(
          'flex cursor-pointer flex-col items-center justify-center rounded-xl border-2 border-dashed px-6 py-8 transition-colors',
          dragging ? 'border-accent bg-accent/5' : 'border-border bg-card hover:border-accent/50',
          busy && 'pointer-events-none opacity-60'
        )}
        onClick={() => !busy && document.getElementById('bulk-file-input')?.click()}
      >
        <p className="text-sm text-muted">
          Drop EPUB or PDF files (or a folder) here, or click to browse
        </p>
        {/* eslint-disable-next-line no-restricted-syntax -- a file picker must be a real hidden <input type="file">; no primitive can wrap it */}
        <input
          id="bulk-file-input"
          type="file"
          accept=".epub,.pdf"
          multiple
          className="hidden"
          onChange={handleInputChange}
          data-testid="file-input"
        />
        {/* eslint-disable-next-line no-restricted-syntax -- a file picker must be a real hidden <input type="file">; no primitive can wrap it */}
        <input
          id="bulk-folder-input"
          type="file"
          className="hidden"
          onChange={handleInputChange}
          data-testid="folder-input"
          // Spread: older @types/react lack the attribute.
          {...{ webkitdirectory: '' }}
        />
      </div>

      {(phase.kind === 'uploading' || phase.kind === 'done') && (
        <UploadProgressDisplay
          progress={phase.progress}
          done={phase.kind === 'done'}
          onRetry={retryFailedUpload}
        />
      )}
      {phase.kind === 'error' && <Alert tone="danger">{phase.message}</Alert>}

      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="secondary"
          disabled={busy}
          onClick={() => document.getElementById('bulk-file-input')?.click()}
        >
          Browse files
        </Button>
        <Button
          type="button"
          variant="secondary"
          disabled={busy}
          onClick={() => document.getElementById('bulk-folder-input')?.click()}
        >
          Browse folder
        </Button>
        {(phase.kind === 'done' || phase.kind === 'error') && (
          <Button type="button" variant="secondary" onClick={handleReset}>
            Import more
          </Button>
        )}
      </div>
    </div>
  )
}

interface UploadProgressDisplayProps {
  progress: UploadProgress
  done: boolean
  onRetry: (item: FailedUpload, title: string, author: string) => Promise<void>
}

function UploadProgressDisplay({ progress, done, onRetry }: UploadProgressDisplayProps) {
  const { processed, failed, total, linked, added, errors } = progress
  const allFailed = done && failed === total

  return (
    <Card padding="sm" className="space-y-2">
      <div className="flex items-center justify-between text-sm">
        <span className="text-fg">
          {processed} / {total} uploaded
          {failed > 0 && (
            <span className="ml-1 text-danger" role="status">
              ({failed} failed)
            </span>
          )}
        </span>
        {!done && <span className="text-xs text-muted">Uploading…</span>}
        {done && !allFailed && <span className="text-xs text-success">Done</span>}
        {done && allFailed && (
          <span className="text-xs text-danger" role="alert">
            Failed
          </span>
        )}
      </div>

      {done && processed > 0 && (
        <p className="text-xs text-muted">
          {linked > 0 && `${linked} linked to existing`}
          {linked > 0 && added > 0 && ' — '}
          {added > 0 && `${added} added as new`}
        </p>
      )}

      {errors.length > 0 && (
        <ul className="space-y-2">
          {errors.map((item, i) => (
            <li key={i}>
              {/* eslint-disable-next-line ui/use-primitives -- per-file detail; the failed count above announces it */}
              <p className="break-words text-xs text-danger">
                {item.file.name}: {item.message}
              </p>
              {done && item.message.includes(UNRECOGNIZED_BOOK_TEXT) && (
                <FailedFileRecovery item={item} onRetry={onRetry} />
              )}
            </li>
          ))}
        </ul>
      )}
    </Card>
  )
}

// Retries an unrecognized upload with a typed title/author.

interface FailedFileRecoveryProps {
  item: FailedUpload
  onRetry: (item: FailedUpload, title: string, author: string) => Promise<void>
}

function FailedFileRecovery({ item, onRetry }: FailedFileRecoveryProps) {
  const [title, setTitle] = useState('')
  const [author, setAuthor] = useState('')
  const [retrying, setRetrying] = useState(false)

  async function handleRetry() {
    setRetrying(true)
    try {
      await onRetry(item, title, author)
    } finally {
      setRetrying(false)
    }
  }

  return (
    <div className="mt-1 flex flex-col gap-2 sm:flex-row">
      <Input
        aria-label="Title"
        placeholder="Title"
        value={title}
        onChange={(e) => setTitle(e.target.value)}
        className="min-w-0 sm:flex-1"
        disabled={retrying}
      />
      <Input
        aria-label="Author"
        placeholder="Author (optional)"
        value={author}
        onChange={(e) => setAuthor(e.target.value)}
        className="min-w-0 sm:flex-1"
        disabled={retrying}
      />
      <Button
        type="button"
        variant="secondary"
        disabled={retrying || title.trim() === ''}
        onClick={handleRetry}
      >
        {retrying ? 'Retrying…' : 'Retry'}
      </Button>
    </div>
  )
}
