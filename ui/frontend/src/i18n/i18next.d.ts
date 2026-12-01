import 'i18next';
import type { defaultNS, resources } from './resources';

// Types every key against the English catalog, so a misspelt key or a missing
// one fails `npm run check`.
declare module 'i18next' {
  interface CustomTypeOptions {
    defaultNS: typeof defaultNS;
    resources: (typeof resources)['en'];
  }
}
