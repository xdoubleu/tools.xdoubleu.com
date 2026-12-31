import '@testing-library/jest-dom/vitest'
import { TextEncoder, TextDecoder as NodeTextDecoder } from 'util'

globalThis.TextEncoder = TextEncoder
Object.defineProperty(globalThis, 'TextDecoder', {
  value: NodeTextDecoder,
  writable: true,
  configurable: true
})

type LinkProps = { href: string; children?: React.ReactNode }

// Components render <Link> outside a router in unit tests, so every test gets
// a plain anchor; __tests__/components/ui/link.test.tsx unmocks the real one.
vi.mock('@/components/ui/link', () => ({
  Link: ({ href, children, ...rest }: LinkProps) => (
    <a href={href} {...rest}>
      {children}
    </a>
  ),
  useLinkPending: () => false
}))

// Testing Library's waitFor/findBy only advance fake timers when it sees
// Jest's global; Vitest's clock is compatible with the same call.
Object.assign(globalThis, {
  jest: { advanceTimersByTime: (ms: number) => vi.advanceTimersByTime(ms) }
})
