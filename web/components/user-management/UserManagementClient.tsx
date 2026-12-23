import { mutate } from 'swr'
import {
  useUsers,
  useSetRole,
  useSetAppAccess,
  useSetDisplayName,
  useDeactivateUser
} from '@/hooks/useUserManagement'
import { Code, ConnectError } from '@connectrpc/connect'
import { Button } from '@/components/ui/button'
import type { AppUser } from '@/lib/gen/access/v1/access_pb'
import { useState } from 'react'
import { Checkbox } from '@/components/ui/checkbox'
import { ConfirmDialog } from '@/components/ui/dialog'
import { FieldError } from '@/components/ui/field-error'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import { Card } from '@/components/ui/card'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader, PageHeaderLink } from '@/components/ui/page-header'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow
} from '@/components/ui/table'
import { TogglePill } from '@/components/ui/toggle-pill'
import { swrKeys } from '@/lib/swrKeys'

const APP_NAMES = [
  'games',
  'books',
  'feeds',
  'mealplans',
  'movies',
  'recipes',
  'shoppinglist',
  'taste'
]

function useUserActions(user: AppUser) {
  const setRole = useSetRole()
  const setAppAccess = useSetAppAccess()

  async function handleRoleChange(role: string) {
    await setRole(user.id, role)
    await mutate(swrKeys.userManagementUsers)
  }

  async function handleAccessToggle(appName: string) {
    const grant = !user.appAccess.includes(appName)
    await setAppAccess(user.id, appName, grant)
    await mutate(swrKeys.userManagementUsers)
  }

  return { handleRoleChange, handleAccessToggle }
}

type RoleSelectProps = { user: AppUser }

/** Role select. Shared by the mobile card and the desktop table row. */
function RoleSelect({ user }: RoleSelectProps) {
  const { handleRoleChange } = useUserActions(user)
  return (
    <Select
      aria-label={`Role for ${user.email}`}
      value={user.role}
      onChange={(e) => void handleRoleChange(e.target.value)}
      className="w-auto"
    >
      <option value="user">user</option>
      <option value="admin">admin</option>
    </Select>
  )
}

/** Grants at once; a revoke asks first. Returns the state and the dialog to render. */
function useAccessChange(user: AppUser, appName: string) {
  const { handleAccessToggle } = useUserActions(user)
  const [confirming, setConfirming] = useState(false)
  const hasAccess = user.appAccess.includes(appName)
  const dialog = (
    <ConfirmDialog
      open={confirming}
      onOpenChange={setConfirming}
      title={`Revoke ${appName} from ${user.email}?`}
      description="They lose access to the app straight away."
      confirmLabel="Revoke"
      destructive
      onConfirm={() => void handleAccessToggle(appName)}
    />
  )
  const change = () => (hasAccess ? setConfirming(true) : void handleAccessToggle(appName))
  return { hasAccess, change, dialog }
}

/** The user's email over a full-name field that saves on blur; a blank name is not saved. */
function UserIdentity({ user }: RoleSelectProps) {
  const setDisplayName = useSetDisplayName()
  const [name, setName] = useState(user.displayName)
  const [error, setError] = useState('')

  async function save() {
    const trimmed = name.trim()
    if (!trimmed || trimmed === user.displayName) {
      setName(user.displayName)
      return
    }
    setError('')
    try {
      await setDisplayName(user.id, trimmed)
      await mutate(swrKeys.userManagementUsers)
    } catch {
      setError('Failed to save full name.')
    }
  }

  return (
    <div className="space-y-1">
      <p className="break-all text-sm font-medium text-fg">{user.email}</p>
      <Input
        aria-label={`Full name for ${user.email}`}
        placeholder="Full name"
        value={name}
        onChange={(e) => setName(e.target.value)}
        onBlur={() => void save()}
        aria-describedby={error ? `name-error-${user.id}` : undefined}
      />
      <FieldError id={`name-error-${user.id}`}>{error}</FieldError>
    </div>
  )
}

