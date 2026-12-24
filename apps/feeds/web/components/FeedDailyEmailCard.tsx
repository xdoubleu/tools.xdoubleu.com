import { Alert } from '@/components/ui/alert'
import { Checkbox } from '@/components/ui/checkbox'
import { SettingsSection } from '@/components/ui/settings-section'
import { LoadingState } from '@/components/ui/states'
import { useAsyncAction } from '@/hooks/useAsyncAction'
import { useEmailPreferences, useSetDailyEmail } from '../hooks/useFeeds'

export default function FeedDailyEmailCard() {
  const { data } = useEmailPreferences()
  const setDailyEmail = useSetDailyEmail()
  const { run, pending, error } = useAsyncAction()

  return (
    <SettingsSection
      title="Daily email"
      description="A morning email with your top 5 unread items. Every email also has an unsubscribe link."
    >
      {error && (
        <Alert tone="danger" className="mb-3">
          {error}
        </Alert>
      )}
      {data ? (
        <Checkbox
          checked={data.dailyEmail}
          disabled={pending}
          onChange={(e) =>
            run(
              () => setDailyEmail(e.target.checked),
              "Couldn't save the daily email setting. Try again."
            )
          }
          label="Email me my top items every morning"
        />
      ) : (
        <LoadingState placement="inline" />
      )}
    </SettingsSection>
  )
}
