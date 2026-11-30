import { fireEvent, render, screen } from '@testing-library/react'
import { PASSKEY_BANNER_DISMISSED_KEY, PasskeyBanner } from '@/components/settings/PasskeyBanner'

let mockSupported = true

vi.mock('@/hooks/useAuth', () => ({
  passkeysSupported: () => mockSupported,
  usePasskeys: vi.fn()
}))

import { usePasskeys } from '@/hooks/useAuth'

function list(passkeys: unknown) {
  vi.mocked(usePasskeys).mockReturnValue({
    // @ts-expect-error -- mock returns partial hook response for test purposes
    data: passkeys === undefined ? undefined : { passkeys, hasPassword: true }
  })
}

beforeEach(() => {
  localStorage.clear()
  mockSupported = true
  list([])
})

describe('PasskeyBanner', () => {
  it('nudges an account without passkeys', () => {
    render(<PasskeyBanner />)
    expect(screen.getByText('Add a passkey to sign in faster and safer')).toBeInTheDocument()
  })

  it('stays hidden while loading, with a passkey, or where passkeys are unsupported', () => {
    list(undefined)
    const loading = render(<PasskeyBanner />)
    expect(loading.container).toBeEmptyDOMElement()
    loading.unmount()

    list([{ id: 'p1' }])
    const has = render(<PasskeyBanner />)
    expect(has.container).toBeEmptyDOMElement()
    has.unmount()

    list([])
    mockSupported = false
    const unsupported = render(<PasskeyBanner />)
    expect(unsupported.container).toBeEmptyDOMElement()
  })

  it('remembers a dismissal', () => {
    const { unmount } = render(<PasskeyBanner />)
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(screen.queryByText(/Add a passkey/)).not.toBeInTheDocument()
    expect(localStorage.getItem(PASSKEY_BANNER_DISMISSED_KEY)).toBe('1')
    unmount()

    render(<PasskeyBanner />)
    expect(screen.queryByText(/Add a passkey/)).not.toBeInTheDocument()
  })
})
