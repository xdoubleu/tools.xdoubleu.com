import type { Schemas } from './api.server'
import { sectionGroups } from './sectionGroups'

const base: Schemas['Task'] = {
  id: 't1',
  number: 1,
  title: 'Buy milk',
  description: '',
  done: false,
  priority: 0,
  labelIds: [],
  subtasks: []
}
const section: Schemas['Section'] = { id: 's1', name: 'Now', position: 0, projectId: 'p1' }

describe('sectionGroups', () => {
  it('keeps sections in order and puts unknown or missing sections last', () => {
    const groups = sectionGroups(
      [
        { ...base, id: 't1', sectionId: 's1' },
        { ...base, id: 't2' },
        { ...base, id: 't3', sectionId: 'gone' }
      ],
      [section]
    )
    expect(groups.map((group) => group.title)).toEqual(['Now', 'No section'])
    expect(groups[0].tasks.map((task) => task.id)).toEqual(['t1'])
    expect(groups[1].tasks.map((task) => task.id)).toEqual(['t2', 't3'])
  })
})
