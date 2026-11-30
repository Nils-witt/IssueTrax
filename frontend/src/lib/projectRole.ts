import { useProject } from '../api/hooks';
import { projectRoles, type ProjectRole } from '../api/types';

/** Reports whether role allows everything least allows. */
export function roleAtLeast(role: ProjectRole | undefined, least: ProjectRole): boolean {
  return projectRoles.indexOf(role ?? 'none') >= projectRoles.indexOf(least);
}

/**
 * What the signed-in user may do in a project. While the project loads,
 * nothing is allowed, so write controls do not flash up for viewers.
 */
export function useProjectPermissions(key: string) {
  const role = useProject(key).data?.role;

  return {
    role,
    canEdit: roleAtLeast(role, 'editor'),
    canMaintain: roleAtLeast(role, 'maintainer'),
  };
}
