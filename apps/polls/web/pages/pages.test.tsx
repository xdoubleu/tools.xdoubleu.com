import { render, screen } from '@testing-library/react'
import NewPollPage from './new/page'
import VotePage from './vote/[token]/page'

vi.mock('../components/CreatePollClient', () => ({ default: () => <p>create a poll</p> }))
vi.mock('../components/SharedPollClient', () => ({ default: () => <p>vote on a poll</p> }))

describe('polls pages', () => {
  it.each([
    [NewPollPage, 'create a poll'],
    [VotePage, 'vote on a poll']
  ])('renders its client', (Page, text) => {
    render(<Page />)
    expect(screen.getByText(text)).toBeInTheDocument()
  })
})
