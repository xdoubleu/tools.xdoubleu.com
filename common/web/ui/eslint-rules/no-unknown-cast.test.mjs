import { RuleTester } from 'eslint'
import typescriptEslint from 'typescript-eslint'
import rule from './no-unknown-cast.mjs'

const ruleTester = new RuleTester({ languageOptions: { parser: typescriptEslint.parser } })

ruleTester.run('design/no-unknown-cast', rule, {
  valid: ['const a = value as string', 'const b: unknown = value', 'const c = value as unknown'],
  invalid: [{ code: 'const a = value as unknown as string', errors: [{ messageId: 'cast' }] }]
})
