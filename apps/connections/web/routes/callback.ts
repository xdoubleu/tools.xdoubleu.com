import { redirect, type LoaderFunctionArgs } from 'react-router'
import { connectionsApi } from '../lib/api.server'
import { siteOf } from '../lib/sites'

/** Where the other service sends someone back to. It always leads on, so the answer in the address doesn't stay in sight. */
export async function loader(visit: LoaderFunctionArgs) {
  const id = String(visit.params.site)
  const site = siteOf(id)
  if (!site) throw new Response(null, { status: 404 })
  const query = new URL(visit.request.url).search.slice(1)
  const { response } = await connectionsApi(visit).PUT(`/${site.owner}/{site}`, {
    params: { path: { site: id } },
    body: { query }
  })
  return redirect(`/?${response.ok ? 'connected' : 'failed'}=${id}`)
}
