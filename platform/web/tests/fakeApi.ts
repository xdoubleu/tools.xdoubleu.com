import { readFileSync } from 'node:fs'
import { createServer, type IncomingHttpHeaders, type Server } from 'node:http'
import path from 'node:path'

/** What was asked, such as "GET /polls". */
type Call = { what: string; body: unknown; headers: IncomingHttpHeaders }

/** The path of the API's address on the server, from the deploy config. */
function deployedPath(): string {
  const file = path.resolve(import.meta.dirname, '../../../config/deploy.pages.yml')
  const url = /^ +API_URL: (\S+)$/m.exec(readFileSync(file, 'utf8'))
  if (!url) throw new Error('config/deploy.pages.yml has no API_URL')
  return new URL(url[1]).pathname.replace(/\/$/, '')
}

/** Stands in for the API, which is only under /api: answers by method and address, and records the calls. */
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
      if (!req.url?.startsWith('/api/')) {
        res.writeHead(405).end()
        return
      }
      const what = `${req.method} ${req.url.slice('/api'.length)}`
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
    return `http://127.0.0.1:${address.port}${deployedPath()}`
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
