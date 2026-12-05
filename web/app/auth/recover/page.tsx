import { useState } from 'react'
import { Link } from '@/components/ui/link'
import { useRequestPasskeyRecovery } from '@/hooks/useAuth'
import { ConnectError } from '@connectrpc/connect'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'

export default function RecoverPage() {
  const requestRecovery = useRequestPasskeyRecovery()

  const [email, setEmail] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [sent, setSent] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setSubmitting(true)
    setError(null)
    try {
      await requestRecovery(email)
      setSent(true)
    } catch (err) {
      setError(
        err instanceof ConnectError ? err.rawMessage : 'Something went wrong. Please try again.'
      )
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <PageContainer size="centered">
      <PageHeader title="Can't sign in?" />
      <Card>
        {sent ? (
          <div className="space-y-4">
            <p className="text-sm text-subtle">
              If an account with that email exists, we sent a link. It works once and expires in 15
              minutes. Open it to sign in and add a new passkey, then set a new password if you need
              one.
            </p>
            <Button asChild variant="link" className="w-full">
              <Link href="/auth/sign-in">Back to sign in</Link>
            </Button>
          </div>
        ) : (
          <form onSubmit={handleSubmit} className="space-y-4">
            <p className="text-sm text-subtle">
              Lost your passkey or password? Enter your email and we&apos;ll send a link to get back
              in and add a new passkey.
            </p>
            <Field label="Email" htmlFor="email">
              <Input
                id="email"
                type="email"
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                required
              />
            </Field>

            {error && <Alert tone="danger">{error}</Alert>}

            <Button type="submit" disabled={submitting} className="w-full">
              {submitting ? 'Sending…' : 'Send recovery link'}
            </Button>

            <div className="text-center">
              <Button asChild variant="link">
                <Link href="/auth/sign-in">Back to sign in</Link>
              </Button>
            </div>
          </form>
        )}
      </Card>
    </PageContainer>
  )
}
