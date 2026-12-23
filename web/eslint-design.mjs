// Design limits for all web code, tests included. Appended last so no earlier
// block loosens them.
import noInlineObjectTypes from './eslint-rules/no-inline-object-types.mjs'

export default [
  {
    files: ['**/*.{js,jsx,mjs,ts,tsx}'],
    plugins: { design: { rules: { 'no-inline-object-types': noInlineObjectTypes } } },
    rules: {
      'max-depth': ['error', 4],
      'max-classes-per-file': ['error', 1],
      'design/no-inline-object-types': 'error'
    }
  }
]
