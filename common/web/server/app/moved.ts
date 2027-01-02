import { redirect, type LoaderFunctionArgs } from 'react-router'

/**
 * An app's pages used to be under its name: /todos/today is now /today. 307, so that a
 * form someone still had open arrives too.
 */
function moved({ request }: LoaderFunctionArgs) {
  const { pathname, search } = new URL(request.url)
  // All slashes after the name: "//elsewhere" would be another site.
  return redirect(pathname.replace(/^\/[^/]+\/*/, '/') + search, 307)
}

export const loader = (visit: LoaderFunctionArgs) => moved(visit)
export const action = (visit: LoaderFunctionArgs) => moved(visit)
