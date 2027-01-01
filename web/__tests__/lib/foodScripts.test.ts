import { readFileSync } from 'node:fs'

const run = (name: string, hydrated = true) => {
  if (hydrated) document.documentElement.dataset.hydrated = 'true'
  else delete document.documentElement.dataset.hydrated
  new Function(readFileSync(`public/${name}.js`, 'utf8'))()
}
const find = (selector: string) => {
  const found = document.querySelector<HTMLElement>(selector)
  if (!found) throw new Error(`no ${selector}`)
  return found
}
const settled = () => new Promise((resolve) => setTimeout(resolve))

describe('public/food-list.js', () => {
  it('ticks without a reload, and leaves other forms alone', () => {
    document.body.innerHTML = `
      <form data-tick><button value="aaaaaaaa" aria-pressed="false">Milk</button></form>
      <form data-tick><button value="bbbbbbbb" aria-pressed="true">Nails</button></form>
      <form id="other"></form>`
    run('food-list')
    const send = (selector: string) =>
      find(selector).dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))

    expect(send('form')).toBe(false)
    expect(find('button').getAttribute('aria-pressed')).toBe('true')
    expect(document.cookie).toContain('food_ticks=aaaaaaaa.bbbbbbbb')
    expect(send('form')).toBe(false)
    expect(document.cookie).toContain('food_ticks=bbbbbbbb')
    expect(send('#other')).toBe(true)
  })
})

describe('public/food-export.js', () => {
  const writeText = vi.fn()
  const share = vi.fn()

  beforeEach(() => {
    vi.stubGlobal('navigator', { clipboard: { writeText }, share })
    writeText.mockReset().mockResolvedValue(undefined)
    share.mockReset().mockRejectedValue(new Error('closed'))
    document.body.innerHTML = `
      <button data-copy="1 l - Milk" hidden></button>
      <button data-share="List" hidden></button>
      <p id="export-said"></p>`
  })

  it('copies, and says so', async () => {
    run('food-export')
    expect(find('[data-copy]').hidden).toBe(false)
    find('[data-copy]').click()
    await settled()
    expect(writeText).toHaveBeenCalledWith('1 l - Milk')
    expect(find('#export-said').textContent).toBe('Copied.')

    writeText.mockRejectedValue(new Error('no'))
    find('[data-copy]').click()
    await settled()
    expect(find('#export-said').textContent).toContain('Could not copy.')
  })

  it('shares, or copies where a browser can not', async () => {
    run('food-export')
    find('[data-share]').click()
    await settled()
    expect(share).toHaveBeenCalledWith({ text: 'List' })
    expect(writeText).not.toHaveBeenCalled()

    vi.stubGlobal('navigator', { clipboard: { writeText } })
    find('[data-share]').click()
    expect(writeText).toHaveBeenCalledWith('List')
  })

  it('waits for hydration before showing the buttons', () => {
    run('food-export', false)
    expect(find('[data-copy]').hidden).toBe(true)
    window.dispatchEvent(new Event('rr-hydrated'))
    expect(find('[data-copy]').hidden).toBe(false)
  })
})

describe('public/food-cooking.js', () => {
  const release = vi.fn()
  const request = vi.fn()
  const pressed = () => find('#cooking-mode').getAttribute('aria-pressed')

  beforeEach(() => {
    release.mockReset()
    request.mockReset().mockResolvedValue({ release })
    document.body.innerHTML = '<button id="cooking-mode" aria-pressed="false" hidden></button>'
  })

  it('stays hidden where the screen can not be kept on', () => {
    vi.stubGlobal('navigator', {})
    run('food-cooking')
    expect(find('#cooking-mode').hidden).toBe(true)
  })

  it('keeps the screen on, also after coming back, until it is turned off', async () => {
    vi.stubGlobal('navigator', { wakeLock: { request } })
    run('food-cooking')
    find('#cooking-mode').click()
    await settled()
    expect(pressed()).toBe('true')
    document.dispatchEvent(new Event('visibilitychange'))
    await settled()
    expect(request).toHaveBeenCalledTimes(2)

    find('#cooking-mode').click()
    expect(release).toHaveBeenCalledOnce()
    expect(pressed()).toBe('false')
    document.dispatchEvent(new Event('visibilitychange'))
    expect(request).toHaveBeenCalledTimes(2)
  })

  it('lets go when it was turned off meanwhile, and shows a refusal', async () => {
    vi.stubGlobal('navigator', { wakeLock: { request } })
    run('food-cooking')
    find('#cooking-mode').click()
    find('#cooking-mode').click()
    await settled()
    expect(release).toHaveBeenCalledOnce()

    request.mockRejectedValue(new Error('low battery'))
    find('#cooking-mode').click()
    await settled()
    expect(pressed()).toBe('false')
  })
})
