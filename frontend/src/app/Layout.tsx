import MenuIcon from '@mui/icons-material/Menu';
import AppBar from '@mui/material/AppBar';
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import Container from '@mui/material/Container';
import Divider from '@mui/material/Divider';
import Drawer from '@mui/material/Drawer';
import IconButton from '@mui/material/IconButton';
import List from '@mui/material/List';
import ListItemButton from '@mui/material/ListItemButton';
import ListItemText from '@mui/material/ListItemText';
import MenuItem from '@mui/material/MenuItem';
import Select from '@mui/material/Select';
import Toolbar from '@mui/material/Toolbar';
import Typography from '@mui/material/Typography';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, Outlet, useLocation, useMatches } from 'react-router';
import { signOut } from '../api/client';
import { unsubscribeBeforeSignOut } from '../api/push';
import { useMe, useVersion } from '../api/hooks';
import { useLiveUpdates } from '../api/live';
import { ErrorMessage } from '../components/ErrorMessage';
import { Loading } from '../components/Loading';
import { NotificationToggle } from '../components/NotificationToggle';
import { languages, type Language } from '../i18n';

/**
 * App frame. Every page needs a session: without one the API answers 401
 * and the client redirects to /auth/login, so pages only render signed in.
 */
export function Layout() {
  const { t } = useTranslation();
  const me = useMe();
  useLiveUpdates(me.isSuccess);
  // Routes opt into using the whole viewport width with `handle: { fullWidth: true }`.
  const fullWidth = useMatches().some((m) => (m.handle as { fullWidth?: boolean } | undefined)?.fullWidth);
  const { pathname } = useLocation();
  // Below the md breakpoint the nav collapses into a drawer behind a menu button.
  const [menuOpen, setMenuOpen] = useState(false);

  // `match` lists extra path prefixes that mark an item active; Issues lives
  // under the project list (/) and the project pages (/p/…, /projects/…).
  const navItems: { to: string; label: string; match?: string[] }[] = [
    { to: '/', label: t('issues.tab'), match: ['/p/', '/projects/'] },
    { to: '/storages', label: t('storages.nav') },
    { to: '/item-types', label: t('itemTypes.nav') },
    { to: '/manufacturers', label: t('catalog.nav') },
    { to: '/service-accounts', label: t('serviceAccounts.nav') },
    ...(me.data?.admin ? [{ to: '/audit-log', label: t('auditLog.nav') }] : []),
    { to: '/api-docs', label: t('app.apiDocs') },
  ];

  const handleSignOut = () => void unsubscribeBeforeSignOut().then(signOut);

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', minHeight: '100vh' }}>
      <AppBar position="static" color="default" elevation={0} sx={{ borderBottom: 1, borderColor: 'divider' }}>
        <Toolbar variant="dense" sx={{ gap: { xs: 1, md: 2 } }}>
          <IconButton
            edge="start"
            color="inherit"
            aria-label={t('app.menu')}
            onClick={() => setMenuOpen(true)}
            sx={{ display: { md: 'none' } }}
          >
            <MenuIcon />
          </IconButton>
          <Typography
            component={Link}
            to="/"
            variant="h6"
            noWrap
            sx={{ fontWeight: 700, color: 'inherit', textDecoration: 'none', flexGrow: 1, minWidth: 0 }}
          >
            {t('app.name')}
          </Typography>
          <Box sx={{ display: { xs: 'none', md: 'flex' }, alignItems: 'center', gap: 2 }}>
            {navItems.map((item) => (
              <Button key={item.to} component={Link} to={item.to} size="small" color="inherit">
                {item.label}
              </Button>
            ))}
            <LanguageSelect />
          </Box>
          {me.data && (
            <>
              <NotificationToggle email={me.data.email} />
              <Box sx={{ display: { xs: 'none', md: 'flex' }, alignItems: 'center', gap: 2 }}>
                <Typography variant="body2" title={me.data.email} noWrap>
                  {me.data.displayName}
                </Typography>
                <Button size="small" color="inherit" onClick={handleSignOut}>
                  {t('app.signOut')}
                </Button>
              </Box>
            </>
          )}
        </Toolbar>
      </AppBar>
      <Drawer open={menuOpen} onClose={() => setMenuOpen(false)} sx={{ display: { md: 'none' } }}>
        <Box sx={{ width: 260, display: 'flex', flexDirection: 'column', height: '100%' }} role="navigation">
          {me.data && (
            <Box sx={{ px: 2, py: 1.5 }}>
              <Typography variant="subtitle2" noWrap>
                {me.data.displayName}
              </Typography>
              <Typography variant="caption" color="text.secondary" noWrap component="div">
                {me.data.email}
              </Typography>
            </Box>
          )}
          <Divider />
          <List onClick={() => setMenuOpen(false)}>
            {navItems.map((item) => (
              <ListItemButton
                key={item.to}
                component={Link}
                to={item.to}
                selected={isActive(pathname, item)}
              >
                <ListItemText primary={item.label} />
              </ListItemButton>
            ))}
          </List>
          <Box sx={{ flexGrow: 1 }} />
          <Divider />
          <Box sx={{ px: 2, py: 1, display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
            <Typography variant="body2">{t('app.language')}</Typography>
            <LanguageSelect />
          </Box>
          {me.data && (
            <List disablePadding>
              <ListItemButton onClick={handleSignOut}>
                <ListItemText primary={t('app.signOut')} />
              </ListItemButton>
            </List>
          )}
        </Box>
      </Drawer>
      <Container component="main" maxWidth={fullWidth ? false : 'lg'} sx={{ pt: 3, pb: 8, flexGrow: 1 }}>
        {me.isPending && <Loading />}
        {me.isError && <ErrorMessage error={me.error} />}
        {me.isSuccess && <Outlet />}
      </Container>
      <Footer />
    </Box>
  );
}

function isActive(pathname: string, item: { to: string; match?: string[] }) {
  if (pathname === item.to) return true;
  const prefixes = item.match ?? [`${item.to}/`];
  return prefixes.some((p) => pathname.startsWith(p));
}

function LanguageSelect() {
  const { t, i18n } = useTranslation();
  return (
    <Select
      size="small"
      variant="standard"
      disableUnderline
      value={i18n.resolvedLanguage ?? languages[0]}
      onChange={(e) => void i18n.changeLanguage(e.target.value as Language)}
      inputProps={{ 'aria-label': t('app.language') }}
    >
      {languages.map((l) => (
        <MenuItem key={l} value={l}>
          {l.toUpperCase()}
        </MenuItem>
      ))}
    </Select>
  );
}

/**
 * Shows the build the server runs: the git tag (or `git describe` output
 * such as v1.2.0-3-gabc1234), falling back to the commit for untagged builds.
 */
function Footer() {
  const { data } = useVersion();
  if (!data) return null;

  const label = data.version !== 'dev' ? data.version : data.commit !== 'unknown' ? data.commit : 'dev';

  return (
    <Box component="footer" sx={{ borderTop: 1, borderColor: 'divider', py: 1.5, textAlign: 'center' }}>
      <Typography variant="caption" color="text.secondary" title={`commit ${data.commit}`} sx={{ fontFamily: 'monospace' }}>
        {label}
      </Typography>
    </Box>
  );
}
