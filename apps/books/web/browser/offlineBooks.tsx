import { createRoot } from 'react-dom/client'
import OfflineBooks from '../components/OfflineBooks'
import { OFFLINE_BOOKS_ID } from '../lib/offlineBooks'

const place = document.getElementById(OFFLINE_BOOKS_ID)
if (place) createRoot(place).render(<OfflineBooks />)
