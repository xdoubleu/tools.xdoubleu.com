import { swrKeys } from '@/lib/swrKeys'

// Pins every key to its exact literal: SWR serializes keys, so drift splits
// the cache between readers and invalidators.
describe('swrKeys', () => {
  it('static keys match their historical literals', () => {
    expect(swrKeys.currentUser).toBe('/auth/current-user')
    expect(swrKeys.userManagementUsers).toBe('/user-management/users')
    expect(swrKeys.webRelease).toBe('/release')
    expect(swrKeys.books).toBe('/books')
    expect(swrKeys.koboDevices).toBe('/books/kobo/devices')
    expect(swrKeys.bookDuplicates).toBe('/books/duplicates')
    expect(swrKeys.resyncProposals).toBe('/books/resync-proposals')
  })

  it('dynamic keys match their historical shapes', () => {
    expect(swrKeys.booksProgress('a', 'b')).toEqual(['/books/progress', 'a', 'b'])
    expect(swrKeys.kepubStatus('42')).toEqual(['/books/kepub-status', '42'])
    expect(swrKeys.tasteEvents('books')).toEqual(['/taste/events', 'books'])
    expect(swrKeys.tasteEvents('books', true)).toEqual(['/taste/events', 'books', 'shared'])
  })

  it('webRelease stays off /api, which the DO ingress routes to the api service', () => {
    expect(swrKeys.webRelease.startsWith('/api')).toBe(false)
  })
})
