import { redirect, type LoaderFunctionArgs } from 'react-router'

/** The library was at /library, before it became the home page. */
export const loader = ({ request }: LoaderFunctionArgs) =>
  redirect(`/${new URL(request.url).search}`)
