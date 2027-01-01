declare module 'jsdom' {
  interface JSDOMOptions {
    url?: string
    runScripts?: 'outside-only' | 'dangerously'
    pretendToBeVisual?: boolean
  }

  /** Runs no scripts and loads nothing, unless it is told to. */
  export class JSDOM {
    constructor(html?: string, options?: JSDOMOptions)
    readonly window: Window & typeof globalThis
  }
}
