import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ThemeProvider, useTheme } from 'next-themes';
import { ThemeColor } from './theme-color';

// The --sidebar declarations of both themes, taken from the real stylesheet.
function sidebarRules(): string {
  const css = readFileSync(path.resolve(__dirname, '../../styles/globals.css'), 'utf8');
  const block = (selector: string) => {
    const body = css.match(new RegExp(`^${selector} \\{([^}]*)\\}`, 'm'))?.[1] ?? '';
    const decl = body.match(/--sidebar:[^;]+;/)?.[0] ?? '';
    return `${selector} { ${decl} }`;
  };
  return `${block(':root')}\n${block('html\\.dark').replace('\\', '')}`;
}

function Switcher() {
  const { setTheme } = useTheme();
  return (
    <>
      <button onClick={() => setTheme('light')}>light</button>
      <button onClick={() => setTheme('dark')}>dark</button>
      <button onClick={() => setTheme('system')}>system</button>
    </>
  );
}

function renderApp() {
  return render(
    <ThemeProvider attribute="class" storageKey="theme" defaultTheme="system" enableSystem>
      <ThemeColor />
      <Switcher />
    </ThemeProvider>,
  );
}

const themeColor = () =>
  document.querySelector('meta[name="theme-color"]')?.getAttribute('content');

describe('ThemeColor', () => {
  let osDark = false;
  const osListeners = new Set<() => void>();

  beforeEach(() => {
    const style = document.createElement('style');
    style.id = 'sidebar-rules';
    style.textContent = sidebarRules();
    document.head.appendChild(style);
    const meta = document.createElement('meta');
    meta.name = 'theme-color';
    meta.content = '#000000';
    document.head.appendChild(meta);
    document.documentElement.className = '';
    vi.mocked(localStorage.getItem).mockReturnValue(null);

    osDark = false;
    osListeners.clear();
    vi.mocked(window.matchMedia).mockImplementation(
      (query: string) =>
        ({
          get matches() {
            return query === '(prefers-color-scheme: dark)' && osDark;
          },
          media: query,
          addListener: (l: () => void) => osListeners.add(l),
          removeListener: (l: () => void) => osListeners.delete(l),
          addEventListener: (_: string, l: () => void) => osListeners.add(l),
          removeEventListener: (_: string, l: () => void) => osListeners.delete(l),
        }) as unknown as MediaQueryList,
    );
  });

  afterEach(() => {
    document.getElementById('sidebar-rules')?.remove();
    document.querySelector('meta[name="theme-color"]')?.remove();
    document.documentElement.className = '';
  });

  it('sets the sidebar colour of each theme the user picks', async () => {
    const user = userEvent.setup();
    renderApp();

    await user.click(screen.getByText('light'));
    await waitFor(() => expect(themeColor()).toBe('#4c1d95'));

    await user.click(screen.getByText('dark'));
    await waitFor(() => expect(themeColor()).toBe('#0c0a1c'));
  });

  it('follows the OS while the theme is system', async () => {
    const user = userEvent.setup();
    renderApp();
    await user.click(screen.getByText('system'));
    await waitFor(() => expect(themeColor()).toBe('#4c1d95'));

    osDark = true;
    act(() => osListeners.forEach((l) => l()));

    await waitFor(() => expect(themeColor()).toBe('#0c0a1c'));
  });
});

// theme-init.js runs before the stylesheet loads, so it repeats the colours;
// this fails when they drift from globals.css.
describe('theme-init.js', () => {
  const script = readFileSync(path.resolve(__dirname, '../../../public/theme-init.js'), 'utf8');

  afterEach(() => {
    document.getElementById('sidebar-rules')?.remove();
    document.querySelector('meta[name="theme-color"]')?.remove();
    document.documentElement.className = '';
    document.documentElement.style.colorScheme = '';
  });

  it.each(['light', 'dark'])('sets the %s sidebar colour before first paint', (theme) => {
    const meta = document.createElement('meta');
    meta.name = 'theme-color';
    meta.content = '#000000';
    document.head.appendChild(meta);
    vi.mocked(localStorage.getItem).mockReturnValue(theme);

    new Function(script)();

    const style = document.createElement('style');
    style.id = 'sidebar-rules';
    style.textContent = sidebarRules();
    document.head.appendChild(style);
    const sidebar = getComputedStyle(document.documentElement).getPropertyValue('--sidebar').trim();
    expect(sidebar).toMatch(/^#[0-9a-f]{6}$/);
    expect(meta.getAttribute('content')).toBe(sidebar);
  });
});

// The manifest, the SPA shell's initial meta and the standalone pages are
// static: they all carry the dark theme's sidebar colour.
describe('static theme colours', () => {
  afterEach(() => {
    document.getElementById('sidebar-rules')?.remove();
    document.documentElement.className = '';
  });

  it('match the dark theme sidebar colour in globals.css', () => {
    const style = document.createElement('style');
    style.id = 'sidebar-rules';
    style.textContent = sidebarRules();
    document.head.appendChild(style);
    document.documentElement.className = 'dark';
    const dark = getComputedStyle(document.documentElement).getPropertyValue('--sidebar').trim();
    expect(dark).toBe('#0c0a1c');

    const frontend = path.resolve(__dirname, '../../..');
    const manifest = JSON.parse(
      readFileSync(path.join(frontend, 'public/manifest.webmanifest'), 'utf8'),
    ) as { theme_color: string; background_color: string };
    expect(manifest.theme_color).toBe(dark);
    expect(manifest.background_color).toBe(dark);

    const html = readFileSync(path.join(frontend, 'index.html'), 'utf8');
    expect(html).toContain(`<meta name="theme-color" content="${dark}" />`);

    // The standalone migrate and setup pages have no theme switching (#1957).
    for (const page of ['migrate', 'setup']) {
      const standalone = readFileSync(path.join(frontend, `../${page}/index.html`), 'utf8');
      expect(standalone, page).toContain(`<meta name="theme-color" content="${dark}">`);
    }
  });
});
