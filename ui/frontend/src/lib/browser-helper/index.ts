export { useHandoff, type Handoff } from './use-handoff';

/**
 * The Browser helper's store listings. Chrome's is a placeholder until the
 * Chrome Web Store listing exists (#1917).
 */
export const BROWSER_HELPER_STORE_URLS = {
  firefox: 'https://addons.mozilla.org/firefox/addon/nexorious-browser-helper/',
  chrome: 'https://chromewebstore.google.com/search/Nexorious',
} as const;
