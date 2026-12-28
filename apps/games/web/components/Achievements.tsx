import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState } from '@/components/ui/states'
import { formatPercent } from '@/lib/format'
import type { Schemas } from '../lib/api.server'

type AchievementItemProps = { achievement: Schemas['Achievement'] }

function AchievementItem({ achievement }: AchievementItemProps) {
  const { name, description, iconUrl, achieved, globalPercent } = achievement
  return (
    <Card padding="sm" className="flex items-start gap-3">
      {iconUrl && (
        <img
          src={iconUrl}
          alt=""
          width={48}
          height={48}
          loading="lazy"
          className="size-12 shrink-0 rounded-lg object-cover"
        />
      )}
      <div className="min-w-0 flex-1 space-y-0.5 text-xs text-muted">
        <div className="flex flex-wrap items-center gap-2">
          <h3 className="min-w-0 break-words text-sm font-semibold text-fg">{name}</h3>
          <Badge variant={achieved ? 'success' : 'secondary'}>
            {achieved ? 'Achieved' : 'Locked'}
          </Badge>
          {!description && <Badge variant="secondary">Hidden</Badge>}
        </div>
        {description && <p>{description}</p>}
        {globalPercent !== undefined && <p>{`${formatPercent(globalPercent)} of players`}</p>}
      </div>
    </Card>
  )
}

type AchievementsProps = { achievements: Schemas['Achievement'][]; showCompleted: boolean }

/** A game's achievements, the most common first; completed ones only when asked for. */
export function Achievements({ achievements, showCompleted }: AchievementsProps) {
  if (achievements.length === 0) {
    return <EmptyState placement="inline">No achievements for this game.</EmptyState>
  }
  const open = achievements.filter((achievement) => !achievement.achieved)
  const visible = showCompleted ? achievements : open
  return (
    <section className="space-y-3">
      <SectionHeading>
        {`Achievements (${achievements.length - open.length}/${achievements.length})`}
      </SectionHeading>
      {visible.map((achievement, i) => (
        <AchievementItem key={`${achievement.name}-${i}`} achievement={achievement} />
      ))}
      {visible.length === 0 && (
        <EmptyState placement="inline">All achievements completed.</EmptyState>
      )}
    </section>
  )
}
