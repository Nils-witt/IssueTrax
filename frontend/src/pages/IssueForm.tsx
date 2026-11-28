import Button from '@mui/material/Button';
import MenuItem from '@mui/material/MenuItem';
import Stack from '@mui/material/Stack';
import TextField from '@mui/material/TextField';
import { useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { useTags, useUsers } from '../api/hooks';
import { issuePriorities, issueStatuses, type CreateIssueInput, type IssuePriority, type IssueStatus } from '../api/types';
import { ErrorMessage } from '../components/ErrorMessage';
import { MarkdownEditor } from '../components/MarkdownEditor';
import { StorageItemPicker } from '../components/StorageItemPicker';
import { TagInput } from '../components/TagInput';
import { UserPicker } from '../components/UserPicker';
import { fieldErrorText } from '../lib/errors';

export interface IssueFormValues {
  title: string;
  description: string;
  status: IssueStatus;
  priority: IssuePriority;
  tags: string[];
  assignees: string[];
  storageItems: string[];
}

interface IssueFormProps {
  projectKey: string;
  initial: IssueFormValues;
  submitLabel: string;
  pending: boolean;
  error: unknown;
  onSubmit: (values: CreateIssueInput) => void;
  onCancel: () => void;
}

/** Form for creating an issue (an existing one is edited inline on its page). */
export function IssueForm({ projectKey, initial, submitLabel, pending, error, onSubmit, onCancel }: IssueFormProps) {
  const { t } = useTranslation();
  const tags = useTags(projectKey);
  const users = useUsers();
  const [values, setValues] = useState(initial);

  const set = <K extends keyof IssueFormValues>(k: K, v: IssueFormValues[K]) => setValues((prev) => ({ ...prev, [k]: v }));
  const fieldError = (field: string) => fieldErrorText(t, error, field);

  function submit(e: FormEvent) {
    e.preventDefault();
    onSubmit(values);
  }

  return (
    <Stack component="form" onSubmit={submit} spacing={3} sx={{ maxWidth: '44rem' }}>
      <TextField
        id="title"
        label={t('issues.title')}
        value={values.title}
        onChange={(e) => set('title', e.target.value)}
        required
        autoFocus
        error={!!fieldError('title')}
        helperText={fieldError('title')}
        slotProps={{ htmlInput: { maxLength: 200 } }}
      />

      <MarkdownEditor
        id="description"
        label={`${t('issues.description')} (${t('app.optional')})`}
        value={values.description}
        onChange={(v) => set('description', v)}
        error={fieldError('description')}
      />

      <Stack direction="row" spacing={2}>
        <TextField
          select
          id="status"
          label={t('issues.status')}
          value={values.status}
          onChange={(e) => set('status', e.target.value as IssueStatus)}
          error={!!fieldError('status')}
          helperText={fieldError('status')}
          sx={{ flex: 1, maxWidth: '16rem' }}
        >
          {issueStatuses.map((s) => (
            <MenuItem key={s} value={s}>
              {t(`status.${s}`)}
            </MenuItem>
          ))}
        </TextField>

        <TextField
          select
          id="priority"
          label={t('issues.priority')}
          value={values.priority}
          onChange={(e) => set('priority', e.target.value as IssuePriority)}
          error={!!fieldError('priority')}
          helperText={fieldError('priority')}
          sx={{ flex: 1, maxWidth: '16rem' }}
        >
          {issuePriorities.map((p) => (
            <MenuItem key={p} value={p}>
              {t(`priority.${p}`)}
            </MenuItem>
          ))}
        </TextField>
      </Stack>

      <TagInput
        id="tags"
        label={t('issues.tags')}
        value={values.tags}
        onChange={(v) => set('tags', v)}
        tags={tags.data ?? []}
        error={fieldError('tags')}
      />

      {users.data && (
        <UserPicker
          id="assignees"
          label={t('issues.assignees')}
          users={users.data}
          value={values.assignees}
          onChange={(v) => set('assignees', v)}
          error={fieldError('assignees')}
        />
      )}

      <StorageItemPicker
        id="storage-items"
        label={`${t('issues.storageItems')} (${t('app.optional')})`}
        value={values.storageItems}
        onChange={(v) => set('storageItems', v)}
        error={fieldError('storageItems')}
      />

      <ErrorMessage error={error} />

      <Stack direction="row" spacing={1}>
        <Button type="submit" variant="contained" loading={pending}>
          {submitLabel}
        </Button>
        <Button onClick={onCancel}>{t('app.cancel')}</Button>
      </Stack>
    </Stack>
  );
}
