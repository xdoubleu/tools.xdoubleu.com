import { createRoot } from 'react-dom/client'
import OfflineBooks from '../components/OfflineBooks'
import { OFFLINE_BOOKS_ID } from '../lib/offlineBooks'

const place = document.getElementById(OFFLINE_BOOKS_ID)
function mount() {
  if (place) createRoot(place).render(<OfflineBooks />)
}
if (document.documentElement.dataset.hydrated === 'true') mount()
else addEventListener('rr-hydrated', mount, { once: true })
