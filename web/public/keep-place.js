// A form reloads the page. On a form with data-keep-place this brings the visitor back
// to exactly where they were; without it, the page lands near the form's anchor field.
;(function () {
  var KEY = 'keep-place'
  var saved = JSON.parse(sessionStorage.getItem(KEY) || 'null')
  sessionStorage.removeItem(KEY)
  if (saved && saved.path === location.pathname) scrollTo(0, saved.y)

  document.addEventListener('submit', function (event) {
    var form = event.target
    if (!form.hasAttribute('data-keep-place')) return
    form.elements.namedItem('anchor').value = ''
    sessionStorage.setItem(KEY, JSON.stringify({ path: location.pathname, y: scrollY }))
  })
})()
