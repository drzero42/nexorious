// The Games · DLC · All choice of the IGDB search on Add Game (#2097),
// mirrored to localStorage so Add Game starts on the choice last made there.
// The match dialog never reads or writes it.

import { IGDB_SEARCH_SHOWS, type IGDBSearchShow } from '@/types';

const KEY = 'nexorious:add-game-show:v1';

/** Write the Add Game search choice to localStorage. Never throws. */
export function saveAddGameShow(show: IGDBSearchShow): void {
  try {
    localStorage.setItem(KEY, show);
  } catch {
    // Storage unavailable — persistence is best-effort.
  }
}

/** Read the saved Add Game search choice; Games when absent or not a choice. Never throws. */
export function loadAddGameShow(): IGDBSearchShow {
  try {
    const raw = localStorage.getItem(KEY);
    const show = IGDB_SEARCH_SHOWS.find((choice) => choice === raw);
    if (show) return show;
  } catch {
    // Storage unavailable: fall back to the default.
  }
  return 'games';
}
