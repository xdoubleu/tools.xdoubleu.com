import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { TaskList } from '../components/TaskList'
import { changeTask, loadTaskList } from '../lib/taskList.server'

export const loader = (visit: LoaderFunctionArgs) => loadTaskList(visit, { view: 'today' })

export const action = changeTask

export default function TodayPage() {
  const data = useLoaderData<typeof loader>()
  return (
    <TaskList
      title="Today"
      description={`Due today or overdue, by the clock in ${data.timeZone}.`}
      path="/todos/today"
      data={data}
    />
  )
}
