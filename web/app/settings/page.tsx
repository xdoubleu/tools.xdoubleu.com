import { useCurrentUser, usePasskeys } from '@/hooks/useAuth'
import { getRelease, pocketIdEnabled } from '@/lib/env'
import { PageHeader } from '@/components/ui/page-header'
import { SettingsSection, SettingsSections } from '@/components/ui/settings-section'
import { ErrorState, LoadingState } from '@/components/ui/states'
import { PageContainer } from '@/components/ui/page-container'
import { McpSetupSection } from '@/components/settings/McpSetupSection'
import { PasskeyBanner } from '@/components/settings/PasskeyBanner'
import { PasskeysSection } from '@/components/settings/PasskeysSection'
import { PocketIdSection } from '@/components/settings/PocketIdSection'
import { PasswordSection } from '@/components/settings/PasswordSection'
import { TabBarSection } from '@/components/settings/TabBarSection'
import { AppearanceSection } from '@/components/settings/AppearanceSection'
import { ChangePasswordSection } from '@/components/settings/ChangePasswordSection'
import { TwoFactorSection } from '@/components/settings/TwoFactorSection'

export default function SettingsPage() {
  const { data, error, isLoading } = useCurrentUser()

  const { data: access } = usePasskeys()

  if (error && !data) {
    return <ErrorState what="your account" placement="page" />
  }
  if (isLoading || !data) {
    return <LoadingState placement="page" />
  }

  // A passwordless account has no password to change and no use for TOTP.
  const passwordless = access?.hasPassword === false

  const release = getRelease()

  return (
    <PageContainer size="narrow">
      <PageHeader title="Account settings" />
      <PasskeyBanner />

      <SettingsSections>
        {!passwordless && <ChangePasswordSection />}
        {!passwordless && <TwoFactorSection hasMFA={data.hasMfa} />}

        {pocketIdEnabled() && <PocketIdSection />}

        <PasskeysSection />

        <PasswordSection />

        <TabBarSection />

        <AppearanceSection />

        <SettingsSection title="Privacy">
          <p className="text-sm text-subtle">
            Usage analytics and session recording are enabled to help improve the app.
          </p>
        </SettingsSection>

        <McpSetupSection />

        {release && (
          <SettingsSection title="About">
            <p className="font-mono text-sm text-subtle">Release {release.substring(0, 7)}</p>
          </SettingsSection>
        )}
      </SettingsSections>
    </PageContainer>
  )
}
