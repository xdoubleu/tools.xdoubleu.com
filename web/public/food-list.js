// Ticks things off the shopping list at once, also where the phone has no signal. The
// ticks are in a cookie that apps/food/web/lib/ticks.ts reads; without this script the
// server sets it.
;(function () {
  document.addEventListener('submit', function (event) {
    if (!event.target.hasAttribute('data-tick')) return
    event.preventDefault()
    var button = event.target.querySelector('button')
    var ticked = button.getAttribute('aria-pressed') === 'true'
    button.setAttribute('aria-pressed', String(!ticked))
    var all = document.querySelectorAll('[data-tick] button[aria-pressed="true"]')
    var keys = Array.from(all, function (one) {
      return one.value
    })
    document.cookie = 'food_ticks=' + keys.join('.') + '; path=/; max-age=31536000; samesite=lax'
  })
})()
