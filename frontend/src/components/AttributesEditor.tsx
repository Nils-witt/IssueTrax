// Free-form item attributes: viewing them, and editing them as rows of a
// key and a JSON value.
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import IconButton from '@mui/material/IconButton';
import Stack from '@mui/material/Stack';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import AddIcon from '@mui/icons-material/Add';
import DeleteIcon from '@mui/icons-material/DeleteOutlined';
import { useTranslation } from 'react-i18next';
import type { JsonValue } from '../api/types';
import { checkRows, nextAttributeRow, type AttributeRow } from '../lib/attributes';
import { fieldErrorText } from '../lib/errors';

/** Edits attribute rows; error is the last save's error, for server-side field errors. */
export function AttributesEditor({ rows, onChange, error }: { rows: AttributeRow[]; onChange: (rows: AttributeRow[]) => void; error?: unknown }) {
  const { t } = useTranslation();
  const problems = checkRows(rows);

  const change = (key: number, patch: Partial<AttributeRow>) => onChange(rows.map((r) => (r.key === key ? { ...r, ...patch } : r)));
  const remove = (key: number) => onChange(rows.filter((r) => r.key !== key));
  const add = () => onChange([...rows, nextAttributeRow()]);

  return (
    <Stack spacing={1.5}>
      {rows.length === 0 && <Typography color="text.secondary">{t('attributes.none')}</Typography>}
      {rows.map((row) => {
        const p = problems.get(row.key);
        // Server-side errors are reported per key ("attributes.<key>").
        const serverError = row.name ? fieldErrorText(t, error, `attributes.${row.name}`) : undefined;
        const nameError = p?.name ? t(p.name) : undefined;
        const valueError = p?.value && row.value.trim() !== '' ? t(p.value) : undefined;

        return (
          <Stack key={row.key} direction={{ xs: 'column', sm: 'row' }} spacing={1} sx={{ alignItems: { sm: 'flex-start' } }}>
            <TextField
              size="small"
              label={t('attributes.key')}
              value={row.name}
              onChange={(e) => change(row.key, { name: e.target.value })}
              error={!!nameError || !!serverError}
              helperText={nameError ?? serverError}
              sx={{ width: { sm: '30%' }, flexShrink: 0 }}
              slotProps={{ htmlInput: { maxLength: 100, autoComplete: 'off' } }}
            />
            <TextField
              fullWidth
              multiline
              maxRows={8}
              size="small"
              label={t('attributes.value')}
              value={row.value}
              onChange={(e) => change(row.key, { value: e.target.value })}
              error={!!valueError}
              helperText={valueError ?? t('attributes.valueHint')}
              slotProps={{ htmlInput: { spellCheck: false, style: { fontFamily: 'monospace', fontSize: '0.9rem' } } }}
            />
            <Box sx={{ pt: { sm: 0.5 }, alignSelf: { xs: 'flex-end', sm: 'flex-start' } }}>
              <IconButton size="small" aria-label={t('attributes.removeNamed', { name: row.name })} onClick={() => remove(row.key)}>
                <DeleteIcon fontSize="small" />
              </IconButton>
            </Box>
          </Stack>
        );
      })}
      <Box>
        <Button size="small" startIcon={<AddIcon />} onClick={add}>
          {t('attributes.add')}
        </Button>
      </Box>
    </Stack>
  );
}

/** A JSON value for display: strings as plain text, everything else as indented JSON. */
export function AttributeValue({ value }: { value: JsonValue }) {
  if (typeof value === 'string') return <>{value}</>;

  return (
    <Box component="code" sx={{ fontFamily: 'monospace', fontSize: '0.9em', whiteSpace: 'pre-wrap' }}>
      {JSON.stringify(value, null, 2)}
    </Box>
  );
}
