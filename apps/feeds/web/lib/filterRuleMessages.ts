import { ConnectError, Code } from '@connectrpc/connect'

export function createRuleErrorMessage(err: unknown): string {
  if (err instanceof ConnectError && err.code === Code.AlreadyExists) {
    return 'That rule already exists.'
  }
  return 'Adding the rule failed. Please try again.'
}
