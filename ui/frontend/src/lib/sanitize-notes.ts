import DOMPurify from 'dompurify';

// The elements the notes editor (TipTap StarterKit) produces, plus b, i and
// h4-h6, which notes from the API and the imports may carry. The server cleans
// a note with the same allow-list when it stores it (internal/notehtml), but
// notes stored before that were never cleaned, so anything else is dropped here
// too. A change here is a change there: both are tested against one fixture.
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
// javascript: and data: targets. start and type number an ordered list.
// target and rel are kept only to open links in a new tab: the hook below
// rewrites both.
const ALLOWED_ATTR = ['href', 'target', 'rel', 'start', 'type'];

// The editor's own link attributes. A link that opens a new tab always gets
// this rel, so a note cannot drop noopener and hand the new page our window.
const LINK_TARGET = '_blank';
const LINK_REL = 'noopener noreferrer nofollow';

// An instance of our own, so the hook does not change DOMPurify for other callers.
const purify = DOMPurify();
purify.addHook('afterSanitizeAttributes', (node) => {
  if (node.tagName !== 'A') return;
  if (node.hasAttribute('target')) {
    node.setAttribute('target', LINK_TARGET);
    node.setAttribute('rel', LINK_REL);
  } else {
    node.removeAttribute('rel');
  }
});

/**
 * Returns a game's personal notes as HTML that is safe to put in the page:
 * only the editor's formatting is kept, and no script, event handler, style or
 * unsafe link target survives.
 */
export function sanitizeNotes(html: string): string {
  return purify.sanitize(html, {
    ALLOWED_TAGS,
    ALLOWED_ATTR,
    // DOMPurify keeps data-* and aria-* attributes even with ALLOWED_ATTR set.
    ALLOW_DATA_ATTR: false,
    ALLOW_ARIA_ATTR: false,
  });
}
