import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { pushConfig, pushPost, type PushConfig } from '../lib/push'

function urlBase64ToUint8Array(value: string) {
  const padding = '='.repeat((4 - (value.length % 4)) % 4)
  const base64 = (value + padding).replace(/-/g, '+').replace(/_/g, '/')
  const raw = window.atob(base64)
  const out = new Uint8Array(raw.length)
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i)
  return out
}

/**
 * The opt-in for notifications, shown only with JavaScript. Without JavaScript
 * it stays hidden and the page works as before.
 */
export function PushControl() {
  const [visible, setVisible] = useState(false)
  const [status, setStatus] = useState('Get notified on this device.')
  const [subscribed, setSubscribed] = useState(false)
  const [toggleBusy, setToggleBusy] = useState(false)
  const [testBusy, setTestBusy] = useState(false)
  const [config, setConfig] = useState<PushConfig | null>(null)
  const registrationRef = useRef<ServiceWorkerRegistration | null>(null)

  function renderState(subscription: PushSubscription | null) {
    if (subscription && Notification.permission === 'granted') {
      setSubscribed(true)
      setStatus('Notifications are on for this device.')
      return
    }
    setSubscribed(false)
    setStatus(
      Notification.permission === 'denied'
        ? 'Notifications are blocked. Allow them in the browser settings.'
        : 'Get notified on this device.'
    )
  }

  async function saveSubscription(subscription: PushSubscription) {
    const json = subscription.toJSON()
    return pushPost('/push/subscriptions', {
      endpoint: subscription.endpoint,
      keys: { p256dh: json.keys?.p256dh ?? '', auth: json.keys?.auth ?? '' }
    })
  }

  useEffect(() => {
    let gone = false
    if (
      !('serviceWorker' in navigator) ||
      !('PushManager' in window) ||
      !('Notification' in window)
    ) {
      return
    }
    async function start() {
      const found = await pushConfig()
      if (!found || !found.enabled || !found.publicKey) return
      const registration = await navigator.serviceWorker.register('/sw.js')
      await navigator.serviceWorker.ready
      const subscription = await registration.pushManager.getSubscription()
      if (gone) return
      registrationRef.current = registration
      setConfig(found)
      setVisible(true)
      renderState(subscription)
      if (subscription && Notification.permission === 'granted') {
        await saveSubscription(subscription)
      }
    }
    void start().catch(() => {
      if (!gone) setVisible(false)
    })
    return () => {
      gone = true
    }
  }, [])

  async function toggle() {
    const registration = registrationRef.current
    if (!registration || !config || toggleBusy) return
    setToggleBusy(true)
    try {
      const current = await registration.pushManager.getSubscription()
      if (current && Notification.permission === 'granted') {
        await pushPost('/push/unsubscribe', { endpoint: current.endpoint })
        await current.unsubscribe()
        renderState(null)
        return
      }
      const permission = await Notification.requestPermission()
      if (permission !== 'granted') {
        renderState(null)
        return
      }
      try {
        const subscription = await registration.pushManager.subscribe({
          userVisibleOnly: true,
          applicationServerKey: urlBase64ToUint8Array(config.publicKey)
        })
        const answer = await saveSubscription(subscription)
        if (!answer.ok) throw new Error(`server answered ${answer.status}`)
        renderState(subscription)
      } catch {
        setStatus('Could not turn on notifications. Try again.')
      }
    } finally {
      setToggleBusy(false)
    }
  }

  async function sendTest() {
    if (testBusy) return
    setTestBusy(true)
    try {
      const answer = await pushPost('/push/test')
      setStatus(answer.ok ? 'Test notification sent.' : 'Could not send a test notification.')
    } finally {
      setTestBusy(false)
    }
  }

  return (
    <section
      data-push
      hidden={!visible}
      aria-label="Notifications"
      className="mx-auto max-w-3xl pt-4 pl-[var(--inset-left)] pr-[var(--inset-right)]"
    >
      <div className="flex flex-wrap items-center gap-3 rounded-xl border border-border bg-card p-3 text-sm shadow-sm">
        <div className="mr-auto">
          <p className="font-medium">Notifications</p>
          <p data-push-status className="text-muted">
            {status}
          </p>
        </div>
        <Button
          type="button"
          variant="secondary"
          data-push-toggle
          disabled={toggleBusy}
          onClick={() => void toggle()}
        >
          {subscribed ? 'Turn off notifications' : 'Turn on notifications'}
        </Button>
        <Button
          type="button"
          variant="ghost"
          data-push-test
          hidden={!subscribed}
          disabled={testBusy}
          onClick={() => void sendTest()}
        >
          Send a test
        </Button>
      </div>
    </section>
  )
}
