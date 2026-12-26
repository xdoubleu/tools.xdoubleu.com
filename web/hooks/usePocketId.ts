import useSWR from 'swr'
import { createServiceClient } from '@/lib/client'
import { AuthService } from '@/lib/gen/auth/v1/auth_pb'
import { swrKeys } from '@/lib/swrKeys'

/** Which Pocket ID account the signed-in person linked, if any. */
export function usePocketIdLink() {
  const client = createServiceClient(AuthService)
  return useSWR(swrKeys.pocketIdLink, async () => {
    const { linked, username } = await client.getPocketIDLink({})
    return { linked, username }
  })
}

/** Returns where to send the browser to link an account. Needs a recent sign-in. */
export function useBeginPocketIdLink() {
  const client = createServiceClient(AuthService)
  return async () => (await client.beginPocketIDLink({})).url
}

/** Removes the link. Needs a recent sign-in. */
export function useUnlinkPocketId() {
  const client = createServiceClient(AuthService)
  return () => client.unlinkPocketID({})
}
