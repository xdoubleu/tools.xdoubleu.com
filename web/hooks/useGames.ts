import { useCallback, useMemo } from 'react'
import useSWR from 'swr'
import { createServiceClient } from '@/lib/client'
import { getApiUrl } from '@/lib/env'
import { swrKeys } from '@/lib/swrKeys'
import { GamesService, PlayMode } from '@/lib/gen/games/v1/games_pb'
import type {
  GetSteamResponse,
  GetSteamGameResponse,
  GetSteamDistributionResponse,
  GetRecentlyActiveGamesResponse,
  GetWishlistResponse,
  GetSeriesResponse,
  GetIntegrationsResponse,
  Integrations
} from '@/lib/gen/games/v1/games_pb'

/** The All/Solo/Co-op filter shared by the library, stats panel and distribution. */
export type SteamMode = 'all' | 'solo' | 'co-op'

const PLAY_MODE: Record<SteamMode, PlayMode> = {
  all: PlayMode.ALL,
  solo: PlayMode.SOLO,
  'co-op': PlayMode.CO_OP
}

export function useSteam(mode: SteamMode = 'all') {
  const client = createServiceClient(GamesService)
  const key = mode === 'all' ? swrKeys.games : swrKeys.gamesByMode(mode)
  return useSWR<GetSteamResponse, Error>(key, () =>
    client.getSteam(mode === 'all' ? {} : { mode: PLAY_MODE[mode] })
  )
}

export function useSteamGame(gameId: number) {
  const client = createServiceClient(GamesService)
  return useSWR<GetSteamGameResponse, Error>(gameId ? swrKeys.game(gameId) : null, () =>
    client.getSteamGame({ gameId })
  )
}

export function useSteamDistribution(bucket: number, mode: SteamMode = 'all') {
  const client = createServiceClient(GamesService)
  return useSWR<GetSteamDistributionResponse, Error>(swrKeys.gamesDistribution(bucket, mode), () =>
    client.getSteamDistribution(mode === 'all' ? { bucket } : { bucket, mode: PLAY_MODE[mode] })
  )
}

export function useSteamProgress(dateStart?: string, dateEnd?: string) {
  const client = createServiceClient(GamesService)
  return useSWR<GetSteamResponse, Error>(swrKeys.gamesProgress(dateStart, dateEnd), () =>
    client.getSteam({ dateStart, dateEnd })
  )
}

export function useRecentlyActiveGames() {
  const client = createServiceClient(GamesService)
  return useSWR<GetRecentlyActiveGamesResponse, Error>(swrKeys.gamesRecent, () =>
    client.getRecentlyActiveGames({})
  )
}

export function useWishlist() {
  const client = createServiceClient(GamesService)
  return useSWR<GetWishlistResponse, Error>(swrKeys.gamesWishlist, () => client.getWishlist({}))
}

export function useSeries() {
  const client = createServiceClient(GamesService)
  return useSWR<GetSeriesResponse, Error>(swrKeys.gamesSeries, () => client.getSeries({}))
}

export function useSetGameFavourite() {
  const client = createServiceClient(GamesService)
  return (gameId: number, favourite: boolean) => client.setGameFavourite({ gameId, favourite })
}

export function useSetGameCoOp() {
  const client = createServiceClient(GamesService)
  return (gameId: number, coOp: boolean) => client.setGameCoOp({ gameId, coOp })
}

// Must be stable: SteamGameClient's poll interval depends on it.
export function useRefreshSteamGame() {
  const client = useMemo(() => createServiceClient(GamesService), [])
  return useCallback((gameId: number) => client.refreshSteamGame({ gameId }), [client])
}

export function useRefreshSteam() {
  return () =>
    fetch(`${getApiUrl()}/games/api/progress/steam/refresh`, {
      method: 'POST',
      credentials: 'include'
    })
}

export function useIntegrations() {
  const client = createServiceClient(GamesService)
  return useSWR<GetIntegrationsResponse, Error>(
    swrKeys.gamesIntegrations,
    () => client.getIntegrations({}),
    {
      revalidateOnFocus: false,
      revalidateOnReconnect: false
    }
  )
}

export function useSaveIntegrations() {
  const client = createServiceClient(GamesService)
  return (integrations: Integrations) => client.saveIntegrations({ integrations })
}
