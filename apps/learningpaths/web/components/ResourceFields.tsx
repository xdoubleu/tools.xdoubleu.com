import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import type { ResourceDraft } from '../lib/draft'
import { resourceTarget } from '../lib/edits'
import { EditButton, LinkPicker, type LinkPickerProps } from './LinkPicker'
import type { RowsProps } from './ModuleFields'

function linkOf(resource: ResourceDraft): LinkPickerProps['linked'] {
  const { bookId, bookTitle, feedId, feedTitle } = resource
  if (bookId) return { kind: 'book', title: bookTitle }
  if (feedId) return { kind: 'feed', title: feedTitle }
  return undefined
}

interface ResourceFieldsProps extends RowsProps {
  index: number
  resource: ResourceDraft
}

export function ResourceFields({ index, resource, kinds, finding }: ResourceFieldsProps) {
  const at = `resources.${index}`
  const target = resourceTarget(index)
  const name = `resource ${index + 1}`
  return (
    <Card variant="inset" id={target} className="scroll-mt-4 space-y-2">
      {(['bookId', 'bookTitle', 'feedId', 'feedTitle'] as const).map((field) => (
        <Input key={field} type="hidden" name={`${at}.${field}`} value={resource[field]} readOnly />
      ))}
      <Input
        name={`${at}.text`}
        aria-label={`Text of ${name}`}
        placeholder="Such as a web address or a book"
        defaultValue={resource.text}
        maxLength={2000}
      />
      <div className="flex flex-wrap items-center gap-2">
        <LinkPicker
          target={target}
          linked={linkOf(resource)}
          kinds={kinds}
          finding={finding}
          row={name}
        />
        <EditButton
          intent={`remove-resource:${index}`}
          at="resources"
          label="Remove"
          name={`Remove ${name}`}
        />
      </div>
    </Card>
  )
}
