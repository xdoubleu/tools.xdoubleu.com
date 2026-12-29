import { createRoot } from 'react-dom/client'
import ConnectKoboCallback from '../components/ConnectKoboCallback'
import { KOBO_CALLBACK_ID } from '../lib/kobo'

const place = document.getElementById(KOBO_CALLBACK_ID)
if (place) {
  createRoot(place).render(
    <ConnectKoboCallback
      syncUrl={place.dataset.syncUrl ?? ''}
      serial={place.dataset.serial ?? ''}
    />
  )
}
