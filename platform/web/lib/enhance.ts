interface ResponseStatus {
  status: number
}

interface RequestResponse {
  raw: ResponseStatus
}

interface RequestContext {
  sourceElement: Element
  sourceEvent: Event | null
  response?: RequestResponse
}

interface BeforeResponseDetail {
  ctx?: RequestContext
}

interface ErrorDetail {
  ctx?: RequestContext
}

interface Submitter {
  name?: string | null
  value?: string | null
}

interface SubmitterEvent extends Event {
  submitter: Submitter | null
}

interface DetailEvent<T> extends Event {
  detail: T
}

function hasDetail<T>(event: Event): event is DetailEvent<T> {
  return 'detail' in event
}

function hasSubmitter(event: Event): event is SubmitterEvent {
  return 'submitter' in event
}

function isForm(element: Element): element is HTMLFormElement {
  return element.tagName === 'FORM'
}

function submitterOf(event: Event | null): Submitter | null {
  if (!event || !hasSubmitter(event)) return null
  return event.submitter?.name ? event.submitter : null
}

/** Posts the form as if the browser had sent it, keeping the clicked submit button's name and value. */
function submitNatively(doc: Document, ctx: RequestContext) {
  const source = ctx.sourceElement
  const form = isForm(source) ? source : source.closest('form')
  if (!form) return
  const submitter = submitterOf(ctx.sourceEvent)
  if (submitter?.name) {
    for (const old of form.querySelectorAll('[data-enhance-fallback]')) old.remove()
    const field = doc.createElement('input')
    field.type = 'hidden'
    field.name = submitter.name
    field.value = submitter.value ?? ''
    field.setAttribute('data-enhance-fallback', '')
    form.append(field)
  }
  form.submit()
}

/**
 * Makes an enhanced page fall back to a normal form post when htmx cannot finish: an error
 * response (4xx/5xx) or a request/swap error.
 */
export function installEnhance(doc: Document) {
  const handled = new WeakSet<object>()
  const fallback = (ctx: RequestContext | undefined) => {
    if (!ctx || handled.has(ctx)) return
    handled.add(ctx)
    submitNatively(doc, ctx)
  }
  doc.addEventListener('htmx:before:response', (event) => {
    if (!hasDetail<BeforeResponseDetail>(event)) return
    const ctx = event.detail.ctx
    if (!ctx?.response || ctx.response.raw.status < 400) return
    event.preventDefault()
    fallback(ctx)
  })
  doc.addEventListener('htmx:error', (event) => {
    fallback(hasDetail<ErrorDetail>(event) ? event.detail.ctx : undefined)
  })
}
