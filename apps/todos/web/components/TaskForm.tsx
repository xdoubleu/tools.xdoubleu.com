import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import type { Schemas } from '../lib/api.server'
import { PRIORITIES } from '../lib/format'

type Tag = Schemas['Tag']

interface TaskFormProps {
  fields: Schemas['TaskFields']
  projects: Tag[]
  labels: Tag[]
  sections: Schemas['Section'][]
  error?: string
}

/** Everything about a task that can be changed, saved together. */
export function TaskForm({ fields, projects, labels, sections, error }: TaskFormProps) {
  return (
    <form method="post" className="space-y-4">
      {error && <Alert tone="danger">{error}</Alert>}
      <Field label="Title" htmlFor="title">
        <Input id="title" name="title" defaultValue={fields.title} maxLength={500} required />
      </Field>
      <Field label="Notes" htmlFor="description">
        <Textarea
          id="description"
          name="description"
          rows={3}
          defaultValue={fields.description}
          maxLength={10000}
        />
      </Field>
      <Field label="Project" htmlFor="project">
        <Select id="project" name="project" defaultValue={fields.projectId}>
          <option value="">Inbox</option>
          {projects.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </Select>
      </Field>
      <Field label="Section" htmlFor="section">
        <Select id="section" name="section" defaultValue={fields.sectionId ?? ''}>
          <option value="">No section</option>
          {sections.map((section) => (
            <option key={section.id} value={section.id}>
              {section.name}
            </option>
          ))}
        </Select>
      </Field>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Field label="Due" htmlFor="due">
          <Input id="due" name="due" type="date" defaultValue={fields.dueDate} />
        </Field>
        <Field label="Deadline" htmlFor="deadline">
          <Input id="deadline" name="deadline" type="date" defaultValue={fields.deadline} />
        </Field>
      </div>
      <Field label="Priority" htmlFor="priority">
        <Select id="priority" name="priority" defaultValue={fields.priority}>
          {PRIORITIES.map((p) => (
            <option key={p.value} value={p.value}>
              {p.label}
            </option>
          ))}
        </Select>
      </Field>
      <Field
        label="Repeats"
        htmlFor="recur"
        hint="Such as “every thursday”, “every last friday” or “every 3 days”."
      >
        <Input id="recur" name="recur" defaultValue={fields.recur} autoComplete="off" />
      </Field>
      {labels.length > 0 && (
        <fieldset>
          <legend className="text-sm font-medium">Labels</legend>
          <div className="flex flex-wrap gap-x-4">
            {labels.map((l) => (
              <Checkbox
                key={l.id}
                id={`label-${l.id}`}
                name="label"
                value={l.id}
                label={l.name}
                defaultChecked={fields.labelIds?.includes(l.id)}
              />
            ))}
          </div>
        </fieldset>
      )}
      <Button type="submit">Save</Button>
    </form>
  )
}
