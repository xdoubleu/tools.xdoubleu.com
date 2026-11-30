import useSWR from 'swr'
import { setTabPinsWrite } from '@/lib/account/offlineWrites'
import { createServiceClient } from '@/lib/client'
import { AuthService } from '@/lib/gen/auth/v1/auth_pb'
import { enqueueWrite, sendWrite } from '@/lib/offline/outbox'
import { swrKeys } from '@/lib/swrKeys'

export function useSignIn() {
  const client = createServiceClient(AuthService)
  return (email: string, password: string, rememberMe: boolean, redirect: string) =>
    client.signIn({ email, password, rememberMe, redirect })
}

export function useSignOut() {
  const client = createServiceClient(AuthService)
  return () => client.signOut({})
}

export function useForgotPassword() {
  const client = createServiceClient(AuthService)
  return (email: string) => client.forgotPassword({ email })
}

/** Emails a one-time link that lets someone without a working passkey add a new one. Always succeeds for a well-formed request, known email or not. */
export function useRequestPasskeyRecovery() {
  const client = createServiceClient(AuthService)
  return (email: string) => client.requestPasskeyRecovery({ email })
}

/** Opens the emailed link: the api sets a restricted session that can only register a passkey. */
export function useRedeemPasskeyRecovery() {
  const client = createServiceClient(AuthService)
  return (token: string) => client.redeemPasskeyRecovery({ token })
}

export function useExchangeToken() {
  const client = createServiceClient(AuthService)
  return (accessToken: string, refreshToken: string) =>
    client.exchangeToken({ accessToken, refreshToken })
}

export function useUpdatePassword() {
  const client = createServiceClient(AuthService)
  return (currentPassword: string, newPassword: string) =>
    client.updatePassword({ currentPassword, newPassword })
}

export function useResetPassword() {
  const client = createServiceClient(AuthService)
  return (token: string, newPassword: string) => client.resetPassword({ token, newPassword })
}

export function useRegenerateRecoveryCodes() {
  const client = createServiceClient(AuthService)
  return (code: string) => client.regenerateRecoveryCodes({ code })
}

/** Saves the tab bar apps; the cached user shows them at once, even offline. Throws if the server refuses. */
export function useSetTabPins() {
  return async (tabPins: string[]) => {
    await sendWrite(enqueueWrite(setTabPinsWrite, { tabPins }))
  }
}

/** Reports the user switching to an app; fire and forget, since it only ranks default pins. */
export function useRecordAppOpen() {
  const client = createServiceClient(AuthService)
  return (app: string) => client.recordAppOpen({ app })
}

export function useMFAChallenge() {
  const client = createServiceClient(AuthService)
  return (code: string) => client.mFAChallenge({ code })
}

export function useMFAEnroll() {
  const client = createServiceClient(AuthService)
  return () => client.mFAEnroll({})
}

export function useMFAEnrollVerify() {
  const client = createServiceClient(AuthService)
  return (factorId: string, code: string) => client.mFAEnrollVerify({ factorId, code })
}

export function useMFAUnenroll() {
  const client = createServiceClient(AuthService)
  return (code: string) => client.mFAUnenroll({ code })
}

export function useCurrentUser() {
  const client = createServiceClient(AuthService)
  return useSWR(swrKeys.currentUser, () => client.getCurrentUser({}), {
    revalidateOnFocus: false
  })
}

export function usePasskeys() {
  const client = createServiceClient(AuthService)
  return useSWR(swrKeys.passkeys, async () => {
    const { passkeys, hasPassword } = await client.listPasskeys({})
    return { passkeys, hasPassword }
  })
}

/** Whether to offer a first passkey after a password sign-in: none yet, not snoozed, not dismissed too often. */
export function usePasskeyOffer() {
  const client = createServiceClient(AuthService)
  return async () => (await client.getPasskeyOffer({})).offer
}

