// While someone plays: presses "Refresh" on the page of a game every minute, so that
// new achievements show by themselves. The page has this only when that is turned on.
;(function () {
  setInterval(function () {
    if (document.hidden) return
    var form = document.getElementById('refresh')
    form.requestSubmit(form.querySelector('button'))
  }, 60000)
})()
