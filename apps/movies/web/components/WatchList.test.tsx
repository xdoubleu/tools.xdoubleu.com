import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { WatchList } from './WatchList'

const seen: FormData[] = []

it('saves a changed watch date without pressing Save', async () => {
  const router = createMemoryRouter(
    [
      {
        path: '/t1',
        element: (
          <WatchList
            anchor="watches"
            watches={[{ at: '2029-12-24T12:00:00Z' }]}
            timeZone="Europe/Brussels"
          />
        ),
        loader: () => null,
        action: ({ request }) => {
          void request.formData().then((form) => seen.push(form))
          return null
        }
      }
    ],
    { initialEntries: ['/t1'] }
  )
  render(<RouterProvider router={router} />)
  await act(async () => {
    await Promise.resolve()
  })
  const input = screen.getByLabelText('Watch 1 date')
  fireEvent.change(input, { target: { value: '2029-12-25' } })
  await waitFor(() => expect(seen).toHaveLength(1))
  expect(seen[0].get('intent')).toBe('edit-watch')
  expect(seen[0].get('day')).toBe('2029-12-25')
  expect(seen[0].get('index')).toBe('0')
})
