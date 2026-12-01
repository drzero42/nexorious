import { ExternalLink } from 'lucide-react';

/**
 * Markup for connection help text rendered with `<Trans>`: `<strong>`,
 * `<code>`, and `<anchor>…<icon /></anchor>` for an external link to `href`
 * (not `<link>`: `<Trans>` parses that as a void HTML tag and drops its text).
 */
export function helpMarkup(href?: string) {
  return {
    strong: <strong />,
    code: <code />,
    anchor: (
      <a
        href={href}
        target="_blank"
        rel="noopener noreferrer"
        className="text-primary underline underline-offset-4"
      />
    ),
    icon: <ExternalLink className="inline h-3 w-3" />,
  };
}
