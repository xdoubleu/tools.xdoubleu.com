import { useRouteParams } from '@/hooks/navigation'
import { Suspense } from 'react'
import ReadBookClient from '../../../components/ReadBookClient'
import { LoadingState } from '@/components/ui/states'

type ReadBookRouteParams = { id: string }

export default function ReadBookPage() {
  const { id } = useRouteParams<ReadBookRouteParams>()
  return (
    <Suspense fallback={<LoadingState className="p-6" />}>
      <ReadBookClient id={id} />
    </Suspense>
  )
}
