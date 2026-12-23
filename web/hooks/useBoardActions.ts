import { useState } from 'react'
import { Code, ConnectError } from '@connectrpc/connect'
import { useFactoryActions } from '@/hooks/useFactory'
import { TASK_DATA_TYPE } from '@/lib/factory/board'
import { TaskStatus, type Task } from '@/lib/gen/factory/v1/factory_pb'

type DroppedData = Pick<DataTransfer, 'getData'>

/** What handling a dropped card needs from the drag event. */
export interface CardDrop {
  preventDefault: () => void
  dataTransfer: DroppedData
}

/** Moving cards (drop, close epic) and pausing pickup, with what went wrong. */
export function useBoardActions(tasks: Task[] | undefined, paused: boolean) {
  const { setPickupPaused, move } = useFactoryActions()
  const [pickupError, setPickupError] = useState('')
  const [moveError, setMoveError] = useState('')
  const [draggingId, setDraggingId] = useState<string | null>(null)
  const [dragOverStatus, setDragOverStatus] = useState<number | null>(null)

  const togglePickup = async () => {
    setPickupError('')
    try {
      await setPickupPaused(!paused)
    } catch (err) {
      setPickupError(
        err instanceof Error ? err.message : 'Couldn\u2019t change auto pickup. Try again.'
      )
    }
  }

  const closeEpic = async (task: Task) => {
    setMoveError('')
    try {
      await move(task.id, TaskStatus.DONE)
    } catch {
      setMoveError('Couldn\u2019t close the epic. Try again.')
    }
  }

  const dropTask = async (task: Task, status: number) => {
    setMoveError('')
    if (task.status === status) return
    try {
      await move(task.id, status)
    } catch (err) {
      setMoveError(
        ConnectError.from(err).code === Code.PermissionDenied
          ? 'Only you, in the browser, can mark a task Ready.'
          : 'Couldn\u2019t move the task. Try again.'
      )
    }
  }

  const onDrop = (status: number) => (event: CardDrop) => {
    event.preventDefault()
    setDragOverStatus(null)
    const id = event.dataTransfer.getData(TASK_DATA_TYPE)
    const task = tasks?.find((t) => t.id === id)
    setDraggingId(null)
    if (task) void dropTask(task, status)
  }

  return {
    togglePickup,
    pickupError,
    closeEpic,
    onDrop,
    moveError,
    draggingId,
    setDraggingId,
    dragOverStatus,
    setDragOverStatus
  }
}
