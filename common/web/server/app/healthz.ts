/** The proxy's health check; it does not ask the API, so an API restart leaves this server up. */
export function loader() {
  return new Response('ok')
}
