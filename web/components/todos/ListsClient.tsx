import { useState } from 'react'
import { useTodoShortcuts } from '@/hooks/useTodoShortcuts'
import ShortcutsSheet from '@/components/todos/ShortcutsSheet'
import { useLabels, useProjects, useTodoActions } from '@/hooks/useTodos'
import AppSections from '@/components/AppSections'
import TagManager from '@/components/todos/TagManager'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { SettingsSection, SettingsSections } from '@/components/ui/settings-section'

export default function ListsClient() {
  const projects = useProjects()
  const labels = useLabels()
  const actions = useTodoActions()
  const [helpOpen, setHelpOpen] = useState(false)
  useTodoShortcuts(!helpOpen, (action) => {
    if (action === 'help') setHelpOpen(true)
  })

  return (
    <PageContainer>
      <PageHeader title="Projects and labels" />
      <AppSections app="todos" />
      <SettingsSections>
        <SettingsSection
          title="Projects"
          description="Group tasks. Tasks without one are in the Inbox."
        >
          <TagManager
            noun="project"
            hrefBase="/todos/project"
            items={projects.data?.projects}
            error={Boolean(projects.error)}
            onCreate={(name) => actions.createProject(name, '')}
            onRename={(p, name) => actions.updateProject(p.id, name, p.color)}
            onDelete={actions.deleteProject}
            deleteNote="Its tasks move to the Inbox."
          />
        </SettingsSection>
        <SettingsSection title="Labels" description="Tag tasks across projects.">
          <TagManager
            noun="label"
            hrefBase="/todos/label"
            items={labels.data?.labels}
            error={Boolean(labels.error)}
            onCreate={(name) => actions.createLabel(name, '')}
            onRename={(l, name) => actions.updateLabel(l.id, name, l.color)}
            onDelete={actions.deleteLabel}
            deleteNote="It is removed from its tasks."
          />
        </SettingsSection>
      </SettingsSections>
      <ShortcutsSheet open={helpOpen} onOpenChange={setHelpOpen} />
    </PageContainer>
  )
}
