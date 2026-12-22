// Design limits for all web code, tests included. Appended last so no earlier
// block loosens them.
export default [
  {
    files: ['**/*.{js,jsx,mjs,ts,tsx}'],
    rules: {
      'max-depth': ['error', 4],
      'max-classes-per-file': ['error', 1]
    }
  }
]
