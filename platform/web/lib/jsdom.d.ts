declare module 'jsdom' {
  /** Runs no scripts and loads nothing, unless it is told to. */
  export class JSDOM {
    constructor(html?: string)
    readonly window: Window & typeof globalThis
  }
}
