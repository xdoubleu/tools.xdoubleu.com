import type { Schemas } from './api.server'

/** What a quick-add line would become, as the server parses it. */
export async function previewQuickAdd(
  line: string,
  signal?: AbortSignal
): Promise<Schemas['Parsed']> {
  const query = new URLSearchParams({ line })
  const response = await fetch(`/quick-add/preview?${query}`, { signal })
  if (!response.ok) throw new Error(`Could not preview the task (${response.status}).`)
  const parsed: Schemas['Parsed'] = await response.json()
  return parsed
}
