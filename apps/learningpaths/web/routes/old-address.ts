import { redirect } from 'react-router'

/** The list was at /learningpaths/list in the old app; it is the first page now. */
export const loader = () => redirect('/')
