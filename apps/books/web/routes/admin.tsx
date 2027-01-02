import {
  redirect,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { accepted, answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Button } from '@/components/ui/button'
import { PageHeader, PageHeaderLink } from '@/components/ui/page-header'
import { SettingsSection, SettingsSections } from '@/components/ui/settings-section'
import { books } from '../app'
import { CatalogueScan } from '../components/CatalogueScan'
import { SourceCounts } from '../components/SourceCounts'
import { booksApi, refuse } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const api = booksApi(visit)
  const [scan, stats] = await Promise.all([
    api.GET('/books/catalog/scan'),
    api.GET('/books/catalog/stats')
  ])
  return {
    scan: answered(visit, scan),
    stats: answered(visit, stats),
    timeZone: visitorTimeZone(visit.request)
  }
}

export async function action(visit: ActionFunctionArgs) {
  const intent = text(await visit.request.formData(), 'intent')
  const api = booksApi(visit)
  if (intent === 'stop') accepted(visit, await api.DELETE('/books/catalog/scan'))
  else if (intent === 'scan' || intent === 'scan-all') {
    const body = { everything: intent === 'scan-all' }
    accepted(visit, await api.POST('/books/catalog/scan', { body }))
  } else if (intent === 'storage-scan') {
    accepted(visit, await api.POST('/books/storage/scan'))
  } else refuse()
  return redirect('/admin')
}

export default function AdminPage() {
  const { scan, stats, timeZone } = useLoaderData<typeof loader>()
  const { running } = scan
  return (
    <AppFrame app={books} current="/settings">
      <title>Catalogue</title>
      <PageHeader
        breadcrumb={[{ label: 'Settings', href: '/settings' }, { label: 'Catalogue' }]}
        title="Catalogue"
      />
      <SettingsSections>
        <SettingsSection
          title="Look books up"
          description="Asks other sites about the books, to compare with what is known here."
        >
          <CatalogueScan scan={scan} timeZone={timeZone} />
          <form method="post" className="flex flex-wrap gap-2">
            {running ? (
              <Button type="submit" name="intent" value="stop" variant="secondary">
                Stop
              </Button>
            ) : (
              <>
                <Button type="submit" name="intent" value="scan">
                  Look up new books
                </Button>
                <Button type="submit" name="intent" value="scan-all" variant="secondary">
                  Look everything up again
                </Button>
              </>
            )}
          </form>
          <div>
            <PageHeaderLink href="/admin/review">Review what was found</PageHeaderLink>
          </div>
        </SettingsSection>
        <SettingsSection
          title="Files without a book"
          description="Looks for files in storage that belong to no book. This also runs every day."
        >
          <form method="post" className="flex flex-wrap gap-2">
            <Button type="submit" name="intent" value="storage-scan" variant="secondary">
              Look for files now
            </Button>
          </form>
        </SettingsSection>
        <SettingsSection title="Duplicates" description="Books that are in the catalogue twice.">
          <div>
            <PageHeaderLink href="/admin/duplicates">Merge duplicates</PageHeaderLink>
          </div>
        </SettingsSection>
        <SettingsSection title="What other sites know">
          <SourceCounts stats={stats} />
        </SettingsSection>
      </SettingsSections>
      <div className="mt-6">
        <TimeZoneNote timeZone={timeZone} />
      </div>
    </AppFrame>
  )
}
