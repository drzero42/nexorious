// Apply the stored theme before the bundle loads, so the page never flashes
// the wrong one. Mirrors next-themes (attribute "class", storage key "theme",
// default "system"); see routes/__root.tsx. A file, not an inline script:
// the server's Content-Security-Policy allows no inline script.
/* global localStorage, matchMedia, document */
try {
  var theme = localStorage.getItem('theme') || 'system';
  if (theme === 'system')
    theme = matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  if (theme === 'light' || theme === 'dark') {
    document.documentElement.classList.add(theme);
    document.documentElement.style.colorScheme = theme;
    // The status bar takes the theme's --sidebar colour (globals.css), which
    // is not loaded yet; components/theme/theme-color.tsx keeps it in step.
    var themeColor = document.querySelector('meta[name="theme-color"]');
    if (themeColor) themeColor.setAttribute('content', theme === 'dark' ? '#0c0a1c' : '#4c1d95');
  }
} catch {
  // No storage access: the app applies the default theme once it loads.
}
