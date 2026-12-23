import TasksClient from '../../components/TasksClient'

export default function TodosTodayPage() {
  return <TasksClient view="today" title="Today" description="Due today or overdue." />
}
