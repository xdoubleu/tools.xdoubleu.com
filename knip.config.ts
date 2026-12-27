import type { KnipConfig } from 'knip'

const config: KnipConfig = {
  workspaces: {
    // The root holds only tool configs found from app folders.
    '.': { entry: ['eslint.config.mjs', 'prettier.config.cjs'], project: ['*.{mjs,cjs,ts}'] },
    web: {
      entry: ['app/**/*.{ts,tsx}', 'lib/client.ts', 'components/**/*.{ts,tsx}', 'scripts/*.mjs'],
      project: [
        'app/**/*.{ts,tsx}',
        'src/**/*.{ts,tsx}',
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
      entry: ['pages/**/page.tsx', 'routes/**/*.{ts,tsx}', '**/*.test.{ts,tsx}'],
      project: ['**/*.{ts,tsx}'],
      paths: { '@/*': ['../../../web/*'], '@platform/*': ['../../../platform/web/*'] }
    },
    'platform/web': {
      entry: ['tests/**/*.test.ts'],
      project: ['**/*.{ts,tsx}'],
      paths: { '@/*': ['../../web/*'], '@platform/*': ['./*'] }
    }
  },
  ignoreBinaries: ['buf', 'psql', 'go']
}

export default config
