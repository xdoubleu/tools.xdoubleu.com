import type { LoaderFunctionArgs } from 'react-router'
import { previewQuickTask } from '../lib/quickAdd.server'

/** The live preview of a quick-add line, asked while someone types it. */
export async function loader(visit: LoaderFunctionArgs) {
  const line = new URL(visit.request.url).searchParams.get('line') ?? ''
  const parsed = await previewQuickTask(visit, line)
  return Response.json(parsed, { headers: { 'Cache-Control': 'no-store' } })
}
