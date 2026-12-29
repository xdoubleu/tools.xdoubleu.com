import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { ConfirmDelete } from '@platform/components/ConfirmDelete'
import { AppFrame } from '@platform/components/AppFrame'
import { accepted, answered } from '@platform/lib/api.server'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Card, CardTitle } from '@/components/ui/card'
import { PageHeader } from '@/components/ui/page-header'
import { SettingsSection, SettingsSections } from '@/components/ui/settings-section'
import { EmptyState } from '@/components/ui/states'
import { alerts } from '../app'
import { RuleForm } from '../components/RuleForm'
import { alertsApi, type Schemas } from '../lib/api.server'
import { text } from '../lib/forms'
import {
  destinationLabel,
  matchSummary,
  NEW_RULE,
  priorityLabel,
  readRule,
  ruleDraft,
  type RuleDraft
} from '../lib/rules'

const SAVE_ERROR =
  'Could not save the rule. Check that a Todos hook is chosen for board destinations.'

export async function loader(visit: LoaderFunctionArgs) {
  const api = alertsApi(visit)
  const [rules, hooks] = await Promise.all([
    api.GET('/alerts/rules'),
    api.GET('/alerts/todos-hooks')
  ])
  return { rules: answered(visit, rules), hooks: answered(visit, hooks) }
}

type Refused = {
  intent: 'add' | 'update'
  id?: string
  draft: RuleDraft
  error: string
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const api = alertsApi(visit)
  const intent = text(form, 'intent')
  const id = text(form, 'id')
  const params = { path: { id } }

  if (intent === 'delete') {
    accepted(visit, await api.DELETE('/alerts/rules/{id}', { params }))
    return redirect('/')
  }
  if (intent !== 'add' && intent !== 'update') {
    throw new Response(null, { status: 400 })
  }

  const { draft, body } = readRule(form)
  const answer =
    intent === 'add'
      ? await api.POST('/alerts/rules', { body })
      : await api.PUT('/alerts/rules/{id}', { params, body })
  if (answer.response.status === 422) {
    const error: Refused = { intent, id: id || undefined, draft, error: SAVE_ERROR }
    return data(error, 400)
  }
  const rule = answered(visit, answer)
  return redirect(`/#rule-${rule.id}`)
}

type RuleCardProps = {
  rule: Schemas['Rule']
  hooks: Schemas['TodoHook'][]
  refused?: Refused
}

function RuleCard({ rule, hooks, refused }: RuleCardProps) {
  const hook = hooks.find((one) => one.id === rule.todosHookId)
  const error = refused?.intent === 'update' && refused.id === rule.id ? refused.error : undefined
  const draft =
    refused?.intent === 'update' && refused.id === rule.id ? refused.draft : ruleDraft(rule)
  return (
    <Card id={`rule-${rule.id}`} className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <CardTitle className="min-w-0 flex-1 break-words">{rule.name}</CardTitle>
        <Badge variant={rule.enabled ? 'success' : 'secondary'}>
          {rule.enabled ? 'Enabled' : 'Disabled'}
        </Badge>
      </div>
      <p className="break-words text-sm text-muted">{matchSummary(rule)}</p>
      <p className="break-words text-sm text-muted">
        {[
          `Destination: ${destinationLabel(rule.destination)}`,
          hook && `Hook: ${hook.name}`,
          rule.section && `Section: ${rule.section}`,
          `Priority: ${priorityLabel(rule.priority)}`
        ]
          .filter(Boolean)
          .join(' · ')}
      </p>
      {rule.labels.length > 0 && (
        <p className="break-words text-sm text-muted">{`Labels: ${rule.labels.join(', ')}`}</p>
      )}
      {error && <Alert tone="danger">{error}</Alert>}
      <details>
        <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm font-medium text-muted">
          Edit rule
        </summary>
        <div className="space-y-4 pb-2">
          <RuleForm
            draft={draft}
            hooks={hooks}
            idPrefix={`rule-${rule.id}`}
            intent="update"
            id={rule.id}
            submitLabel="Save rule"
          />
          <ConfirmDelete
            what="rule"
            note="Incoming alerts will no longer use it."
            fields={{ id: rule.id }}
          />
        </div>
      </details>
    </Card>
  )
}

export default function RulesPage() {
  const { rules, hooks } = useLoaderData<typeof loader>()
  const refused = useActionData<typeof action>()
  const addRefused = refused?.intent === 'add' ? refused : undefined
  return (
    <AppFrame app={alerts} current="/">
      <title>Alert rules</title>
      <PageHeader
        title="Rules"
        description="Route incoming alerts to Todos tasks, Slack, or both."
      />
      <SettingsSections>
        <SettingsSection title="Alert rules">
          {rules.length === 0 ? (
            <EmptyState placement="inline">
              No alert rules yet. Add one below to route incoming alerts.
            </EmptyState>
          ) : (
            <div className="space-y-3">
              {rules.map((rule) => (
                <RuleCard key={rule.id} rule={rule} hooks={hooks} refused={refused} />
              ))}
            </div>
          )}
        </SettingsSection>
        <SettingsSection
          title="Add a rule"
          description="Rules are checked in order of specificity; the most specific enabled match wins."
        >
          {addRefused && <Alert tone="danger">{addRefused.error}</Alert>}
          <RuleForm
            draft={addRefused?.draft ?? NEW_RULE}
            hooks={hooks}
            idPrefix="new-rule"
            intent="add"
            submitLabel="Add rule"
          />
        </SettingsSection>
      </SettingsSections>
    </AppFrame>
  )
}
