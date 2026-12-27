import { useEffect } from 'react'
import { SWRConfig } from 'swr'
import { startAnalytics } from '@/lib/analytics'
import { persistMiddleware } from '@/lib/offline/persist'
import { claimOfflineData } from '@/lib/offline/session'

type SWRProviderProps = { children: React.ReactNode }

// Responses are saved for offline use (lib/offline/persist.ts).
export default function SWRProvider({ children }: SWRProviderProps) {
  return <SWRConfig value={{ use: [persistMiddleware] }}>{children}</SWRConfig>
}

/** Per-user side effects of being signed in: analytics and offline ownership. */
export function useSessionEffects(userId: string | undefined) {
  useEffect(() => {
    if (userId) startAnalytics(userId)
  }, [userId])

  useEffect(() => {
    if (userId) void claimOfflineData(userId)
  }, [userId])
}
