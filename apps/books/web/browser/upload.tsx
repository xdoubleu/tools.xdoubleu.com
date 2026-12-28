import { createRoot } from 'react-dom/client'
import BulkBookUploader from '../components/BulkBookUploader'
import { UPLOAD_ID } from '../lib/upload'
import { uploadBook } from '../lib/uploadBook'

const place = document.getElementById(UPLOAD_ID)
if (place) createRoot(place).render(<BulkBookUploader upload={uploadBook} />)
