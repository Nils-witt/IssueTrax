import Chip, { type ChipProps } from '@mui/material/Chip';
import { useTranslation } from 'react-i18next';
import type { IssuePriority } from '../api/types';

const colors: Record<IssuePriority, ChipProps['color']> = {
  none: 'default',
  low: 'info',
  medium: 'primary',
  high: 'warning',
  urgent: 'error',
};

/** Chip for an issue's priority; renders nothing for "none" unless showNone is set. */
export function PriorityBadge({ priority, showNone = false }: { priority: IssuePriority; showNone?: boolean }) {
  const { t } = useTranslation();

  if (priority === 'none' && !showNone) return null;

  return <Chip size="small" color={colors[priority]} label={t(`priority.${priority}`)} sx={{ fontWeight: 600 }} />;
}
