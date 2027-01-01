// The notifications opt-in on a page with JavaScript. Without it the control
// stays hidden and the page works as before.
;(function () {
  var root = document.querySelector('[data-push]')
  if (!root) return
  if (!('serviceWorker' in navigator) || !('PushManager' in window) || !('Notification' in window))
    return

  var status = root.querySelector('[data-push-status]')
  var toggle = root.querySelector('[data-push-toggle]')
  var test = root.querySelector('[data-push-test]')
  var config = null
  var registration = null

  function urlBase64ToUint8Array(value) {
    var padding = '='.repeat((4 - (value.length % 4)) % 4)
    var base64 = (value + padding).replace(/-/g, '+').replace(/_/g, '/')
    var raw = window.atob(base64)
    var out = new Uint8Array(raw.length)
    for (var i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i)
    return out
  }

  function say(text) {
    status.textContent = text
  }

  function render(subscription) {
    if (subscription && Notification.permission === 'granted') {
      toggle.textContent = 'Turn off notifications'
      toggle.hidden = false
      test.hidden = false
      say('Notifications are on for this device.')
    } else {
      toggle.textContent = 'Turn on notifications'
      toggle.hidden = false
      test.hidden = true
      if (Notification.permission === 'denied') {
        say('Notifications are blocked. Allow them in the browser settings.')
      } else {
        say('Get notified on this device.')
      }
    }
  }

  function postJson(path, body) {
    return fetch(path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body || {})
    })
  }

  async function enable() {
    var permission = await Notification.requestPermission()
    if (permission !== 'granted') {
      render(null)
      return
    }
    try {
      var subscription = await registration.pushManager.subscribe({
        userVisibleOnly: true,
        applicationServerKey: urlBase64ToUint8Array(config.publicKey)
      })
      var json = subscription.toJSON()
      var answer = await postJson('/push/subscriptions', {
        endpoint: subscription.endpoint,
        keys: { p256dh: json.keys.p256dh, auth: json.keys.auth }
      })
      if (!answer.ok) throw new Error('server answered ' + answer.status)
      render(subscription)
    } catch (error) {
      say('Could not turn on notifications. Try again.')
    }
  }

  async function disable() {
    var subscription = await registration.pushManager.getSubscription()
    if (subscription) {
      await postJson('/push/unsubscribe', { endpoint: subscription.endpoint })
      await subscription.unsubscribe()
    }
    render(null)
  }

  toggle.addEventListener('click', async function () {
    toggle.disabled = true
    try {
      var current = await registration.pushManager.getSubscription()
      if (current && Notification.permission === 'granted') await disable()
      else await enable()
    } finally {
      toggle.disabled = false
    }
  })

  test.addEventListener('click', async function () {
    test.disabled = true
    try {
      var answer = await postJson('/push/test')
      say(answer.ok ? 'Test notification sent.' : 'Could not send a test notification.')
    } finally {
      test.disabled = false
    }
  })

  async function start() {
    var answer = await fetch('/push/config')
    if (!answer.ok) return
    config = await answer.json()
    if (!config.enabled || !config.publicKey) return
    registration = await navigator.serviceWorker.register('/sw.js')
    await navigator.serviceWorker.ready
    var subscription = await registration.pushManager.getSubscription()
    root.hidden = false
    render(subscription)
    if (subscription && Notification.permission === 'granted') {
      var json = subscription.toJSON()
      await postJson('/push/subscriptions', {
        endpoint: subscription.endpoint,
        keys: { p256dh: json.keys.p256dh, auth: json.keys.auth }
      })
    }
  }

  function begin() {
    start().catch(function () {
      root.hidden = true
    })
  }

  if (document.documentElement.dataset.hydrated === 'true') begin()
  else addEventListener('rr-hydrated', begin, { once: true })
})()
