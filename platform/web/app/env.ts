/** Public runtime config the browser scripts read, matching web's /env.js. */
export function loader() {
  const env = {
    KOBO_GATEWAY_RELEASE: process.env.KOBO_GATEWAY_RELEASE || 'dev'
  }
  return new Response(`window.__ENV__=${JSON.stringify(env)}`, {
    headers: {
      'Content-Type': 'application/javascript; charset=utf-8',
      'Cache-Control': 'no-store'
    }
  })
}
