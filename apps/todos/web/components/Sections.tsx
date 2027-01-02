import { ConfirmDelete } from '@platform/components/ConfirmDelete'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import type { Schemas } from '../lib/api.server'

type Section = Schemas['Section']

interface SectionMenuProps {
  section: Section
}

/** Rename or delete one section from its heading or column. */
export function SectionMenu({ section }: SectionMenuProps) {
  const anchor = `section-${section.id}`
  return (
    <details className="relative">
      <summary
        aria-label={`Edit ${section.name}`}
        className="inline-flex min-h-11 min-w-11 cursor-pointer items-center justify-center rounded-xl px-2 text-sm text-muted hover:text-fg hover:bg-hover"
      >
        Edit
      </summary>
      <Card
        padding="sm"
        className="absolute right-0 top-full z-10 mt-1 w-64 max-w-[calc(100vw-2rem)] space-y-3 shadow-elevated"
      >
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
            className="min-w-0 flex-1"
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
      </Card>
    </details>
  )
}

interface AddSectionProps {
  projectId: string
  /** Open the form again after a refused add. */
  open?: boolean
}

/** The inline form that adds a section to a project. */
export function AddSection({ projectId, open }: AddSectionProps) {
  return (
    <details id="sections" open={open || undefined} className="scroll-mt-4">
      <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm font-medium text-muted hover:text-fg">
        Add section
      </summary>
      <form method="post" className="mt-2 flex gap-2">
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
          className="min-w-0 flex-1"
        />
        <Button type="submit" name="intent" value="add">
          Add
        </Button>
      </form>
    </details>
  )
}
