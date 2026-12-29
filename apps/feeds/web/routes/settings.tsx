import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { anchor, text } from '@platform/lib/forms'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { PageHeader } from '@/components/ui/page-header'
import { SettingsSection, SettingsSections } from '@/components/ui/settings-section'
import { feeds } from '../app'
import { FilterRules, type TypedRule } from '../components/FilterRules'
import { SuggestedRules } from '../components/SuggestedRules'
import { feedsApi, loadNames } from '../lib/api.server'
import { filteredMessage } from '../lib/filteredMessage'

export async function loader(visit: LoaderFunctionArgs) {
  const api = feedsApi(visit)
  const [settings, rules, suggestions, names] = await Promise.all([
    api.GET('/feeds/settings'),
    api.GET('/feeds/rules'),
    api.GET('/feeds/suggestions/rules'),
    loadNames(visit)
  ])
  const { searchParams } = new URL(visit.request.url)
  const hid = searchParams.get('hid')
  return {
    ...answered(visit, settings),
    rules: answered(visit, rules),
    suggestions: answered(visit, suggestions),
    names,
    notice: hid === null ? searchParams.has('saved') && 'Saved.' : filteredMessage(Number(hid))
  }
}

const PROBLEMS: Partial<Record<number, string>> = {
  409: 'That rule already exists.',
  422: 'Fill in what to match, in at most 200 characters.'
}

async function addRule(visit: Visit, form: FormData) {
  const typed: TypedRule = {
    feed: text(form, 'feed') || undefined,
    kind: text(form, 'kind') === 'category' ? 'category' : 'title',
    value: text(form, 'value')
  }
  const answer = await feedsApi(visit).POST('/feeds/rules', { body: typed })
  const problem = PROBLEMS[answer.response.status]
  if (problem) return data({ problem, typed }, 400)
  return redirect(`/settings?hid=${answered(visit, answer).hidden}`)
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const api = feedsApi(visit)
  switch (text(form, 'intent')) {
    case 'add-rule':
      return addRule(visit, form)
    case 'delete': {
      const params = { path: { id: text(form, 'id') } }
      accepted(visit, await api.DELETE('/feeds/rules/{id}', { params }))
      break
    }
    case 'dismiss': {
      const query = { feed: text(form, 'feed'), category: text(form, 'value') }
      accepted(visit, await api.DELETE('/feeds/suggestions/rules', { params: { query } }))
      break
    }
    case 'save': {
      const body = {
        dailyEmail: text(form, 'dailyEmail') !== '',
        problemEmail: text(form, 'problemEmail') !== ''
      }
      accepted(visit, await api.PUT('/feeds/settings', { body }))
      return redirect('/settings?saved')
    }
    default:
      throw new Response(null, { status: 400 })
  }
  return redirect(`/settings${anchor(form)}`)
}

export default function SettingsPage() {
  const { dailyEmail, problemEmail, rules, suggestions, names, notice } =
    useLoaderData<typeof loader>()
  const refused = useActionData<typeof action>()
  return (
    <AppFrame app={feeds} current="/settings">
      <title>Feeds settings</title>
      <PageHeader title="Settings" />
      {notice && !refused && (
        <Alert tone="success" className="mb-6">
          {notice}
        </Alert>
      )}
      <SettingsSections>
        <SettingsSection
          title="Emails"
          description="The morning email with your top 5 unread items, and a note when a feed breaks or goes quiet."
        >
          <KeepPlaceForm anchor="" className="flex flex-wrap items-center gap-4">
            <Checkbox
              name="dailyEmail"
              value="on"
              defaultChecked={dailyEmail}
              label="Email me my top items every morning"
            />
            <Checkbox
              name="problemEmail"
              value="on"
              defaultChecked={problemEmail}
              label="Email me when a feed breaks or goes quiet"
            />
            <Button type="submit" name="intent" value="save" variant="secondary">
              Save
            </Button>
          </KeepPlaceForm>
        </SettingsSection>
        <SuggestedRules suggestions={suggestions} />
        <SettingsSection
          title="Filter rules"
          description="Hide items from the stream. A new rule also hides matching unread items you already have; read, bookmarked and dismissed items are never touched."
        >
          <FilterRules
            rules={rules}
            names={names}
            typed={refused?.typed}
            problem={refused?.problem}
          />
        </SettingsSection>
      </SettingsSections>
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
