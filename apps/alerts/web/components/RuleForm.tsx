import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import type { Schemas } from '../lib/api.server'
import { DESTINATIONS, PRIORITIES, type RuleDraft } from '../lib/rules'

interface RuleFormProps {
  draft: RuleDraft
  hooks: Schemas['TodoHook'][]
  /** Makes field ids unique when a page shows more than one rule form. */
  idPrefix: string
  intent: 'add' | 'update'
  /** Present when editing an existing rule. */
  id?: string
  submitLabel: string
}

/** The fields of a rule, for adding or editing one. */
export function RuleForm({ draft, hooks, idPrefix, intent, id, submitLabel }: RuleFormProps) {
  const fieldId = (name: string) => `${idPrefix}-${name}`
  return (
    <form method="post" className="space-y-4">
      {id && <Input type="hidden" name="id" value={id} readOnly />}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Field label="Name" htmlFor={fieldId('name')} className="sm:col-span-2">
          <Input
            id={fieldId('name')}
            name="name"
            defaultValue={draft.name}
            maxLength={100}
            required
          />
        </Field>
        <Field label="Source" htmlFor={fieldId('matchSource')} hint="Any source when empty.">
          <Input
            id={fieldId('matchSource')}
            name="matchSource"
            defaultValue={draft.matchSource}
            maxLength={200}
            autoComplete="off"
          />
        </Field>
        <Field label="Rule" htmlFor={fieldId('matchRule')} hint="Any rule when empty.">
          <Input
            id={fieldId('matchRule')}
            name="matchRule"
            defaultValue={draft.matchRule}
            maxLength={200}
            autoComplete="off"
          />
        </Field>
        <Field label="Severity" htmlFor={fieldId('matchSeverity')} hint="Any severity when empty.">
          <Input
            id={fieldId('matchSeverity')}
            name="matchSeverity"
            defaultValue={draft.matchSeverity}
            maxLength={200}
            autoComplete="off"
          />
        </Field>
        <Field label="Destination" htmlFor={fieldId('destination')}>
          <Select id={fieldId('destination')} name="destination" defaultValue={draft.destination}>
            {DESTINATIONS.map((one) => (
              <option key={one.value} value={one.value}>
                {one.label}
              </option>
            ))}
          </Select>
        </Field>
        <Field
          label="Todos hook"
          htmlFor={fieldId('todosHookId')}
          hint="Required for board destinations."
        >
          <Select id={fieldId('todosHookId')} name="todosHookId" defaultValue={draft.todosHookId}>
            <option value="">No Todos hook</option>
            {hooks.map((hook) => (
              <option key={hook.id} value={hook.id}>
                {hook.name}
              </option>
            ))}
          </Select>
        </Field>
        <Field label="Section" htmlFor={fieldId('section')} hint="Todos section when empty.">
          <Input
            id={fieldId('section')}
            name="section"
            defaultValue={draft.section}
            maxLength={200}
            autoComplete="off"
          />
        </Field>
        <Field
          label="Labels"
          htmlFor={fieldId('labels')}
          hint="Comma-separated, added to matching Todos tasks."
          className="sm:col-span-2"
        >
          <Input
            id={fieldId('labels')}
            name="labels"
            defaultValue={draft.labels}
            autoComplete="off"
          />
        </Field>
        <Field label="Priority" htmlFor={fieldId('priority')}>
          <Select id={fieldId('priority')} name="priority" defaultValue={draft.priority}>
            {PRIORITIES.map((one) => (
              <option key={one.value} value={one.value}>
                {one.label}
              </option>
            ))}
          </Select>
        </Field>
        <div className="sm:col-span-2">
          <Checkbox
            id={fieldId('enabled')}
            name="enabled"
            value="on"
            label="Enabled"
            defaultChecked={draft.enabled}
          />
        </div>
      </div>
      <Button type="submit" name="intent" value={intent}>
        {submitLabel}
      </Button>
    </form>
  )
}
