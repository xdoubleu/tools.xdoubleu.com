import useSWR, { mutate } from 'swr'
import { swrKeys } from '@/lib/swrKeys'
import { createServiceClient } from '@/lib/client'
import { LibraryService, type SeriesSummary } from '@/lib/gen/books/v1/library_pb'

/** The user's series with their derived state: wanted, started, dropped and not-a-series. */
export function useSeriesList() {
  const client = createServiceClient(LibraryService)
  return useSWR<SeriesSummary[], Error>(swrKeys.bookSeriesList, () =>
    client.listSeries({}).then((r) => r.series)
  )
}

/** Series actions change only the series entry, never the books. */
export function useSeriesActions() {
  const client = createServiceClient(LibraryService)
  const run = (call: () => Promise<unknown>) => async () => {
    await call()
    await mutate(swrKeys.bookSeriesList)
  }
  return {
    add: (name: string) => run(() => client.addSeries({ name }))(),
    drop: (name: string) => run(() => client.dropSeries({ name }))(),
    undoDrop: (name: string) => run(() => client.undoDropSeries({ name }))(),
    setNotASeries: (name: string, notASeries: boolean) =>
      run(() => client.setSeriesNotASeries({ name, notASeries }))()
  }
}
