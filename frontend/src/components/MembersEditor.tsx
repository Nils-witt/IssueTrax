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
import type { UseMutationResult } from '@tanstack/react-query';
import { useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { useUsers } from '../api/hooks';
import { defaultRoles, memberRoles, type ProjectMember, type ProjectRole, type User } from '../api/types';
import { ErrorMessage } from './ErrorMessage';
import { Loading } from './Loading';

type SetMember = UseMutationResult<ProjectMember, Error, { userId: string; role: ProjectRole }>;
type RemoveMember = UseMutationResult<null, Error, string>;

export interface MembersEditorProps {
  /** The caller's role where the members apply. */
  role: ProjectRole;
  defaultRole: DefaultRoleControl;
  members: { data?: ProjectMember[]; error: unknown; isPending: boolean };
  setMember: SetMember;
  removeMember: RemoveMember;
  texts: RoleTexts;
  /** Whether the caller may change the default role and members. */
  canMaintain: boolean;
  /** The id of the heading the member table is labelled by. */
  labelledBy: string;
}

/** A default role and the members with their roles; only maintainers can change them. */
export function MembersEditor({ role, defaultRole, members, setMember, removeMember, texts, canMaintain, labelledBy }: MembersEditorProps) {
  const { t } = useTranslation();

  return (
    <>
      <Typography>{t('members.yourRole', { role: texts.label(role) })}</Typography>

      <DefaultRoleSelect control={defaultRole} texts={texts} disabled={!canMaintain} />

      <ErrorMessage error={members.error} />
      {members.isPending && <Loading />}
      {members.data?.length === 0 && <Typography color="text.secondary">{t('members.empty')}</Typography>}
      {members.data && members.data.length > 0 && (
        <MemberTable
          members={members.data}
          texts={texts}
          canMaintain={canMaintain}
          setMember={setMember}
          remove={removeMember}
          labelledBy={labelledBy}
        />
      )}

      {canMaintain && members.data && <AddMember members={members.data} texts={texts} setMember={setMember} />}
    </>
  );
}

/** How roles are named and explained where they apply, e.g. in projects or storages. */
export interface RoleTexts {
  /** The name of role. */
  label: (role: ProjectRole) => string;
  /** What role allows. */
  hint: (role: ProjectRole) => string;
}

function RoleOption({ role, texts }: { role: ProjectRole; texts: RoleTexts }) {
  return <ListItemText primary={texts.label(role)} secondary={texts.hint(role)} />;
}

/** What changing the default role needs: the current one and how to set it. */
export interface DefaultRoleControl {
  value: ProjectRole;
  onChange: (role: ProjectRole) => void;
  isPending: boolean;
  error: unknown;
}

function DefaultRoleSelect({ control, texts, disabled }: { control: DefaultRoleControl; texts: RoleTexts; disabled: boolean }) {
  const { t } = useTranslation();

  return (
    <>
      <TextField
        select
        id="defaultRole"
        size="small"
        label={t('members.defaultRole')}
        value={control.value}
        disabled={disabled || control.isPending}
        onChange={(e) => control.onChange(e.target.value as ProjectRole)}
        slotProps={{ select: { renderValue: (v) => texts.label(v as ProjectRole) } }}
        sx={{ maxWidth: '22rem' }}
      >
        {defaultRoles.map((r) => (
          <MenuItem key={r} value={r}>
            <RoleOption role={r} texts={texts} />
          </MenuItem>
        ))}
      </TextField>
      <ErrorMessage error={control.error} />
    </>
  );
}

function MemberRoleSelect({
  label,
  value,
  texts,
  disabled,
  onChange,
}: {
  label: string;
  value: ProjectRole;
  texts: RoleTexts;
  disabled?: boolean;
  onChange: (role: ProjectRole) => void;
}) {
  return (
    <TextField
      select
      size="small"
      value={value}
      disabled={disabled}
      onChange={(e) => onChange(e.target.value as ProjectRole)}
      slotProps={{ htmlInput: { 'aria-label': label }, select: { renderValue: (v) => texts.label(v as ProjectRole) } }}
      sx={{ minWidth: '10rem' }}
    >
      {memberRoles.map((r) => (
        <MenuItem key={r} value={r}>
          <RoleOption role={r} texts={texts} />
        </MenuItem>
      ))}
    </TextField>
  );
}

function MemberTable({
  members,
  texts,
  canMaintain,
  setMember,
  remove,
  labelledBy,
}: {
  members: ProjectMember[];
  texts: RoleTexts;
  canMaintain: boolean;
  setMember: SetMember;
  remove: RemoveMember;
  labelledBy: string;
}) {
  const { t } = useTranslation();

  return (
    <>
      <TableContainer component={Paper} variant="outlined">
        <Table size="small" aria-labelledby={labelledBy}>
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
                      texts={texts}
                      disabled={setMember.isPending}
                      onChange={(role) => setMember.mutate({ userId: m.user.id, role })}
                    />
                  ) : (
                    texts.label(m.role)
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

function AddMember({ members, texts, setMember }: { members: ProjectMember[]; texts: RoleTexts; setMember: SetMember }) {
  const { t } = useTranslation();
  const users = useUsers();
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
        <MemberRoleSelect label={t('members.role')} value={role} texts={texts} onChange={setRole} />
        <Button type="submit" variant="contained" disabled={!user} loading={setMember.isPending}>
          {t('members.add')}
        </Button>
      </Stack>
      <ErrorMessage error={setMember.error} />
    </Stack>
  );
}
