import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { SectionHeading } from '@/components/ui/section-heading'
import { Textarea } from '@/components/ui/textarea'
import type { Schemas } from '../lib/api.server'
import { scheduleTypes, type PathDraft } from '../lib/draft'
import type { Attempt } from '../lib/editor.server'
import type { Kind } from '../lib/edits'
import { EditButton } from './LinkPicker'
import { ModuleFields, type RowsProps } from './ModuleFields'
import { ResourceFields } from './ResourceFields'

type DraftProps = { draft: PathDraft }

function AboutFields({ draft }: DraftProps) {
  return (
    <>
      <Field label="Title" htmlFor="title">
        <Input id="title" name="title" defaultValue={draft.title} maxLength={500} required />
      </Field>
      <Field label="Goal" htmlFor="goal">
        <Textarea id="goal" name="goal" rows={2} defaultValue={draft.goal} maxLength={5000} />
      </Field>
      <Field label="Routine" htmlFor="routine" hint="Such as “30 minutes every weekday morning”.">
        <Input id="routine" name="routine" defaultValue={draft.routine} maxLength={1000} />
      </Field>
    </>
  )
}

function Modules({ draft, ...rows }: DraftProps & RowsProps) {
  return (
    <section id="modules" className="scroll-mt-4 space-y-3">
      <SectionHeading level="eyebrow" as="h2">
        Modules
      </SectionHeading>
      <datalist id="item-types">
        {['read', 'study', 'do', 'checkpoint'].map((type) => (
          <option key={type} value={type} />
        ))}
      </datalist>
      <Input type="hidden" name="modules" value={draft.modules.length} readOnly />
      {draft.modules.map((module, i) => (
        <ModuleFields key={i} index={i} module={module} {...rows} />
      ))}
      <EditButton intent="add-module" at={`module-${draft.modules.length}`} label="Add module" />
    </section>
  )
}

function Reminders({ draft }: DraftProps) {
  return (
    <section id="reminders" className="scroll-mt-4 space-y-3">
      <SectionHeading level="eyebrow" as="h2">
        Todoist reminders
      </SectionHeading>
      <p className="text-sm text-muted">
        How often the reminder of each type of step comes back, as a Todoist date such as “every day
        at 20:00”. Leave one empty for a reminder without a date.
      </p>
      {scheduleTypes(draft).map(({ type, due }) => (
        <Field key={type} label={type} htmlFor={`reminder-${type}`}>
          <Input type="hidden" name="schedule.type" value={type} readOnly />
          <Input id={`reminder-${type}`} name="schedule.due" defaultValue={due} maxLength={200} />
        </Field>
      ))}
      <EditButton intent="refresh" at="reminders" label="Show new types" />
    </section>
  )
}

function Resources({ draft, ...rows }: DraftProps & RowsProps) {
  return (
    <section id="resources" className="scroll-mt-4 space-y-3">
      <SectionHeading level="eyebrow" as="h2">
        Resources
      </SectionHeading>
      <Input type="hidden" name="resources" value={draft.resources.length} readOnly />
      {draft.resources.map((resource, i) => (
        <ResourceFields key={i} index={i} resource={resource} {...rows} />
      ))}
      <EditButton intent="add-resource" at={`r-${draft.resources.length}`} label="Add resource" />
    </section>
  )
}

type LinksProps = { links: Schemas['Links'] }

/** Says which apps can't be linked to, when one can't. */
function Unreachable({ links }: LinksProps) {
  const away = [!links.books && 'Books', !links.feeds && 'Feeds'].filter(Boolean)
  if (!away.length) return null
  return (
    <p className="text-sm text-muted">
      {`${away.join(' and ')} can’t be reached from here yet, so nothing new can be linked there. Links you already have stay.`}
    </p>
  )
}

interface PathFormProps extends Attempt {
  links: Schemas['Links']
}

/** Everything about a path, saved together. */
export function PathForm({ draft, links, finding, error }: PathFormProps) {
  const kinds: Kind[] = [
    ...(links.books ? (['book'] as const) : []),
    ...(links.feeds ? (['feed'] as const) : [])
  ]
  return (
    <form method="post" className="space-y-6">
      {/* Enter presses the first button of a form: that has to be the one that saves. */}
      <Button type="submit" className="sr-only" tabIndex={-1} aria-hidden>
        Save
      </Button>
      {error && <Alert tone="danger">{error}</Alert>}
      <AboutFields draft={draft} />
      <Unreachable links={links} />
      <Modules draft={draft} kinds={kinds} finding={finding} />
      <Reminders draft={draft} />
      <Resources draft={draft} kinds={kinds} finding={finding} />
      <Button type="submit" className="w-full">
        Save path
      </Button>
    </form>
  )
}
