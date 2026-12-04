import NotificationsActiveIcon from '@mui/icons-material/NotificationsActive';
import NotificationsNoneIcon from '@mui/icons-material/NotificationsNone';
import IconButton from '@mui/material/IconButton';
import ListItemText from '@mui/material/ListItemText';
import Menu from '@mui/material/Menu';
import MenuItem from '@mui/material/MenuItem';
import Switch from '@mui/material/Switch';
import Tooltip from '@mui/material/Tooltip';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useEmailNotifications } from '../api/email';
import { PushServiceUnavailableError, usePushNotifications } from '../api/push';

/**
 * App bar bell with a menu that turns notifications on or off: push
 * notifications for this browser and notification emails for the
 * signed-in person. Each entry shows only when the browser and server
 * support it; with neither, nothing is rendered.
 */
export function NotificationToggle({ email: address }: { email: string }) {
  const { t } = useTranslation();
  const menuId = useId();
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const push = usePushNotifications();
  const email = useEmailNotifications();

  const showPush = push.state !== 'unavailable';
  const showEmail = email.settings.data?.available === true && address !== '';
  if (!showPush && !showEmail) return null;

  const pushOn = push.state === 'on';
  const emailOn = showEmail && email.settings.data?.enabled === true;
  const failed = push.toggle.isError || email.toggle.isError;

  const pushHint =
    push.state === 'blocked'
      ? t('notifications.blocked')
      : push.toggle.error instanceof PushServiceUnavailableError
        ? t('notifications.noPushService')
        : push.toggle.isError
          ? t('notifications.failed')
          : undefined;

  const emailHint = email.toggle.isError ? t('notifications.emailFailed') : t('notifications.emailTo', { email: address });

  return (
    <>
      <Tooltip title={t('notifications.menu')}>
        <IconButton
          size="small"
          color={failed ? 'error' : 'inherit'}
          aria-label={t('notifications.menu')}
          aria-haspopup="true"
          aria-controls={anchor ? menuId : undefined}
          aria-expanded={anchor ? true : undefined}
          onClick={(e) => setAnchor(e.currentTarget)}
        >
          {pushOn || emailOn ? <NotificationsActiveIcon fontSize="small" /> : <NotificationsNoneIcon fontSize="small" />}
        </IconButton>
      </Tooltip>
      <Menu
        id={menuId}
        anchorEl={anchor}
        open={anchor !== null}
        onClose={() => setAnchor(null)}
        slotProps={{ paper: { sx: { maxWidth: 360 } } }}
      >
        {showPush && (
          <MenuItem
            role="menuitemcheckbox"
            aria-checked={pushOn}
            disabled={push.state === 'blocked' || push.toggle.isPending}
            onClick={() => push.toggle.mutate(!pushOn)}
          >
            <ListItemText
              primary={t('notifications.browser')}
              secondary={pushHint}
              slotProps={{
                secondary: { color: push.toggle.isError ? 'error' : 'text.secondary', sx: { whiteSpace: 'normal' } },
              }}
            />
            <Switch edge="end" size="small" checked={pushOn} tabIndex={-1} slotProps={{ input: { 'aria-hidden': true } }} />
          </MenuItem>
        )}
        {showEmail && (
          <MenuItem
            role="menuitemcheckbox"
            aria-checked={emailOn}
            disabled={email.toggle.isPending}
            onClick={() => email.toggle.mutate(!emailOn)}
          >
            <ListItemText
              primary={t('notifications.email')}
              secondary={emailHint}
              slotProps={{
                secondary: { color: email.toggle.isError ? 'error' : 'text.secondary', sx: { whiteSpace: 'normal' } },
              }}
            />
            <Switch edge="end" size="small" checked={emailOn} tabIndex={-1} slotProps={{ input: { 'aria-hidden': true } }} />
          </MenuItem>
        )}
      </Menu>
    </>
  );
}
