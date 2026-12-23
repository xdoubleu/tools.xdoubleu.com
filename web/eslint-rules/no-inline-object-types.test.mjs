import { RuleTester } from 'eslint'
import typescriptEslint from 'typescript-eslint'
import rule from './no-inline-object-types.mjs'

const ruleTester = new RuleTester({ languageOptions: { parser: typescriptEslint.parser } })

ruleTester.run('design/no-inline-object-types', rule, {
  valid: [
    'type Point = { x: number }',
    'interface Point { x: number }',
    'const move = (to: Point) => to'
  ],
  invalid: [
    { code: 'const move = (to: { x: number }) => to', errors: [{ messageId: 'inline' }] },
    { code: 'const seen = new Map<string, { x: number }>()', errors: [{ messageId: 'inline' }] },
    { code: 'type Path = { points: { x: number }[] }', errors: [{ messageId: 'inline' }] },
    { code: 'type Either = { x: number } | string', errors: [{ messageId: 'inline' }] }
  ]
})
