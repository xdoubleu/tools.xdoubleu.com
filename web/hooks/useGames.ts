import { useCallback, useMemo } from 'react'
import useSWR from 'swr'
import { createServiceClient } from '@/lib/client'
import { getApiUrl } from '@/lib/env'
import { swrKeys } from '@/lib/swrKeys'
import { GamesService } from '@/lib/gen/games/v1/games_pb'
import type {
  GetSteamResponse,
  GetSteamGameResponse,
  GetSteamDistributionResponse,
  GetRecentlyActiveGamesResponse,
  GetWishlistResponse,
  GetIntegrationsResponse,
  Integrations
} from '@/lib/gen/games/v1/games_pb'

export function useSteam() {
  const client = createServiceClient(GamesService)
  return useSWR<GetSteamResponse, Error>(swrKeys.games, () => client.getSteam({}))
}

export function useSteamGame(gameId: number) {
  const client = createServiceClient(GamesService)
  return useSWR<GetSteamGameResponse, Error>(gameId ? swrKeys.game(gameId) : null, () =>
    client.getSteamGame({ gameId })
  )
}

export function useSteamDistribution(bucket: number) {
  const client = createServiceClient(GamesService)
  return useSWR<GetSteamDistributionResponse, Error>(swrKeys.gamesDistribution(bucket), () =>
    client.getSteamDistribution({ bucket })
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
