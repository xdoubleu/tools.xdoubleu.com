import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type HeadersArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { accepted, answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { showDate } from '@platform/lib/times'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { PageHeader, PageHeaderLink } from '@/components/ui/page-header'
import { SettingsSection, SettingsSections } from '@/components/ui/settings-section'
import { EmptyState } from '@/components/ui/states'
import { books } from '../app'
import koboScript from '../browser/kobo.tsx?worker&url'
import offlineScript from '../browser/offlineBooks.tsx?worker&url'
import script from '../browser/upload.tsx?worker&url'
import { Problem } from '../components/Problem'
import { Unfold } from '../components/Unfold'
import { afterForm, booksApi, isAdmin, problemWith, type Schemas } from '../lib/api.server'
import { allowing, FILE_STORE } from '../lib/contentSecurity'
import { KOBO_HELPER, KOBO_ID } from '../lib/kobo'
import { OFFLINE_BOOKS_ID } from '../lib/offlineBooks'
import { UPLOAD_ID } from '../lib/upload'
import { plural } from '../lib/volumes'

/** The uploader sends books straight to the store; a Kobo is changed by a helper on the Mac. */
export const headers = ({ parentHeaders }: HeadersArgs) =>
  allowing(parentHeaders, { 'connect-src': [FILE_STORE, KOBO_HELPER] })

/** What to say after a Kobo was changed. */
const KOBO_SAYS: Partial<Record<string, string>> = {
  connected: 'Connected. Eject your Kobo safely and unplug it; it then syncs with Books.',
  restored: 'Your Kobo syncs with only the Kobo store again. Eject it safely and unplug it.',
  'gateway-key': 'The Kobo Gateway will update itself from Books.',
  'gateway-key-forgotten': 'The Kobo Gateway will no longer update itself.'
}

export async function loader(visit: LoaderFunctionArgs) {
  const [devices, admin] = await Promise.all([
    booksApi(visit).GET('/books/kobo/devices'),
    isAdmin(visit)
  ])
  const { searchParams } = new URL(visit.request.url)
  const imported = searchParams.get('imported')
  return {
    devices: answered(visit, devices),
    admin,
    imported: imported && /^\d+$/.test(imported) ? Number(imported) : undefined,
    kobo: KOBO_SAYS[searchParams.get('kobo') ?? ''],
    timeZone: visitorTimeZone(visit.request)
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const api = booksApi(visit)
  if (text(form, 'intent') === 'disconnect') {
    const params = { path: { id: text(form, 'device') } }
    accepted(visit, await api.DELETE('/books/kobo/devices/{id}', { params }))
    return redirect('/settings')
  }
  if (text(form, 'intent') === 'logging-on') {
    const params = { path: { id: text(form, 'device') } }
    accepted(visit, await api.PUT('/books/kobo/devices/{id}/logging', { params }))
    return afterForm(visit, form)
  }
  if (text(form, 'intent') === 'logging-off') {
    const params = { path: { id: text(form, 'device') } }
    accepted(visit, await api.DELETE('/books/kobo/devices/{id}/logging', { params }))
    return afterForm(visit, form)
  }
  const file = form.get('csv')
  if (!(file instanceof File) || file.size === 0) {
    return data({ error: 'Choose a CSV file first.' }, 422)
  }
  const answer = await api.POST('/books/import', { body: { csv: await file.text() } })
  const problem = problemWith(visit, answer)
  if (problem) return data({ error: problem }, 422)
  return redirect(`/settings?imported=${answered(visit, answer).books}`)
}

type DeviceProps = { device: Schemas['Device']; timeZone: string }

const Logging = ({ id, logging }: Pick<Schemas['Device'], 'id' | 'logging'>) => (
  <div className="space-y-2 py-2">
    <p className="text-sm text-muted">
      {logging ? 'Debug logging is on. Turning it off deletes the log.' : 'Debug logging is off.'}
    </p>
    <div className="flex flex-wrap items-center gap-2">
      <KeepPlaceForm anchor={`kobo-${id}`} fields={{ device: id }}>
        <Button
          type="submit"
          name="intent"
          value={logging ? 'logging-off' : 'logging-on'}
          variant="secondary"
        >
          {logging ? 'Turn logging off' : 'Turn logging on'}
        </Button>
      </KeepPlaceForm>
      <PageHeaderLink href={`/settings/kobos/${id}/log`}>Read the log</PageHeaderLink>
    </div>
  </div>
)

const Device = ({ device: { id, name, serial, lastSeenAt, logging }, timeZone }: DeviceProps) => (
  <Card id={`kobo-${id}`}>
    <p className="break-words font-medium">{name}</p>
    <p className="text-sm text-muted">
      {[
        serial && `Serial ${serial}`,
        lastSeenAt ? `Last synced ${showDate(lastSeenAt, timeZone)}` : 'Never synced'
      ]
        .filter(Boolean)
        .join(' · ')}
    </p>
    <Logging id={id} logging={logging} />
    <Unfold title="Disconnect…">
      <form method="post" className="space-y-2">
        <Input type="hidden" name="device" value={id} readOnly />
        <p className="text-sm text-muted">It can’t sync any more until you set it up again.</p>
        <Button type="submit" name="intent" value="disconnect" variant="destructive">
          Disconnect
        </Button>
      </form>
    </Unfold>
  </Card>
)

export default function SettingsPage() {
  const { devices, admin, imported, kobo, timeZone } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  return (
    <AppFrame app={books} current="/settings">
      <title>Books settings</title>
      <PageHeader title="Settings" />
      <Problem attempt={attempt} />
      {imported !== undefined && !attempt && (
        <Alert tone="success" className="mb-4">{`Imported ${plural(imported, 'book')}.`}</Alert>
      )}
      <SettingsSections>
        <SettingsSection
          title="Upload ebooks"
          description="EPUB or PDF files. Books are recognized by themselves and added to your library."
        >
          <div id={UPLOAD_ID}>
            <noscript>Uploading needs JavaScript.</noscript>
          </div>
        </SettingsSection>
        <SettingsSection
          title="Import books"
          description="Your library from a CSV export of Goodreads, or one like it."
        >
          <form
            method="post"
            encType="multipart/form-data"
            className="flex flex-wrap items-center gap-2"
          >
            <Input type="file" name="csv" accept=".csv,text/csv" aria-label="CSV file" required />
            <Button type="submit" variant="secondary">
              Import
            </Button>
          </form>
        </SettingsSection>
        <SettingsSection
          title="Offline books"
          description="Books you open are kept on this device for reading without a connection."
        >
          <div id={OFFLINE_BOOKS_ID}>
            <noscript>Keeping and listing books offline needs JavaScript.</noscript>
          </div>
        </SettingsSection>
        <SettingsSection title="Kobo" description="The devices that get your books.">
          {kobo && !attempt && <Alert tone="success">{kobo}</Alert>}
          {devices.length === 0 && (
            <EmptyState placement="inline">No Kobo connected yet.</EmptyState>
          )}
          {devices.map((device) => (
            <Device key={device.id} device={device} timeZone={timeZone} />
          ))}
          <div id={KOBO_ID}>
            <noscript>Connecting a Kobo needs JavaScript.</noscript>
          </div>
          <TimeZoneNote timeZone={timeZone} />
        </SettingsSection>
        {admin && (
          <SettingsSection title="Catalogue" description="What everyone’s books share.">
            <div>
              <PageHeaderLink href="/admin">Look after the catalogue</PageHeaderLink>
            </div>
          </SettingsSection>
        )}
      </SettingsSections>
      <script src="/env.js" />
      <script type="module" src={script} />
      <script type="module" src={koboScript} />
      <script type="module" src={offlineScript} />
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
