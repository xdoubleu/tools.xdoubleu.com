import { useState } from 'react'
import { Link } from '@/components/ui/link'
import { useRequestSignUp } from '@/hooks/useAuth'
import { ConnectError } from '@connectrpc/connect'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'

export default function SignUpPage() {
  const requestSignUp = useRequestSignUp()

  const [email, setEmail] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [sent, setSent] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setSubmitting(true)
    setError(null)
    try {
      await requestSignUp(email)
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
      <PageHeader title="Create an account" />
      <Card>
        {sent ? (
          <div className="space-y-4">
            <p className="text-sm text-subtle">
              Check your email for a link. It works once and expires soon. Open it to create your
              passkey.
            </p>
            <Button asChild variant="link" className="w-full">
              <Link href="/auth/sign-in">Back to sign in</Link>
            </Button>
          </div>
        ) : (
          <form onSubmit={handleSubmit} className="space-y-4">
            <p className="text-sm text-subtle">
              Enter your email and we&apos;ll send a link to verify it. There is no password: you
              sign in with a passkey.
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
              {submitting ? 'Sending…' : 'Send verification link'}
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
