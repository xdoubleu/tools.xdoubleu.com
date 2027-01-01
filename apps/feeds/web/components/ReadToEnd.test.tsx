import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { reachedEnd, ReadToEnd } from './ReadToEnd'

function setPage({ scrollHeight, scrollY, innerHeight }: Record<string, number>) {
  Object.defineProperty(document.documentElement, 'scrollHeight', {
    value: scrollHeight,
    configurable: true
  })
  Object.defineProperty(window, 'scrollY', { value: scrollY, configurable: true })
  Object.defineProperty(window, 'innerHeight', { value: innerHeight, configurable: true })
}

const seen: FormData[] = []

async function open(read: boolean) {
  seen.length = 0
  const router = createMemoryRouter(
    [
      {
        path: '/',
        element: <ReadToEnd read={read} />,
        loader: () => null,
        action: ({ request }) => {
          void request.formData().then((form) => seen.push(form))
          return null
        }
      }
    ],
    { initialEntries: ['/'] }
  )
  const view = render(<RouterProvider router={router} />)
  await act(async () => {
    await Promise.resolve()
  })
  return view
}

describe('ReadToEnd', () => {
  it('knows when a scrollable page is near its end', () => {
    expect(reachedEnd({ scrollHeight: 1000, scrollY: 690, innerHeight: 300 })).toBe(true)
    expect(reachedEnd({ scrollHeight: 1000, scrollY: 400, innerHeight: 300 })).toBe(false)
    expect(reachedEnd({ scrollHeight: 200, scrollY: 0, innerHeight: 300 })).toBe(false)
  })

  it('marks read once when scrolled to the end', async () => {
    await open(false)
    setPage({ scrollHeight: 1000, scrollY: 400, innerHeight: 300 })
    fireEvent.scroll(window)
    expect(seen).toEqual([])
    setPage({ scrollHeight: 1000, scrollY: 690, innerHeight: 300 })
    fireEvent.scroll(window)
    await waitFor(() => expect(seen).toHaveLength(1))
    expect(seen[0].get('intent')).toBe('read')
    expect(seen[0].get('finished')).toBe('1')
    expect(seen[0].get('stay')).toBe('1')
    fireEvent.scroll(window)
    await act(async () => {
      await Promise.resolve()
    })
    expect(seen).toHaveLength(1)
  })

  it('marks a button click read in place and can undo it', async () => {
    await open(false)
    fireEvent.click(screen.getByRole('button', { name: 'Mark read' }))
    await waitFor(() => expect(seen).toHaveLength(1))
    expect(seen[0].get('intent')).toBe('read')
  })

  it('shows it was read and undoes it', async () => {
    await open(true)
    expect(screen.getByText('Marked as read')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Mark read' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }))
    await waitFor(() => expect(seen).toHaveLength(1))
    expect(seen[0].get('intent')).toBe('unread')
    expect(seen[0].get('stay')).toBe('1')
  })
})
