import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { RouterProvider, createRouter } from '@tanstack/react-router';
import { z } from 'zod';
import './i18n';
import { routeTree } from './routeTree.gen';

// The server's Content-Security-Policy forbids eval. Zod would otherwise probe
// for it with new Function, which the browser reports as a violation even
// though Zod catches the error and falls back to this same path.
z.config({ jitless: true });

const router = createRouter({ routeTree });

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>,
);
