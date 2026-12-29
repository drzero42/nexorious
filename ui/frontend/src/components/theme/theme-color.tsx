import { useEffect } from 'react';

/**
 * Keeps `<meta name="theme-color">` (the phone's status bar, and the title bar
 * of an installed app) the sidebar colour of the active theme. It watches the
 * theme class on <html> rather than next-themes' state, because next-themes
 * applies the class after its children's effects run. public/theme-init.js
 * sets the same colour before first paint. Renders nothing.
 */
export function ThemeColor() {
  useEffect(() => {
    const root = document.documentElement;
    const apply = () => {
      const colour = getComputedStyle(root).getPropertyValue('--sidebar').trim();
      const meta = document.querySelector('meta[name="theme-color"]');
      if (colour && meta) meta.setAttribute('content', colour);
    };
    apply();
    const observer = new MutationObserver(apply);
    observer.observe(root, { attributes: true, attributeFilter: ['class'] });
    return () => observer.disconnect();
  }, []);

  return null;
}
