import { Button } from '@/components/ui/button'

/**
 * The opt-in for notifications, shown only with JavaScript. Without JavaScript
 * it stays hidden and the page works as before.
 */
export function PushControl() {
  return (
    <section
      data-push
      hidden
      aria-label="Notifications"
      className="mx-auto max-w-3xl pt-4 pl-[var(--inset-left)] pr-[var(--inset-right)]"
    >
      <div className="flex flex-wrap items-center gap-3 rounded-xl border border-border bg-card p-3 text-sm shadow-sm">
        <div className="mr-auto">
          <p className="font-medium">Notifications</p>
          <p data-push-status className="text-muted">
            Get notified on this device.
          </p>
        </div>
        <Button type="button" variant="secondary" data-push-toggle>
          Turn on notifications
        </Button>
        <Button type="button" variant="ghost" data-push-test hidden>
          Send a test
        </Button>
      </div>
      <script src="/push.js" defer />
    </section>
  )
}
