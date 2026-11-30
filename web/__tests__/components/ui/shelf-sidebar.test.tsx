import React from 'react'
import { render, screen, fireEvent, within } from '@testing-library/react'
import { ShelfSidebar } from '@/components/ui/shelf-sidebar'
import { sectionSeries, seriesProgress } from '@/lib/books/seriesSections'

const shelves = [
  { id: 'all', label: 'All', count: 3 },
  { id: 'done', label: 'Done', count: 1 }
]

function setup(props: Partial<React.ComponentProps<typeof ShelfSidebar>> = {}) {
  const onSelectShelf = mk()
  const onSelectTag = mk()
  render(
    <ShelfSidebar
      shelves={shelves}
      selectedShelfId="all"
      selectedTag={null}
      onSelectShelf={onSelectShelf}
      onSelectTag={onSelectTag}
      {...props}
    />
  )
  return { onSelectShelf, onSelectTag }
}
const mk = () => vi.fn()

describe('ShelfSidebar', () => {
  it('marks only the selected shelf as current and selects on click', () => {
    const { onSelectShelf } = setup()
    const nav = screen.getByRole('navigation', { name: 'Library navigation' })
    expect(within(nav).getByText('All').closest('button')).toHaveAttribute('aria-current', 'true')
    expect(within(nav).getByText('Done').closest('button')).not.toHaveAttribute('aria-current')
    expect(within(nav).getByText('All').closest('button')).toHaveClass('text-accent', 'rounded-xl')
    expect(within(nav).getByText('Done').closest('button')).toHaveClass('text-subtle')
    fireEvent.click(within(nav).getByText('Done'))
    expect(onSelectShelf).toHaveBeenCalledWith('done')
  })

  it('renders no tag section without tags', () => {
    setup()
    expect(screen.queryByText('Tags')).not.toBeInTheDocument()
    expect(screen.queryByLabelText('Tags')).not.toBeInTheDocument()
  })

  it('renders tags in both layouts, marks the active one and selects on click', () => {
    const { onSelectTag } = setup({
      selectedShelfId: null,
      selectedTag: 'fantasy',
      allTags: [
        { name: 'fantasy', count: 2 },
        { name: 'scifi', count: 1 }
      ]
    })
    const nav = screen.getByRole('navigation', { name: 'Library navigation' })
    expect(within(nav).getByText('fantasy').closest('button')).toHaveAttribute(
      'aria-current',
      'true'
    )
    expect(within(nav).getByText('scifi').closest('button')).not.toHaveAttribute('aria-current')
    const pills = within(screen.getByLabelText('Tags'))
    expect(pills.getByText('fantasy').closest('button')).toHaveAttribute('aria-pressed', 'true')
    expect(pills.getByText('scifi').closest('button')).toHaveAttribute('aria-pressed', 'false')
    fireEvent.click(screen.getAllByText('scifi')[1])
    expect(onSelectTag).toHaveBeenCalledWith('scifi')
    fireEvent.click(within(nav).getByText('scifi'))
    expect(onSelectTag).toHaveBeenCalledTimes(2)
  })

  it('selects no mobile tab when nothing is selected', () => {
    setup({ selectedShelfId: null })
    for (const tab of screen.getAllByRole('tab')) {
      expect(tab).toHaveAttribute('aria-selected', 'false')
    }
  })

  it('links series with the given href builder', () => {
    setup({
      series: [{ name: 'Dune', read: 1, total: 6, href: '/s/Dune' }]
    })
    for (const a of screen.getAllByRole('link', { name: /Dune/ })) {
      expect(a).toHaveAttribute('href', '/s/Dune')
    }
  })
})

describe('series grouping', () => {
  const series = [
    { name: 'Done', read: 3, total: 3, href: '/s/Done', group: 'finished' as const },
    { name: 'Old', read: 1, total: 4, href: '/s/Old', group: 'dropped' as const },
    { name: 'Wish', read: 0, total: 0, href: '/s/Wish', group: 'wanted' as const },
    { name: 'Going', read: 2, total: 5, href: '/s/Going', group: 'in-progress' as const }
  ]

  it('orders sections by state and shows x of y', () => {
    expect(sectionSeries(series).map((s) => s.id)).toEqual([
      'in-progress',
      'wanted',
      'finished',
      'dropped'
    ])
    expect(seriesProgress(series[3])).toBe('2 of 5')
    expect(seriesProgress(series[2])).toBe('0')
  })

  it('keeps a flat list without groups and skips empty sections', () => {
    expect(sectionSeries([{ name: 'A', read: 0, total: 1, href: '/a' }])).toHaveLength(1)
    expect(sectionSeries(series.slice(0, 1)).map((s) => s.id)).toEqual(['finished'])
  })

  it('collapses dropped series until opened', () => {
    setup({ series })
    const mobile = within(screen.getByLabelText('Series'))
    expect(mobile.getByText('Going')).toBeInTheDocument()
    expect(mobile.queryByText('Old')).not.toBeInTheDocument()
    fireEvent.click(mobile.getByRole('button', { name: /Dropped \(1\)/ }))
    expect(mobile.getByText('Old')).toBeInTheDocument()
    expect(screen.getAllByText('2 of 5').length).toBeGreaterThan(0)
  })
})
