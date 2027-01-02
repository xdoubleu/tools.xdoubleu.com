import rule from './max-state-hooks.mjs'
import { ruleTester } from './rule-tester.mjs'

ruleTester.run('design/max-state-hooks', rule, {
  valid: [
    { code: 'function A() { useState(); useState() }', options: [2] },
    { code: 'function A() { useState() }\nfunction B() { useState() }', options: [1] },
    { code: 'function A() { useState(); const f = () => useState() }', options: [1] }
  ],
  invalid: [
    {
      code: 'function A() { useState(); useReducer(r, 0) }',
      options: [1],
      errors: [{ messageId: 'tooMany' }]
    },
    {
      code: 'const useA = () => { useState(); useState(); useState() }',
      options: [2],
      errors: [{ messageId: 'tooMany' }]
    }
  ]
})
