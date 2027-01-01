import type { KnipConfig } from 'knip'

const config: KnipConfig = {
  workspaces: {
    // The root holds only tool configs found from app folders.
    '.': { entry: ['eslint.config.mjs', 'prettier.config.cjs'], project: ['*.{mjs,cjs,ts}'] },
    web: {
      entry: ['components/**/*.{ts,tsx}', 'scripts/*.mjs'],
      project: [
        'components/**/*.{ts,tsx}',
        'lib/**/*.{ts,tsx}',
        'hooks/**/*.{ts,tsx}',
        'scripts/*.mjs'
      ],
      ignore: ['lib/gen/**'],
      ignoreDependencies: [
        // Used via CSS @import/@plugin directives in app/globals.css — knip cannot trace CSS imports
        '@tailwindcss/typography',
        'tailwindcss'
      ]
    },
    'apps/*/web': {
      entry: ['routes/**/*.{ts,tsx}', '**/*.test.{ts,tsx}'],
      project: ['**/*.{ts,tsx}'],
      paths: { '@/*': ['../../../web/*'], '@platform/*': ['../../../platform/web/*'] }
    },
    'platform/web': {
      entry: ['tests/**/*.test.ts'],
      project: ['**/*.{ts,tsx}'],
      paths: { '@/*': ['../../web/*'], '@platform/*': ['./*'] },
      ignoreDependencies: ['htmx.org']
    }
  },
  ignoreBinaries: ['buf']
}

export default config
