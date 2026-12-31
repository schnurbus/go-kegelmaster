import js from '@eslint/js'
import globals from 'globals'
import reactHooks from 'eslint-plugin-react-hooks'
import reactRefresh from 'eslint-plugin-react-refresh'
import tseslint from 'typescript-eslint'
import { defineConfig, globalIgnores } from 'eslint/config'

export default defineConfig([
  globalIgnores(['dist']),
  {
    files: ['**/*.{ts,tsx}'],
    extends: [
      js.configs.recommended,
      tseslint.configs.recommended,
      reactHooks.configs.flat.recommended,
      reactRefresh.configs.vite,
    ],
    languageOptions: {
      ecmaVersion: 2020,
      globals: globals.browser,
    },
    rules: {
      // Only reports that React Compiler skips components using TanStack Table.
      // The project does not use the compiler.
      'react-hooks/incompatible-library': 'off',
    },
  },
  {
    // shadcn/ui exports its variants next to the component, and each context
    // file its provider with the matching hook. The rule only affects how the
    // dev server hot-reloads these files.
    files: ['src/components/ui/**', 'src/context/**', 'src/components/theme-provider.tsx'],
    rules: {
      'react-refresh/only-export-components': 'off',
    },
  },
])
