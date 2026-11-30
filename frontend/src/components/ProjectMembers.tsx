import DeleteIcon from '@mui/icons-material/DeleteOutlined';
import Autocomplete from '@mui/material/Autocomplete';
import Button from '@mui/material/Button';
import IconButton from '@mui/material/IconButton';
import ListItemText from '@mui/material/ListItemText';
import MenuItem from '@mui/material/MenuItem';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableContainer from '@mui/material/TableContainer';
import TableHead from '@mui/material/TableHead';
import TableRow from '@mui/material/TableRow';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import { useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { useProjectMembers, useRemoveProjectMember, useSetProjectMember, useUpdateProject, useUsers } from '../api/hooks';
import { defaultRoles, memberRoles, type Project, type ProjectMember, type ProjectRole, type User } from '../api/types';
import { ErrorMessage } from './ErrorMessage';
import { Loading } from './Loading';

/** Who may do what in a project: its default role and its members. Only maintainers can change them. */
export function ProjectMembers({ project, canMaintain }: { project: Project; canMaintain: boolean }) {
  const { t } = useTranslation();
  const members = useProjectMembers(project.key);

  return (
    <Stack component="section" spacing={2} aria-labelledby="members-title" sx={{ maxWidth: '44rem' }}>
      <Typography id="members-title" variant="h5" component="h2">
        {t('members.title')}
      </Typography>
      <Typography color="text.secondary">{t('members.intro')}</Typography>
      <Typography>{t('members.yourRole', { role: t(`roles.${project.role}`) })}</Typography>

      <DefaultRoleSelect project={project} disabled={!canMaintain} />

      <ErrorMessage error={members.error} />
      {members.isPending && <Loading />}
      {members.data?.length === 0 && <Typography color="text.secondary">{t('members.empty')}</Typography>}
      {members.data && members.data.length > 0 && (
        <MemberTable projectKey={project.key} members={members.data} canMaintain={canMaintain} />
      )}

      {canMaintain && members.data && <AddMember projectKey={project.key} members={members.data} />}
    </Stack>
  );
}

function RoleOption({ role }: { role: ProjectRole }) {
  const { t } = useTranslation();

  return <ListItemText primary={t(`roles.${role}`)} secondary={t(`roles.hint.${role}`)} />;
}

function DefaultRoleSelect({ project, disabled }: { project: Project; disabled: boolean }) {
  const { t } = useTranslation();
  const update = useUpdateProject(project.key);

  return (
    <>
      <TextField
        select
        id="defaultRole"
        size="small"
        label={t('members.defaultRole')}
        value={project.defaultRole}
        disabled={disabled || update.isPending}
        onChange={(e) => update.mutate({ defaultRole: e.target.value as ProjectRole })}
        slotProps={{ select: { renderValue: (v) => t(`roles.${v as ProjectRole}`) } }}
        sx={{ maxWidth: '22rem' }}
      >
        {defaultRoles.map((r) => (
          <MenuItem key={r} value={r}>
            <RoleOption role={r} />
          </MenuItem>
        ))}
      </TextField>
      <ErrorMessage error={update.error} />
    </>
  );
}

function MemberRoleSelect({
  label,
  value,
  disabled,
  onChange,
}: {
  label: string;
  value: ProjectRole;
  disabled?: boolean;
  onChange: (role: ProjectRole) => void;
}) {
  const { t } = useTranslation();

  return (
    <TextField
      select
      size="small"
      value={value}
      disabled={disabled}
      onChange={(e) => onChange(e.target.value as ProjectRole)}
      slotProps={{ htmlInput: { 'aria-label': label }, select: { renderValue: (v) => t(`roles.${v as ProjectRole}`) } }}
      sx={{ minWidth: '10rem' }}
    >
      {memberRoles.map((r) => (
        <MenuItem key={r} value={r}>
          <RoleOption role={r} />
        </MenuItem>
      ))}
    </TextField>
  );
}

function MemberTable({ projectKey, members, canMaintain }: { projectKey: string; members: ProjectMember[]; canMaintain: boolean }) {
  const { t } = useTranslation();
  const setMember = useSetProjectMember(projectKey);
  const remove = useRemoveProjectMember(projectKey);

  return (
    <>
      <TableContainer component={Paper} variant="outlined">
        <Table size="small" aria-labelledby="members-title">
          <TableHead>
            <TableRow>
              <TableCell>{t('members.person')}</TableCell>
              <TableCell>{t('members.role')}</TableCell>
              {canMaintain && <TableCell padding="checkbox" />}
            </TableRow>
          </TableHead>
          <TableBody>
            {members.map((m) => (
              <TableRow key={m.user.id}>
                <TableCell>
                  {m.user.displayName}
                  <Typography variant="body2" color="text.secondary">
                    {m.user.email}
                  </Typography>
                </TableCell>
                <TableCell>
                  {canMaintain ? (
                    <MemberRoleSelect
                      label={t('members.roleOf', { name: m.user.displayName })}
                      value={m.role}
                      disabled={setMember.isPending}
                      onChange={(role) => setMember.mutate({ userId: m.user.id, role })}
                    />
                  ) : (
                    t(`roles.${m.role}`)
                  )}
                </TableCell>
                {canMaintain && (
                  <TableCell padding="checkbox">
                    <IconButton
                      aria-label={t('members.remove', { name: m.user.displayName })}
                      onClick={() => remove.mutate(m.user.id)}
                      disabled={remove.isPending}
                    >
                      <DeleteIcon />
                    </IconButton>
                  </TableCell>
                )}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      <ErrorMessage error={setMember.error ?? remove.error} />
    </>
  );
}

function AddMember({ projectKey, members }: { projectKey: string; members: ProjectMember[] }) {
  const { t } = useTranslation();
  const users = useUsers();
  const setMember = useSetProjectMember(projectKey);
  const [user, setUser] = useState<User | null>(null);
  const [role, setRole] = useState<ProjectRole>('editor');

  // Service accounts have grants instead of memberships.
  const candidates = (users.data ?? []).filter((u) => !u.serviceAccount && !members.some((m) => m.user.id === u.id));

  function submit(e: FormEvent) {
    e.preventDefault();
    if (!user) return;
    setMember.mutate({ userId: user.id, role }, { onSuccess: () => setUser(null) });
  }

  return (
    <Stack component="form" onSubmit={submit} spacing={1}>
      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} sx={{ alignItems: { sm: 'flex-start' } }}>
        <Autocomplete
          id="add-member"
          size="small"
          options={candidates}
          value={user}
          onChange={(_, next) => setUser(next)}
          getOptionLabel={(u) => u.displayName}
          getOptionKey={(u) => u.id}
          isOptionEqualToValue={(a, b) => a.id === b.id}
          filterOptions={(options, { inputValue }) => {
            const q = inputValue.trim().toLowerCase();
            return options.filter((u) => u.displayName.toLowerCase().includes(q) || u.email.toLowerCase().includes(q));
          }}
          renderOption={({ key, ...props }, u) => (
            <li key={key} {...props}>
              <span>
                {u.displayName}
                <br />
                <small style={{ opacity: 0.7 }}>{u.email}</small>
              </span>
            </li>
          )}
          renderInput={(params) => <TextField {...params} label={t('members.addPerson')} />}
          sx={{ flex: 1, minWidth: '14rem' }}
        />
        <MemberRoleSelect label={t('members.role')} value={role} onChange={setRole} />
        <Button type="submit" variant="contained" disabled={!user} loading={setMember.isPending}>
          {t('members.add')}
        </Button>
      </Stack>
      <ErrorMessage error={setMember.error} />
    </Stack>
  );
}
