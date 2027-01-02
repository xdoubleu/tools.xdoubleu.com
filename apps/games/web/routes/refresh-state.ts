import type { LoaderFunctionArgs } from 'react-router'
import { answered } from '@platform/lib/api.server'
import { gamesApi } from '../lib/api.server'

/** How far a Steam refresh has got, for the page to ask while it runs. */
export async function loader(visit: LoaderFunctionArgs) {
  const state = answered(visit, await gamesApi(visit).GET('/refresh'))
  return Response.json(state, { headers: { 'Cache-Control': 'no-store' } })
}
