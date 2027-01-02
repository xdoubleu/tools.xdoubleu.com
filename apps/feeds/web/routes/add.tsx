import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { CopyButton } from '@platform/components/CopyButton'
import { ChoiceLinks } from '@platform/components/ChoiceLinks'
import { answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { feeds } from '../app'
import { NewFeedFields, type Typed } from '../components/NewFeedFields'
import { feedsApi, loadFeeds } from '../lib/api.server'
import { KIND_ORDER, KINDS, kindOf, newFeed, problemOf } from '../lib/newFeed'

export async function loader(visit: LoaderFunctionArgs) {
  // Sends someone without access away.
  await loadFeeds(visit)
  return { kind: kindOf(new URL(visit.request.url).searchParams.get('kind')) }
}

type Result = { address: string; problem: string; typed: Typed }

const refused = (problem: string, form: FormData) => {
  const names = ['url', 'title', 'categories', 'keywords', 'author']
  const typed = Object.fromEntries(names.map((name) => [name, text(form, name)]))
  return data<Result>({ address: '', problem, typed }, 400)
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const body = newFeed(kindOf(text(form, 'kind')), form)
  if (!body) return refused('Fill in arXiv categories, such as cs.AI.', form)
  const answer = await feedsApi(visit).POST('/subscriptions', { body })
  const problem = problemOf(answer.response.status)
  if (problem) return refused(problem, form)
  const { address = '' } = answered(visit, answer)
  // The address is only known now, so this page shows it. It never goes in a link.
  if (address) return data<Result>({ address, problem: '', typed: {} })
  return redirect('/manage?added')
}

type NewAddressProps = { address: string }

function NewAddress({ address }: NewAddressProps) {
  return (
    <Alert tone="success" className="mb-6 space-y-2">
      <Field
        label="Subscribe to the newsletter with this address. Copy it now, it won’t be shown again:"
        htmlFor="address"
      >
        <div className="flex flex-wrap gap-2">
          <Input id="address" readOnly value={address} className="min-w-0 flex-1" />
          <CopyButton target="address" />
        </div>
      </Field>
      <Button asChild variant="link">
        <a href="/manage">See your feeds</a>
      </Button>
    </Alert>
  )
}

export default function AddPage() {
  const { kind } = useLoaderData<typeof loader>()
  const { address, problem, typed = {} } = useActionData<typeof action>() ?? {}
  return (
    <AppFrame app={feeds} current="/add">
      <title>Add a feed</title>
      <PageHeader title="Add a feed" />
      {address && <NewAddress address={address} />}
      <ChoiceLinks
        aria-label="Kind of feed"
        choices={KIND_ORDER.map((one) => ({
          href: `/add?kind=${one}`,
          label: KINDS[one].label,
          active: one === kind
        }))}
      />
      <form method="post" className="mt-4 space-y-4">
        <p className="text-sm text-muted">{KINDS[kind].hint}</p>
        <Input type="hidden" name="kind" value={kind} readOnly />
        <NewFeedFields kind={kind} typed={typed} />
        {problem && <Alert tone="danger">{problem}</Alert>}
        <Button type="submit">Subscribe</Button>
      </form>
    </AppFrame>
  )
}
