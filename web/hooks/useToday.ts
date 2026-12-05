import useSWR from 'swr'
import { createServiceClient } from '@/lib/client'
import { HomeService } from '@/lib/gen/home/v1/home_pb'
import type { GetTodayResponse } from '@/lib/gen/home/v1/home_pb'
import { swrKeys } from '@/lib/swrKeys'

/** The Today summary: one block per app the user can use. */
export function useToday() {
  const client = createServiceClient(HomeService)
  return useSWR<GetTodayResponse, Error>(swrKeys.today, () => client.getToday({}))
}
