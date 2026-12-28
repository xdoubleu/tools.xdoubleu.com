import { ConfirmDelete } from '@platform/components/ConfirmDelete'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import { EmptyState } from '@/components/ui/states'
import type { Schemas } from '../lib/api.server'
import { nameIn } from '../lib/names'
import { FeedSelect } from './FeedSelect'

type Names = Record<string, string>

type RuleRowProps = { rule: Schemas['Rule']; names: Names }

function RuleRow({ rule, names }: RuleRowProps) {
  const { id, feed, kind, value, hidden } = rule
  const what = kind === 'category' ? 'Category' : 'Title contains'
  return (
    <li>
      <Card variant="inset" className="text-sm">
        <p className="font-medium wrap-anywhere">{value}</p>
        <p className="text-muted wrap-anywhere">
          {`${what} · ${feed ? nameIn(names, feed) : 'All feeds'}`}
        </p>
        <div className="flex flex-wrap items-start gap-x-4">
          <Button asChild variant="link" className="min-h-11 sm:min-h-11">
            <a href={feed ? `/hidden?feed=${feed}` : '/hidden'}>{`${hidden} filtered`}</a>
          </Button>
          <ConfirmDelete
            what="rule"
            note="Items it already hid stay hidden; new matching items show up again."
            fields={{ id }}
          />
        </div>
      </Card>
    </li>
  )
}

export type TypedRule = Schemas['RuleMatch']

type FilterRulesProps = {
  rules: Schemas['Rule'][]
  names: Names
  /** What was typed for a rule that was refused, and why. */
  typed?: TypedRule
  problem?: string
}

/** The rules that hide items, and a form for another. */
export function FilterRules({ rules, names, typed, problem }: FilterRulesProps) {
  return (
    <div className="space-y-4">
      <form method="post" className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <Field label="Applies to" htmlFor="feed">
          <FeedSelect id="feed" names={names} defaultValue={typed?.feed} />
        </Field>
        <Field label="Match" htmlFor="kind">
          <Select id="kind" name="kind" defaultValue={typed?.kind}>
            <option value="title">Title contains</option>
            <option value="category">Category</option>
          </Select>
        </Field>
        <Field
          label="Value"
          htmlFor="value"
          hint="Matched ignoring case; a category must match exactly."
          error={problem}
          className="sm:col-span-2"
        >
          <Input
            id="value"
            name="value"
            maxLength={200}
            required
            defaultValue={typed?.value}
            aria-describedby={problem && 'value-error'}
          />
        </Field>
        <div className="sm:col-span-2">
          <Button type="submit" name="intent" value="add-rule">
            Add rule
          </Button>
        </div>
      </form>
      {rules.length === 0 && <EmptyState placement="inline">No filter rules yet.</EmptyState>}
      <ul aria-label="Filter rules" className="space-y-2">
        {rules.map((rule) => (
          <RuleRow key={rule.id} rule={rule} names={names} />
        ))}
      </ul>
    </div>
  )
}
