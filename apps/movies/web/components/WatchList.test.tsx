import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { saveWatchDate, WatchList } from './WatchList'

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

it('ignores a date change that is not in a watch form', () => {
  const loose = document.createElement('input')
  document.body.append(loose)
  expect(() => saveWatchDate(loose)).not.toThrow()
  const form = document.createElement('form')
  const input = document.createElement('input')
  form.append(input)
  document.body.append(form)
  expect(() => saveWatchDate(input)).not.toThrow()
  loose.remove()
  form.remove()
})
