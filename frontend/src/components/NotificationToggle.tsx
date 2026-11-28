import NotificationsActiveIcon from '@mui/icons-material/NotificationsActive';
import NotificationsNoneIcon from '@mui/icons-material/NotificationsNone';
import NotificationsOffIcon from '@mui/icons-material/NotificationsOff';
import IconButton from '@mui/material/IconButton';
import Tooltip from '@mui/material/Tooltip';
import { useTranslation } from 'react-i18next';
import { usePushNotifications } from '../api/push';

/**
 * App bar bell that turns push notifications on or off for this browser.
 * Renders nothing when the browser or the server does not support push.
 */
export function NotificationToggle() {
  const { t } = useTranslation();
  const { state, toggle } = usePushNotifications();

  if (state === 'unavailable') return null;

  const label =
    state === 'blocked'
      ? t('notifications.blocked')
      : toggle.isError
        ? t('notifications.failed')
        : state === 'on'
          ? t('notifications.disable')
          : t('notifications.enable');

  const icon =
    state === 'on' ? (
      <NotificationsActiveIcon fontSize="small" />
    ) : state === 'blocked' ? (
      <NotificationsOffIcon fontSize="small" />
    ) : (
      <NotificationsNoneIcon fontSize="small" />
    );

  return (
    <Tooltip title={label}>
      {/* The span keeps the tooltip working while the button is disabled. */}
      <span>
        <IconButton
          size="small"
          color={toggle.isError ? 'error' : 'inherit'}
          aria-label={label}
          aria-pressed={state === 'on'}
          disabled={state === 'blocked' || toggle.isPending}
          onClick={() => toggle.mutate(state !== 'on')}
        >
          {icon}
        </IconButton>
      </span>
    </Tooltip>
  );
}
