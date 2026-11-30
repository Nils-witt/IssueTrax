import type { Grant, Scope } from '../api/types';
import { scopes as allScopes } from '../api/types';

/** The scope each scope implies (mirrors domain.Scope.implied). */
export const implied: Partial<Record<Scope, Scope>> = {
  'projects:write': 'projects:read',
  'issues:write': 'issues:read',
  'comments:write': 'issues:read',
  'attachments:write': 'issues:read',
  'storage:write': 'storage:read',
  'catalog:write': 'catalog:read',
};

/** Adds implied scopes and sorts like the server does. */
export function normalizeScopes(list: Scope[]): Scope[] {
  const set = new Set<Scope>();

  for (const s of list) {
    set.add(s);
    const imp = implied[s];
    if (imp) set.add(imp);
  }

  return [...set].sort();
}

/** The grant a new key starts with when it is limited: what the account has. */
export function keyGrantFrom(account: Grant): Grant {
  return {
    allScopes: false,
    scopes: account.allScopes ? [...allScopes].sort() : [...account.scopes],
    allProjects: true,
    projects: [],
    allStorages: true,
    storages: [],
  };
}

/** Reports whether grant allows nothing at all. */
export function grantsNothing(g: Grant): boolean {
  if (!g.allScopes && g.scopes.length === 0) return true;
  if (g.allScopes) return false;

  const noProjects = !g.allProjects && g.projects.length === 0;
  const noStorages = !g.allStorages && g.storages.length === 0;

  // Every scope needs something it cannot reach.
  return g.scopes.every((s) => (noProjects && projectScope.test(s)) || (noStorages && storageScope.test(s)));
}

const projectScope = /^(projects|issues|comments|attachments):/;
const storageScope = /^storage:/;
