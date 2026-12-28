import type { Schemas } from './api.server'

/** Asks where to put a book. */
type Start = { step: 'start'; about: Schemas['NewUploadBody'] }

/** Tells that a book is there. */
type Finish = { step: 'finish'; about: Schemas['FinishedUploadBody'] }

/** What the uploader sends to its page, which passes it on to the API. */
export type UploadStep = Start | Finish

/** The element the uploader is put in. */
export const UPLOAD_ID = 'upload-books'
