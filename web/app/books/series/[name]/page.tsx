import { useRouteParams } from '@/hooks/navigation'
import SeriesBooksClient from '@/components/books/SeriesBooksClient'

type BookSeriesRouteParams = { name: string }

export default function SeriesPage() {
  const { name } = useRouteParams<BookSeriesRouteParams>()
  const decoded = decodeURIComponent(name)
  return <SeriesBooksClient name={decoded} />
}
