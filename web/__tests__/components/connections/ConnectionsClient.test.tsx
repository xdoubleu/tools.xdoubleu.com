import { create } from '@bufbuild/protobuf'
import { render, screen } from '@testing-library/react'
import { ListOAuthConnectionsResponseSchema } from '@/lib/gen/observability/v1/observability_pb'
import ConnectionsClient from '@/components/connections/ConnectionsClient'

const mockUseOAuthConnections = vi.fn()
const mockMutate = vi.fn()
const mockRouterReplace = vi.fn()
let mockSearchParams = new URLSearchParams()

vi.mock('@/hooks/navigation', () => ({
  useRouter: () => ({ replace: mockRouterReplace }),
  useSearchParams: () => mockSearchParams,
  usePathname: () => '/connections'
}))

vi.mock('@/hooks/useConnections', () => ({
  useOAuthConnections: () => mockUseOAuthConnections(),
  useDisconnectOAuthConnection: () => vi.fn()
}))

type ProviderConfigDialogProps = { provider: string; open: boolean }

vi.mock('@/components/connections/ProviderConfigDialog', () => ({
  __esModule: true,
  default: ({ provider, open }: ProviderConfigDialogProps) =>
    open ? <div data-testid="provider-config-dialog">Configuring {provider}</div> : null
}))

beforeEach(() => {
  vi.clearAllMocks()
  mockSearchParams = new URLSearchParams()
  mockMutate.mockResolvedValue(undefined)
  mockUseOAuthConnections.mockReturnValue({
    data: create(ListOAuthConnectionsResponseSchema, { connections: [] }),
    mutate: mockMutate
  })
})

describe('ConnectionsClient', () => {
  it('renders the integrations card', () => {
    render(<ConnectionsClient />)
    expect(screen.getByText('Integrations')).toBeInTheDocument()
  })

  it('shows a success banner and revalidates connections on oauth_connected', async () => {
    mockSearchParams = new URLSearchParams('oauth_connected=github')

    render(<ConnectionsClient />)

    expect(await screen.findByText('Connected github.')).toBeInTheDocument()
    expect(mockMutate).toHaveBeenCalled()
    expect(mockRouterReplace).toHaveBeenCalledWith('/connections')
  })

  it('auto-opens the config dialog for the just-connected provider', async () => {
    mockSearchParams = new URLSearchParams('oauth_connected=sentry')

    render(<ConnectionsClient />)

    expect(await screen.findByTestId('provider-config-dialog')).toHaveTextContent(
      'Configuring sentry'
    )
  })

  it('preserves other query params when clearing the oauth params', async () => {
    mockSearchParams = new URLSearchParams('oauth_connected=github&foo=bar')

    render(<ConnectionsClient />)

    await screen.findByText('Connected github.')
    expect(mockRouterReplace).toHaveBeenCalledWith('/connections?foo=bar')
  })

  it('shows an error banner on oauth_error without revalidating', async () => {
    mockSearchParams = new URLSearchParams('oauth_error=github')

    render(<ConnectionsClient />)

    expect(
      await screen.findByText('Failed to connect github. Check the server logs for details.')
    ).toBeInTheDocument()
    expect(mockRouterReplace).toHaveBeenCalledWith('/connections')
  })

  it('shows no banner and does not touch the URL when neither param is present', () => {
    render(<ConnectionsClient />)

    expect(screen.queryByText(/Connected|Failed to connect/)).not.toBeInTheDocument()
    expect(mockRouterReplace).not.toHaveBeenCalled()
  })
})
