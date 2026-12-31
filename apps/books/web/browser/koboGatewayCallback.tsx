import { createRoot } from 'react-dom/client'
import KoboGatewayCallback from '../components/KoboGatewayCallback'
import { KOBO_GATEWAY_CALLBACK_ID } from '../lib/koboGateway'

const place = document.getElementById(KOBO_GATEWAY_CALLBACK_ID)
if (place) {
  createRoot(place).render(<KoboGatewayCallback token={place.dataset.token ?? ''} />)
}
