import {
  redirect,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { accepted, answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { SettingsSection } from '@/components/ui/settings-section'
import { ErrorState } from '@/components/ui/states'
import { TogglePill } from '@/components/ui/toggle-pill'
import { listHref } from '@/lib/listScope'
import { moviesOn } from '../app'
import TmdbAttribution from '../components/TmdbAttribution'
import { isShared, moviesApi, type Schemas } from '../lib/api.server'
import { logoUrl } from '../lib/format'
import { keepPlaceSubmit } from '@platform/lib/keepPlace'

export async function loader(visit: LoaderFunctionArgs) {
  const answer = await moviesApi(visit).GET('/services')
  // The list comes from TMDB, which can be away.
  const services = answer.response.status >= 500 ? null : answered(visit, answer)
  return { services, shared: isShared(visit) }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const params = { path: { id: Number(text(form, 'id')) } }
  const api = moviesApi(visit)
  accepted(
    visit,
    text(form, 'intent') === 'remove'
      ? await api.DELETE('/services/{id}', { params })
      : await api.PUT('/services/{id}', { params })
  )
  return redirect(listHref('/settings', isShared(visit)))
}

type ServicePillProps = { service: Schemas['Service'] }

function ServicePill({ service: { id, name, logoPath, mine } }: ServicePillProps) {
  return (
    <form method="post" data-keep-place onSubmit={keepPlaceSubmit}>
      <Input type="hidden" name="id" value={id} readOnly />
      <Input type="hidden" name="anchor" value="" readOnly />
      <TogglePill
        type="submit"
        name="intent"
        value={mine ? 'remove' : 'add'}
        active={mine}
        className="text-fg"
        label={
          <span className="flex items-center gap-2">
            {logoPath && (
              <img
                src={logoUrl(logoPath)}
                alt=""
                width={24}
                height={24}
                loading="lazy"
                className="rounded"
              />
            )}
            {name}
          </span>
        }
      />
    </form>
  )
}

export default function SettingsPage() {
  const { services, shared } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={moviesOn(shared)} current={listHref('/settings', shared)}>
      <title>Movies settings</title>
      <PageHeader title="Settings" />
      <SettingsSection
        title="Streaming services"
        description="Titles you can watch on them without renting or buying are marked in your own backlog and can be filtered."
      >
        {services ? (
          <ul aria-label="Streaming services" className="flex flex-wrap gap-2">
            {services.map((service) => (
              <li key={service.id}>
                <ServicePill service={service} />
              </li>
            ))}
          </ul>
        ) : (
          <ErrorState what="services" />
        )}
      </SettingsSection>
      <TmdbAttribution />
    </AppFrame>
  )
}
