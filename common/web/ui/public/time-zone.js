// Pages come from the server, which can't know the visitor's time zone. This puts it
// in a cookie that common/web/server/lib/timeZone.server.ts reads, and asks for the page
// again when the cookie is new or changed, such as on the first visit.
;(function () {
  var cookie = 'time_zone=' + encodeURIComponent(Intl.DateTimeFormat().resolvedOptions().timeZone)
  function known() {
    return document.cookie.split('; ').indexOf(cookie) >= 0
  }
  if (known()) return
  var secure = location.protocol === 'https:' ? '; secure' : ''
  document.cookie = cookie + '; path=/; max-age=31536000; samesite=lax' + secure
  // Not when cookies are blocked, or it would never stop.
  if (known()) location.replace(location.pathname + location.search)
})()
