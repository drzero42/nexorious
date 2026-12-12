import { readFileSync } from 'node:fs';
import path from 'node:path';
import { describe, it, expect } from 'vitest';
import { generateHTML, type JSONContent } from '@tiptap/react';
import StarterKit from '@tiptap/starter-kit';
import { sanitizeNotes } from './sanitize-notes';

// The notes editor's HTML, shared with the server's sanitizer test.
const editorFixture = readFileSync(
  path.resolve(__dirname, '../../../../internal/notehtml/testdata/editor.html'),
  'utf8',
).trim();

const text = (t: string, marks?: JSONContent['marks']): JSONContent => ({
  type: 'text',
  text: t,
  marks,
});
const para = (...content: JSONContent[]): JSONContent => ({ type: 'paragraph', content });
const item = (t: string): JSONContent => ({ type: 'listItem', content: [para(text(t))] });

describe('sanitizeNotes', () => {
  it('keeps the HTML the notes editor produces, which the server also keeps', () => {
    // Rendered by TipTap with the editor's extensions, so a change to what the
    // editor writes (e.g. new link attributes) shows up here. It must equal the
    // fixture the server's sanitizer (internal/notehtml) is tested against, so
    // the two allow-lists stay in step.
    const html = generateHTML(
      {
        type: 'doc',
        content: [
          ...[1, 2, 3].map((level) => ({
            type: 'heading',
            attrs: { level },
            content: [text(`H${level}`)],
          })),
          para(
            text('bold', [{ type: 'bold' }]),
            text(' italic', [{ type: 'italic' }]),
            text(' struck', [{ type: 'strike' }]),
            text(' under', [{ type: 'underline' }]),
            text(' code', [{ type: 'code' }]),
            { type: 'hardBreak' },
            text('link', [{ type: 'link', attrs: { href: 'https://example.com/x?a=1&b=2' } }]),
            text(' mail', [{ type: 'link', attrs: { href: 'mailto:a@example.com' } }]),
          ),
          para(text('Tom & Jerry <3 > 2')),
          // Quotes stay raw in text, and a non-breaking space is &nbsp;: the
          // server must write them the same way.
          para(
            text('It\'s "quoted"\u00a0here', [
              { type: 'link', attrs: { href: 'https://example.com/it\'s?q="x"' } },
            ]),
          ),
          { type: 'bulletList', content: [item('one')] },
          { type: 'orderedList', attrs: { start: 3, type: 'a' }, content: [item('two')] },
          { type: 'blockquote', content: [para(text('quote'))] },
          { type: 'codeBlock', content: [text('if (a < b && c) {}')] },
          { type: 'horizontalRule' },
        ],
      },
      [StarterKit.configure({ heading: { levels: [1, 2, 3] } })],
    );
    expect(html).toBe(editorFixture);
    expect(sanitizeNotes(editorFixture)).toBe(editorFixture);
  });

  it('gives a link that opens a new tab the editor target and rel', () => {
    expect(sanitizeNotes('<a href="https://example.com" target="_top" rel="opener">l</a>')).toBe(
      '<a href="https://example.com" target="_blank" rel="noopener noreferrer nofollow">l</a>',
    );
  });

  it('keeps plain text, escaping markup characters', () => {
    expect(sanitizeNotes('Finished 2 < 3 & more')).toBe('Finished 2 &lt; 3 &amp; more');
  });

  it.each([
    ['an event handler', '<img src=x onerror=alert(1)>'],
    ['a script element', '<script>alert(1)</script>'],
    ['an svg with an onload handler', '<svg onload=alert(1)></svg>'],
    ['an iframe', '<iframe src="https://example.com"></iframe>'],
    ['a form', '<form action="https://example.com"><input name="password"></form>'],
    ['a style element', '<style>body{display:none}</style>'],
    ['a meta refresh', '<meta http-equiv="refresh" content="0;url=https://example.com">'],
  ])('removes %s', (_, html) => {
    expect(sanitizeNotes(`<p>ok</p>${html}`)).toBe('<p>ok</p>');
  });

  it.each([
    ['javascript:', 'javascript:alert(1)'],
    ['javascript: with mixed case and whitespace', ' JaVaScRiPt:alert(1)'],
    ['data:', 'data:text/html,<script>alert(1)</script>'],
  ])('drops a %s link target but keeps the text', (_, href) => {
    expect(sanitizeNotes(`<a href="${href}">click</a>`)).toBe('<a>click</a>');
  });

  it('drops style, class, id and other attributes outside the allow-list', () => {
    expect(
      sanitizeNotes(
        '<p style="position:fixed" class="x" id="y" data-x="1" aria-label="a" title="t">text</p>' +
          '<a href="https://example.com" rel="opener" onclick="alert(1)">l</a>',
      ),
    ).toBe('<p>text</p><a href="https://example.com">l</a>');
  });

  it('returns an empty string for markup with nothing allowed in it', () => {
    expect(sanitizeNotes('<img src=x onerror=alert(1)>')).toBe('');
  });
});
