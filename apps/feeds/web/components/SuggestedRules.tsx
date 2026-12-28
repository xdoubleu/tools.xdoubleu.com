import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { SettingsSection } from '@/components/ui/settings-section'
import type { Schemas } from '../lib/api.server'

type SuggestedRulesProps = { suggestions: Schemas['SuggestedRule'][] }

/** Rules for categories that hardly get read; nothing while there are none. */
export function SuggestedRules({ suggestions }: SuggestedRulesProps) {
  if (suggestions.length === 0) return null
  return (
    <div id="suggestions" className="scroll-mt-4">
      <SettingsSection
        title="Suggested filters"
        description="Categories you rarely read in the last 90 days. A rule hides their unread items; nothing is hidden until you add one."
      >
        <ul className="space-y-2">
          {suggestions.map(({ feed, name, category, read, items }) => (
            <li key={`${feed}:${category}`}>
              <Card variant="inset" className="space-y-2 text-sm">
                <p className="wrap-anywhere">
                  {`${name} · ${category} · read ${read} of ${items}`}
                </p>
                <KeepPlaceForm
                  anchor="suggestions"
                  fields={{ feed, kind: 'category', value: category }}
                  className="flex flex-wrap gap-2"
                >
                  <Button type="submit" name="intent" value="add-rule">
                    Add rule
                  </Button>
                  <Button type="submit" name="intent" value="dismiss" variant="secondary">
                    Dismiss
                  </Button>
                </KeepPlaceForm>
              </Card>
            </li>
          ))}
        </ul>
      </SettingsSection>
    </div>
  )
}
