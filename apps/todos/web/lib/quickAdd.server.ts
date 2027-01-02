import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { todosApi } from './api.server'
import { todayIn } from './today'

const bodyOf = (visit: Visit, line: string) => ({
  text: line,
  today: todayIn(visitorTimeZone(visit.request))
})

/** Adds a task from a quick-add line; tells why the API refused it, if it did. */
export async function addQuickTask(visit: Visit, line: string): Promise<string | undefined> {
  const answer = await todosApi(visit).POST('/quick-add', { body: bodyOf(visit, line) })
  if (answer.response.status === 422) {
    return 'Could not add the task. It needs a title next to its shortcuts.'
  }
  accepted(visit, answer)
  return undefined
}

/** What a quick-add line would become, without storing anything. */
export async function previewQuickTask(visit: Visit, line: string) {
  return answered(
    visit,
    await todosApi(visit).POST('/quick-add/preview', { body: bodyOf(visit, line) })
  )
}
