import admin from './locales/en/admin.json';
import collections from './locales/en/collections.json';
import common from './locales/en/common.json';
import errors from './locales/en/errors.json';
import games from './locales/en/games.json';
import profile from './locales/en/profile.json';
import shell from './locales/en/shell.json';
import sync from './locales/en/sync.json';
import adminEs from './locales/es/admin.json';
import collectionsEs from './locales/es/collections.json';
import commonEs from './locales/es/common.json';
import errorsEs from './locales/es/errors.json';
import gamesEs from './locales/es/games.json';
import profileEs from './locales/es/profile.json';
import shellEs from './locales/es/shell.json';
import syncEs from './locales/es/sync.json';

// One namespace per area, so area work does not edit the same catalog file;
// `common` holds words more than one area uses. `collections` is pools, tags
// and library health. `errors` holds the text for API error codes, keyed by
// the code (internal/apierror).
const en = { common, shell, games, sync, collections, admin, profile, errors };

// Every other language has exactly the keys English has (`catalogs.test.ts`).
const es = {
  common: commonEs,
  shell: shellEs,
  games: gamesEs,
  sync: syncEs,
  collections: collectionsEs,
  admin: adminEs,
  profile: profileEs,
  errors: errorsEs,
};

export const defaultNS = 'common';

export const resources = { en, es };
