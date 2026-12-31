import {
  redirect,
  useLoaderData,
  type ActionFunctionArgs,
  type HeadersArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { PageHeader } from '@/components/ui/page-header'
import { SettingsSection, SettingsSections } from '@/components/ui/settings-section'
import { connections as app } from '../app'
import { Notice } from '../components/Notice'
import { SiteRow } from '../components/SiteRow'
import { connectionsApi } from '../lib/api.server'
import { signInAddresses, siteOf } from '../lib/sites'

/** "Connect" is a form that leads to the other service, which the page has to allow. */
export function headers({ parentHeaders }: HeadersArgs) {
  const own = new Headers(parentHeaders)
  const policy = own.get('Content-Security-Policy') ?? ''
  own.set(
    'Content-Security-Policy',
    policy.replace("form-action 'self'", `form-action 'self' ${signInAddresses}`)
  )
  return own
}

export async function loader(visit: LoaderFunctionArgs) {
  const api = connectionsApi(visit)
  const [personal, platform] = await Promise.all([api.GET('/personal'), api.GET('/platform')])
  // Someone may see one part, or both. Without either there is no page.
  const refused = [personal, platform].filter(({ response }) => response.status === 403)
  const { searchParams } = new URL(visit.request.url)
  return {
    personal: refused.length === 1 && refused[0] === personal ? [] : answered(visit, personal),
    platform: platform.response.status === 403 ? [] : answered(visit, platform),
    connected: searchParams.get('connected'),
    failed: searchParams.get('failed'),
    left: searchParams.get('left'),
    timeZone: visitorTimeZone(visit.request)
  }
}

function textIn(form: FormData, name: string) {
  const field = form.get(name)
  return typeof field === 'string' ? field : ''
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const id = textIn(form, 'site')
  const site = siteOf(id)
  if (!site) throw new Response(null, { status: 404 })
  const api = connectionsApi(visit)
  const params = { path: { site: id } }
  if (form.get('intent') === 'connect') {
    const { url } = answered(visit, await api.POST(`/${site.owner}/{site}/sign-in`, { params }))
    return redirect(url)
  }
  const answer = await api.DELETE(`/${site.owner}/{site}`, { params })
  // Already gone, as in another tab.
  if (answer.response.status === 404) return redirect('/')
  const { cancelled } = answered(visit, answer)
  return redirect(cancelled ? '/' : `/?left=${id}`)
}

export default function ConnectionsPage() {
  const { personal, platform, timeZone, ...result } = useLoaderData<typeof loader>()
  const sections = [
    {
      title: 'Yours',
      description: 'Only for you, and only for the apps you have.',
      list: personal
    },
    {
      title: 'The platform’s',
      description: 'For everyone at once. Only admins see these.',
      list: platform
    }
  ].filter(({ list }) => list.length > 0)

  return (
    <AppFrame app={app} current="/">
      <title>Connections</title>
      <PageHeader title="Connections" description="Your accounts at other services." />
      <div className="space-y-8">
        <Notice {...result} />
        <SettingsSections>
          {sections.map(({ title, description, list }) => (
            <SettingsSection key={title} title={title} description={description}>
              {list.map((connection) => (
                <SiteRow key={connection.site} connection={connection} timeZone={timeZone} />
              ))}
            </SettingsSection>
          ))}
        </SettingsSections>
        {sections.length === 0 && (
          <p className="text-sm text-muted">None of your apps needs an account elsewhere.</p>
        )}
      </div>
    </AppFrame>
  )
}
