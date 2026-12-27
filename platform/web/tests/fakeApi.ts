import { createServer, type IncomingHttpHeaders, type Server } from 'node:http'

type Json = Record<string, unknown>
type Call = { method: string; body: unknown; headers: IncomingHttpHeaders }
type Failure = { code: string }

/** Stands in for the API: answers Connect's JSON calls by method name and records them. */
export class FakeApi {
  calls: Call[] = []
  answers: Record<string, Json> = {}
  failures: Record<string, Failure | undefined> = {}
  /** Sent with every answer, as when the API renews a session. */
  setCookies: string[] = []
  private server: Server = createServer((req, res) => {
    let raw = ''
    req.on('data', (chunk) => (raw += String(chunk)))
    req.on('end', () => {
      const method = req.url?.split('/').pop() ?? ''
      this.calls.push({ method, body: JSON.parse(raw), headers: req.headers })
      const failure = this.failures[method]
      res.writeHead(failure ? 400 : 200, {
        'Content-Type': 'application/json',
        'Set-Cookie': this.setCookies
      })
      res.end(JSON.stringify(failure ?? this.answers[method] ?? {}))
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
