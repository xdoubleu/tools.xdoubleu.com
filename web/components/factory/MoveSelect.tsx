import { useState } from 'react'
import { Code, ConnectError } from '@connectrpc/connect'
import { TaskStatus, type Task } from '@/lib/gen/factory/v1/factory_pb'
import { COLUMNS } from '@/lib/factory/board'
import { useFactoryActions } from '@/hooks/useFactory'
import type { WaitFields } from '@/hooks/useFactory'
import WaitDialog from '@/components/factory/WaitDialog'
import { FieldError } from '@/components/ui/field-error'
import { Select } from '@/components/ui/select'

/** Select that moves a task between columns; shows a message when the move is refused. */
export function MoveSelect({ task }: { task: Task }) {
  const { move } = useFactoryActions()
  const [failure, setFailure] = useState('')
  const [waiting, setWaiting] = useState(false)
  const errorId = `move-${task.id}-error`

  const onChange = async (status: TaskStatus, wait?: WaitFields) => {
    setFailure('')
    try {
      await (wait ? move(task.id, status, wait) : move(task.id, status))
    } catch (err) {
      setFailure(
        ConnectError.from(err).code === Code.PermissionDenied
          ? 'Only you, in the browser, can mark a task Ready.'
          : "Couldn't move the task. Try again."
      )
    }
  }

  return (
    <>
      <Select
        aria-label={`Move ${task.title}`}
        aria-describedby={failure ? errorId : undefined}
        value={task.status}
        onChange={(e) => {
          const status: TaskStatus = Number(e.target.value)
          if (status === TaskStatus.WAITING) setWaiting(true)
          else void onChange(status)
        }}
      >
        {COLUMNS.map((c) => (
          <option key={c.status} value={c.status}>
            {c.label}
          </option>
        ))}
      </Select>
      <FieldError id={errorId}>{failure}</FieldError>
      {waiting && (
        <WaitDialog
          task={task}
          onSubmit={(wait) => move(task.id, TaskStatus.WAITING, wait)}
          onClose={() => setWaiting(false)}
        />
      )}
    </>
  )
}
