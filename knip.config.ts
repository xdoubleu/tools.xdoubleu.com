import type { KnipConfig } from 'knip'

const config: KnipConfig = {
  workspaces: {
    // The root holds only tool configs found from app folders.
    '.': { entry: ['eslint.config.mjs', 'prettier.config.cjs'], project: ['*.{mjs,cjs,ts}'] },
    'common/web/ui': {
      entry: ['components/**/*.{ts,tsx}', 'scripts/*.mjs'],
      project: [
        'components/**/*.{ts,tsx}',
        'lib/**/*.{ts,tsx}',
        'hooks/**/*.{ts,tsx}',
        'scripts/*.mjs'
      ],
      ignoreDependencies: [
        // Used via CSS @import/@plugin directives in app/globals.css — knip cannot trace CSS imports
        '@tailwindcss/typography',
        'tailwindcss'
      ]
    },
    'apps/*/web': {
      entry: ['routes/**/*.{ts,tsx}', '**/*.test.{ts,tsx}'],
      project: ['**/*.{ts,tsx}'],
      paths: {
        '@/*': ['../../../common/web/ui/*'],
        '@platform/*': ['../../../common/web/server/*']
      }
    },
    'common/web/server': {
      entry: ['tests/**/*.test.ts', 'app/sw.ts'],
      project: ['**/*.{ts,tsx}'],
      paths: { '@/*': ['../ui/*'], '@platform/*': ['./*'] }
    }
  }
}

export default config
