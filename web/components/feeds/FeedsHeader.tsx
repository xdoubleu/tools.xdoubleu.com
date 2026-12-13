import { useCurrentUser } from '@/hooks/useAuth'
import { useRouter, useSearchParams } from '@/hooks/navigation'
import FeedBookmarkedItemsClient from '@/components/feeds/FeedBookmarkedItemsClient'
import FeedDailyEmailCard from '@/components/feeds/FeedDailyEmailCard'
import FeedFilterRulesCard from '@/components/feeds/FeedFilterRulesCard'
import FeedHiddenItemsClient from '@/components/feeds/FeedHiddenItemsClient'
import FeedManager from '@/components/feeds/FeedManager'
import FeedRuleSuggestionsCard from '@/components/feeds/FeedRuleSuggestionsCard'
import FeedsNotificationSettingsCard from '@/components/feeds/FeedsNotificationSettingsCard'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'
import { Link } from '@/components/ui/link'
import { PageHeader } from '@/components/ui/page-header'
import { SegmentedTabs } from '@/components/ui/segmented-tabs'
import { SettingsSections } from '@/components/ui/settings-section'

export type FeedSheet = 'manage' | 'settings' | 'saved' | 'hidden'

const SHEETS: readonly FeedSheet[] = ['manage', 'settings', 'saved', 'hidden']

// The open sheet, from `?sheet=`; anything else means none.
export function useFeedSheet(): FeedSheet | null {
  const value = useSearchParams().get('sheet')
  return SHEETS.find((s) => s === value) ?? null
}

export function feedSheetHref(sheet: FeedSheet): string {
  return `/feeds?sheet=${sheet}`
}

const SAVED_TABS: { value: 'saved' | 'hidden'; label: string }[] = [
  { value: 'saved', label: 'Bookmarked' },
  { value: 'hidden', label: 'Hidden' }
]

// Every feed setting opens as a sheet from the header; the sheet lives in the URL so the other
// pages can link to it.
export default function FeedsHeader() {
  const { data: currentUser } = useCurrentUser()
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
            Filter rules, the daily email and admin options.
          </DialogDescription>
          <SettingsSections>
            <div className="space-y-4">
              <FeedFilterRulesCard />
              <FeedRuleSuggestionsCard />
            </div>
            <FeedDailyEmailCard />
            <FeedsNotificationSettingsCard />
            {currentUser?.role === 'admin' && (
              <Button asChild variant="secondary">
                <Link href="/feeds/health">Feed health</Link>
              </Button>
            )}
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
