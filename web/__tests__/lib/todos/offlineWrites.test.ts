import { create, isMessage, type DescMessage, type MessageInitShape } from '@bufbuild/protobuf'
import type { OfflineWrite } from '@/lib/offline/registry'
import { ListTasksResponseSchema, TaskSchema } from '@/lib/gen/todos/v1/todos_pb'
import {
  quickAddWrite,
  setTaskDoneWrite,
  todoWrites,
  updateTaskWrite
} from '@/lib/todos/offlineWrites'

function run<I extends DescMessage>(
  write: OfflineWrite<I>,
  init: MessageInitShape<I>,
  key: unknown,
  data: unknown
) {
  return write.apply(key, data, write.encode(init), undefined)
}

const list = (...ids: string[]) =>
  create(ListTasksResponseSchema, {
    tasks: ids.map((id) => create(TaskSchema, { id, title: id, dueDate: '2030-01-01' }))
  })

const tasks = (data: unknown) => (isMessage(data, ListTasksResponseSchema) ? data.tasks : [])

const inbox = ['/todos/tasks', 'inbox', '', '', '2030-01-01']
const today = ['/todos/tasks', 'today', '', '', '2030-01-01']
const ID = '11111111-1111-4111-8111-111111111111'

describe('todos offline writes', () => {
  it('adds a client-id placeholder once, only to views that show an undated task', () => {
    const init = { id: ID, text: 'Pay rent', today: '2030-01-01' }
    const once = run(quickAddWrite, init, inbox, list('a'))
    const twice = run(quickAddWrite, init, inbox, once)
    expect(twice).toEqual(once)
    expect(tasks(once).map((t) => t.id)).toEqual(['a', ID])
    // A refetch that already carries the server row leaves it alone.
    const arrived = list('a', ID)
    expect(run(quickAddWrite, init, inbox, arrived)).toEqual(arrived)

    const data = list('a')
    expect(
      tasks(run(quickAddWrite, init, ['/todos/tasks', 'all'], list('a'))).map((t) => t.id)
    ).toEqual(['a', ID])
    expect(run(quickAddWrite, init, today, data)).toBe(data)
    expect(run(quickAddWrite, init, '/todos/projects', data)).toBe(data)
    expect(quickAddWrite.describe(quickAddWrite.encode(init))).toBe('Add “Pay rent”')
    expect(todoWrites).toEqual([quickAddWrite, setTaskDoneWrite, updateTaskWrite])
  })

  it('edits a task added offline, before the add is sent', () => {
    const pending = run(quickAddWrite, { id: ID, text: 'Pay rent' }, inbox, list('a'))
    const done = run(setTaskDoneWrite, { id: ID, done: true }, inbox, pending)
    expect(tasks(done)[1]).toMatchObject({ id: ID, done: true })
  })

  it('sets done on the matching task in any list', () => {
    const out = run(setTaskDoneWrite, { id: 'b', done: true }, today, list('a', 'b'))
    expect(tasks(out).map((t) => t.done)).toEqual([false, true])
    expect(setTaskDoneWrite.describe(setTaskDoneWrite.encode({ id: 'b', done: true }))).toBe(
      'Complete a task'
    )
    expect(setTaskDoneWrite.describe(setTaskDoneWrite.encode({ id: 'b', done: false }))).toBe(
      'Reopen a task'
    )
    expect(run(setTaskDoneWrite, { id: 'b', done: true }, '/todos/labels', 5)).toBe(5)
  })

  it('applies an update to the matching task', () => {
    const init = { id: 'a', title: 'New', dueDate: '2030-01-02', priority: 2 }
    const out = run(updateTaskWrite, init, inbox, list('a', 'b'))
    expect(tasks(out)[0]).toMatchObject({ title: 'New', dueDate: '2030-01-02', priority: 2 })
    expect(tasks(out)[1].title).toBe('b')
    expect(updateTaskWrite.describe(updateTaskWrite.encode(init))).toBe('Edit “New”')
  })
})
