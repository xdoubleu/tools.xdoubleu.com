import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { SectionHeading } from '@/components/ui/section-heading'
import type { Schemas } from '../lib/api.server'
import { withSpare, type Line } from '../lib/lines'

interface LineFieldsProps {
  title: string
  /** What one line is: "ingredient". */
  what: string
  lines: Line[]
  /** The names to choose from. */
  names: Schemas['ItemName'][]
  /** The parts of a recipe a line can be in; only a recipe has them. */
  grouped?: boolean
  /** What is odd about a line. */
  hintOf?: (line: Line) => string | undefined
}

interface LineProps extends Pick<LineFieldsProps, 'grouped' | 'hintOf'> {
  id: string
  name: string
  line: Line
}

function GroupFields({ id, line }: Pick<LineProps, 'id' | 'line'>) {
  return (
    <>
      <Field label="Part of the recipe" htmlFor={`${id}-group`} hint="Such as Sauce.">
        <Input id={`${id}-group`} name="group" defaultValue={line.group} maxLength={100} />
      </Field>
      <Field
        label="Or-group"
        htmlFor={`${id}-alternative`}
        hint="Lines with the same one replace each other; the first is bought."
      >
        <Input
          id={`${id}-alternative`}
          name="alternative"
          defaultValue={line.alternative}
          maxLength={100}
        />
      </Field>
    </>
  )
}

function LineRow({ id, name, line, grouped, hintOf }: LineProps) {
  const hint = hintOf?.(line)
  return (
    <li role="group" aria-label={name} className="space-y-1 py-3">
      <div className="flex flex-wrap gap-2">
        <Input
          name="item"
          aria-label={`Name of ${name}`}
          placeholder="Name"
          list="item-names"
          autoComplete="off"
          defaultValue={line.name}
          maxLength={200}
          className="basis-full sm:flex-1 sm:basis-0"
        />
        <Input
          name="amount"
          aria-label={`Amount of ${name}`}
          placeholder="Amount"
          autoComplete="off"
          defaultValue={line.amount}
          className="min-w-0 flex-1 sm:w-24 sm:flex-none"
        />
        <Input
          name="unit"
          aria-label={`Unit of ${name}`}
          placeholder="Unit"
          autoComplete="off"
          defaultValue={line.unit}
          maxLength={50}
          className="min-w-0 flex-1 sm:w-24 sm:flex-none"
        />
      </div>
      {hint && <p className="text-sm text-muted">{hint}</p>}
      {grouped && (
        <details>
          <summary
            aria-label={`More about ${name}`}
            className="inline-flex min-h-11 min-w-11 cursor-pointer items-center text-sm text-muted"
          >
            {[line.group, line.alternative && `or: ${line.alternative}`]
              .filter(Boolean)
              .join(' · ') || 'More'}
          </summary>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <GroupFields id={id} line={line} />
          </div>
        </details>
      )}
    </li>
  )
}

/** Lines of a name, an amount and a unit, with empty ones to add to. */
export function LineFields({ title, what, lines, names, ...rest }: LineFieldsProps) {
  return (
    <section id="lines" className="scroll-mt-4">
      <SectionHeading level="eyebrow" as="h2">
        {title}
      </SectionHeading>
      <p className="mt-1 text-sm text-muted">
        Amounts can be fractions, such as 1½ or 1/2. Empty lines are left out.
      </p>
      <datalist id="item-names">
        {names.map(({ name }) => (
          <option key={name} value={name} />
        ))}
      </datalist>
      <ul className="divide-y divide-border">
        {withSpare(lines).map((line, i) => (
          <LineRow key={i} id={`line-${i}`} name={`${what} ${i + 1}`} line={line} {...rest} />
        ))}
      </ul>
    </section>
  )
}
