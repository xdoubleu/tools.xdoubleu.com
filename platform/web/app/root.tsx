import { type ReactNode } from 'react'
import { isRouteErrorResponse, Links, Meta, Outlet, useRouteError } from 'react-router'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { keepSession } from '../lib/session.server'
import './app.css'

const contentSecurityPolicy = [
  "default-src 'self'",
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: https:",
  "frame-ancestors 'none'",
  "base-uri 'self'",
  // Signing out is a form, and leads on to Pocket ID.
  "form-action 'self' https://id.xdoubleu.com",
  "object-src 'none'"
].join('; ')

export const middleware = [keepSession]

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
        <script src="/time-zone.js" />
        <Meta />
        <Links />
      </head>
      <body className="min-h-dvh bg-bg text-fg">{children}</body>
    </html>
  )
}

export default function Root() {
  return <Outlet />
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
        <PageHeader title={title} description={description} />
      </PageContainer>
    </main>
  )
}
