import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, it, expect, vi } from 'vitest';

// public/sw.js is served as is, so it is tested by running its source against
// a fake service worker global.
const source = readFileSync(resolve(__dirname, '../../public/sw.js'), 'utf8');

type Listener = (event: unknown) => void;

interface FakeTab {
  url: string;
  focus: ReturnType<typeof vi.fn>;
  navigate: ReturnType<typeof vi.fn>;
}

function loadWorker(tabs: FakeTab[] = []) {
  const listeners = new Map<string, Listener>();
  const self = {
    location: new URL('https://nexorious.example'),
    addEventListener: (type: string, listener: Listener) => listeners.set(type, listener),
    skipWaiting: vi.fn(),
    registration: { showNotification: vi.fn().mockResolvedValue(undefined) },
    clients: {
      claim: vi.fn().mockResolvedValue(undefined),
      matchAll: vi.fn().mockResolvedValue(tabs),
      openWindow: vi.fn().mockResolvedValue(null),
    },
  };
  new Function('self', source)(self);
  return { self, listeners };
}

function tab(url: string): FakeTab {
  const t: FakeTab = { url, focus: vi.fn(), navigate: vi.fn().mockResolvedValue(undefined) };
  t.focus.mockResolvedValue(t);
  return t;
}

async function click(listeners: Map<string, Listener>, url: string) {
  let done: Promise<unknown> = Promise.resolve();
  listeners.get('notificationclick')!({
    notification: { close: vi.fn(), data: { url } },
    waitUntil: (p: Promise<unknown>) => (done = p),
  });
  await done;
}

describe('service worker', () => {
  it('has no fetch handler, so it never serves the app from a cache', () => {
    const { listeners } = loadWorker();
    expect([...listeners.keys()].sort()).toEqual([
      'activate',
      'install',
      'notificationclick',
      'push',
    ]);
    expect(source).not.toMatch(/caches\./);
  });

  it('shows a push with its title, body and link', async () => {
    const { self, listeners } = loadWorker();
    let done: Promise<unknown> = Promise.resolve();
    listeners.get('push')!({
      data: { json: () => ({ title: 'Sync failed', body: 'Steam', url: '/jobs/j-1' }) },
      waitUntil: (p: Promise<unknown>) => (done = p),
    });
    await done;
    expect(self.registration.showNotification).toHaveBeenCalledWith(
      'Sync failed',
      expect.objectContaining({ body: 'Steam', data: { url: '/jobs/j-1' } }),
    );
  });

  it('focuses an open tab and navigates it to the link', async () => {
    const open = tab('https://nexorious.example/games');
    const { self, listeners } = loadWorker([tab('https://other.example/'), open]);
    await click(listeners, '/jobs/j-1');
    expect(open.focus).toHaveBeenCalled();
    expect(open.navigate).toHaveBeenCalledWith('https://nexorious.example/jobs/j-1');
    expect(self.clients.openWindow).not.toHaveBeenCalled();
  });

  it('opens a new tab when none is open', async () => {
    const { self, listeners } = loadWorker([]);
    await click(listeners, '/profile#notifications');
    expect(self.clients.openWindow).toHaveBeenCalledWith(
      'https://nexorious.example/profile#notifications',
    );
  });

  it('opens a new tab when the open one cannot be navigated', async () => {
    const open = tab('https://nexorious.example/games');
    open.navigate.mockRejectedValue(new TypeError('not controlled'));
    const { self, listeners } = loadWorker([open]);
    await click(listeners, '/review');
    expect(self.clients.openWindow).toHaveBeenCalledWith('https://nexorious.example/review');
  });

  it('never opens another origin', async () => {
    const { self, listeners } = loadWorker([]);
    await click(listeners, 'https://evil.example/x');
    expect(self.clients.openWindow).toHaveBeenCalledWith('https://nexorious.example/dashboard');
  });
});
