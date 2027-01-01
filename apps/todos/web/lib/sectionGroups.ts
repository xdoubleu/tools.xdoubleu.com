import type { Schemas } from './api.server'

type Section = Schemas['Section']
type Task = Schemas['Task']

export interface SectionGroup {
  key: string
  title: string
  section?: Section
  tasks: Task[]
}

/** The tasks of a project, grouped into their sections and a last group without one. */
export function sectionGroups(tasks: Task[], sections: Section[]): SectionGroup[] {
  const known = new Set(sections.map((section) => section.id))
  return [
    ...sections.map((section) => ({
      key: section.id,
      title: section.name,
      section,
      tasks: tasks.filter((task) => task.sectionId === section.id)
    })),
    {
      key: 'none',
      title: 'No section',
      tasks: tasks.filter((task) => !task.sectionId || !known.has(task.sectionId))
    }
  ]
}
