import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { afterEach, beforeAll, afterAll, vi } from 'vitest';
import type React from 'react';
import { toast } from 'sonner';
import { server } from './mocks/server';
// The real English catalog, so text queries match the English strings.
import '@/i18n';

// Establish API mocking before all tests
beforeAll(() => {
  server.listen({ onUnhandledFrame: 'error' });
});

// Reset any request handlers that we may add during the tests,
// so they don't affect other tests
afterEach(() => {
  cleanup();
  server.resetHandlers();
  vi.mocked(toast.success).mockClear();
  vi.mocked(toast.error).mockClear();
  vi.mocked(toast.info).mockClear();
});

// Clean up after the tests are finished
afterAll(() => {
  server.close();
});

// Toasts are asserted through these spies; no test renders the Toaster.
vi.mock('sonner', () => ({
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
  Toaster: () => null,
}));

// Mock @tanstack/react-router for tests
vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>();
  return {
    ...actual,
    useNavigate: () => vi.fn(),
    useParams: () => ({}),
    useSearch: () => ({}),
    useRouterState: vi.fn((opts?: { select?: (s: unknown) => unknown }) => {
      const state = { location: { pathname: '/', search: '', hash: '' } };
      return opts?.select ? opts.select(state) : state;
    }),
    Link: ({
      children,
      to,
      params,
      hash,
      ...props
    }: {
      children: React.ReactNode;
      to: string;
      params?: Record<string, string>;
      hash?: string;
      [key: string]: unknown;
    }) => {
      // eslint-disable-next-line @typescript-eslint/no-require-imports
      const React = require('react');
      let href = to;
      if (params && typeof params === 'object') {
        for (const [key, value] of Object.entries(params)) {
          href = href.replace(`$${key}`, String(value));
        }
      }
      if (hash) href += `#${hash}`;
      return React.createElement('a', { href, ...props }, children);
    },
  };
});

// Mock localStorage
const localStorageMock = {
  getItem: vi.fn(),
  setItem: vi.fn(),
  removeItem: vi.fn(),
  clear: vi.fn(),
  length: 0,
  key: vi.fn(),
};

Object.defineProperty(window, 'localStorage', {
  value: localStorageMock,
});

// Mock sessionStorage — Map-backed so it behaves like real storage (some tests
// round-trip values through it, e.g. games_list_return_url), while still being
// vi.fn() spies that tests can assert on or override per-call.
const sessionStore = new Map<string, string>();
const sessionStorageMock = {
  getItem: vi.fn((key: string) => sessionStore.get(key) ?? null),
  setItem: vi.fn((key: string, value: string) => {
    sessionStore.set(key, value);
  }),
  removeItem: vi.fn((key: string) => {
    sessionStore.delete(key);
  }),
  clear: vi.fn(() => {
    sessionStore.clear();
  }),
  length: 0,
  key: vi.fn(),
};

Object.defineProperty(window, 'sessionStorage', {
  value: sessionStorageMock,
});

// Mock matchMedia
Object.defineProperty(window, 'matchMedia', {
  writable: true,
  value: vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: vi.fn(),
    removeListener: vi.fn(),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    dispatchEvent: vi.fn(),
  })),
});

// Mock ResizeObserver
class ResizeObserverMock {
  observe = vi.fn();
  unobserve = vi.fn();
  disconnect = vi.fn();
}

Object.defineProperty(window, 'ResizeObserver', {
  value: ResizeObserverMock,
});

// Mock IntersectionObserver
class IntersectionObserverMock {
  observe = vi.fn();
  unobserve = vi.fn();
  disconnect = vi.fn();
  root = null;
  rootMargin = '';
  thresholds = [];
}

Object.defineProperty(window, 'IntersectionObserver', {
  value: IntersectionObserverMock,
});

// @testing-library/user-event v14's `setup()` unconditionally swaps
// `navigator.clipboard` for its own internal stub. That clobbers any clipboard
// spy a test installs in `beforeEach` (e.g. `Object.assign(navigator, {
// clipboard: { writeText: vi.fn() } })`), so assertions on the spy never fire.
// Wrap `setup()` to preserve whatever clipboard the test already installed:
// snapshot it before delegating, then restore it afterwards.
vi.mock('@testing-library/user-event', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@testing-library/user-event')>();
  const realSetup = actual.default.setup.bind(actual.default);
  const wrappedSetup: typeof actual.default.setup = (options) => {
    const preserved = Object.getOwnPropertyDescriptor(navigator, 'clipboard');
    const api = realSetup(options);
    if (preserved) {
      Object.defineProperty(navigator, 'clipboard', preserved);
    }
    return api;
  };
  const wrapped = { ...actual.default, setup: wrappedSetup };
  return { ...actual, default: wrapped, userEvent: wrapped };
});

// Mock scrollIntoView for cmdk and other components that use it
Element.prototype.scrollIntoView = vi.fn();

// JSDOM 29 doesn't implement document.elementFromPoint; TipTap's Placeholder extension
// calls posAtCoords() during plugin initialisation which hits this method.
document.elementFromPoint = vi.fn().mockReturnValue(null);

// Nor the layout of a text range, which a focused TipTap editor scrolls to.
Range.prototype.getClientRects = () => [] as unknown as DOMRectList;
Range.prototype.getBoundingClientRect = () => new DOMRect();

// Mock hasPointerCapture for Radix UI components
Element.prototype.hasPointerCapture = vi.fn(() => false);
Element.prototype.setPointerCapture = vi.fn();
Element.prototype.releasePointerCapture = vi.fn();

// Export the storage mocks for test access
export { localStorageMock, sessionStorageMock };
