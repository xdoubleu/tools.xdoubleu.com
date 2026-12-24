export type SeriesGroup = 'in-progress' | 'wanted' | 'finished' | 'dropped'

type SeriesGroupOption = { id: SeriesGroup; label: string }

const SERIES_GROUPS: SeriesGroupOption[] = [
  { id: 'in-progress', label: 'In progress' },
  { id: 'wanted', label: 'Wanted' },
  { id: 'finished', label: 'Finished' },
  { id: 'dropped', label: 'Dropped' }
]

export interface SeriesSection<T> {
  id: SeriesGroup | null
  label: string | null
  items: T[]
}

type GroupedSeriesName = { name: string; group?: SeriesGroup }

/** Sections in state order, empty ones dropped; a flat list when nothing has a group. */
export function sectionSeries<T extends GroupedSeriesName>(series: T[]): SeriesSection<T>[] {
  if (!series.some((s) => s.group)) return [{ id: null, label: null, items: series }]
  return SERIES_GROUPS.map(({ id, label }) => ({
    id,
    label,
    items: series.filter((s) => s.group === id)
  })).filter((section) => section.items.length > 0)
}

type SeriesReadCount = { read: number; total: number }

/** "2 of 5", or just the count when the total is unknown. */
export function seriesProgress(s: SeriesReadCount): string {
  return s.total > 0 ? `${s.read} of ${s.total}` : `${s.read}`
}
