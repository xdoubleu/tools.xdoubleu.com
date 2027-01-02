import { Menu as MenuIcon, Plus } from 'lucide-react'
import { type ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/cn'
import { Analytics } from './Analytics'
import { PushControl } from './PushControl'
import './app-frame.css'

const itemClass =
  'inline-flex min-h-11 items-center rounded-xl px-3 text-sm font-medium focus-visible:outline-none focus-visible:ring-2'
const barItemClass = cn(itemClass, 'hover:bg-brand-ink/10 focus-visible:ring-brand-ink')

type PageLink = { href: string; label: string }

/** What an app fills in; the frame does the rest, the same for every app. */
export interface FramedApp {
  /** The app's folder name, which its theme.css goes by. */
  id: string
  name: string
  /** Its own icon, imported with `?url`: a new icon gets a new address, or browsers keep the old one. */
  icon: string
  /** The pages in the menu. The first is where the app's name leads. */
  pages: [PageLink, ...PageLink[]]
  /** The one thing people come to do. A button that stays in sight on a phone too. */
  action?: PageLink
  /** Shows the notifications opt-in; enabled per app. */
  push?: boolean
}

type BarProps = { app: FramedApp; current?: string }

interface PagesProps extends BarProps {
  linkClassName: string
}

function Pages({ app, current, linkClassName }: PagesProps) {
  return app.pages.map(({ href, label }) => (
    <a
      key={href}
      href={href}
      aria-current={current === href ? 'page' : undefined}
      className={cn(linkClassName, 'aria-[current=page]:font-bold')}
    >
      {label}
    </a>
  ))
}

type SignOutProps = { className: string }

/** The gateway answers this address, not the app; it only takes a post. */
function SignOut({ className }: SignOutProps) {
  return (
    <form method="post" action="/sign-out">
      <Button type="submit" variant="ghost" className={className}>
        Sign out
      </Button>
    </form>
  )
}

type ActionProps = { action: PageLink; current?: string }

function Action({ action, current }: ActionProps) {
  return (
    <Button
      asChild
      className="gap-1 bg-brand-ink text-brand hover:bg-brand-ink/85 active:bg-brand-ink/85"
    >
      <a href={action.href} aria-current={current === action.href ? 'page' : undefined}>
        <Plus aria-hidden className="size-4" />
        {action.label}
      </a>
    </Button>
  )
}

/** The pages and signing out, on a phone; it opens without a script. */
function PhoneMenu(props: BarProps) {
  return (
    <details className="relative sm:hidden">
      <summary
        aria-label="Menu"
        className={cn(barItemClass, 'cursor-pointer list-none [&::-webkit-details-marker]:hidden')}
      >
        <MenuIcon aria-hidden className="size-6" />
      </summary>
      <div className="absolute right-0 top-full z-10 mt-1 flex w-44 flex-col gap-2 rounded-xl bg-card p-1 text-fg shadow-elevated">
        <Pages {...props} linkClassName={cn(itemClass, 'hover:bg-hover')} />
        <SignOut className="w-full justify-start px-3" />
      </div>
    </details>
  )
}

function Bar({ app, current }: BarProps) {
  return (
    <nav aria-label={app.name} className="flex flex-1 items-center justify-end gap-2">
      <div className="mr-auto flex max-sm:hidden">
        <Pages app={app} current={current} linkClassName={barItemClass} />
      </div>
      {app.action && <Action action={app.action} current={current} />}
      <div className="max-sm:hidden">
        <SignOut className="px-3 text-brand-ink hover:bg-brand-ink/10 active:bg-brand-ink/10" />
      </div>
      <PhoneMenu app={app} current={current} />
    </nav>
  )
}

const nameClass = 'flex items-center gap-2'

interface AppFrameProps extends BarProps {
  /** For someone who came by a link and may have no account: only the name, no menu. */
  guest?: boolean
  /** Use the whole screen width instead of the centred column, for boards. */
  wide?: boolean
  children: ReactNode
}

/** The width shared by the bar and the page below it. */
const widthClass = (wide: boolean) => (wide ? 'max-w-none' : 'max-w-3xl')

/**
 * The frame every app's pages sit in: a bar in the app's own colour with its icon, name
 * and menu, and the page in the middle below it.
 */
export function AppFrame({ app, current, guest = false, wide = false, children }: AppFrameProps) {
  const name = (
    <>
      <img src={app.icon} alt="" className="size-11" />
      <span className="app-name text-2xl font-bold tracking-tight">{app.name}</span>
    </>
  )
  return (
    <div data-app={app.id}>
      <link rel="icon" href={app.icon} type="image/svg+xml" />
      <header className="bg-brand pt-[var(--inset-top)] text-brand-ink">
        <div
          className={cn(
            'mx-auto flex items-center gap-4 py-2 pl-[var(--inset-left)] pr-[var(--inset-right)]',
            widthClass(wide)
          )}
        >
          {guest ? (
            <div className={nameClass}>{name}</div>
          ) : (
            <>
              <a href={app.pages[0].href} className={nameClass}>
                {name}
              </a>
              <Bar app={app} current={current} />
              <Analytics />
            </>
          )}
        </div>
      </header>
      {app.push && !guest && <PushControl />}
      <main
        className={cn(
          'mx-auto py-8 pl-[var(--inset-left)] pr-[var(--inset-right)]',
          widthClass(wide)
        )}
      >
        {children}
      </main>
    </div>
  )
}
