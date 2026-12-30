type Connect = { step: 'connect'; name: string; serial: string }
type Undo = { step: 'undo'; id: string }
type Forget = { step: 'forget'; serial: string }

/** Connects a Kobo, undoes that, or forgets every one with a serial number. */
export type KoboStep = Connect | Undo | Forget

/** The element that connecting a Kobo is put in. */
export const KOBO_ID = 'connect-kobo'

/** The element that connects the Kobo after Pocket ID sends the visitor back. */
export const KOBO_CALLBACK_ID = 'connect-kobo-callback'

/** The helper on someone's Mac that changes a Kobo over USB. */
export const KOBO_HELPER = 'https://127.0.0.1:41132'

/** The Books image serves the helper; the old site keeps its copy for old helpers. */
export const HELPER_DOWNLOAD = '/downloads/kobo-gateway.dmg'

/** Whether a Kobo that syncs with this address syncs with us, also from before Books moved. */
export function syncsWithUs(endpoint: string, here: string): boolean {
  return [here, 'https://tools.xdoubleu.com'].some((ours) =>
    endpoint.startsWith(`${ours}/books/kobo/`)
  )
}
