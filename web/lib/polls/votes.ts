import { Answer } from '@/lib/gen/polls/v1/polls_pb'

/** What a browser keeps of its own vote; the secret is the only way to edit it. */
export interface StoredVote {
  voteId: string
  secret: string
}

const DB_NAME = 'polls'
const STORE = 'votes'

// IndexedDB rather than localStorage: the secret is a credential, and this keeps
// it out of the plain key-value store that scripts and extensions read first.
function openDb(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, 1)
    req.onupgradeneeded = () => req.result.createObjectStore(STORE)
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(new Error('indexedDB open failed', { cause: req.error }))
  })
}

async function withStore<T>(
  mode: IDBTransactionMode,
  fn: (store: IDBObjectStore) => IDBRequest<T>
): Promise<T | undefined> {
  try {
    const db = await openDb()
    return await new Promise<T | undefined>((resolve, reject) => {
      const tx = db.transaction(STORE, mode)
      const req = fn(tx.objectStore(STORE))
      tx.oncomplete = () => {
        db.close()
        resolve(req.result)
      }
      tx.onabort = () => reject(new Error('indexedDB transaction aborted', { cause: tx.error }))
    })
  } catch {
    // Unavailable (private browsing): the vote still counts, it just can't be edited later.
    return undefined
  }
}

export async function loadStoredVote(token: string): Promise<StoredVote | null> {
  const found: unknown = await withStore('readonly', (s) => s.get(token))
  if (typeof found !== 'object' || found === null) return null
  const { voteId, secret } = found as Partial<StoredVote>
  return voteId && secret ? { voteId, secret } : null
}

export async function saveStoredVote(token: string, vote: StoredVote): Promise<void> {
  await withStore('readwrite', (s) => s.put(vote, token))
}

export const ANSWERS = [
  { value: Answer.YES, label: 'Yes' },
  { value: Answer.MAYBE, label: 'Maybe' },
  { value: Answer.NO, label: 'No' }
] as const

type CountAnswersVoteAnswer = { optionId: string; answer: Answer }

type CountAnswersVote = { answers: CountAnswersVoteAnswer[] }

export function countAnswers(
  votes: CountAnswersVote[],
  optionId: string
): Record<'yes' | 'maybe' | 'no', number> {
  const counts = { yes: 0, maybe: 0, no: 0 }
  for (const vote of votes) {
    const a = vote.answers.find((x) => x.optionId === optionId)?.answer
    if (a === Answer.YES) counts.yes++
    else if (a === Answer.MAYBE) counts.maybe++
    else if (a === Answer.NO) counts.no++
  }
  return counts
}
