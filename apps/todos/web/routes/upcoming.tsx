import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { TaskList } from '../components/TaskList'
import { changeTask, loadTaskList } from '../lib/taskList.server'

export const loader = (visit: LoaderFunctionArgs) => loadTaskList(visit, { view: 'upcoming' })

export const action = changeTask

export default function UpcomingPage() {
  const data = useLoaderData<typeof loader>()
  return <TaskList title="Upcoming" path="/todos/upcoming" data={data} />
}
