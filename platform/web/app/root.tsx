import { type ReactNode } from 'react'
import {
  isRouteErrorResponse,
  Links,
  Meta,
  Outlet,
  Scripts,
  ScrollRestoration,
  useRouteError,
  useRouteLoaderData,
  type LoaderFunctionArgs,
  type MiddlewareFunction
} from 'react-router'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { KeepPlaceRestore } from '../components/KeepPlaceRestore'
import { analyticsFor } from '../lib/analytics.server'
import { appMetaFor } from '../lib/appMeta'
import { normalizeDataRequest } from '../lib/requestUrl.server'
import { keepSession } from '../lib/session.server'
import './app.css'

const contentSecurityPolicy = [
  "default-src 'self'",
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: https:",
  // PostHog, which records in a worker of its own.
  "connect-src 'self' https://*.i.posthog.com",
  "worker-src 'self' blob:",
  "frame-ancestors 'none'",
  "base-uri 'self'",
  // Signing out is a form, and leads on to Pocket ID.
  "form-action 'self' https://id.xdoubleu.com",
  "object-src 'none'"
].join('; ')

const normalizeRequest: MiddlewareFunction<Response> = async ({ request }, next) => {
  normalizeDataRequest({ request })
  return next()
}

export const middleware = [normalizeRequest, keepSession]

export function loader(visit: LoaderFunctionArgs) {
  return { analytics: analyticsFor(visit), app: appMetaFor(visit.request) }
}

export function headers() {
  return {
    'Cache-Control': 'private, no-store',
    'Content-Security-Policy': contentSecurityPolicy,
    'Referrer-Policy': 'strict-origin-when-cross-origin',
    'Strict-Transport-Security': 'max-age=31536000; includeSubDomains',
    'X-Content-Type-Options': 'nosniff'
  }
}

type LayoutProps = { children: ReactNode }

/** The document. Hydration adds to it; links and forms still work without JavaScript. */
export function Layout({ children }: LayoutProps) {
  const data = useRouteLoaderData<typeof loader>('root')
  const app = data?.app
  return (
    <html lang="en" suppressHydrationWarning>
      <head>
        <meta charSet="utf-8" />
        <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover" />
        <meta name="theme-color" content={app?.themeColor} />
        <meta name="mobile-web-app-capable" content="yes" />
        <meta name="apple-mobile-web-app-capable" content="yes" />
        <meta name="application-name" content={app?.name} />
        <meta name="apple-mobile-web-app-title" content={app?.name} />
        <meta name="apple-mobile-web-app-status-bar-style" content="default" />
        <link rel="manifest" href="/app.webmanifest" />
        <link rel="apple-touch-icon" sizes="180x180" href={app?.iconApple} />
        <script src="/theme-init.js" />
        <script src="/time-zone.js" />
        <script src="/offline.js" defer />
        <Meta />
        <Links />
      </head>
      <body className="min-h-dvh bg-bg text-fg">
        <p
          data-offline-banner
          hidden
          suppressHydrationWarning
          role="status"
          className="fixed inset-x-0 top-0 z-[100] bg-fg px-3 py-1 text-center text-xs text-bg"
        >
          Offline — showing saved pages.
        </p>
        {children}
        <ScrollRestoration />
        <Scripts />
      </body>
    </html>
  )
}

export default function Root() {
  return (
    <>
      <Outlet />
      <KeepPlaceRestore />
    </>
  )
}

type Message = { title: string; description: string }

const BROKEN: Message = {
  title: 'Something went wrong',
  description: 'Reload the page, or try again in a minute.'
}

const REFUSALS: Partial<Record<number, Message>> = {
  403: { title: 'No access', description: 'You do not have access to this app.' },
  404: { title: 'Page not found', description: 'This page does not exist.' }
}

export function ErrorBoundary() {
  const error = useRouteError()
  const status = isRouteErrorResponse(error) ? error.status : 500
  const { title, description } = REFUSALS[status] ?? BROKEN
  return (
    <main className="py-6 pl-[var(--inset-left)] pr-[var(--inset-right)]">
      <PageContainer size="centered">
        <title>{title}</title>
        <link rel="icon" href="/icon.svg" type="image/svg+xml" />
        <PageHeader title={title} description={description} />
      </PageContainer>
    </main>
  )
}
