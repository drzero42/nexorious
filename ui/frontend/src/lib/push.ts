// Browser push: whether this browser can turn it on, turning it on, and
// turning it off when its user logs out. The service worker that shows the
// notifications is public/sw.js.

import type { PushSubscriptionBody } from '@/api/notifications';

/** Why push cannot be turned on in this browser. */
export type PushBlocker = 'insecure' | 'iosNotInstalled' | 'unsupported' | 'denied';

const SERVICE_WORKER_URL = '/sw.js';

function isIOS(): boolean {
  const ua = navigator.userAgent;
  // iPadOS asks for desktop sites and says Macintosh; only it has touch there.
  return /iPhone|iPad|iPod/.test(ua) || (ua.includes('Macintosh') && navigator.maxTouchPoints > 1);
}

function isInstalledApp(): boolean {
  const standalone = window.matchMedia?.('(display-mode: standalone)').matches ?? false;
  return standalone || (navigator as Navigator & { standalone?: boolean }).standalone === true;
}

function hasPushSupport(): boolean {
  return 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;
}

/**
 * pushBlocker returns why push cannot be turned on here, or null when it can.
 * A page served over plain HTTP (other than localhost) cannot use a service
 * worker; iOS and iPadOS only offer push to an app added to the home screen.
 */
export function pushBlocker(): PushBlocker | null {
  if (!window.isSecureContext) return 'insecure';
  if (isIOS() && !isInstalledApp()) return 'iosNotInstalled';
  if (!hasPushSupport()) return 'unsupported';
  if (Notification.permission === 'denied') return 'denied';
  return null;
}

/** The browser's answer when it was asked for permission and did not grant it. */
export class PushPermissionError extends Error {
  constructor(readonly permission: NotificationPermission) {
    super(`notification permission ${permission}`);
  }
}

function base64UrlToBytes(value: string): Uint8Array<ArrayBuffer> {
  const base64 = (value + '='.repeat((4 - (value.length % 4)) % 4))
    .replace(/-/g, '+')
    .replace(/_/g, '/');
  const raw = atob(base64);
  const bytes = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i);
  return bytes;
}

function sameKey(a: ArrayBuffer | null, b: Uint8Array): boolean {
  if (!a || a.byteLength !== b.byteLength) return false;
  const view = new Uint8Array(a);
  return view.every((byte, i) => byte === b[i]);
}

/**
 * requestPushPermission asks for notification permission. Call it first in a
 * click handler: browsers only ask in answer to a user's gesture.
 */
export async function requestPushPermission(): Promise<void> {
  const permission = await Notification.requestPermission();
  if (permission !== 'granted') throw new PushPermissionError(permission);
}

/**
 * subscribeThisBrowser registers the service worker and subscribes this
 * browser with the server's public key, reusing its subscription when it was
 * made with that key. Permission must already be granted.
 */
export async function subscribeThisBrowser(publicKey: string): Promise<PushSubscriptionBody> {
  const key = base64UrlToBytes(publicKey);
  await navigator.serviceWorker.register(SERVICE_WORKER_URL, { scope: '/' });
  const registration = await navigator.serviceWorker.ready;
  let subscription = await registration.pushManager.getSubscription();
  // A subscription made with another server key cannot receive this server's pushes.
  if (subscription && !sameKey(subscription.options.applicationServerKey, key)) {
    await subscription.unsubscribe();
    subscription = null;
  }
  subscription ??= await registration.pushManager.subscribe({
    userVisibleOnly: true,
    applicationServerKey: key,
  });
  return subscription.toJSON() as PushSubscriptionBody;
}

/**
 * unsubscribeThisBrowser turns push off in this browser, and returns the
 * endpoint it had so the server can delete its push channel; null when push
 * was not on here.
 */
export async function unsubscribeThisBrowser(): Promise<string | null> {
  // Logging out must not fail on push, so every failure here is swallowed.
  let subscription: PushSubscription | null | undefined;
  try {
    if (!('serviceWorker' in navigator)) return null;
    const registration = await navigator.serviceWorker.getRegistration('/');
    subscription = await registration?.pushManager.getSubscription();
  } catch {
    return null;
  }
  if (!subscription) return null;
  try {
    await subscription.unsubscribe();
  } catch {
    // The server still deletes the channel; a later push would be refused anyway.
  }
  return subscription.endpoint;
}
