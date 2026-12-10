import DOMPurify from 'dompurify';

// The elements the notes editor (TipTap StarterKit) can produce. Notes also
// arrive through the API and the imports unchecked, so anything else is dropped.
const ALLOWED_TAGS = [
  'p',
  'br',
  'strong',
  'b',
  'em',
  'i',
  's',
  'u',
  'code',
  'pre',
  'blockquote',
  'h1',
  'h2',
  'h3',
  'h4',
  'h5',
  'h6',
  'ul',
  'ol',
  'li',
  'hr',
  'a',
];

// href is checked against DOMPurify's URI allow-list, which rejects
// javascript: and data: targets.
const ALLOWED_ATTR = ['href', 'start'];

/**
 * Returns a game's personal notes as HTML that is safe to put in the page:
 * only the editor's formatting is kept, and no script, event handler, style or
 * unsafe link target survives.
 */
export function sanitizeNotes(html: string): string {
  return DOMPurify.sanitize(html, {
    ALLOWED_TAGS,
    ALLOWED_ATTR,
    ALLOW_DATA_ATTR: false,
    ALLOW_ARIA_ATTR: false,
  });
}
