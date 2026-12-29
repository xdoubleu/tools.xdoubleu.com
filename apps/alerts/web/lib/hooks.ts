import type { Schemas } from './api.server'
import { text } from './forms'

export interface HookDraft {
  name: string
  url: string
  token: string
}

export const NEW_HOOK: HookDraft = { name: '', url: '', token: '' }

export interface HookBody {
  name: string
  url: string
  token?: string
}

export interface HookRead {
  draft: HookDraft
  body: HookBody
}

/** Reads the hook form; an empty token is left out of the update body. */
export function readHook(form: FormData): HookRead {
  const draft: HookDraft = {
    name: text(form, 'name'),
    url: text(form, 'url'),
    token: text(form, 'token')
  }
  const body: HookBody = {
    name: draft.name,
    url: draft.url,
    ...(draft.token ? { token: draft.token } : {})
  }
  return { draft, body }
}

export type Hook = Schemas['TodoHook']
