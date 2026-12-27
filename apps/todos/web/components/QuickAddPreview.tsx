import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { formatDate } from '@/lib/dates'
import type { Schemas } from '../lib/api.server'
import { priorityShortcut } from '../lib/format'

type QuickAddPreviewProps = { parsed: Schemas['Parsed'] }

/** What a quick-add line would become. */
export function QuickAddPreview({ parsed }: QuickAddPreviewProps) {
  const { title, project, labels, priority, dueDate, deadline, recur } = parsed
  const parts = [
    project && `#${project}`,
    ...labels.map((label) => `@${label}`),
    priorityShortcut(priority),
    dueDate && `Due ${formatDate(dueDate)}`,
    deadline && `Deadline ${formatDate(deadline)}`,
    recur && `Repeats ${recur}`
  ].filter((part) => typeof part === 'string' && part !== '')
  return (
    <Card role="status" className="space-y-2">
      <p className="break-words font-medium">{title || 'Still needs a title'}</p>
      <div className="flex flex-wrap gap-1.5">
        {parts.map((part) => (
          <Badge key={part} variant="secondary">
            {part}
          </Badge>
        ))}
      </div>
    </Card>
  )
}
