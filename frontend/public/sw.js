// IssueTrax service worker: shows Web Push notifications about issues.
//
// Push messages carry data (see PushMessage in docs/openapi.yaml), not
// text. The app posts its current translations here ({type: 'texts'}), so
// notifications use the language chosen in the app; they are kept in the
// Cache API because a service worker is stopped between events.

const TEXTS_CACHE = 'issuetrax-texts';
const TEXTS_URL = '/__issuetrax/notification-texts';

/** Used until the app has sent its translations. */
const FALLBACK_TEXTS = {
  assigned: 'Assigned to you by {{actor}}.',
  status: 'Status set to {{status}} by {{actor}}.',
  comment: '{{actor}} commented: {{excerpt}}',
  someone: 'Someone',
  statuses: { draft: 'Draft', open: 'Open', closed: 'Closed', archived: 'Archived' },
};

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()));

self.addEventListener('message', (event) => {
  if (event.data?.type === 'texts') {
    event.waitUntil(saveTexts(event.data.texts));
  }
});

self.addEventListener('push', (event) => {
  event.waitUntil(showNotification(event.data));
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  event.waitUntil(openApp(event.notification.data?.url ?? '/'));
});

// The push service replaced the subscription (e.g. it expired): subscribe
// again with the same key and tell the server.
self.addEventListener('pushsubscriptionchange', (event) => {
  event.waitUntil(resubscribe(event.oldSubscription, event.newSubscription));
});

async function saveTexts(texts) {
  const cache = await caches.open(TEXTS_CACHE);
  await cache.put(TEXTS_URL, new Response(JSON.stringify(texts), { headers: { 'Content-Type': 'application/json' } }));
}

async function loadTexts() {
  try {
    const cache = await caches.open(TEXTS_CACHE);
    const res = await cache.match(TEXTS_URL);
    if (res) return { ...FALLBACK_TEXTS, ...(await res.json()) };
  } catch {
    // Fall through to the defaults.
  }
  return FALLBACK_TEXTS;
}

/** Fills {{name}} placeholders from values. */
function format(template, values) {
  return template.replace(/\{\{(\w+)\}\}/g, (_, name) => values[name] ?? '');
}

async function showNotification(data) {
  let msg;
  try {
    msg = data?.json();
  } catch {
    msg = undefined;
  }
  if (!msg?.kind || !msg.key) return;

  const texts = await loadTexts();
  const template = texts[msg.kind];
  if (!template) return;

  const body = format(template, {
    actor: msg.actor || texts.someone,
    status: texts.statuses?.[msg.status] ?? msg.status ?? '',
    excerpt: msg.excerpt ?? '',
  });

  await self.registration.showNotification(`${msg.key}: ${msg.title}`, {
    body,
    icon: '/favicon.svg',
    // One notification per issue: a newer one replaces the older.
    tag: `issue:${msg.key}`,
    renotify: true,
    data: { url: msg.url },
  });
}

async function openApp(path) {
  const url = new URL(path, self.location.origin);
  // Only ever open app pages.
  if (url.origin !== self.location.origin) return;

  const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
  for (const client of windows) {
    if (new URL(client.url).origin === url.origin && 'focus' in client) {
      await client.focus();
      if ('navigate' in client) await client.navigate(url.href);
      return;
    }
  }
  await self.clients.openWindow(url.href);
}

async function resubscribe(oldSubscription, newSubscription) {
  let subscription = newSubscription;
  if (!subscription) {
    const settings = await fetch('/api/push', { headers: { Accept: 'application/json' } }).then((r) => (r.ok ? r.json() : null));
    if (!settings?.enabled) return;
    subscription = await self.registration.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: settings.publicKey,
    });
  }

  await fetch('/api/push/subscriptions', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(subscription.toJSON()),
  });

  if (oldSubscription?.endpoint && oldSubscription.endpoint !== subscription.endpoint) {
    await fetch(`/api/push/subscriptions?endpoint=${encodeURIComponent(oldSubscription.endpoint)}`, { method: 'DELETE' });
  }
}
