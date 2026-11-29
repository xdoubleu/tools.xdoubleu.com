import { create } from '@bufbuild/protobuf'
import { ListTasksResponseSchema, TaskSchema } from '@/lib/gen/todos/v1/todos_pb'
import {
  pendingTaskId,
  quickAddWrite,
  setTaskDoneWrite,
  updateTaskWrite
} from '@/lib/todos/offlineWrites'

const list = (...ids: string[]) =>
  create(ListTasksResponseSchema, {
    tasks: ids.map((id) => create(TaskSchema, { id, title: id, dueDate: '2030-01-01' }))
  })
const inbox = ['/todos/tasks', 'inbox', '', '', '2030-01-01']
const today = ['/todos/tasks', 'today', '', '', '2030-01-01']

describe('todos offline writes', () => {
  it('adds a placeholder once, only to views that show an undated task', () => {
    const req = quickAddWrite.encode({ text: 'Pay rent', today: '2030-01-01' })
    const once = quickAddWrite.apply(inbox, list('a'), req, undefined)
    const twice = quickAddWrite.apply(inbox, once, req, undefined)
    expect(twice).toEqual(once)
    expect((once as ReturnType<typeof list>).tasks.map((t) => t.id)).toEqual([
      'a',
      pendingTaskId('Pay rent')
    ])
    const data = list('a')
    expect(quickAddWrite.apply(today, data, req, undefined)).toBe(data)
    expect(quickAddWrite.apply('/todos/projects', data, req, undefined)).toBe(data)
    expect(quickAddWrite.describe(req)).toBe('Add “Pay rent”')
  })

  it('sets done on the matching task in any list', () => {
    const req = setTaskDoneWrite.encode({ id: 'b', done: true })
    const out = setTaskDoneWrite.apply(today, list('a', 'b'), req, undefined)
    expect((out as ReturnType<typeof list>).tasks.map((t) => t.done)).toEqual([false, true])
    expect(setTaskDoneWrite.describe(req)).toBe('Complete a task')
    expect(setTaskDoneWrite.describe(setTaskDoneWrite.encode({ id: 'b', done: false }))).toBe(
      'Reopen a task'
    )
    expect(setTaskDoneWrite.apply('/todos/labels', 5, req, undefined)).toBe(5)
  })

  it('applies an update to the matching task', () => {
    const req = updateTaskWrite.encode({ id: 'a', title: 'New', dueDate: '2030-01-02', priority: 2 })
    const out = updateTaskWrite.apply(inbox, list('a', 'b'), req, undefined) as ReturnType<
      typeof list
    >
    expect(out.tasks[0]).toMatchObject({ title: 'New', dueDate: '2030-01-02', priority: 2 })
    expect(out.tasks[1].title).toBe('b')
    expect(updateTaskWrite.describe(req)).toBe('Edit “New”')
  })
})
