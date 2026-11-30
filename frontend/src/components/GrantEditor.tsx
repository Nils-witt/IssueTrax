import Autocomplete from '@mui/material/Autocomplete';
import Checkbox from '@mui/material/Checkbox';
import Chip from '@mui/material/Chip';
import FormControlLabel from '@mui/material/FormControlLabel';
import Radio from '@mui/material/Radio';
import RadioGroup from '@mui/material/RadioGroup';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TableRow from '@mui/material/TableRow';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import { useEffect, useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { useProjects } from '../api/hooks';
import type { Grant, Scope } from '../api/types';
import { grantsNothing, implied, normalizeScopes } from '../lib/grants';

type Area = 'projects' | 'issues' | 'comments' | 'attachments' | 'storage' | 'catalog' | 'users';

/** The scope table's rows: what can be read and written per area. */
const areas: { area: Area; read?: Scope; write?: Scope }[] = [
  { area: 'projects', read: 'projects:read', write: 'projects:write' },
  { area: 'issues', read: 'issues:read', write: 'issues:write' },
  { area: 'comments', write: 'comments:write' },
  { area: 'attachments', write: 'attachments:write' },
  { area: 'storage', read: 'storage:read', write: 'storage:write' },
  { area: 'catalog', read: 'catalog:read', write: 'catalog:write' },
  { area: 'users', read: 'users:read' },
];

interface GrantEditorProps {
  value: Grant;
  onChange: (grant: Grant) => void;
  /**
   * The account's grant when editing a key: scopes and projects outside it
   * are not offered, and the "all" options mean "all of the account's".
   */
  limit?: Grant;
  /** Validation errors for "scopes" / "projects", if any. */
  scopesError?: string;
  projectsError?: string;
}

/** Edits a grant: a scope table plus which projects the project scopes reach. */
export function GrantEditor({ value, onChange, limit, scopesError, projectsError }: GrantEditorProps) {
  const { t } = useTranslation();
  const forKey = !!limit;
  const allowedScope = (s: Scope) => !limit || limit.allScopes || limit.scopes.includes(s);

  const selected = new Set(value.scopes);
  const forced = new Set(value.scopes.map((s) => implied[s]).filter((s): s is Scope => !!s));

  function toggle(scope: Scope, on: boolean) {
    const next = on ? [...value.scopes, scope] : value.scopes.filter((s) => s !== scope);

    onChange({ ...value, scopes: normalizeScopes(next) });
  }

  function scopeBox(scope: Scope | undefined, label: string) {
    if (!scope) return null;

    const checked = value.allScopes || selected.has(scope);
    const disabled = value.allScopes || forced.has(scope) || !allowedScope(scope);

    return (
      <Checkbox
        size="small"
        checked={checked && allowedScope(scope)}
        disabled={disabled}
        onChange={(e) => toggle(scope, e.target.checked)}
        slotProps={{ input: { 'aria-label': `${label}: ${scope}` } }}
      />
    );
  }

  return (
    <Stack spacing={2}>
      <Stack spacing={0.5}>
        <Typography variant="subtitle2" component="h3">
          {t('grants.scopes')}
        </Typography>
        <FormControlLabel
          control={
            <Checkbox
              checked={value.allScopes}
              onChange={(e) => onChange({ ...value, allScopes: e.target.checked, scopes: e.target.checked ? [] : value.scopes })}
            />
          }
          label={forKey ? t('grants.allScopesKey') : t('grants.allScopes')}
        />
        <Table size="small" aria-label={t('grants.scopes')}>
          <TableHead>
            <TableRow>
              <TableCell>{t('grants.area')}</TableCell>
              <TableCell align="center">{t('grants.read')}</TableCell>
              <TableCell align="center">{t('grants.write')}</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {areas.map(({ area, read, write }) => (
              <TableRow key={area}>
                <TableCell>{t(`grants.areas.${area}`)}</TableCell>
                <TableCell align="center" padding="checkbox">
                  {scopeBox(read, t(`grants.areas.${area}`))}
                </TableCell>
                <TableCell align="center" padding="checkbox">
                  {scopeBox(write, t(`grants.areas.${area}`))}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        {scopesError && (
          <Typography variant="body2" color="error">
            {scopesError}
          </Typography>
        )}
      </Stack>

      <ProjectsEditor value={value} onChange={onChange} limit={limit} error={projectsError} />
    </Stack>
  );
}

function ProjectsEditor({
  value,
  onChange,
  limit,
  error,
}: {
  value: Grant;
  onChange: (grant: Grant) => void;
  limit?: Grant;
  error?: string;
}) {
  const { t } = useTranslation();
  const projects = useProjects();
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = projects;

  // The picker offers every project, so load them all.
  useEffect(() => {
    if (hasNextPage && !isFetchingNextPage) void fetchNextPage();
  }, [hasNextPage, isFetchingNextPage, fetchNextPage]);

  const names = useMemo(
    () => new Map((projects.data?.pages ?? []).flatMap((p) => p.items).map((p) => [p.key, p.name])),
    [projects.data],
  );

  const options = limit && !limit.allProjects ? limit.projects : [...names.keys()];

  return (
    <Stack spacing={1}>
      <Typography variant="subtitle2" component="h3">
        {t('grants.projects')}
      </Typography>
      <Typography variant="body2" color="text.secondary">
        {t('grants.projectsHint')}
      </Typography>
      <RadioGroup
        value={value.allProjects ? 'all' : 'some'}
        onChange={(e) => onChange({ ...value, allProjects: e.target.value === 'all', projects: e.target.value === 'all' ? [] : value.projects })}
      >
        <FormControlLabel value="all" control={<Radio size="small" />} label={limit ? t('grants.allProjectsKey') : t('grants.allProjects')} />
        <FormControlLabel value="some" control={<Radio size="small" />} label={t('grants.someProjects')} />
      </RadioGroup>
      {!value.allProjects && (
        <Autocomplete
          multiple
          size="small"
          options={options}
          value={value.projects}
          onChange={(_, keys) => onChange({ ...value, projects: [...keys].sort() })}
          getOptionLabel={(key) => (names.has(key) ? `${key} · ${names.get(key)}` : key)}
          loading={projects.isPending}
          renderValue={(keys, getItemProps) =>
            keys.map((key, index) => {
              const { key: itemKey, ...props } = getItemProps({ index });

              return <Chip key={itemKey} size="small" label={key} {...props} />;
            })
          }
          renderInput={(params) => (
            <TextField {...params} label={t('grants.pickProjects')} error={!!error} helperText={error} />
          )}
        />
      )}
    </Stack>
  );
}

/** Shows a grant compactly as chips. */
export function GrantSummary({ grant, forKey }: { grant: Grant; forKey?: boolean }) {
  const { t } = useTranslation();

  if (forKey && grant.allScopes && grant.allProjects) {
    return (
      <Typography variant="body2" color="text.secondary">
        {t('grants.inherits')}
      </Typography>
    );
  }

  if (!forKey && grantsNothing(grant)) {
    return <Chip size="small" color="warning" variant="outlined" label={t('grants.none')} />;
  }

  // Implied reads add nothing to read.
  const shown = grant.scopes.filter((s) => !grant.scopes.some((o) => implied[o] === s));

  return (
    <Stack direction="row" spacing={0.5} useFlexGap sx={{ flexWrap: 'wrap' }}>
      {grant.allScopes ? (
        <Chip size="small" label={forKey ? t('grants.accountScopes') : t('grants.allScopesChip')} />
      ) : (
        shown.map((s) => <Chip key={s} size="small" variant="outlined" label={s} sx={{ fontFamily: 'monospace' }} />)
      )}
      {grant.allProjects ? (
        <Chip size="small" label={forKey ? t('grants.accountProjects') : t('grants.allProjectsChip')} />
      ) : (
        grant.projects.map((p) => <Chip key={p} size="small" color="primary" variant="outlined" label={p} />)
      )}
    </Stack>
  );
}
