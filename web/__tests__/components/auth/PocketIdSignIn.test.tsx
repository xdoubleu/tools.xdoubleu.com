import { render, screen } from '@testing-library/react'
import { PocketIdSignIn } from '@/components/auth/PocketIdSignIn'

afterEach(() => window.history.replaceState(null, '', '/'))

describe('PocketIdSignIn', () => {
  it('links to Pocket ID with the page to come back to', () => {
    render(<PocketIdSignIn next="/food?week=1" />)
    expect(screen.getByRole('link', { name: 'Continue with Pocket ID' })).toHaveAttribute(
      'href',
      expect.stringContaining('/auth/pocket-id/start?next=%2Ffood%3Fweek%3D1')
    )
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it.each([
    ['unknown', /isn’t linked yet/],
    ['failed', /didn’t work/]
  ])('explains a %s result', (result, message) => {
    window.history.replaceState(null, '', `/auth/sign-in?pocket_id=${result}`)
    render(<PocketIdSignIn next="/" />)
    expect(screen.getByText(message)).toBeInTheDocument()
  })
})
