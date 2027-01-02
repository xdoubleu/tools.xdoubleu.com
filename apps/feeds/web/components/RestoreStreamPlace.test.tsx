import { render } from '@testing-library/react'
import { RestoreStreamPlace } from './RestoreStreamPlace'
import { rememberStreamPlace } from '../lib/streamPlace'

afterEach(() => {
  vi.unstubAllGlobals()
  sessionStorage.clear()
})

it('scrolls back to where the stream was left', () => {
  rememberStreamPlace(window.location.pathname + window.location.search, 300)
  const scroll = vi.fn()
  vi.stubGlobal('scrollTo', scroll)
  render(<RestoreStreamPlace />)
  expect(scroll).toHaveBeenCalledWith(0, 300)
})

it('stays at the top when there is no remembered place', () => {
  const scroll = vi.fn()
  vi.stubGlobal('scrollTo', scroll)
  render(<RestoreStreamPlace />)
  expect(scroll).not.toHaveBeenCalled()
})
