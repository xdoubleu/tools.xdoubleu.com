import { useEffect, useState } from 'react'
import { useRouter, useSearchParams } from '@/hooks/navigation'
import { useOAuthConnections } from '../hooks/useConnections'
import AppSections from '@/components/AppSections'
import { Alert } from '@/components/ui/alert'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import FactoryConfigNav from './FactoryConfigNav'
import OAuthConnectionsCard from './OAuthConnectionsCard'

type OauthNotice = {
  tone: 'success' | 'danger'
  text: string
}

export default function ConnectionsClient() {
  const router = useRouter()
  const searchParams = useSearchParams()
  const oauthConnections = useOAuthConnections()
  const [oauthMessage, setOAuthMessage] = useState<OauthNotice | null>(null)
  const [configuringProvider, setConfiguringProvider] = useState<string | null>(null)

  useEffect(() => {
    const connected = searchParams.get('oauth_connected')
    const errored = searchParams.get('oauth_error')
    if (!connected && !errored) return

    if (connected) {
      setOAuthMessage({ tone: 'success', text: `Connected ${connected}.` })
      void oauthConnections.mutate()
      setConfiguringProvider(connected)
    } else if (errored) {
      setOAuthMessage({
        tone: 'danger',
        text: `Failed to connect ${errored}. Check the server logs for details.`
      })
    }

    const params = new URLSearchParams(searchParams)
    params.delete('oauth_connected')
    params.delete('oauth_error')
    router.replace(params.size > 0 ? `/factory/connections?${params}` : '/factory/connections')
    // Once per incoming URL, not on SWR/router identity changes.
  }, [searchParams])

  return (
    <PageContainer size="narrow">
      <PageHeader title="Connections" />
      <AppSections app="factory" />
      <FactoryConfigNav />
      {oauthMessage && <Alert tone={oauthMessage.tone}>{oauthMessage.text}</Alert>}
      <OAuthConnectionsCard
        data={oauthConnections.data}
        configuringProvider={configuringProvider}
        onConfiguringProviderChange={setConfiguringProvider}
      />
    </PageContainer>
  )
}
