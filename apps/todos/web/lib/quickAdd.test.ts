import { previewQuickAdd } from './quickAdd'

const fetchMock = vi.fn()

beforeEach(() => {
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => vi.unstubAllGlobals())

describe('previewQuickAdd', () => {
  it('asks the preview route with the line and signal, and returns the parsed result', async () => {
    const parsed = {
      title: 'Pay rent',
      labels: ['bills'],
      priority: 4,
      dueDate: '2030-01-05'
    }
    fetchMock.mockResolvedValue(Response.json(parsed))
    const controller = new AbortController()
    expect(await previewQuickAdd('Pay rent #home', controller.signal)).toEqual(parsed)
    expect(fetchMock).toHaveBeenCalledWith('/quick-add/preview?line=Pay+rent+%23home', {
      signal: controller.signal
    })
  })

  it('fails when the preview route refuses', async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 500 }))
    await expect(previewQuickAdd('x')).rejects.toThrow('Could not preview the task (500).')
  })
})
