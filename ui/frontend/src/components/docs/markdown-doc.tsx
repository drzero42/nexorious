import { useEffect, useRef, useState } from 'react';
import ReactMarkdown, { type Components } from 'react-markdown';
import remarkGfm from 'remark-gfm';
import rehypeSlug from 'rehype-slug';
import { useTranslation } from 'react-i18next';

interface TocEntry {
  id: string;
  text: string;
  level: 2 | 3;
}

function scrollToId(id: string) {
  document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
}

/**
 * A link in the rendered Markdown: a same-page `#anchor` scrolls to its
 * heading, anything else opens in a new tab.
 */
const DocLink: NonNullable<Components['a']> = ({ href, children, node, ...props }) => {
  // `node` is the hast node react-markdown passes; strip it so it isn't
  // spread onto the DOM <a>. (eslint here flags `_`-prefixed unused vars,
  // so we discard it explicitly rather than renaming.)
  void node;
  if (href?.startsWith('#')) {
    return (
      <a
        href={href}
        onClick={(e) => {
          e.preventDefault();
          scrollToId(href.slice(1));
        }}
        {...props}
      >
        {children}
      </a>
    );
  }
  return (
    <a href={href} target="_blank" rel="noopener noreferrer" {...props}>
      {children}
    </a>
  );
};

const components = { a: DocLink };

export function MarkdownDoc({ markdown }: { markdown: string }) {
  const { t } = useTranslation('shell');
  const containerRef = useRef<HTMLDivElement>(null);
  const [toc, setToc] = useState<TocEntry[]>([]);

  // ReactMarkdown (the synchronous default export) commits headings to the DOM
  // before this effect runs, so reading their ids here is safe. Don't swap it
  // for MarkdownHooks (async) without revisiting this.
  // Build the TOC from the rendered headings so each entry's id matches exactly
  // the id rehype-slug assigned (including github-slugger de-duplication).
  useEffect(() => {
    const root = containerRef.current;
    if (!root) return;
    const entries: TocEntry[] = [];
    root.querySelectorAll('h2, h3').forEach((h) => {
      if (!h.id) return;
      entries.push({
        id: h.id,
        text: h.textContent ?? '',
        level: h.tagName === 'H2' ? 2 : 3,
      });
    });
    setToc(entries);
  }, [markdown]);

  return (
    <div className="flex gap-8">
      {toc.length > 0 && (
        <nav
          aria-label={t('docs.onThisPage')}
          className="hidden lg:block w-56 shrink-0 sticky top-6 self-start text-sm"
        >
          <p className="mb-2 font-medium text-muted-foreground">{t('docs.onThisPage')}</p>
          <ul className="space-y-1">
            {toc.map((e) => (
              <li key={e.id} className={e.level === 3 ? 'pl-3' : ''}>
                <a
                  href={`#${e.id}`}
                  className="text-muted-foreground hover:text-foreground"
                  onClick={(ev) => {
                    ev.preventDefault();
                    scrollToId(e.id);
                  }}
                >
                  {e.text}
                </a>
              </li>
            ))}
          </ul>
        </nav>
      )}

      <div ref={containerRef} className="prose dark:prose-invert min-w-0 max-w-none flex-1">
        <ReactMarkdown
          remarkPlugins={[remarkGfm]}
          rehypePlugins={[rehypeSlug]}
          components={components}
        >
          {markdown}
        </ReactMarkdown>
      </div>
    </div>
  );
}
