import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import type { Notice } from '../lib/taskList.server'

type UndoNoticeProps = { notice: Notice; list: string }

/** Says what just happened, at the bottom of the screen, and offers to undo it. */
export function UndoNotice({ notice, list }: UndoNoticeProps) {
  return (
    <form
      method="post"
      action={list}
      data-keep-place
      className="fixed inset-x-4 bottom-[calc(env(safe-area-inset-bottom)+1rem)] z-40 mx-auto flex max-w-sm items-center justify-between gap-3 rounded-xl bg-fg py-1 pr-1 pl-4 text-sm text-bg shadow-card"
    >
      <span role="status" className="min-w-0 truncate">
        {notice.message}
      </span>
      <Input type="hidden" name="id" value={notice.taskId} readOnly />
      <Input type="hidden" name="due" value={notice.due} readOnly />
      <Input type="hidden" name="anchor" value={`task-${notice.taskId}`} readOnly />
      <Button type="submit" name="intent" value={notice.undo} variant="ghost" className="text-bg">
        Undo
      </Button>
    </form>
  )
}
