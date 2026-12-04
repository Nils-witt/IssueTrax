// Web Push: registers the service worker (public/sw.js) and manages this
// browser's push subscription.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { request } from './client';
import type { PushSettings } from './types';

/** Whether this browser can receive Web Push at all (needs a secure context). */
export const pushSupported =
  typeof window !== 'undefined' &&
  window.isSecureContext &&
  'serviceWorker' in navigator &&
  'PushManager' in window &&
  'Notification' in window;

const keys = {
  settings: ['push', 'settings'] as const,
  subscription: ['push', 'subscription'] as const,
};

/** Registers the service worker once; later calls reuse the registration. */
let registration: Promise<ServiceWorkerRegistration> | undefined;

function serviceWorker(): Promise<ServiceWorkerRegistration> {
  registration ??= navigator.serviceWorker.register('/sw.js', { scope: '/' }).then(() => navigator.serviceWorker.ready);
  return registration;
}

async function currentSubscription(): Promise<PushSubscription | null> {
  const reg = await serviceWorker();
  return reg.pushManager.getSubscription();
}

/** Thrown when the browser offers the Push API but has no working push service. */
export class PushServiceUnavailableError extends Error {
  constructor(cause: unknown) {
    super('push service not available in this browser', { cause });
    this.name = 'PushServiceUnavailableError';
  }
}

/** The push state of this browser, as shown by the notifications toggle. */
export type PushState = 'unavailable' | 'blocked' | 'off' | 'on';

/**
 * Tracks and changes whether this browser gets push notifications for the
 * signed-in person. `unavailable` means the browser or server does not
 * support push, so nothing should be shown.
 */
export function usePushNotifications() {
  const qc = useQueryClient();

  const settings = useQuery({
    queryKey: keys.settings,
    queryFn: () => request<PushSettings>('GET', '/api/push'),
    staleTime: Infinity,
    enabled: pushSupported,
  });
  const enabled = pushSupported && settings.data?.enabled === true;

  const subscription = useQuery({
    queryKey: keys.subscription,
    queryFn: currentSubscription,
    staleTime: Infinity,
    enabled,
  });

  useNotificationTexts(enabled);

  const toggle = useMutation({
    mutationFn: async (on: boolean) => {
      if (on) {
        await subscribe(settings.data!.publicKey!);
      } else {
        await unsubscribe();
      }
    },
    onSettled: () => qc.invalidateQueries({ queryKey: keys.subscription }),
  });

  let state: PushState = 'unavailable';
  if (enabled && subscription.isSuccess) {
    if (Notification.permission === 'denied') state = 'blocked';
    else state = subscription.data ? 'on' : 'off';
  }

  return { state, toggle };
}

async function subscribe(publicKey: string): Promise<void> {
  if ((await Notification.requestPermission()) !== 'granted') {
    throw new Error('notification permission not granted');
  }

  const reg = await serviceWorker();
  let sub = await reg.pushManager.getSubscription();

  // A subscription made with another server key cannot be reused.
  if (sub && !sameKey(sub.options.applicationServerKey, publicKey)) {
    await sub.unsubscribe();
    sub = null;
  }

  sub ??= await reg.pushManager
    .subscribe({ userVisibleOnly: true, applicationServerKey: publicKey })
    .catch((err: unknown) => {
      // The browser has no push service to register with: Chromium builds
      // without Google API keys cannot reach Firebase Cloud Messaging.
      if (err instanceof DOMException && err.name === 'AbortError') throw new PushServiceUnavailableError(err);
      throw err;
    });
  await request<null>('POST', '/api/push/subscriptions', sub.toJSON());
}

async function unsubscribe(): Promise<void> {
  const sub = await currentSubscription();
  if (!sub) return;

  await request<null>('DELETE', `/api/push/subscriptions?endpoint=${encodeURIComponent(sub.endpoint)}`);
  await sub.unsubscribe();
}

/**
 * Stops push notifications in this browser before signing out, so the next
 * person using it does not get them. Failures are ignored: signing out
 * must not depend on push.
 */
export async function unsubscribeBeforeSignOut(): Promise<void> {
  if (!pushSupported || !(await navigator.serviceWorker.getRegistration('/'))) return;
  await unsubscribe().catch(() => undefined);
}

function sameKey(key: ArrayBuffer | null, publicKey: string): boolean {
  if (!key) return false;
  const b64 = btoa(String.fromCharCode(...new Uint8Array(key)))
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=+$/, '');
  return b64 === publicKey;
}

/**
 * Sends the notification texts in the app's language to the service
 * worker, now and whenever the language changes.
 */
function useNotificationTexts(enabled: boolean) {
  const { t, i18n } = useTranslation();

  useEffect(() => {
    if (!enabled) return;

    void serviceWorker().then((reg) =>
      reg.active?.postMessage({
        type: 'texts',
        texts: {
          // Raw templates: the service worker fills in the placeholders.
          assigned: t('notifications.assigned', { skipInterpolation: true }),
          status: t('notifications.status', { skipInterpolation: true }),
          comment: t('notifications.comment', { skipInterpolation: true }),
          someone: t('notifications.someone'),
          statuses: {
            draft: t('status.draft'),
            open: t('status.open'),
            closed: t('status.closed'),
            archived: t('status.archived'),
          },
        },
      }),
    );
  }, [enabled, t, i18n.resolvedLanguage]);
}
