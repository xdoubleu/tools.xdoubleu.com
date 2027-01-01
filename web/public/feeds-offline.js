// Keeps the articles of the stream on this device so they can be read on a bad connection.
// Each page is kept under its own address and under the `?opened` link the stream uses.
;(function () {
  if (navigator.onLine === false) return
  if (typeof caches === 'undefined' || !window.fetch) return

  var links = document.querySelectorAll('ul[aria-label="Items"] a[href$="?opened"]')
  var urls = []
  for (var i = 0; i < links.length && urls.length < 100; i++) {
    var href = links[i].getAttribute('href')
    if (!href || href.charAt(0) !== '/') continue
    var url = href.split('?')[0]
    if (urls.indexOf(url) === -1) urls.push(url)
  }
  if (urls.length === 0) return

  caches
    .open('pages')
    .then(function (cache) {
      var next = 0
      function warm() {
        if (next >= urls.length) return Promise.resolve()
        var url = urls[next++]
        var opened = url + '?opened'
        return Promise.all([cache.match(url), cache.match(opened)])
          .then(function (hits) {
            if (hits[0] && hits[1]) return
            return fetch(url)
              .then(function (answer) {
                if (!answer.ok) return
                if (answer.url) {
                  var final = new URL(answer.url)
                  if (final.origin !== location.origin || final.pathname !== url) return
                }
                var copy = answer.clone()
                return Promise.all([cache.put(url, answer), cache.put(opened, copy)])
              })
              .catch(function () {})
          })
          .then(warm)
      }
      return Promise.all([warm(), warm(), warm()])
    })
    .catch(function () {})
})()
