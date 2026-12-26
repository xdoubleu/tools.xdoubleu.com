import { type ReactNode } from 'react'
import { isRouteErrorResponse, Links, Meta, Outlet, useRouteError } from 'react-router'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import './app.css'

const contentSecurityPolicy = [
  "default-src 'self'",
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: https:",
  "frame-ancestors 'none'",
  "base-uri 'self'",
  "form-action 'self'",
  "object-src 'none'"
].join('; ')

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

/** The document. It loads no React in the browser: links and forms are the native ones. */
export function Layout({ children }: LayoutProps) {
  return (
    <html lang="en" suppressHydrationWarning>
      <head>
        <meta charSet="utf-8" />
        <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover" />
        <link rel="icon" href="/icon.svg" type="image/svg+xml" />
        <script src="/theme-init.js" />
        <Meta />
        <Links />
      </head>
      <body className="min-h-dvh bg-bg text-fg">
        <main className="py-6 pl-[var(--inset-left)] pr-[var(--inset-right)]">{children}</main>
      </body>
    </html>
  )
}

export default function Root() {
  return <Outlet />
}

export function ErrorBoundary() {
  const error = useRouteError()
  const missing = isRouteErrorResponse(error) && error.status === 404
  return (
    <PageContainer size="centered">
      <title>{missing ? 'Page not found' : 'Something went wrong'}</title>
      <PageHeader
        title={missing ? 'Page not found' : 'Something went wrong'}
        description={
          missing ? 'This page does not exist.' : 'Reload the page, or try again in a minute.'
        }
      />
    </PageContainer>
  )
}
