/** The release named at `url`; empty when none is published. */
export async function fetchRunnerRelease(url: string): Promise<string> {
  const res = await fetch(url, { cache: 'no-store' })
  return res.ok ? (await res.text()).trim() : ''
}
