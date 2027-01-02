import { act, fireEvent, render, screen } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { PlanForm } from './PlanForm'

const requests: string[] = []

function open() {
  const router = createMemoryRouter(
    [
      {
        path: '/',
        element: (
          <PlanForm
            search={{ from: '', to: '', when: '', arrive: false }}
            from={{ text: '', choices: [] }}
            to={{ text: '', choices: [] }}
            stations={[]}
            when=""
          />
        ),
        loader: ({ request }) => {
          requests.push(new URL(request.url).search)
          return null
        }
      }
    ],
    { initialEntries: ['/'] }
  )
  render(<RouterProvider router={router} />)
  return router
}

beforeEach(() => {
  requests.length = 0
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('PlanForm', () => {
  it('searches while the stations and time are filled in, without a submit', async () => {
    const router = open()
    await act(async () => {
      await Promise.resolve()
    })
    fireEvent.change(screen.getByLabelText('From'), { target: { value: 'Brussel' } })
    fireEvent.change(screen.getByLabelText('To'), { target: { value: '3' } })
    await act(async () => {
      await vi.advanceTimersByTimeAsync(400)
    })
    expect(requests.at(-1)).toContain('from=Brussel')
    expect(requests.at(-1)).toContain('to=3')
    expect(router.state.location.search).toContain('from=Brussel')
  })

  it('waits while only one station is set, and clears the timer when gone', async () => {
    const { unmount } = render(
      <RouterProvider
        router={createMemoryRouter([
          {
            path: '/',
            element: (
              <PlanForm
                search={{ from: '', to: '', when: '', arrive: false }}
                from={{ text: '', choices: [] }}
                to={{ text: '', choices: [] }}
                stations={[]}
                when=""
              />
            )
          }
        ])}
      />
    )
    const from = screen.getByLabelText('From')
    fireEvent.change(from, { target: { value: 'Brussel' } })
    await act(async () => {
      await vi.advanceTimersByTimeAsync(500)
    })
    expect(requests).toEqual([])
    fireEvent.change(from, { target: { value: 'Brussel-Noord' } })
    unmount()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(500)
    })
    expect(requests).toEqual([])
  })

  it('waits while only the destination is set', async () => {
    open()
    await act(async () => {
      await Promise.resolve()
    })
    requests.length = 0
    fireEvent.change(screen.getByLabelText('To'), { target: { value: 'Ghent' } })
    await act(async () => {
      await vi.advanceTimersByTimeAsync(500)
    })
    expect(requests).toEqual([])
  })
})
