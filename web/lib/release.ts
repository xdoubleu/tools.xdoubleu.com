export type ReleaseResponse = { release: string }

/** The release the web app is currently serving. */
export async function fetchRelease(url: string): Promise<ReleaseResponse> {
  const res = await fetch(url)
  return res.json()
}
