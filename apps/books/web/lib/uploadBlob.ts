/** PUTs `file` to a storage upload URL, bypassing the API. */
export function putBlob(url: string, file: File): Promise<Response> {
  return fetch(url, {
    method: 'PUT',
    body: file,
    headers: { 'Content-Type': file.type || 'application/octet-stream' }
  })
}
