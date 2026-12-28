import createDOMPurify from 'dompurify'
import { JSDOM } from 'jsdom'
import { articleHtml, cleanArticle } from '@/lib/sanitizeHtml'

const { window } = new JSDOM('')
const tools = {
  purify: createDOMPurify(window),
  parse: (html: string) => new window.DOMParser().parseFromString(html, 'text/html')
}

/** The full address, if it is one of a website. */
function webAddress(address: string, from?: string): string | undefined {
  const url = URL.parse(address, from)
  return url && /^https?:$/.test(url.protocol) ? url.href : undefined
}

/** A place on the page itself, or a picture that is in the article. */
const staysHere = (element: Element, address: string) =>
  address.startsWith('#') || (element.tagName === 'IMG' && address.startsWith('data:image/'))

/**
 * Another site's article, safe to put on a page: sanitized as in the browser, and its
 * links lead only to websites. Relative ones count from where the article came from.
 */
export function safeArticle(html: string, from?: string): string {
  const doc = cleanArticle(html, tools)
  for (const name of ['href', 'src']) {
    for (const element of doc.querySelectorAll(`[${name}]`)) {
      const address = element.getAttribute(name) ?? ''
      if (staysHere(element, address)) continue
      const full = webAddress(address, from)
      if (full) element.setAttribute(name, full)
      else element.removeAttribute(name)
    }
  }
  return articleHtml(doc)
}
