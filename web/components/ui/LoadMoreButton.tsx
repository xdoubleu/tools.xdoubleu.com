import { Button } from '@/components/ui/button'

type LoadMoreButtonProps = { onClick: () => void; loading: boolean }

export function LoadMoreButton({ onClick, loading }: LoadMoreButtonProps) {
  return (
    <div className="flex justify-center mt-6">
      <Button variant="secondary" onClick={onClick} disabled={loading}>
        {loading ? 'Loading…' : 'Load more'}
      </Button>
    </div>
  )
}
