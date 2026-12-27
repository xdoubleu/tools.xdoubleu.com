import { readFileSync } from 'node:fs'
import { createServer, type IncomingHttpHeaders, type Server } from 'node:http'
import path from 'node:path'

type Json = Record<string, unknown>
type Call = { method: string; body: unknown; headers: IncomingHttpHeaders }
type Failure = { code: string }

/** The path of the API's address on the server, from the deploy config. */
function deployedPath(): string {
  const file = path.resolve(import.meta.dirname, '../../../config/deploy.pages.yml')
  const url = /^ +API_URL: (\S+)$/m.exec(readFileSync(file, 'utf8'))
  if (!url) throw new Error('config/deploy.pages.yml has no API_URL')
  return new URL(url[1]).pathname.replace(/\/$/, '')
}

/** Stands in for the API, which is only under /api: answers Connect's JSON calls by method name and records them. */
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
      if (!req.url?.startsWith('/api/')) {
        res.writeHead(405).end()
        return
      }
      const method = req.url.split('/').pop() ?? ''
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
