import { JSDOM } from 'jsdom'
import { installEnhance } from '../lib/enhance'

const PAGE = `
  <form method="post">
    <input type="hidden" name="id" value="i1">
    <button type="submit" name="intent" value="dismiss">Dismiss</button>
  </form>
`

interface StatusOnly {
  status: number
}

interface ResponseOf {
  raw: StatusOnly
}

interface Ctx {
  sourceElement: Element
  sourceEvent: Event | null
  response?: ResponseOf
}

function page() {
  const dom = new JSDOM(PAGE, { url: 'http://localhost/' })
  const document = dom.window.document
  installEnhance(document)
  const form = dom.window.document.querySelector<HTMLFormElement>('form')!
  const submit = vi.fn()
  form.submit = submit
  return { dom, document, form, submit }
}

function send(document: Document, name: string, detail: unknown) {
  const event = new document.defaultView!.CustomEvent(name, {
    detail,
    bubbles: true,
    cancelable: true
  })
  return event
}

describe('installEnhance', () => {
  it('keeps the normal form post when a response is fine', () => {
    const { document, form, submit } = page()
    const ctx: Ctx = { sourceElement: form, sourceEvent: null }
    const event = send(document, 'htmx:before:response', {
      ctx: { ...ctx, response: { raw: { status: 200 } } }
    })
    form.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(false)
    expect(submit).not.toHaveBeenCalled()
  })

  it('falls back to a normal form post on an error response', () => {
    const { document, form, submit } = page()
    const event = send(document, 'htmx:before:response', {
      ctx: {
        sourceElement: form,
        sourceEvent: null,
        response: { raw: { status: 500 } }
      }
    })
    form.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(true)
    expect(submit).toHaveBeenCalledOnce()
  })

  it('keeps the clicked submit button when falling back', () => {
    const { dom, document, form, submit } = page()
    const button = form.querySelector('button')!
    const click = new dom.window.SubmitEvent('submit', {
      submitter: button,
      bubbles: true,
      cancelable: true
    })
    const event = send(document, 'htmx:before:response', {
      ctx: {
        sourceElement: form,
        sourceEvent: click,
        response: { raw: { status: 403 } }
      }
    })
    form.dispatchEvent(event)
    expect(submit).toHaveBeenCalledOnce()
    const sent = form.querySelectorAll('[data-enhance-fallback]')
    expect(sent).toHaveLength(1)
    const copied = form.querySelector<HTMLInputElement>('[data-enhance-fallback]')
    expect(copied?.name).toBe('intent')
    expect(copied?.value).toBe('dismiss')
  })

  it('falls back on a request error, once per request', () => {
    const { document, form, submit } = page()
    const ctx: Ctx = { sourceElement: form, sourceEvent: null }
    form.dispatchEvent(send(document, 'htmx:error', { ctx }))
    form.dispatchEvent(send(document, 'htmx:error', { ctx }))
    expect(submit).toHaveBeenCalledOnce()
  })

  it('does nothing for an error without a request context', () => {
    const { document, submit } = page()
    document.dispatchEvent(send(document, 'htmx:error', { error: new Error('boom') }))
    expect(submit).not.toHaveBeenCalled()
  })

  it('finds the form from a source element inside it and submits once', () => {
    const { document, form, submit } = page()
    const button = form.querySelector('button')!
    form.dispatchEvent(
      send(document, 'htmx:before:response', {
        ctx: {
          sourceElement: button,
          sourceEvent: new form.ownerDocument.defaultView!.Event('submit'),
          response: { raw: { status: 500 } }
        }
      })
    )
    expect(submit).toHaveBeenCalledOnce()
    expect(form.querySelectorAll('[data-enhance-fallback]')).toHaveLength(0)
  })

  it('does nothing when the source element is not in a form', () => {
    const { document, submit } = page()
    const loose = document.createElement('button')
    document.body.append(loose)
    const event = send(document, 'htmx:before:response', {
      ctx: {
        sourceElement: loose,
        sourceEvent: null,
        response: { raw: { status: 500 } }
      }
    })
    loose.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(true)
    expect(submit).not.toHaveBeenCalled()
  })

  it('replaces an earlier fallback field instead of sending both', () => {
    const { document, form, submit } = page()
    const sendWith = (value: string) =>
      form.dispatchEvent(
        send(document, 'htmx:error', {
          ctx: {
            sourceElement: form,
            sourceEvent: { submitter: { name: 'intent', value } }
          }
        })
      )
    sendWith('dismiss')
    sendWith('bookmark')
    expect(submit).toHaveBeenCalledTimes(2)
    const copied = form.querySelectorAll<HTMLInputElement>('[data-enhance-fallback]')
    expect(copied).toHaveLength(1)
    expect(copied[0].value).toBe('bookmark')
  })

  it('keeps an empty value when the submitter has none', () => {
    const { document, form, submit } = page()
    form.dispatchEvent(
      send(document, 'htmx:error', {
        ctx: { sourceElement: form, sourceEvent: { submitter: { name: 'intent' } } }
      })
    )
    expect(submit).toHaveBeenCalledOnce()
    expect(form.querySelector<HTMLInputElement>('[data-enhance-fallback]')?.value).toBe('')
  })

  it('submits without a submitter when the event has none, or has no name', () => {
    const { dom, document, form, submit } = page()
    const unnamed = form.querySelector('button')!
    unnamed.removeAttribute('name')
    const click = new dom.window.SubmitEvent('submit', { submitter: unnamed })
    form.dispatchEvent(
      send(document, 'htmx:before:response', {
        ctx: { sourceElement: form, sourceEvent: click, response: { raw: { status: 500 } } }
      })
    )
    expect(submit).toHaveBeenCalledOnce()
    expect(form.querySelectorAll('[data-enhance-fallback]')).toHaveLength(0)
  })

  it('ignores htmx events without a detail', () => {
    const { document, form, submit } = page()
    const before = new document.defaultView!.Event('htmx:before:response', { bubbles: true })
    form.dispatchEvent(before)
    expect(before.defaultPrevented).toBe(false)
    document.dispatchEvent(new document.defaultView!.Event('htmx:error'))
    expect(submit).not.toHaveBeenCalled()
  })
})
