import { render, screen } from '@testing-library/react'
import { Link } from '@/components/ui/link'

describe('Link', () => {
  it('renders an in-app href as a link', () => {
    render(<Link href="/fast?x=1">Fast</Link>)

    expect(screen.getByRole('link', { name: 'Fast' })).toHaveAttribute('href', '/fast?x=1')
  })

  it.each(['https://example.com/x', 'mailto:a@b.c', '//cdn.example.com/x'])(
    'renders %s as a plain anchor',
    (href) => {
      render(
        <Link href={href} target="_blank" rel="noreferrer">
          Out
        </Link>
      )

      const link = screen.getByRole('link', { name: 'Out' })
      expect(link).toHaveAttribute('href', href)
      expect(link).toHaveAttribute('target', '_blank')
    }
  )
})
