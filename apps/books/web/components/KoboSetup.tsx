import KoboGatewaySetup from './KoboGatewaySetup'
import KoboGatewayDownload from './KoboGatewayDownload'
import { useGatewayStatus } from '../hooks/useKoboGateway'

/** Gateway-driven Kobo setup; shows the download card until the gateway is found. */
export default function KoboSetup() {
  const { data: status } = useGatewayStatus()

  if (status) {
    return <KoboGatewaySetup status={status} />
  }

  return <KoboGatewayDownload />
}
