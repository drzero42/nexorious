import { useEffect } from 'react';
import { createRootRoute, Outlet } from '@tanstack/react-router';
import { ThemeProvider } from 'next-themes';
import { toast } from 'sonner';
import { Toaster } from '@/components/ui/sonner';
import { QueryProvider, AuthProvider } from '@/providers';
import { DocumentTitle, DocumentTitleProvider } from '@/lib/document-title';
import { takeRestoreOutcome } from '@/lib/server-restart';
import { i18n } from '@/i18n';
import { NotFoundPage } from '@/components/not-found/not-found-page';
import { ThemeColor } from '@/components/theme/theme-color';
import { AuthenticatedLayout } from './_authenticated';
import '@fontsource/geist-sans/400.css';
import '@fontsource/geist-sans/500.css';
import '@fontsource/geist-sans/600.css';
import '@fontsource/geist-sans/700.css';
import '@fontsource/geist-mono/400.css';
import '@fontsource-variable/archivo/wdth.css';
import '@/styles/globals.css';

export const Route = createRootRoute({
  head: () => ({
    meta: [{ title: i18n.t('appName', { ns: 'shell' }) }],
  }),
  component: RootComponent,
  // An unknown URL: the root stays (its providers are needed) and this takes
  // the place of its Outlet, inside the signed-in app shell.
  notFoundComponent: () => (
    <AuthenticatedLayout>
      <NotFoundPage />
    </AuthenticatedLayout>
  ),
});

function RootComponent() {
  // A restore ends with the server restarting and the page loading afresh;
  // show the outcome the restore dialog kept for this load.
  useEffect(() => {
    const outcome = takeRestoreOutcome();
    if (outcome) toast[outcome.kind](outcome.message, { duration: 15_000 });
  }, []);

  return (
    <QueryProvider>
      {/* next-themes always renders an inline <script> meant for server
          rendering; React never runs it in this client-only SPA and logs an
          error for it. A non-JavaScript type makes it an inert data block.
          public/theme-init.js applies the stored theme before the bundle
          loads and repeats attribute, storageKey and defaultTheme: change
          them together. */}
      <ThemeProvider
        attribute="class"
        storageKey="theme"
        defaultTheme="system"
        enableSystem
        scriptProps={{ type: 'application/json' }}
      >
        <ThemeColor />
        <AuthProvider>
          <DocumentTitleProvider>
            <DocumentTitle />
            <Outlet />
            <Toaster />
          </DocumentTitleProvider>
        </AuthProvider>
      </ThemeProvider>
    </QueryProvider>
  );
}
