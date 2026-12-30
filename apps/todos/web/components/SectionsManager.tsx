import { ConfirmDelete } from '@platform/components/ConfirmDelete'
import { Alert } from '@/components/ui/alert'
import { Card } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import { EmptyState } from '@/components/ui/states'
import type { Schemas } from '../lib/api.server'

type Section = Schemas['Section']

interface SectionRowProps {
  section: Section
}

function SectionRow({ section }: SectionRowProps) {
  const anchor = `section-${section.id}`
  return (
    <GroupedListItem id={anchor} className="py-0">
      <span className="flex min-h-11 min-w-0 flex-1 items-center break-words font-medium">
        {section.name}
      </span>
      <details className="open:basis-full open:pb-2">
        <summary
          aria-label={`Edit ${section.name}`}
          className="inline-flex min-h-11 cursor-pointer items-center px-3 text-sm text-muted"
        >
          Edit
        </summary>
        <form method="post" className="flex gap-2">
          <Input type="hidden" name="kind" value="section" readOnly />
          <Input type="hidden" name="id" value={section.id} readOnly />
          <Input type="hidden" name="anchor" value={anchor} readOnly />
          <Input
            name="name"
            aria-label={`New name for ${section.name}`}
            defaultValue={section.name}
            maxLength={100}
            required
          />
          <Button type="submit" name="intent" value="rename" variant="secondary">
            Rename
          </Button>
        </form>
        <ConfirmDelete
          what="section"
          note="Its tasks stay in the project."
          fields={{ kind: 'section', id: section.id, anchor }}
        />
      </details>
    </GroupedListItem>
  )
}

interface SectionsManagerProps {
  projectId: string
  sections: Section[]
  error?: string
}

/** A project's sections: add, rename and delete them above its list or board. */
export function SectionsManager({ projectId, sections, error }: SectionsManagerProps) {
  return (
    <Card variant="inset" padding="none" className="mb-6 scroll-mt-[40dvh]">
      <details id="sections" open={error ? true : undefined}>
        <summary className="flex min-h-11 cursor-pointer items-center px-4 text-sm font-medium text-muted">
          Sections
        </summary>
        <div className="space-y-3 px-4 pb-4">
          <form method="post" className="flex gap-2">
            <Input type="hidden" name="kind" value="section" readOnly />
            <Input type="hidden" name="projectId" value={projectId} readOnly />
            <Input type="hidden" name="anchor" value="sections" readOnly />
            <Input
              name="name"
              aria-label="New section"
              placeholder="New section"
              maxLength={100}
              autoComplete="off"
              required
            />
            <Button type="submit" name="intent" value="add">
              Add
            </Button>
          </form>
          {error && <Alert tone="danger">{error}</Alert>}
          {sections.length === 0 ? (
            <EmptyState placement="inline">No sections yet.</EmptyState>
          ) : (
            <GroupedList aria-label="Sections">
              {sections.map((section) => (
                <SectionRow key={section.id} section={section} />
              ))}
            </GroupedList>
          )}
        </div>
      </details>
    </Card>
  )
}