/** "Not now" on the passkey offer: snoozes it for 30 days. */
export function useDismissPasskeyOffer() {
  const client = createServiceClient(AuthService)
  return () => client.dismissPasskeyOffer({})
}

export function useRenamePasskey() {
  const client = createServiceClient(AuthService)
  return (id: string, name: string) => client.renamePasskey({ id, name })
}

export function useRemovePasskey() {
  const client = createServiceClient(AuthService)
  return (id: string) => client.removePasskey({ id })
}

/** Removes the password and TOTP setup; the server needs a passkey and a recent sign-in. */
export function useRemovePassword() {
  const client = createServiceClient(AuthService)
  return () => client.removePassword({})
}

/** Whether this browser can create passkeys through the JSON helpers of the WebAuthn API. */
export function passkeysSupported(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof PublicKeyCredential !== 'undefined' &&
    'parseCreationOptionsFromJSON' in PublicKeyCredential
  )
}

/** Creates a passkey: the server's challenge, the authenticator prompt, then the server's verification. The server names it. */
export function useRegisterPasskey() {
  const client = createServiceClient(AuthService)
  return async () => {
    const { optionsJson } = await client.passkeyRegisterBegin({})
    const credential = await navigator.credentials.create({
      publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(JSON.parse(optionsJson))
    })
    if (!(credential instanceof PublicKeyCredential)) throw new Error('No passkey was created.')
    return (
      await client.passkeyRegisterFinish({
        credentialJson: JSON.stringify(credential.toJSON())
      })
    ).passkey
  }
}

/** Whether this browser can sign in with a passkey through the JSON helpers of the WebAuthn API. */
export function passkeySignInSupported(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof PublicKeyCredential !== 'undefined' &&
    'parseRequestOptionsFromJSON' in PublicKeyCredential
  )
}

/** Whether the browser can offer passkeys in the autofill of a field marked `webauthn`. */
export async function conditionalPasskeyAvailable(): Promise<boolean> {
  if (!passkeySignInSupported()) return false
  return (await PublicKeyCredential.isConditionalMediationAvailable?.()) === true
}

/**
 * Signs in with a discoverable passkey, which counts as MFA: the server's challenge, the
 * authenticator prompt (or, when `conditional`, the field autofill), then the server's
 * verification, which sets the session cookies.
 */
export function usePasskeySignIn() {
  const client = createServiceClient(AuthService)
  return async (
    rememberMe: boolean,
    options: { conditional?: boolean; signal?: AbortSignal } = {}
  ) => {
    const { optionsJson } = await client.passkeySignInBegin({})
    const credential = await navigator.credentials.get({
      publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(JSON.parse(optionsJson)),
      ...(options.conditional ? { mediation: 'conditional' as const } : {}),
      signal: options.signal
    })
    if (!(credential instanceof PublicKeyCredential)) throw new Error('No passkey was used.')
    await client.passkeySignInFinish({
      credentialJson: JSON.stringify(credential.toJSON()),
      rememberMe
    })
  }
}

/** Emails a one-time link that verifies an address for a new account. Always succeeds for a well-formed request, known email or not. */
export function useRequestSignUp() {
  const client = createServiceClient(AuthService)
  return (email: string) => client.requestSignUp({ email })
}

/** Opens the emailed link: the api sets a restricted session that can only finish the sign-up, and returns the verified email. */
export function useRedeemSignUp() {
  const client = createServiceClient(AuthService)
  return async (token: string) => (await client.redeemSignUp({ token })).email
}

/** Creates the account: the server's challenge, the authenticator prompt, then the server's verification, which signs in. */
export function useSignUp() {
  const client = createServiceClient(AuthService)
  return async () => {
    const { optionsJson } = await client.signUpBegin({})
    const credential = await navigator.credentials.create({
      publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(JSON.parse(optionsJson))
    })
    if (!(credential instanceof PublicKeyCredential)) throw new Error('No passkey was created.')
    await client.signUpFinish({ credentialJson: JSON.stringify(credential.toJSON()) })
  }
}
