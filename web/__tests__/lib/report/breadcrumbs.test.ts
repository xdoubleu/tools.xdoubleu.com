import {
  breadcrumbTrail,
  clearBreadcrumbs,
  recordClick,
  recordRoute
} from '@/lib/report/breadcrumbs'

beforeEach(clearBreadcrumbs)

function el(html: string): Element {
  document.body.innerHTML = html
  const found = document.body.querySelector('[data-t]')
  if (!found) throw new Error('no target')
  return found
}

describe('breadcrumbs', () => {
  it('records routes oldest first', () => {
    recordRoute('/books')
    recordRoute('/feeds')
    expect(breadcrumbTrail()).toEqual(['route /books', 'route /feeds'])
  })

  it('caps the trail, dropping the oldest', () => {
    for (let i = 0; i < 40; i++) recordRoute(`/p${i}`)
    const trail = breadcrumbTrail()
    expect(trail).toHaveLength(30)
    expect(trail[0]).toBe('route /p10')
    expect(trail[29]).toBe('route /p39')
  })

  it('records the label of the clicked control, preferring aria-label', () => {
    recordClick(el('<button data-t aria-label="Open menu"><svg></svg></button>'))
    recordClick(el('<button><span data-t>  Add   book </span></button>'))
    expect(breadcrumbTrail()).toEqual(['click Open menu', 'click Add book'])
  })

  it('truncates long labels', () => {
    recordClick(el(`<button data-t>${'x'.repeat(100)}</button>`))
    expect(breadcrumbTrail()[0]).toBe(`click ${'x'.repeat(60)}`)
  })

  it('ignores fields, plain text and non-elements', () => {
    recordClick(el('<input data-t value="secret" />'))
    recordClick(el('<textarea data-t>secret</textarea>'))
    recordClick(el('<div data-t>hello</div>'))
    recordClick(el('<button data-t> </button>'))
    recordClick(null)
    expect(breadcrumbTrail()).toEqual([])
  })

  it('returns a copy', () => {
    recordRoute('/a')
    breadcrumbTrail().push('x')
    expect(breadcrumbTrail()).toEqual(['route /a'])
  })
})
