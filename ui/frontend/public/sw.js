// Nexorious's service worker. It only shows push notifications and opens their
// link on click. It has no fetch handler and caches nothing, so the app is
// always loaded from the server and never served stale.

self.addEventListener('install', () => {
  self.skipWaiting();
});

self.addEventListener('activate', (event) => {
  event.waitUntil(self.clients.claim());
});

// readMessage reads a push's payload: the title, body and link the server
// sent, or the text of a payload that is not JSON.
function readMessage(data) {
  if (!data) return {};
  try {
    return data.json();
  } catch {
    return { body: data.text() };
  }
}

self.addEventListener('push', (event) => {
  const message = readMessage(event.data);
  event.waitUntil(
    self.registration.showNotification(message.title || 'Nexorious', {
      body: message.body || '',
      icon: '/icon-192.png',
      badge: '/icon-192.png',
      data: { url: message.url || '/dashboard' },
    }),
  );
});

// openLink focuses an open Nexorious tab and navigates it to the link, or
// opens a new tab there. The link is a path; anything resolving to another
// origin opens the dashboard instead.
async function openLink(link) {
  let url = new URL(link, self.location.origin);
  if (url.origin !== self.location.origin) url = new URL('/dashboard', self.location.origin);
  const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
  const tab = windows.find((client) => new URL(client.url).origin === self.location.origin);
  if (tab) {
    try {
      const focused = await tab.focus();
      // navigate() refuses a tab this worker does not control yet.
      await focused.navigate(url.href);
      return;
    } catch {
      // Fall through to a new tab.
    }
  }
  await self.clients.openWindow(url.href);
}

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  event.waitUntil(openLink(event.notification.data?.url || '/dashboard'));
});
