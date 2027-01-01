import { fireEvent, render, screen, within } from '@testing-library/react'
import { ShoppingRow } from './ShoppingRow'

const milk = { id: 'aaaaaaaa-1', name: 'Milk', amount: 1.5, unit: 'l' }

beforeEach(() => {
  document.cookie = 'food_ticks=; max-age=0'
})

describe('ShoppingRow ticks', () => {
  it('ticks and untick an item in the local cookie without submitting', () => {
    const { container } = render(<ShoppingRow item={milk} ticked={false} />)
    const form = container.querySelector<HTMLFormElement>('[data-tick]')!
    const button = screen.getByRole('button', { name: /Milk/ })
    expect(button).toHaveAttribute('aria-pressed', 'false')

    fireEvent.submit(form)
    expect(button).toHaveAttribute('aria-pressed', 'true')
    expect(document.cookie).toContain('food_ticks=aaaaaaaa')

    fireEvent.submit(form)
    expect(button).toHaveAttribute('aria-pressed', 'false')
    expect(document.cookie).not.toContain('aaaaaaaa')
  })

  it('keeps the other ticked items', () => {
    const other = document.createElement('button')
    other.setAttribute('aria-pressed', 'true')
    other.value = 'cccccccc'
    const form = document.createElement('form')
    form.setAttribute('data-tick', '')
    form.append(other)
    document.body.append(form)
    const { container } = render(<ShoppingRow item={milk} ticked />)
    fireEvent.submit(container.querySelector<HTMLFormElement>('[data-tick]')!)
    expect(document.cookie).toContain('food_ticks=cccccccc')
    form.remove()
  })
})

describe('ShoppingRow removal', () => {
  it('asks before removing the item, and removes it once confirmed', () => {
    const { container } = render(<ShoppingRow item={milk} ticked={false} />)
    const form = container.querySelectorAll<HTMLFormElement>('form')[1]
    const submitted = vi.fn()
    form.requestSubmit = submitted

    fireEvent.click(screen.getByRole('button', { name: 'Remove' }))
    expect(submitted).not.toHaveBeenCalled()
    let dialog = screen.getByRole('dialog', { name: 'Remove Milk?' })
    expect(dialog).toHaveTextContent("It's taken off the shopping list.")

    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(submitted).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: 'Remove' }))
    dialog = screen.getByRole('dialog', { name: 'Remove Milk?' })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Remove' }))
    expect(submitted).toHaveBeenCalledOnce()
    expect(submitted.mock.calls[0][0]).toMatchObject({ name: 'intent', value: 'remove' })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })
})
