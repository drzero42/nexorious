// Lower case, without accents, split into words.
function wordsOf(text: string): string[] {
  return text
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .toLowerCase()
    .split(/[^\p{L}\p{N}]+/u)
    .filter(Boolean);
}

/** Whether every word typed starts a word of the label. */
export function labelMatches(label: string, query: string): boolean {
  const typed = wordsOf(query);
  const words = wordsOf(label);
  return typed.length > 0 && typed.every((w) => words.some((l) => l.startsWith(w)));
}
