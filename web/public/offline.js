// Registers the offline worker on every page and shows the offline state while it is used.
;(function () {
  var worker = navigator.serviceWorker
  if (worker && worker.register) {
    worker.register('/sw.js', { updateViaCache: 'none' }).catch(function () {})
  }

  var banner = document.querySelector('[data-offline-banner]')
  function update() {
    if (banner) banner.hidden = navigator.onLine !== false
  }
  addEventListener('online', update)
  addEventListener('offline', update)
  update()

  // Signing out clears what this device kept for offline reading.
  document.addEventListener('submit', function (event) {
    var form = event.target
    if (!form || form.getAttribute('action') !== '/sign-out') return
    try {
      Object.keys(localStorage).forEach(function (key) {
        if (key.indexOf('offline:') === 0) localStorage.removeItem(key)
      })
    } catch (error) {}
    if (!worker) return
    if (worker.controller) {
      worker.controller.postMessage({ type: 'clear-offline' })
      return
    }
    worker.ready.then(function (registration) {
      if (registration.active) registration.active.postMessage({ type: 'clear-offline' })
    })
  })
})()
