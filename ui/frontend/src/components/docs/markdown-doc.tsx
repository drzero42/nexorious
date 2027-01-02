import ReactMarkdown, { type Components } from 'react-markdown';
import remarkGfm from 'remark-gfm';
import rehypeSlug from 'rehype-slug';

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
  return (
    <div>
      <div className="prose dark:prose-invert max-w-none wrap-anywhere [&>h2:first-child]:mt-0">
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
