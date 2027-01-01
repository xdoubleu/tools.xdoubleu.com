import { createRoot } from 'react-dom/client'
import BulkBookUploader from '../components/BulkBookUploader'
import { UPLOAD_ID } from '../lib/upload'
import { uploadBook } from '../lib/uploadBook'

const place = document.getElementById(UPLOAD_ID)
function mount() {
  if (place) createRoot(place).render(<BulkBookUploader upload={uploadBook} />)
}
if (document.documentElement.dataset.hydrated === 'true') mount()
else addEventListener('rr-hydrated', mount, { once: true })
