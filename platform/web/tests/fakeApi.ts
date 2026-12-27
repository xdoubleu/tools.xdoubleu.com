import { createServer, type IncomingHttpHeaders, type Server } from 'node:http'

/** What was asked, such as "GET /polls". */
type Call = { what: string; body: unknown; headers: IncomingHttpHeaders }

/** Stands in for the API: answers by method and address, and records the calls. */
export class FakeApi {
  calls: Call[] = []
  answers: Record<string, unknown> = {}
  /** The status an address refuses with. */
  failures: Record<string, number | undefined> = {}
  /** Sent with every answer, as when the API renews a session. */
  setCookies: string[] = []
  private server: Server = createServer((req, res) => {
    let raw = ''
    req.on('data', (chunk) => (raw += String(chunk)))
    req.on('end', () => {
      const what = `${req.method} ${req.url}`
      this.calls.push({ what, body: raw ? JSON.parse(raw) : undefined, headers: req.headers })
      const answer = this.answers[what]
      const status = this.failures[what] ?? (answer === undefined ? 204 : 200)
      res.writeHead(status, { 'Content-Type': 'application/json', 'Set-Cookie': this.setCookies })
      res.end(status === 204 ? undefined : JSON.stringify(status === 200 ? answer : { status }))
    })
  })

  async start(): Promise<string> {
    await new Promise<void>((resolve) => this.server.listen(0, '127.0.0.1', resolve))
    const address = this.server.address()
    if (address === null || typeof address === 'string') throw new Error('no port')
    return `http://127.0.0.1:${address.port}`
  }

  stop() {
    this.server.close()
  }

  reset() {
    this.calls = []
    this.failures = {}
    this.setCookies = []
  }
}
