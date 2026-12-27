// Keeps an open journey of Trains up to date: asks for the page again and takes over
// what changed. The server marks the journey live for as long as it can still change.
;(function () {
  var EVERY = 30000
  var PARTS = ['journey', 'journey-updated']
  var busy = false

  function takeOver(html) {
    var page = new DOMParser().parseFromString(html, 'text/html')
    PARTS.forEach(function (id) {
      var fresh = page.getElementById(id)
      if (!fresh) throw new Error('no journey')
      var shown = document.getElementById(id)
      // What stays the same keeps its focus, and isn't read out again.
      if (!shown.isEqualNode(fresh)) shown.replaceWith(fresh)
    })
  }

  function refresh() {
    if (busy || document.hidden || !document.querySelector('#journey[data-live]')) return
    busy = true
    fetch(location.href, { signal: AbortSignal.timeout(20000) })
      .then(function (answer) {
        if (!answer.ok) throw new Error(answer.status)
        return answer.text()
      })
      .then(takeOver)
      .catch(function () {
        var note = document.getElementById('journey-updated')
        if (note.dataset.failed) return
        note.dataset.failed = 'yes'
        note.textContent += ' Could not update since.'
      })
      .then(function () {
        busy = false
      })
  }

  setInterval(refresh, EVERY)
  // A phone in a pocket stops the timer.
  document.addEventListener('visibilitychange', refresh)
  addEventListener('online', refresh)
})()
