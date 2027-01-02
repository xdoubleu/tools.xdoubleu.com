import { act, render, waitFor } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { StreamItem } from './StreamItem'

const seen: FormData[] = []
const item = {
  id: 'i1',
  feed: 'f1',
  title: 'A post',
  link: 'https://blog.example/post',
  publishedAt: '2029-12-24T23:30:00Z',
  arrivedAt: '2029-12-25T10:00:00Z',
  bookmarked: false,
  categories: [],
  source: 'Blog',
  summary: '',
  why: ''
}

interface Start {
  pointerType: string
  clientX: number
  clientY: number
}

function pointer(type: string, init: Start, bubbles = true) {
  const event = new MouseEvent(type, { bubbles, clientX: init.clientX, clientY: init.clientY })
  Object.defineProperty(event, 'pointerType', { value: init.pointerType })
  return event
}

function swipe(element: Element, dx: number, pointerType = 'touch', dy = 0) {
  element.dispatchEvent(pointer('pointerdown', { pointerType, clientX: 200, clientY: 0 }))
  const half: Start = { pointerType, clientX: 200 + dx / 2, clientY: dy / 2 }
  element.dispatchEvent(pointer('pointermove', half))
  element.dispatchEvent(pointer('pointermove', { pointerType, clientX: 200 + dx, clientY: dy }))
  element.dispatchEvent(pointer('pointerup', { pointerType, clientX: 200 + dx, clientY: dy }))
}

async function open() {
  seen.length = 0
  const router = createMemoryRouter(
    [
      {
        path: '/',
        element: <StreamItem item={item} timeZone="UTC" now={0} from="/?show=40" />,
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

describe('StreamItem swipe', () => {
  it('bookmarks on a right swipe, dismisses on a left swipe, and ignores the mouse', async () => {
    const { container } = await open()
    const card = container.querySelector<HTMLElement>('#item-i1 > div:last-child')!
    swipe(card, 120)
    await waitFor(() => expect(seen).toHaveLength(1))
    expect(seen[0].get('intent')).toBe('bookmark')

    seen.length = 0
    swipe(card, -120)
    await waitFor(() => expect(seen).toHaveLength(1))
    expect(seen[0].get('intent')).toBe('dismiss')

    seen.length = 0
    swipe(card, 120, 'mouse')
    swipe(card, 0, 'touch', 50)
    swipe(card, 5)
    await act(async () => {
      await Promise.resolve()
    })
    expect(seen).toEqual([])
  })

  it('remembers the stream and the filters when opening an item', async () => {
    const { container } = await open()
    const link = container.querySelector<HTMLAnchorElement>('a')!
    expect(link).toHaveAttribute('href', '/i1?opened&from=%2F%3Fshow%3D40')
    link.addEventListener('click', (event) => event.preventDefault())
    link.click()
    expect(sessionStorage.getItem('feeds:stream-place')).toContain('"/?show=40"')
  })
})
