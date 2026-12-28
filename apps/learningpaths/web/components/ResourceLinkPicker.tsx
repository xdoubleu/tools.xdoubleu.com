import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

interface LinkedValue {
  id: string
  title: string
}

interface ResourceLinkPickerProps {
  linkedBook?: LinkedValue
  linkedFeedItem?: LinkedValue
  onUnlink: () => void
}

// Shows what a resource is linked to. Linking is only in the app's new pages: Books and
// Feeds, which know what there is to link, have an address of their own.
export default function ResourceLinkPicker({
  linkedBook,
  linkedFeedItem,
  onUnlink
}: ResourceLinkPickerProps) {
  const linked = linkedBook ?? linkedFeedItem
  if (!linked) return null
  return (
    <div className="flex flex-wrap items-center gap-2 text-sm">
      <Badge className="max-w-full break-words">
        {linkedBook ? '📚' : '📰'} {linked.title}
      </Badge>
      <Button type="button" variant="ghost" onClick={onUnlink}>
        Unlink
      </Button>
    </div>
  )
}
