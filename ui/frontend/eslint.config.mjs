import { defineConfig, globalIgnores } from 'eslint/config';
import js from '@eslint/js';
import tseslint from 'typescript-eslint';
import reactHooks from 'eslint-plugin-react-hooks';
import reactRefresh from 'eslint-plugin-react-refresh';
import eslintConfigPrettier from 'eslint-config-prettier/flat';
import i18next from 'eslint-plugin-i18next';

// Files converted to the i18n catalogs (see src/i18n/index.ts). Each area adds
// its own paths as it is converted; the rule then flags literal text in their
// JSX. It does not see toasts, validation messages, label maps or template
// literals, so check those by reading the code.
const i18nConvertedFiles = [
  'src/components/profile/preferences-section.tsx',
  // Shell and sign-in (#1567).
  'src/routes/__root.tsx',
  'src/routes/_public.tsx',
  'src/routes/_public/**/*.tsx',
  'src/routes/_authenticated.tsx',
  'src/routes/index.tsx',
  'src/routes/_authenticated/help/**/*.tsx',
  'src/components/navigation/**/*.tsx',
  'src/components/theme/**/*.tsx',
  'src/components/ui/**/*.tsx',
  'src/components/docs/**/*.tsx',
  'src/components/route-guard.tsx',
  'src/providers/auth-provider.tsx',
  // Games (#1568).
  'src/routes/_authenticated/games/**/*.tsx',
  'src/routes/_authenticated/dashboard.tsx',
  'src/routes/_authenticated/wishlist.tsx',
  'src/components/games/**/*.tsx',
  'src/components/dashboard/**/*.tsx',
  'src/components/storefront-link.tsx',
  'src/components/status-select-items.tsx',
  // Sync, import and jobs (#1569).
  'src/routes/_authenticated/sync/**/*.tsx',
  'src/routes/_authenticated/jobs/**/*.tsx',
  'src/routes/_authenticated/review.tsx',
  'src/routes/_authenticated/import-export.tsx',
  'src/components/sync/**/*.tsx',
  'src/components/import/**/*.tsx',
  'src/components/jobs/**/*.tsx',
  // Pools, tags and library health (#1570).
  'src/routes/_authenticated/pools/**/*.tsx',
  'src/routes/_authenticated/tags.tsx',
  'src/routes/_authenticated/library-health.tsx',
  'src/components/pools/**/*.tsx',
  'src/components/library-health/**/*.tsx',
  // Admin (#1571).
  'src/routes/_authenticated/admin/**/*.tsx',
  // Profile and settings (#1572).
  'src/routes/_authenticated/profile.tsx',
  'src/components/api-keys/**/*.tsx',
  'src/components/notifications/**/*.tsx',
];

export default defineConfig([
  globalIgnores(['dist/**', 'coverage/**']),
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    plugins: {
      'react-hooks': reactHooks,
      'react-refresh': reactRefresh,
    },
    rules: {
      ...reactHooks.configs.recommended.rules,
      'react-refresh/only-export-components': ['warn', { allowConstantExport: true }],
    },
  },
  // TanStack Router requires exporting `Route` alongside the component in route files
  {
    files: ['src/routes/**/*.tsx', 'src/routes/**/*.ts'],
    rules: {
      'react-refresh/only-export-components': 'off',
    },
  },
  // shadcn/ui components export variants (e.g. buttonVariants) alongside components
  {
    files: ['src/components/ui/**/*.tsx'],
    rules: {
      'react-refresh/only-export-components': 'off',
    },
  },
  // The service worker runs in a service worker global, served as is.
  {
    files: ['public/sw.js'],
    languageOptions: {
      sourceType: 'script',
      globals: { self: 'readonly', URL: 'readonly' },
    },
  },
  // Test utilities are not production components
  {
    files: ['src/test/**/*.tsx', 'src/test/**/*.ts'],
    rules: {
      'react-refresh/only-export-components': 'off',
    },
  },
  {
    files: i18nConvertedFiles,
    // Tests render fixture text that is not interface text.
    ignores: ['**/*.test.tsx'],
    plugins: { i18next },
    rules: {
      // JSX text, plus only the attributes that carry interface text: other
      // attributes (htmlFor, value, variant) hold identifiers, not text.
      'i18next/no-literal-string': [
        'error',
        {
          mode: 'jsx-only',
          'jsx-attributes': {
            include: ['aria-label', 'aria-description', 'title', 'placeholder', 'alt', 'label'],
          },
        },
      ],
    },
  },
  // Must be last: turns off ESLint rules that would conflict with Prettier
  eslintConfigPrettier,
]);
