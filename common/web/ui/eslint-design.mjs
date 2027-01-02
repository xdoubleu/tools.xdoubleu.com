// Design limits for all web code, tests included. Appended last so no earlier
// block loosens them.
import maxStateHooks from './eslint-rules/max-state-hooks.mjs'
import noUnknownCast from './eslint-rules/no-unknown-cast.mjs'
import noInlineObjectTypes from './eslint-rules/no-inline-object-types.mjs'

export default [
  {
    files: ['**/*.{js,jsx,mjs,ts,tsx}'],
    plugins: {
      design: {
        rules: {
          'no-inline-object-types': noInlineObjectTypes,
          'no-unknown-cast': noUnknownCast,
          'max-state-hooks': maxStateHooks
        }
      }
    },
    rules: {
      'max-depth': ['error', 4],
      'max-classes-per-file': ['error', 1],
      'max-params': ['error', 4],
      'design/no-inline-object-types': 'error',
      'design/no-unknown-cast': 'error',
      'no-warning-comments': 'error',
      'design/max-state-hooks': ['error', 8]
    }
  },
  {
    files: ['**/*.{ts,tsx}'],
    rules: {
      '@typescript-eslint/consistent-type-imports': [
        'error',
        // `typeof import('…')` is how vi.importActual is typed.
        { fixStyle: 'inline-type-imports', disallowTypeAnnotations: false }
      ]
    }
  },
  {
    // HTTP calls live in lib/, so components and hooks never build requests.
    // scripts/ are Node tools outside the app.
    files: ['**/*.{js,jsx,mjs,ts,tsx}'],
    ignores: ['lib/**', 'apps/*/web/lib/**', 'common/web/server/lib/**', 'scripts/**'],
    rules: {
      'no-restricted-globals': [
        'error',
        { name: 'fetch', message: 'Call fetch from a function in lib/.' }
      ]
    }
  }
]