/** Deactivates a person after asking: they are signed out and can't sign in. */
function DeactivateButton({ user }: RoleSelectProps) {
  const deactivate = useDeactivateUser()
  const [confirming, setConfirming] = useState(false)
  const [error, setError] = useState('')

  async function run() {
    setError('')
    try {
      await deactivate(user.id)
      await mutate(swrKeys.userManagementUsers)
    } catch (err) {
      const e = ConnectError.from(err)
      setError(e.code === Code.InvalidArgument ? e.rawMessage : 'Failed to deactivate.')
    }
  }

  return (
    <>
      <Button
        variant="ghost"
        size="sm"
        aria-label={`Deactivate ${user.email}`}
        onClick={() => setConfirming(true)}
      >
        Deactivate
      </Button>
      <FieldError id={`deactivate-error-${user.id}`}>{error}</FieldError>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={`Deactivate ${user.email}?`}
        description="They are signed out everywhere and can no longer sign in."
        confirmLabel="Deactivate"
        destructive
        onConfirm={() => void run()}
      />
    </>
  )
}

type AppAccessCheckboxProps = { user: AppUser; appName: string }

/** One app's access as a checkbox that shows the current state. Used in the table row. */
function AppAccessCheckbox({ user, appName }: AppAccessCheckboxProps) {
  const { hasAccess, change, dialog } = useAccessChange(user, appName)
  return (
    <>
      <Checkbox
        checked={hasAccess}
        onChange={change}
        label={<span className="sr-only">{`${appName} access for ${user.email}`}</span>}
        labelClassName="justify-center"
      />
      {dialog}
    </>
  )
}

/** One app's access as a pill named after the app, for the mobile card where no column header names it. */
function AppAccessPill({ user, appName }: AppAccessCheckboxProps) {
  const { hasAccess, change, dialog } = useAccessChange(user, appName)
  return (
    <>
      <TogglePill label={appName} active={hasAccess} onClick={change} />
      {dialog}
    </>
  )
}

export default function UserManagementClient() {
  const { data, isLoading, error } = useUsers()
  const users = data?.users ?? []

  if (isLoading) {
    return <LoadingState placement="page" />
  }

  if (error) {
    return <ErrorState what="users" placement="page" />
  }

  return (
    <PageContainer size="wide">
      <PageHeader
        title="User management"
        actions={<PageHeaderLink href="/user-management/agents">Agents</PageHeaderLink>}
      />

      {/* Mobile-first card-per-row view; the 9-column table would force a
          wide sideways scroll below `sm`. */}
      <div className="space-y-3 sm:hidden">
        {users.length === 0 ? (
          <EmptyState>No users found.</EmptyState>
        ) : (
          users.map((user) => (
            <Card key={user.id} className="space-y-3">
              <UserIdentity user={user} />
              <div className="flex flex-wrap items-center gap-2">
                <RoleSelect user={user} />
                <DeactivateButton user={user} />
              </div>
              <div
                role="group"
                className="flex flex-wrap gap-2"
                aria-label={`App access for ${user.email}`}
              >
                {APP_NAMES.map((appName) => (
                  <AppAccessPill key={appName} user={user} appName={appName} />
                ))}
              </div>
            </Card>
          ))
        )}
      </div>

      <div className="hidden sm:block">
        <Table className="text-left">
          <TableHeader>
            <TableRow>
              <TableHead>User</TableHead>
              <TableHead>Role</TableHead>
              {APP_NAMES.map((name) => (
                <TableHead key={name} className="text-center capitalize">
                  {name}
                </TableHead>
              ))}
              <TableHead>
                <span className="sr-only">Actions</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {users.length === 0 ? (
              <TableRow>
                <TableCell colSpan={3 + APP_NAMES.length} className="py-6 text-center text-muted">
                  No users found.
                </TableCell>
              </TableRow>
            ) : (
              users.map((user) => (
                <TableRow key={user.id}>
                  <TableCell className="break-all text-fg">
                    <UserIdentity user={user} />
                  </TableCell>
                  <TableCell>
                    <RoleSelect user={user} />
                  </TableCell>
                  {APP_NAMES.map((appName) => (
                    <TableCell key={appName} className="text-center">
                      <AppAccessCheckbox user={user} appName={appName} />
                    </TableCell>
                  ))}
                  <TableCell>
                    <DeactivateButton user={user} />
                  </TableCell>
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>
      </div>
    </PageContainer>
  )
}
