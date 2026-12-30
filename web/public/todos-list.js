// Keyboard shortcuts and swipe gestures for a list of tasks in Todos. The page is
// server-rendered: without this script every task still has its own buttons and link.
;(function () {
  var SLOP = 10
  var SWIPE_THRESHOLD = 80
  var GO = { i: '/', t: '/today', u: '/upcoming' }
  var TEXT_TAGS = { INPUT: true, TEXTAREA: true, SELECT: true }
  var NATIVE_ENTER = { BUTTON: true, A: true, SUMMARY: true }
  var rows = Array.prototype.slice.call(document.querySelectorAll('[data-task-row]'))
  var selected = -1
  var pendingG = false

  function typing(target) {
    if (!target || !target.tagName) return false
    return TEXT_TAGS[target.tagName] === true || target.isContentEditable === true
  }

  function select(index) {
    if (rows.length === 0) return
    if (selected >= 0 && rows[selected]) rows[selected].removeAttribute('aria-current')
    selected = Math.min(Math.max(index, 0), rows.length - 1)
    var row = rows[selected]
    row.setAttribute('aria-current', 'true')
    if (row.scrollIntoView) row.scrollIntoView({ block: 'nearest' })
  }

  function clear() {
    if (selected >= 0 && rows[selected]) rows[selected].removeAttribute('aria-current')
    selected = -1
  }

  function move(step) {
    if (rows.length === 0) return
    if (selected < 0) select(step > 0 ? 0 : rows.length - 1)
    else select(selected + step)
  }

  function complete(row) {
    var button = row.querySelector('button[value="complete"]')
    if (!button || !button.form) return
    button.form.requestSubmit(button)
  }

  function open(row) {
    var link = row.querySelector('a[href]')
    if (link) location.href = link.getAttribute('href')
  }

  document.addEventListener('keydown', function (event) {
    if (event.ctrlKey || event.metaKey || event.altKey || typing(event.target)) {
      pendingG = false
      return
    }
    var key = event.key
    if (pendingG && GO[key]) {
      pendingG = false
      event.preventDefault()
      location.href = GO[key]
      return
    }
    pendingG = key === 'g'
    if (pendingG) return
    if (key === 'q') {
      event.preventDefault()
      location.href = '/new'
    } else if (key === '?') {
      event.preventDefault()
      location.href = '/help'
    } else if (key === 'j' || key === 'ArrowDown') {
      event.preventDefault()
      move(1)
    } else if (key === 'k' || key === 'ArrowUp') {
      event.preventDefault()
      move(-1)
    } else if (key === 'Escape') {
      clear()
    } else if (key === 'Enter') {
      if (event.target && NATIVE_ENTER[event.target.tagName] === true) return
      if (selected < 0) return
      event.preventDefault()
      open(rows[selected])
    } else if (key === 'e') {
      if (selected < 0) return
      event.preventDefault()
      complete(rows[selected])
    }
  })

  rows.forEach(function (row) {
    var content = row.querySelector('[data-swipe-content]')
    if (!content) return
    var both = content.getAttribute('data-swipe-content') === 'both'
    var start = null
    var suppressClick = false

    function reset() {
      start = null
      content.style.transform = ''
    }

    content.addEventListener('pointerdown', function (event) {
      if (event.pointerType === 'mouse') return
      suppressClick = false
      start = { x: event.clientX, y: event.clientY, swiping: false, dx: 0 }
    })

    content.addEventListener('pointermove', function (event) {
      if (!start) return
      var dx = event.clientX - start.x
      var dy = event.clientY - start.y
      if (!start.swiping) {
        if (Math.abs(dx) < SLOP && Math.abs(dy) < SLOP) return
        if (Math.abs(dy) > Math.abs(dx)) {
          reset()
          return
        }
        start.swiping = true
      }
      var travel = both ? dx : Math.max(0, dx)
      start.dx = travel
      content.style.transform = travel === 0 ? '' : 'translateX(' + travel + 'px)'
    })

    function up() {
      if (!start) return
      var swiping = start.swiping
      var dx = start.dx
      reset()
      if (!swiping) return
      suppressClick = true
      if (dx >= SWIPE_THRESHOLD) {
        complete(row)
      } else if (both && dx <= -SWIPE_THRESHOLD) {
        var button = row.querySelector('button[value="tomorrow"]')
        if (button && button.form) button.form.requestSubmit(button)
      }
    }

    content.addEventListener('pointerup', up)
    content.addEventListener('pointercancel', reset)
    content.addEventListener(
      'click',
      function (event) {
        if (!suppressClick) return
        suppressClick = false
        event.preventDefault()
        event.stopPropagation()
      },
      true
    )
  })
})()
