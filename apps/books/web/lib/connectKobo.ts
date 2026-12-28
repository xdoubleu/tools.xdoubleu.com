import { configureGateway, revertGateway, type GatewayKobo } from './gatewayClient'
import type { KoboStep } from './kobo'
import { KOBO_DEFAULT_ENDPOINT } from './koboConf'
import { defaultDeviceName } from './koboDevice'

type Answer = { id?: string; url?: string; error?: string }

async function ask(step: KoboStep): Promise<Answer> {
  const response = await fetch('/settings/kobos', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(step)
  })
  const answer: Answer = await response.json().catch(() => ({}))
  if (!response.ok) throw new Error(answer.error ?? `That didn’t work (${response.status}).`)
  return answer
}

/** Makes a Kobo sync with us. If it can't be changed, what it synced with keeps working. */
export async function connectKobo({ serial, volumePath }: GatewayKobo) {
  const { id = '', url = '' } = await ask({
    step: 'connect',
    name: defaultDeviceName(serial),
    serial
  })
  try {
    await configureGateway(url, volumePath)
  } catch (error) {
    await ask({ step: 'undo', id }).catch(() => undefined)
    throw error
  }
}

/** Makes a Kobo sync with only Kobo's own store again. */
export async function restoreKobo({ serial, volumePath }: GatewayKobo) {
  await revertGateway(KOBO_DEFAULT_ENDPOINT, volumePath)
  await ask({ step: 'forget', serial })
}
