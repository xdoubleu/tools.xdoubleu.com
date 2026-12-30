import { text } from './forms'

export interface HookDraft {
  name: string
  url: string
}

export const NEW_HOOK: HookDraft = { name: '', url: '' }

interface HookBody {
  name: string
  url: string
}

export interface HookRead {
  draft: HookDraft
  body: HookBody
}

/** Reads the hook form and returns both what was typed and the body for the API. */
export function readHook(form: FormData): HookRead {
  const draft: HookDraft = {
    name: text(form, 'name'),
    url: text(form, 'url')
  }
  const body: HookBody = {
    name: draft.name,
    url: draft.url
  }
  return { draft, body }
}
