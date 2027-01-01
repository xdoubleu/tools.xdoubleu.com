// Copies or shares the shopping list. The buttons are hidden until this runs; without
// it the list can be downloaded, or copied by hand.
;(function () {
  function begin() {
    var said = document.getElementById('export-said')
    document.querySelectorAll('[data-copy], [data-share]').forEach(function (button) {
      button.hidden = false
      button.addEventListener('click', function () {
        var text = button.dataset.copy || button.dataset.share
        if (button.dataset.share && navigator.share) {
          // Closing the share sheet is not a problem to tell about.
          navigator.share({ text: text }).catch(function () {})
          return
        }
        navigator.clipboard.writeText(text).then(
          function () {
            said.textContent = 'Copied.'
          },
          function () {
            said.textContent = 'Could not copy. Download the list instead.'
          }
        )
      })
    })
  }

  if (document.documentElement.dataset.hydrated === 'true') begin()
  else addEventListener('rr-hydrated', begin, { once: true })
})()
