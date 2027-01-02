// @ts-check
import typescriptEslint from 'typescript-eslint'
import js from '@eslint/js'
import uiPlugin from '../../../scripts/lint/eslint-rules/index.mjs'
import design from './eslint-design.mjs'

// ui/* rules (scripts/lint/eslint-rules/). The first
// three also apply inside components/ui; the rest police call sites.
const uiEverywhere = {
  'ui/mobile-first-classes': 'error',
  'ui/theme-tokens': 'error',
  'ui/no-classname-template': 'error',
  'ui/sentence-case': 'error'
}
const uiCallSites = {
  ...uiEverywhere,
  'ui/card-padding': 'error',
  'ui/shared-patterns': 'error',
  'ui/control-overrides': 'error',
  'ui/dialog-description': 'error',
  'ui/field-labels': 'error',
  'ui/touch-targets': 'error',
  'ui/use-primitives': 'error'
}

const satisfies = {
  selector: 'TSSatisfiesExpression',
  message: 'Avoid satisfies; type the value instead.'
}
const unknownCast = {
  selector: 'TSAsExpression > TSAsExpression > TSUnknownKeyword',
  message: 'Do not cast through unknown: narrow the value or build the type.'
}
const toLocale = {
  selector:
    'MemberExpression[property.name=/^(toLocaleString|toLocaleDateString|toLocaleTimeString)$/]',
  message:
    'toLocale* prints differently per browser and page. Use @/lib/dates (formatDate, formatDateTime, formatTime…) or @/lib/format (formatNumber, formatPercent, formatQuantity, pluralize).'
}

// A test that asks for today sees two days when it runs around midnight.
const realToday = [
  "CallExpression[callee.object.object.name='Temporal'][callee.object.property.name='Now'][callee.property.name=/^(plain|zoned)/]",
  "NewExpression[callee.name='Date'][arguments.length=0]",
  "CallExpression[callee.name='todayIn']",
  "CallExpression[callee.name='localToday'][arguments.length=0]"
].map((selector) => ({
  selector,
  message:
    'Use a fixed day and make the clock stand still (vi.setSystemTime, or a spy on Temporal.Now).'
}))

export default [
  {
    ignores: [
      '**/node_modules',
      '**/dist',
      'common/web/server/build',
      'common/web/server/.react-router',
      '**/public',
      '**/coverage',
      'apps/*/web/lib/api.d.ts',
      '**/.stryker-tmp',
      '**/reports'
    ]
  },
  js.configs.recommended,
  ...typescriptEslint.configs.recommended,
  {
    files: ['**/*.{js,jsx,ts,tsx}'],
    plugins: {
      ui: uiPlugin
    },
    rules: {
      'no-restricted-syntax': ['error', satisfies, unknownCast]
    }
  },
  {
    // Values print through lib/dates.ts and lib/format.ts, the only files allowed toLocale*.
    files: ['**/*.{ts,tsx}'],
    ignores: ['lib/dates.ts', 'lib/format.ts'],
    rules: { 'no-restricted-syntax': ['error', satisfies, unknownCast, toLocale] }
  },
  {
    // Interactive controls go through components/ui/ primitives.
    files: [
      'components/**/*.tsx',
      'app/**/*.tsx',
      'src/**/*.tsx',
      // apps/<app>/web, seen from the repo root.
      'apps/*/web/components/**/*.tsx',
      'apps/*/web/pages/**/*.tsx',
      'apps/*/web/routes/**/*.tsx',
      'common/web/server/app/**/*.tsx'
    ],
    // Tests sit beside an app's code; they are not call sites.
    ignores: ['apps/*/web/**/*.test.tsx'],
    rules: {
      'no-restricted-syntax': [
        'error',
        satisfies,
        unknownCast,
        toLocale,
        {
          selector: "JSXOpeningElement[name.name='button']",
          message:
            'Use Button from @/components/ui/button (or MenuItem/TogglePill/ToggleIconButton) instead of a raw <button>. See components/ui/README.md.'
        },
        {
          selector: "JSXOpeningElement[name.name='input']",
          message:
            'Use Input from @/components/ui/input (or Checkbox/RadioGroup/DateInput) instead of a raw <input>. See components/ui/README.md.'
        },
        {
          selector: "JSXOpeningElement[name.name='select']",
          message:
            'Use Select from @/components/ui/select (or Combobox) instead of a raw <select>. See components/ui/README.md.'
        },
        {
          selector: "JSXOpeningElement[name.name='textarea']",
          message:
            'Use Textarea from @/components/ui/textarea instead of a raw <textarea>. See components/ui/README.md.'
        }
      ],
      ...uiCallSites
    }
  },
  {
    files: ['components/ui/**/*.tsx'],
    rules: {
      'no-restricted-syntax': ['error', satisfies, unknownCast, toLocale],
      ...uiEverywhere,
      'ui/card-padding': 'off',
      'ui/control-overrides': 'off',
      'ui/shared-patterns': 'off',
      'ui/dialog-description': 'off',
      'ui/field-labels': 'off',
      'ui/touch-targets': 'off',
      'ui/use-primitives': 'off'
    }
  },
  {
    files: [
      'scripts/**/*.mjs',
      'eslint-rules/**/*.mjs',
      '../../../scripts/lint/eslint-rules/**/*.mjs'
    ],
    languageOptions: {
      globals: {
        console: 'readonly',
        process: 'readonly',
        URL: 'readonly'
      }
    }
  },
  {
    files: ['*.config.cjs', '.dependency-cruiser.cjs'],
    languageOptions: {
      sourceType: 'commonjs',
      globals: {
        __dirname: 'readonly',
        module: 'writable',
        require: 'readonly'
      }
    },
    rules: {
      '@typescript-eslint/no-require-imports': 'off'
    }
  },
  {
    files: ['**/*.{ts,tsx}'],
    languageOptions: {
      parserOptions: {
        // One TypeScript project covers the shell and every app's web/.
        project: './tsconfig.json',
        tsconfigRootDir: import.meta.dirname
      }
    },
    rules: {
      '@typescript-eslint/no-unsafe-type-assertion': 'error'
    }
  },
  {
    files: ['__tests__/**/*.{ts,tsx}', '**/*.test.{ts,tsx}', '**/*.spec.{ts,tsx}'],
    rules: {
      '@typescript-eslint/no-require-imports': 'off',
      // Tests render bare elements as fixtures; the primitive rules don't apply.
      'no-restricted-syntax': ['error', ...realToday, unknownCast, toLocale]
    }
  },
  ...design
]
