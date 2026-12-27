import { useRouter, useSearchParams } from '@/hooks/navigation'
import FeedBookmarkedItemsClient from './FeedBookmarkedItemsClient'
import FeedDailyEmailCard from './FeedDailyEmailCard'
import FeedFilterRulesCard from './FeedFilterRulesCard'
import FeedHiddenItemsClient from './FeedHiddenItemsClient'
import FeedManager from './FeedManager'
import FeedRuleSuggestionsCard from './FeedRuleSuggestionsCard'
import FeedsNotificationSettingsCard from './FeedsNotificationSettingsCard'
import UnhealthyFeeds from './UnhealthyFeeds'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'
import { PageHeader } from '@/components/ui/page-header'
import { SegmentedTabs } from '@/components/ui/segmented-tabs'
import { SettingsSections } from '@/components/ui/settings-section'

export type FeedSheet = 'manage' | 'settings' | 'saved' | 'hidden'

const SHEETS: readonly FeedSheet[] = ['manage', 'settings', 'saved', 'hidden']

// The open sheet, from `?sheet=`; anything else means none.
function useFeedSheet(): FeedSheet | null {
  const value = useSearchParams().get('sheet')
  return SHEETS.find((s) => s === value) ?? null
}

export function feedSheetHref(sheet: FeedSheet): string {
  return `/feeds?sheet=${sheet}`
}

type SavedTab = { value: 'saved' | 'hidden'; label: string }

const SAVED_TABS: SavedTab[] = [
  { value: 'saved', label: 'Bookmarked' },
  { value: 'hidden', label: 'Hidden' }
]

// Every feed setting opens as a sheet from the header; the sheet lives in the URL so the other
// pages can link to it.
export default function FeedsHeader() {
  const router = useRouter()
  const params = useSearchParams()
  const sheet = useFeedSheet()
  const open = (next: FeedSheet) => router.replace(feedSheetHref(next))
  const close = (isOpen: boolean) => {
    if (!isOpen) router.replace('/feeds')
  }

  return (
    <>
      <PageHeader
        title="Feeds"
        actions={
          <>
            <Button variant="secondary" aria-haspopup="dialog" onClick={() => open('manage')}>
              Manage feeds
            </Button>
            <Button variant="secondary" aria-haspopup="dialog" onClick={() => open('settings')}>
              Settings
            </Button>
            <Button variant="secondary" aria-haspopup="dialog" onClick={() => open('saved')}>
              Saved &amp; hidden
            </Button>
          </>
        }
      />

      <Dialog open={sheet === 'manage'} onOpenChange={close}>
        <DialogContent side="sheet" className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>Manage feeds</DialogTitle>
            <DialogClose />
          </DialogHeader>
          <DialogDescription className="mb-3">
            Subscribe to blogs, news feeds, and email newsletters. New posts land here as items to
            read.
          </DialogDescription>
          <FeedManager />
        </DialogContent>
      </Dialog>

      <Dialog open={sheet === 'settings'} onOpenChange={close}>
        <DialogContent side="sheet" className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>Feed settings</DialogTitle>
            <DialogClose />
          </DialogHeader>
          <DialogDescription className="sr-only">
            Filter rules, emails and feeds that fail.
          </DialogDescription>
          <SettingsSections>
            <div className="space-y-4">
              <FeedFilterRulesCard />
              <FeedRuleSuggestionsCard />
            </div>
            <FeedDailyEmailCard />
            <UnhealthyFeeds />
            <FeedsNotificationSettingsCard />
          </SettingsSections>
        </DialogContent>
      </Dialog>

      <Dialog open={sheet === 'saved' || sheet === 'hidden'} onOpenChange={close}>
        <DialogContent side="sheet" className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>Saved &amp; hidden</DialogTitle>
            <DialogClose />
          </DialogHeader>
          <DialogDescription className="mb-3">
            Bookmarked items, and items hidden by expiry or a filter rule. A restored item returns
            to the stream as unread and is not hidden again.
          </DialogDescription>
          <SegmentedTabs
            aria-label="Show"
            value={sheet === 'hidden' ? 'hidden' : 'saved'}
            options={SAVED_TABS}
            onChange={open}
            className="mb-4"
          />
          {sheet === 'hidden' ? (
            <FeedHiddenItemsClient initialFeedId={params.get('feed') || undefined} />
          ) : (
            <FeedBookmarkedItemsClient />
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}
