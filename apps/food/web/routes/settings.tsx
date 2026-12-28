import { Store, Tags } from 'lucide-react'
import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { Button } from '@/components/ui/button'
import { PageHeader } from '@/components/ui/page-header'
import { SettingsSection, SettingsSections } from '@/components/ui/settings-section'
import { food } from '../app'
import { NamedSection } from '../components/NamedSection'
import { foodApi } from '../lib/api.server'
import { changeNamed } from '../lib/named.server'

const PATH = '/shoppinglist/settings'

export async function loader(visit: LoaderFunctionArgs) {
  const api = foodApi(visit)
  const [categories, stores] = await Promise.all([
    api.GET('/food/categories'),
    api.GET('/food/stores')
  ])
  return { categories: answered(visit, categories), stores: answered(visit, stores) }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const kind = text(form, 'kind') === 'store' ? 'store' : 'category'
  const error = await changeNamed(visit, kind, form)
  return error ? data({ kind, error }, 400) : redirect(PATH)
}

export default function SettingsPage() {
  const { categories, stores } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  const errorOf = (kind: string) => (attempt?.kind === kind ? attempt.error : undefined)
  return (
    <AppFrame app={food}>
      <title>Shopping list settings</title>
      <PageHeader
        title="Settings"
        breadcrumb={[{ label: 'Shopping list', href: '/shoppinglist' }, { label: 'Settings' }]}
      />
      <SettingsSections>
        <SettingsSection
          title="Items"
          description="Give items a category, buy two names as one, or leave them off the list."
        >
          <Button asChild variant="secondary">
            <a href="/shoppinglist/items">All items</a>
          </Button>
        </SettingsSection>
        <NamedSection
          kind="category"
          title="Categories"
          description="Your family shares these."
          icon={Tags}
          list={categories}
          deleteNote="Its items then have no category, and it goes from the order of every store."
          error={errorOf('category')}
        />
        <NamedSection
          kind="store"
          title="Stores"
          description="Only yours. Open one to set in which order you walk past the categories."
          icon={Store}
          list={stores}
          deleteNote="Its order goes too."
          hrefOf={(id) => `/shoppinglist/stores/${id}`}
          error={errorOf('store')}
        />
      </SettingsSections>
    </AppFrame>
  )
}
