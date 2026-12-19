import '../app/globals.css'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { createBrowserRouter, RouterProvider } from 'react-router'
import FactoryClient from '@/components/factory/FactoryClient'

// The embedded Wardkeep app: the hosted board's own component over the same
// hooks and client, so only the transport target differs (docs/engineering/factory.md).
const router = createBrowserRouter([{ path: '*', element: <FactoryClient showSections={false} /> }])

const root = document.getElementById('root')
if (!root) throw new Error('missing #root')

createRoot(root).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>
)
