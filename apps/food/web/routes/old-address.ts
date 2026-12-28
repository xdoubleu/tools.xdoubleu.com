import { redirect, type LoaderFunctionArgs } from 'react-router'

/** Where pages were in the old app, for bookmarks: the plans are the first page now. */
export function loader({ request, params }: LoaderFunctionArgs) {
  if (new URL(request.url).pathname === '/recipes/list') return redirect('/recipes')
  return redirect(params.id ? `/?${new URLSearchParams({ plan: params.id })}` : '/')
}
