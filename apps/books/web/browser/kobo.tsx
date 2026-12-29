import { createRoot } from 'react-dom/client'
import ConnectKobo from '../components/ConnectKobo'
import { KOBO_ID } from '../lib/kobo'

const place = document.getElementById(KOBO_ID)
if (place) createRoot(place).render(<ConnectKobo />)
