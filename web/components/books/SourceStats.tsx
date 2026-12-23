import { useState } from 'react'
import { useSourceStats, useBooksInExactSources } from '@/hooks/useBooks'
import { SOURCE_LABELS } from '@/components/books/SourceCompare'
import { Card } from '@/components/ui/card'
import { SectionHeading } from '@/components/ui/section-heading'
import { LoadingState, ErrorState } from '@/components/ui/states'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow
} from '@/components/ui/table'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogClose
} from '@/components/ui/dialog'
import { Artwork } from '@/components/ui/artwork'

function sourceLabel(source: string): string {
  return SOURCE_LABELS[source] ?? source
}

// Providers the scan checks; excludes the '' "Keep library" entry and Wikidata,
// which only supplies series.
const TOTAL_SOURCES = Object.keys(SOURCE_LABELS).filter((s) => s !== '' && s !== 'wikidata').length

function comboLabel(sources: string[]): string {
  if (sources.length >= TOTAL_SOURCES) return 'All sources'
  return sources.map(sourceLabel).join(' + ')
}

type ExactSourcesDialogProps = {
  sources: string[]
  onOpenChange: (open: boolean) => void
}

// Books found by exactly the given set of sources.
function ExactSourcesDialog({ sources, onOpenChange }: ExactSourcesDialogProps) {
  const { data, isLoading, error } = useBooksInExactSources(sources)
  const title =
    sources.length === 1
      ? `Unique to ${sourceLabel(sources[0])}`
      : `Found in ${comboLabel(sources)}`

  return (
    <Dialog open onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogClose />
        </DialogHeader>
        {isLoading && <LoadingState />}
        {error && <ErrorState what="books" />}
        {data && (
          <ul className="space-y-2">
            {data.books.map((b) => (
              <li key={b.id} className="flex items-center gap-3">
                <Artwork src={b.coverUrl} title={b.title} alt={b.title} initials={2} size="sm" />
                <div className="min-w-0">
                  <p className="truncate text-sm font-medium text-fg">{b.title}</p>
                  {b.authors.length > 0 && (
                    <p className="truncate text-xs text-muted">{b.authors.join(', ')}</p>
                  )}
                </div>
              </li>
            ))}
          </ul>
        )}
      </DialogContent>
    </Dialog>
  )
}

// SourceStats shows per-source coverage, uniqueness and overlap from the last
// scan; clicking a count lists those books.
export default function SourceStats() {
  const { data, isLoading, error } = useSourceStats()
  const [openSources, setOpenSources] = useState<string[] | null>(null)

  if (isLoading) return <LoadingState />
  if (error || !data) return <ErrorState what="source stats" />

  const overlaps = data.overlaps.filter((o) => o.count > 0)
  const missedOverlaps = data.missedOverlaps.filter((o) => o.count > 0)
  const foundTotal = data.totalBooks - data.notFoundAnywhere - data.neverScanned

  return (
    <div className="space-y-3">
      <Table>
        <TableHeader>
          <TableRow className="hover:bg-transparent">
            <TableHead>Source</TableHead>
            <TableHead className="text-right">Found</TableHead>
            <TableHead className="text-right">Missed</TableHead>
            <TableHead className="text-right">Unique</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {data.sources.map((s) => (
            <TableRow key={s.source}>
              <TableCell>{sourceLabel(s.source)}</TableCell>
              <TableCell className="text-right tabular-nums">{s.foundCount}</TableCell>
              <TableCell className="text-right tabular-nums">{s.missedCount}</TableCell>
              <TableCell className="text-right tabular-nums">
                {s.uniqueCount > 0 ? (
                  <Button
                    variant="ghost"
                    size="sm"
                    className="min-w-11 px-2 tabular-nums sm:min-w-0"
                    onClick={() => setOpenSources([s.source])}
                  >
                    {s.uniqueCount}
                  </Button>
                ) : (
                  s.uniqueCount
                )}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Card>
        <div className="space-y-0.5 text-xs text-muted">
          <p className="font-medium text-fg">
            {foundTotal} found across all sources (in at least one).
          </p>
          <p>{data.totalBooks} books in the catalog.</p>
          <p>{data.notFoundAnywhere} missing from all sources.</p>
          <p>{data.neverScanned} never scanned.</p>
        </div>
        {data.seriesComparison && (
          <div className="mt-4 border-t border-border pt-3">
            <SectionHeading level="eyebrow" className="mb-2">
              Series — Wikidata vs Hardcover (your books)
            </SectionHeading>
            <ul className="space-y-1 text-sm">
              {[
                ['Agree', data.seriesComparison.agree],
                ['Disagree', data.seriesComparison.disagree],
                ['Hardcover only', data.seriesComparison.hardcoverOnly],
                ['Wikidata only', data.seriesComparison.wikidataOnly],
                ['Not yet checked on Wikidata', data.seriesComparison.unchecked]
              ].map(([label, count]) => (
                <li key={label} className="flex items-center justify-between gap-2">
                  <span>{label}</span>
                  <span className="tabular-nums">{count}</span>
                </li>
              ))}
            </ul>
          </div>
        )}
        {overlaps.length > 0 && (
          <div className="mt-4 border-t border-border pt-3">
            <SectionHeading level="eyebrow" className="mb-2">
              Overlap — found in exactly these sources
            </SectionHeading>
            <ul className="space-y-1">
              {overlaps.map((o) => (
                <li key={o.sources.join('+')} className="flex items-center justify-between gap-2">
                  <span className="text-sm">{comboLabel(o.sources)}</span>
                  <Button
                    variant="ghost"
                    size="sm"
                    className="min-w-11 px-2 tabular-nums sm:min-w-0"
                    onClick={() => setOpenSources(o.sources)}
                  >
                    {o.count}
                  </Button>
                </li>
              ))}
            </ul>
          </div>
        )}
        {missedOverlaps.length > 0 && (
          <div className="mt-4 border-t border-border pt-3">
            <SectionHeading level="eyebrow" className="mb-2">
              Missed overlaps — missed by exactly these sources
            </SectionHeading>
            <ul className="space-y-1">
              {missedOverlaps.map((o) => (
                <li key={o.sources.join('+')} className="flex items-center justify-between gap-2">
                  <span className="text-sm">{comboLabel(o.sources)}</span>
                  <span className="text-sm tabular-nums">{o.count}</span>
                </li>
              ))}
            </ul>
          </div>
        )}
        {openSources && (
          <ExactSourcesDialog
            sources={openSources}
            onOpenChange={(open) => !open && setOpenSources(null)}
          />
        )}
      </Card>
    </div>
  )
}
