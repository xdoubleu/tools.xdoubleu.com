import { redirect } from 'react-router'

/** The list was at /learningpaths/list, and settings held only the retired Todoist connection. */
export const loader = () => redirect('/')
