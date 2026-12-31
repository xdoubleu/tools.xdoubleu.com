import { redirect } from 'react-router'

/** The list was at /learningpaths/list, and /settings is retired. */
export const loader = () => redirect('/')
