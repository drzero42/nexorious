// The languages whose catalog is complete: the only ones the SPA resolves to
// or offers. A language joins this list once every namespace in its catalog has
// every key English has. Each is named in its own language, so a user who
// cannot read the current interface language can still find theirs.
export const LANGUAGES = [
  { code: 'en', name: 'English' },
  { code: 'es', name: 'Español' },
] as const;

export type LanguageCode = (typeof LANGUAGES)[number]['code'];
