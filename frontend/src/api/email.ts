// Notification emails: whether the signed-in person gets them.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { request } from './client';
import type { EmailSettings } from './types';

const key = ['email', 'settings'] as const;
const path = '/api/me/email-notifications';

/** Reads and changes the signed-in person's notification email setting. */
export function useEmailNotifications() {
  const qc = useQueryClient();

  const settings = useQuery({
    queryKey: key,
    queryFn: () => request<EmailSettings>('GET', path),
    staleTime: Infinity,
  });

  const toggle = useMutation({
    mutationFn: (enabled: boolean) => request<EmailSettings>('PUT', path, { enabled }),
    onSuccess: (data) => qc.setQueryData(key, data),
  });

  return { settings, toggle };
}
