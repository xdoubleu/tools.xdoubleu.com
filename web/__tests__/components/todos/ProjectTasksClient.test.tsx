import { render } from '@testing-library/react'
import { useRouteParams } from '@/hooks/navigation'

type FnProps = { title: string }

const tasksClient = vi.hoisted(() => vi.fn((props: FnProps) => <i>{props.title}</i>))
vi.mock('@/components/todos/TasksClient', () => ({ default: tasksClient }))
vi.mock('@/hooks/useTodos', () => ({
  useProjects: () => ({ data: { projects: [{ id: 'p1', name: 'Home' }] } }),
  useLabels: () => ({ data: { labels: [{ id: 'l1', name: 'bills' }] } })
}))

import ProjectTasksClient from '@/components/todos/ProjectTasksClient'

describe('ProjectTasksClient', () => {
  it('filters by project', () => {
    vi.mocked(useRouteParams).mockReturnValue({ id: 'p1' })
    render(<ProjectTasksClient kind="project" />)
    expect(tasksClient.mock.lastCall?.[0]).toMatchObject({ title: 'Home', projectId: 'p1' })
  })

  it('filters by label, with a fallback title', () => {
    vi.mocked(useRouteParams).mockReturnValue({ id: 'l1' })
    render(<ProjectTasksClient kind="label" />)
    expect(tasksClient.mock.lastCall?.[0]).toMatchObject({ title: 'bills', labelId: 'l1' })
    vi.mocked(useRouteParams).mockReturnValue({ id: 'zz' })
    render(<ProjectTasksClient kind="label" />)
    expect(tasksClient.mock.lastCall?.[0]).toMatchObject({ title: 'Label' })
  })
})
