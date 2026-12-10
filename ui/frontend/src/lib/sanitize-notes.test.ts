import { describe, it, expect } from 'vitest';
import { sanitizeNotes } from './sanitize-notes';

describe('sanitizeNotes', () => {
  it('keeps the formatting the notes editor produces', () => {
    const html =
      '<h1>A</h1><h2>B</h2><h3>C</h3>' +
      '<p><strong>bold</strong> <em>italic</em> <s>struck</s> <u>under</u> <code>x</code><br>line</p>' +
      '<ul><li><p>one</p></li></ul><ol start="3"><li><p>two</p></li></ol>' +
      '<blockquote><p>quote</p></blockquote><pre><code>code</code></pre><hr>' +
      '<p><a href="https://example.com/x">link</a> <a href="mailto:a@example.com">mail</a></p>';
    expect(sanitizeNotes(html)).toBe(html);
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
        '<p style="position:fixed" class="x" id="y" data-x="1" title="t">text</p>' +
          '<a href="https://example.com" target="_blank" onclick="alert(1)">l</a>',
      ),
    ).toBe('<p>text</p><a href="https://example.com">l</a>');
  });

  it('returns an empty string for markup with nothing allowed in it', () => {
    expect(sanitizeNotes('<img src=x onerror=alert(1)>')).toBe('');
  });
});
