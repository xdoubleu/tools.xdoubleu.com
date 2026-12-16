import useSWR, { useSWRConfig } from 'swr'
import { swrKeys } from '@/lib/swrKeys'
import { createServiceClient } from '@/lib/client'
import { TasteService } from '@/lib/gen/taste/v1/taste_pb'
import type { ListBacklogVerdictsResponse } from '@/lib/gen/taste/v1/taste_pb'
import { sharedField } from '@/lib/listScope'

/** Triage verdicts of the caller's own backlogs, or of the family's shared movies list. */
export function useBacklogVerdicts(shared: boolean) {
  const client = createServiceClient(TasteService)
  return useSWR<ListBacklogVerdictsResponse, Error>(swrKeys.tasteBacklog(shared), () =>
    client.listBacklogVerdicts(sharedField(shared))
  )
}

/** Keep dismisses an item's verdict; the list drops it once the server has it. */
export function useKeepBacklogItem(shared: boolean) {
  const client = createServiceClient(TasteService)
  const { mutate } = useSWRConfig()
  return async (app: string, itemId: string) => {
    await client.keepBacklogItem({ app, itemId, ...sharedField(shared) })
    await mutate<ListBacklogVerdictsResponse>(
      swrKeys.tasteBacklog(shared),
      (current) =>
        current && {
          ...current,
          verdicts: current.verdicts.filter((v) => !(v.app === app && v.itemId === itemId))
        }
    )
  }
}
