import { createRoot } from 'react-dom/client'
import ConnectKobo from '../components/ConnectKobo'
import { KOBO_ID } from '../lib/kobo'

const place = document.getElementById(KOBO_ID)
function mount() {
  if (place) createRoot(place).render(<ConnectKobo />)
}
if (document.documentElement.dataset.hydrated === 'true') mount()
else addEventListener('rr-hydrated', mount, { once: true })
