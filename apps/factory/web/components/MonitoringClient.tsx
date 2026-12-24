import { useFactoryMonitoring } from '../hooks/useFactory'
import type { MonitoringIssue, MonitoringSection } from '@/lib/gen/factory/v1/monitoring_pb'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { SectionHeading } from '@/components/ui/section-heading'
import { Badge } from '@/components/ui/badge'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import AppSections from '@/components/AppSections'

/** Links come from GitHub and Sentry; only http(s) ones are rendered as hrefs. */
function webHref(link: string): string | undefined {
  return /^https?:\/\//.test(link) ? link : undefined
}

type IssueProps = { issue: MonitoringIssue }

function Issue({ issue }: IssueProps) {
  const href = webHref(issue.link)
  return (
    <GroupedListItem>
      <Badge variant={issue.severity === 'critical' ? 'danger' : 'warn'}>{issue.severity}</Badge>
      {href ? (
        <Button asChild variant="link" className="h-auto min-w-0 flex-1 justify-start text-left">
          <a href={href} target="_blank" rel="noreferrer" className="break-words whitespace-normal">
            {issue.title}
          </a>
        </Button>
      ) : (
        <span className="min-w-0 flex-1 break-words text-sm">{issue.title}</span>
      )}
    </GroupedListItem>
  )
}

type SectionProps = { section: MonitoringSection }

function Section({ section }: SectionProps) {
  return (
    <section className="mb-6" aria-label={section.name} data-testid={`monitoring-${section.name}`}>
      <SectionHeading
        className="mb-2"
        actions={!section.error && <Badge variant="secondary">{section.issues.length}</Badge>}
      >
        {section.name}
      </SectionHeading>
      {section.error ? (
        <Alert tone="danger">{section.error}</Alert>
      ) : section.issues.length === 0 ? (
        <EmptyState>Nothing open.</EmptyState>
      ) : (
        <GroupedList aria-label={`${section.name} issues`}>
          {section.issues.map((issue) => (
            <Issue key={`${issue.link}|${issue.title}`} issue={issue} />
          ))}
        </GroupedList>
      )}
    </section>
  )
}

/** Open problems of the factory, Sentry and GitHub, one section per source. */
export default function MonitoringClient() {
  const { data, error, isLoading } = useFactoryMonitoring()
  return (
    <PageContainer size="narrow">
      <PageHeader title={data ? `Monitoring · ${data.count} open` : 'Monitoring'} />
      <AppSections app="factory" />
      {error && !data && <ErrorState what="monitoring" />}
      {isLoading && !data && <LoadingState label="monitoring" />}
      {data?.sections.map((section) => (
        <Section key={section.name} section={section} />
      ))}
    </PageContainer>
  )
}
