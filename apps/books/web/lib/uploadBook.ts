import { sha256Hex } from './checksum'
import type { UploadStep } from './upload'
import { putBlob } from './uploadBlob'

type Override = { titleOverride: string; authorOverride: string }
type Outcome = { matchedExisting: boolean }

/** Uploads one book, with a typed title and author if its own can't be read. */
export type UploadBook = (file: File, override?: Override) => Promise<Outcome>

const STEPS = '/settings/upload'
const TRIES = 5
const PAUSE_MS = 1000

const pause = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

type Answer = { error?: string; id?: string; url?: string; alreadyThere?: boolean; known?: boolean }

async function ask(step: UploadStep): Promise<Response> {
  let response = await send(step)
  // Many books at once can be more than the API takes in a moment.
  for (let tried = 1; response.status === 429 && tried < TRIES; tried++) {
    await pause(tried * PAUSE_MS)
    response = await send(step)
  }
  return response
}

const send = (step: UploadStep) =>
  fetch(STEPS, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(step)
  })

async function answerOf(response: Response): Promise<Answer> {
  const answer: Answer = await response.json().catch(() => ({}))
  if (!response.ok) throw new Error(answer.error ?? `Upload failed (${response.status})`)
  return answer
}

/** Asks where to put a book, puts it there, and tells that it is there. */
export const uploadBook: UploadBook = async (file, override) => {
  const about = {
    filename: file.name,
    contentType: file.type || 'application/octet-stream',
    checksum: await sha256Hex(file)
  }
  const attempt = async (checksum: string): Promise<Response> => {
    const start = await ask({ step: 'start', about: { ...about, checksum, size: file.size } })
    const { id = '', url = '', alreadyThere } = await answerOf(start)
    if (!alreadyThere) {
      const put = await putBlob(url, file)
      if (!put.ok) throw new Error(`Upload to storage failed (${put.status})`)
    }
    const title = override?.titleOverride ?? ''
    const author = override?.authorOverride ?? ''
    const response = await ask({ step: 'finish', about: { ...about, id, title, author } })
    // It was there, but went away in between: send the file after all.
    return alreadyThere && response.status === 409 ? attempt('') : response
  }
  const { known = false } = await answerOf(await attempt(about.checksum))
  return { matchedExisting: known }
}
