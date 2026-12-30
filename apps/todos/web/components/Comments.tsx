import { showDateTime } from '@platform/lib/times'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import { SectionHeading } from '@/components/ui/section-heading'
import { Textarea } from '@/components/ui/textarea'
import type { Schemas } from '../lib/api.server'

type Comment = Schemas['Comment']

interface CommentsProps {
  comments: Comment[]
  timeZone: string
  error?: string
  draft?: string
}

/** The notes on a task, oldest first, and a place to add one. */
export function Comments({ comments, timeZone, error, draft }: CommentsProps) {
  const ordered = [...comments].sort(
    (a, b) => a.createdAt.localeCompare(b.createdAt) || a.id.localeCompare(b.id)
  )
  return (
    <section className="space-y-3">
      <SectionHeading id="comments">Comments</SectionHeading>
      {ordered.length > 0 && (
        <GroupedList aria-label="Comments">
          {ordered.map((comment) => (
            <GroupedListItem key={comment.id} className="flex-col items-start gap-1 py-3">
              <p className="break-words whitespace-pre-wrap">{comment.body}</p>
              <p className="text-xs text-muted">
                {comment.author === 'agent' ? 'agent' : 'You'} ·{' '}
                {showDateTime(comment.createdAt, timeZone)}
              </p>
            </GroupedListItem>
          ))}
        </GroupedList>
      )}
      <form method="post" className="space-y-2">
        <Input type="hidden" name="anchor" value="comments" readOnly />
        <Textarea
          id="comment-body"
          name="body"
          aria-label="New comment"
          placeholder="Add a comment"
          rows={2}
          maxLength={10000}
          defaultValue={draft}
          required
        />
        {error && <Alert tone="danger">{error}</Alert>}
        <Button type="submit" name="intent" value="add-comment" variant="secondary">
          Comment
        </Button>
      </form>
    </section>
  )
}
