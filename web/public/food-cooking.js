// Cooking mode: keeps the screen on. The button is hidden where a browser can't.
;(function () {
  function begin() {
    if (!navigator.wakeLock) return
    var button = document.getElementById('cooking-mode')
    var on = false
    var lock = null

    function show() {
      button.setAttribute('aria-pressed', String(on))
    }

    function ask() {
      navigator.wakeLock.request('screen').then(
        function (given) {
          lock = given
          // Turned off while the browser was still deciding.
          if (!on) lock.release()
        },
        function () {
          on = false
          show()
        }
      )
    }

    button.hidden = false
    button.addEventListener('click', function () {
      on = !on
      show()
      if (on) ask()
      else if (lock) lock.release()
    })
    // A browser lets go when the page is out of sight.
    document.addEventListener('visibilitychange', function () {
      if (on && !document.hidden) ask()
    })
  }

  if (document.documentElement.dataset.hydrated === 'true') begin()
  else addEventListener('rr-hydrated', begin, { once: true })
})()
