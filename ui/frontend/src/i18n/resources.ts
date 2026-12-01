import admin from './locales/en/admin.json';
import collections from './locales/en/collections.json';
import common from './locales/en/common.json';
import games from './locales/en/games.json';
import profile from './locales/en/profile.json';
import shell from './locales/en/shell.json';
import sync from './locales/en/sync.json';

// One namespace per area, so area work does not edit the same catalog file;
// `common` holds words more than one area uses. `collections` is pools, tags
// and library health.
const en = { common, shell, games, sync, collections, admin, profile };

export const defaultNS = 'common';

export const resources = { en };
