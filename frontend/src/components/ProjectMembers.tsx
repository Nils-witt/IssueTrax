import Stack from '@mui/material/Stack';
import Typography from '@mui/material/Typography';
import { useTranslation } from 'react-i18next';
import { useProjectMembers, useRemoveProjectMember, useSetProjectMember, useUpdateProject } from '../api/hooks';
import type { Project } from '../api/types';
import { MembersEditor } from './MembersEditor';

/** Who may do what in a project: its default role and its members. Only maintainers can change them. */
export function ProjectMembers({ project, canMaintain }: { project: Project; canMaintain: boolean }) {
  const { t } = useTranslation();
  const members = useProjectMembers(project.key);
  const setMember = useSetProjectMember(project.key);
  const removeMember = useRemoveProjectMember(project.key);
  const update = useUpdateProject(project.key);

  return (
    <Stack component="section" spacing={2} aria-labelledby="members-title" sx={{ maxWidth: '44rem' }}>
      <Typography id="members-title" variant="h5" component="h2">
        {t('members.title')}
      </Typography>
      <Typography color="text.secondary">{t('members.intro')}</Typography>

      <MembersEditor
        role={project.role}
        defaultRole={{
          value: project.defaultRole,
          onChange: (role) => update.mutate({ defaultRole: role }),
          isPending: update.isPending,
          error: update.error,
        }}
        members={members}
        setMember={setMember}
        removeMember={removeMember}
        texts={{ label: (r) => t(`roles.${r}`), hint: (r) => t(`roles.hint.${r}`) }}
        canMaintain={canMaintain}
        labelledBy="members-title"
      />
    </Stack>
  );
}
