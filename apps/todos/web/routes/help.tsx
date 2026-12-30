import { AppFrame } from '@platform/components/AppFrame'
import { Card } from '@/components/ui/card'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { todos } from '../app'
import { SHORTCUTS } from '../lib/keymap'

/** The help page: every keyboard shortcut, and how swiping works. */
export default function HelpPage() {
  return (
    <AppFrame app={todos}>
      <title>Keyboard shortcuts</title>
      <PageHeader
        title="Keyboard shortcuts"
        description="On a list of tasks. They do nothing while you type in a field."
      />
      <div className="space-y-10">
        <section className="space-y-3">
          <SectionHeading>Keys</SectionHeading>
          <Card>
            <dl className="space-y-2 text-sm">
              {SHORTCUTS.map((s) => (
                <div key={s.keys} className="flex items-center justify-between gap-4">
                  <dt className="text-fg">{s.label}</dt>
                  <dd>
                    <kbd className="rounded-md border border-border bg-hover px-1.5 py-0.5 font-mono text-xs text-muted">
                      {s.keys}
                    </kbd>
                  </dd>
                </div>
              ))}
            </dl>
          </Card>
        </section>
        <section className="space-y-3">
          <SectionHeading>Swiping</SectionHeading>
          <Card>
            <dl className="space-y-2 text-sm">
              <div className="flex items-center justify-between gap-4">
                <dt className="text-fg">Swipe a task right</dt>
                <dd className="text-muted">Done</dd>
              </div>
              <div className="flex items-center justify-between gap-4">
                <dt className="text-fg">Swipe a task left</dt>
                <dd className="text-muted">Tomorrow</dd>
              </div>
            </dl>
            <p className="mt-3 text-sm text-muted">
              Both can be undone right after, from the notice at the bottom of the screen.
            </p>
          </Card>
        </section>
      </div>
    </AppFrame>
  )
}
