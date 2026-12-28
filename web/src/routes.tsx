import { wrapCreateBrowserRouter } from '@sentry/react'
import { createBrowserRouter, redirect, redirectDocument, type RouteObject } from 'react-router'
import { PageLoading } from '@/components/ui/PageLoading'
import serverPages from '../../config/pages.json'
import RootLayout from './RootLayout'
import { NotFound, RouteError } from './RouteStates'

type PageModule = { default: React.ComponentType }

// The shell's pages, and each app's own under apps/<app>/web/pages.
const shellPages = import.meta.glob<PageModule>('../app/**/page.tsx')
const appPages = import.meta.glob<PageModule>('../../apps/*/web/pages/**/page.tsx')
const pages = { ...shellPages, ...appPages }

// An app with several entries names each entry's folder under pages.
// ../app/books/[id]/read/page.tsx -> books/:id/read ('' for the home page)
// ../../apps/taste/web/pages/shows/page.tsx -> taste/shows
export function routePath(file: string): string {
  return file
    .replace(/^\.\.\/\.\.\/apps\/([^/]+)\/web\/pages\//, '$1/')
    .replace(/^\.\.\/app\/?/, '')
    .replace(/\/?page\.tsx$/, '')
    .replace(/\[([^\]]+)\]/g, ':$1')
}

export function pageRoutes(modules: Record<string, () => Promise<PageModule>>): RouteObject[] {
  return Object.entries(modules).map(([file, load]) => ({
    path: routePath(file),
    lazy: async () => ({ Component: (await load()).default })
  }))
}

// The hidden list keeps its per-feed filter.
function redirectToHidden(request: Request) {
  const feed = new URL(request.url).searchParams.get('feed')
  return redirect(
    feed ? `/feeds?sheet=hidden&feed=${encodeURIComponent(feed)}` : '/feeds?sheet=hidden'
  )
}

// Paths with no page of their own.
export const redirectRoutes: RouteObject[] = [
  { path: 'books/feed', loader: () => redirect('/feeds') },
  { path: 'feeds/curated', loader: () => redirect('/feeds') },
  { path: 'feeds/settings', loader: () => redirect('/feeds?sheet=settings') },
  { path: 'feeds/stats', loader: () => redirect('/feeds?sheet=manage') },
  { path: 'feeds/health', loader: () => redirect('/feeds?sheet=settings') },
  { path: 'monitoring/connections', loader: () => redirect('/connections') },
  { path: 'feeds/expired', loader: ({ request }) => redirectToHidden(request) },
  { path: 'feeds/filtered', loader: ({ request }) => redirectToHidden(request) },
  { path: 'learningpaths', loader: () => redirect('/learningpaths/list') }
]

// An app that still has its old pages here keeps its addresses.
const hasOldPages = (file: string) => {
  const app = file.split('/')[1]
  const folders = [`../../apps/${app}/web/pages/`, `../app/${app}/`]
  return Object.keys(pages).some((old) => folders.some((folder) => old.startsWith(folder)))
}

// Food's old addresses are folders of their own, not named after the app.
const OLD_FOLDERS: Record<string, string[]> = { food: ['mealplans', 'recipes', 'shoppinglist'] }

// Pages the page server renders (config/pages.json): the browser has to load them.
export const serverPageRoutes: RouteObject[] = [
  ...new Set(
    serverPages
      .filter((page) => !hasOldPages(page.file))
      .flatMap((page) => {
        const app = page.file.split('/')[1]
        return [app, ...(OLD_FOLDERS[app] ?? [])].map((folder) => `/${folder}/*`)
      })
  )
].map((path) => ({ path, loader: ({ request }) => redirectDocument(request.url) }))

export const router = wrapCreateBrowserRouter(createBrowserRouter)([
  {
    Component: RootLayout,
    // Shown while the first page's chunk loads.
    HydrateFallback: PageLoading,
    ErrorBoundary: RouteError,
    children: [
      ...pageRoutes(pages),
      ...redirectRoutes,
      ...serverPageRoutes,
      { path: '*', Component: NotFound }
    ]
  }
])
