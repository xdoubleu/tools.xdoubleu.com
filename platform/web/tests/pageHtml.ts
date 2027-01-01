import { JSDOM } from 'jsdom'

/** The page markup without script contents, such as React's hydration data. */
export function withoutScripts(html: string): string {
  const dom = new JSDOM(html)
  dom.window.document.querySelectorAll('script').forEach((script) => script.remove())
  return dom.window.document.body.innerHTML
}
