import { fireEvent, render, screen } from '@testing-library/react'
import { ArticleBody } from './ArticleBody'

describe('ArticleBody', () => {
  it('opens a picture in a link larger without following the link, and closes it again', () => {
    render(
      <ArticleBody
        html={
          '<p>Words</p><a href="/elsewhere"><img src="https://example.com/a.jpg" alt="A map" /></a>'
        }
      />
    )
    expect(fireEvent.click(screen.getByAltText('A map'))).toBe(false)
    expect(screen.getByRole('dialog')).toBeInTheDocument()
    expect(screen.getByRole('img', { name: 'A map' })).toHaveAttribute(
      'src',
      'https://example.com/a.jpg'
    )
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('ignores taps that are not on a picture', () => {
    render(<ArticleBody html={'<p>Words</p>'} />)
    fireEvent.click(screen.getByText('Words'))
    expect(screen.queryByRole('dialog')).toBeNull()
  })
})
