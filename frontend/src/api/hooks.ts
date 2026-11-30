// TanStack Query hooks for every API resource.
import { queryOptions, useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError, query, request } from './client';
import type {
  ApiKey,
  Attachment,
  AuditEntry,
  AuditFilter,
  Comment,
  CreateApiKeyInput,
  CreatedApiKey,
  Grant,
  CreateIssueInput,
  CreateProjectInput,
  CreateItemTypeInput,
  CreateStorageInput,
  CreateStorageItemInput,
  HardwareModel,
  Issue,
  ItemType,
  ItemTypeView,
  Manufacturer,
  Me,
  Page,
  Project,
  ProjectMember,
  ProjectRole,
  ServiceAccount,
  Storage,
  StorageItem,
  StorageItemFilter,
  Tag,
  UpdateIssueInput,
  UpdateTagInput,
  UpdateProjectInput,
  UpdateItemTypeInput,
  UpdateStorageInput,
  UpdateStorageItemInput,
  User,
  VersionInfo,
} from './types';

const pk = (key: string) => encodeURIComponent(key);

export const keys = {
  me: ['me'] as const,
  version: ['version'] as const,
  users: ['users'] as const,
  projects: ['projects'] as const,
  project: (key: string) => ['project', key.toUpperCase()] as const,
  members: (key: string) => ['members', key.toUpperCase()] as const,
  tags: (key: string) => ['tags', key.toUpperCase()] as const,
  issues: (key: string) => ['issues', key.toUpperCase()] as const,
  issue: (key: string, number: number) => ['issue', key.toUpperCase(), number] as const,
  comments: (key: string, number: number) => ['comments', key.toUpperCase(), number] as const,
  attachments: (key: string, number: number) => ['attachments', key.toUpperCase(), number] as const,
  serviceAccounts: ['serviceAccounts'] as const,
  apiKeys: (accountId: string) => ['apiKeys', accountId] as const,
  auditLog: (filter: AuditFilter) => ['auditLog', filter] as const,
  /** Prefix of every storage query. */
  storages: ['storages'] as const,
  /** Children of parent; null lists the roots. */
  storageChildren: (parent: string | null) => ['storages', 'children', parent ?? ''] as const,
  storage: (id: string) => ['storages', 'one', id] as const,
  storageMembers: (id: string) => ['storages', 'members', id] as const,
  /** Prefix of every storage path, see useStoragePath. */
  storagePaths: ['storagePath'] as const,
  /** Prefix of every storage item query. */
  storageItems: ['storageItems'] as const,
  storageItemsIn: (storage: string, filter: StorageItemFilter) => ['storageItems', 'in', storage, filter] as const,
  storageItemSearch: (filter: StorageItemFilter) => ['storageItems', 'search', filter] as const,
  storageItem: (id: string) => ['storageItems', 'one', id] as const,
  /** Items matching q, e.g. to link them to an issue. */
  storageItemLookup: (q: string) => ['storageItems', 'lookup', q] as const,
  /** Prefix of every linked-issues query; under storageItems, so item changes refresh it too. */
  storageItemIssuesAll: ['storageItems', 'issues'] as const,
  storageItemIssues: (id: string) => ['storageItems', 'issues', id] as const,
  /** Prefix of every item type query. */
  itemTypes: ['itemTypes'] as const,
  /** Children of parent; null lists the roots. */
  itemTypeChildren: (parent: string | null, includeDeleted: boolean) =>
    ['itemTypes', 'children', parent ?? '', includeDeleted] as const,
  itemTypeSearch: (q: string) => ['itemTypes', 'search', q] as const,
  itemType: (id: string) => ['itemTypes', 'one', id] as const,
  /** Prefix of every manufacturer and hardware model query. */
  manufacturers: ['manufacturers'] as const,
  manufacturerList: (q: string, includeDeleted: boolean) => ['manufacturers', 'list', q, includeDeleted] as const,
  hardwareModels: (manufacturer: string, q: string, includeDeleted: boolean) =>
    ['manufacturers', 'models', manufacturer, q, includeDeleted] as const,
  // Under storageItems too, so a new item refreshes the proposal.
  nextAssetTag: (typeId: string) => ['storageItems', 'nextAssetTag', typeId] as const,
};

export function useServiceAccounts() {
  return useQuery({ queryKey: keys.serviceAccounts, queryFn: () => request<ServiceAccount[]>('GET', '/api/service-accounts') });
}

export function useCreateServiceAccount() {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: (name: string) => request<ServiceAccount>('POST', '/api/service-accounts', { name }),
    onSuccess: () =>
      Promise.all([qc.invalidateQueries({ queryKey: keys.serviceAccounts }), qc.invalidateQueries({ queryKey: keys.users })]),
  });
}

export function useSetGrant(accountId: string) {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: (grant: Grant) =>
      request<ServiceAccount>('PUT', `/api/service-accounts/${encodeURIComponent(accountId)}/grant`, grant),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.serviceAccounts }),
  });
}

const accountPath = (id: string) => `/api/service-accounts/${encodeURIComponent(id)}/keys`;

export function useApiKeys(accountId: string) {
  return useQuery({ queryKey: keys.apiKeys(accountId), queryFn: () => request<ApiKey[]>('GET', accountPath(accountId)) });
}

export function useCreateApiKey(accountId: string) {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: (input: CreateApiKeyInput) => request<CreatedApiKey>('POST', accountPath(accountId), input),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.apiKeys(accountId) }),
  });
}

export function useRevokeApiKey(accountId: string) {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: (keyId: string) => request<null>('DELETE', `${accountPath(accountId)}/${encodeURIComponent(keyId)}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.apiKeys(accountId) }),
  });
}

export function useVersion() {
  return useQuery({ queryKey: keys.version, queryFn: () => request<VersionInfo>('GET', '/api/version'), staleTime: Infinity });
}

export function useMe() {
  return useQuery({ queryKey: keys.me, queryFn: () => request<Me>('GET', '/api/me'), staleTime: Infinity });
}

export function useUsers() {
  return useQuery({ queryKey: keys.users, queryFn: () => request<User[]>('GET', '/api/users') });
}

export function useProjects() {
  return useInfiniteQuery({
    queryKey: keys.projects,
    queryFn: ({ pageParam }) => request<Page<Project>>('GET', `/api/projects${query({ cursor: pageParam })}`),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
  });
}

export function useProject(key: string) {
  return useQuery({ queryKey: keys.project(key), queryFn: () => request<Project>('GET', `/api/projects/${pk(key)}`) });
}

export function useCreateProject() {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: (input: CreateProjectInput) => request<Project>('POST', '/api/projects', input),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.projects }),
  });
}

export function useUpdateProject(key: string) {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: (input: UpdateProjectInput) => request<Project>('PATCH', `/api/projects/${pk(key)}`, input),
    onSuccess: (project) => {
      qc.setQueryData(keys.project(key), project);
      void qc.invalidateQueries({ queryKey: keys.projects });
    },
  });
}

export function useProjectMembers(key: string) {
  return useQuery({
    queryKey: keys.members(key),
    queryFn: () => request<ProjectMember[]>('GET', `/api/projects/${pk(key)}/members`),
  });
}

/** Invalidates what a membership change can affect, including the caller's own role. */
function invalidateMembership(qc: ReturnType<typeof useQueryClient>, key: string) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: keys.members(key) }),
    qc.invalidateQueries({ queryKey: keys.project(key) }),
    qc.invalidateQueries({ queryKey: keys.projects }),
  ]);
}

export function useSetProjectMember(key: string) {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: ({ userId, role }: { userId: string; role: ProjectRole }) =>
      request<ProjectMember>('PUT', `/api/projects/${pk(key)}/members/${encodeURIComponent(userId)}`, { role }),
    onSuccess: () => invalidateMembership(qc, key),
  });
}

export function useRemoveProjectMember(key: string) {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: (userId: string) => request<null>('DELETE', `/api/projects/${pk(key)}/members/${encodeURIComponent(userId)}`),
    onSuccess: () => invalidateMembership(qc, key),
  });
}

export function useTags(key: string) {
  return useQuery({ queryKey: keys.tags(key), queryFn: () => request<Tag[]>('GET', `/api/projects/${pk(key)}/tags`) });
}

export function useUpdateTag(key: string) {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: ({ id, ...input }: UpdateTagInput & { id: string }) =>
      request<Tag>('PATCH', `/api/projects/${pk(key)}/tags/${encodeURIComponent(id)}`, input),
    onSuccess: () =>
      Promise.all([
        qc.invalidateQueries({ queryKey: keys.tags(key) }),
        qc.invalidateQueries({ queryKey: keys.issues(key) }),
        qc.invalidateQueries({ queryKey: ['issue', key.toUpperCase()] }),
      ]),
  });
}

/**
 * Lists issues. filterQuery is the URL query string of the issue list
 * page (status, priority, tag, tagMode, assignee, assigneeMode, q), which uses the
 * same parameter names as the API.
 */
export function useIssues(key: string, filterQuery: string) {
  return useInfiniteQuery({
    queryKey: [...keys.issues(key), filterQuery],
    queryFn: ({ pageParam }) => {
      const params = new URLSearchParams(filterQuery);
      if (pageParam) params.set('cursor', pageParam);
      const qs = params.toString();

      return request<Page<Issue>>('GET', `/api/projects/${pk(key)}/issues${qs ? `?${qs}` : ''}`);
    },
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
  });
}

export function useIssue(key: string, number: number) {
  return useQuery({
    queryKey: keys.issue(key, number),
    queryFn: () => request<Issue>('GET', `/api/projects/${pk(key)}/issues/${number}`),
  });
}

function useIssueSaved(key: string) {
  const qc = useQueryClient();

  return (issue: Issue) => {
    qc.setQueryData(keys.issue(key, issue.number), issue);

    return Promise.all([
      qc.invalidateQueries({ queryKey: keys.issues(key) }),
      qc.invalidateQueries({ queryKey: keys.tags(key) }), // new tags may have been created
      qc.invalidateQueries({ queryKey: keys.storageItemIssuesAll }), // links may have changed
    ]);
  };
}

export function useCreateIssue(key: string) {
  const onSuccess = useIssueSaved(key);

  return useMutation({
    mutationFn: (input: CreateIssueInput) => request<Issue>('POST', `/api/projects/${pk(key)}/issues`, input),
    onSuccess,
  });
}

export function useUpdateIssue(key: string, number: number) {
  const onSuccess = useIssueSaved(key);

  return useMutation({
    mutationFn: (input: UpdateIssueInput) => request<Issue>('PATCH', `/api/projects/${pk(key)}/issues/${number}`, input),
    onSuccess,
  });
}

export interface BulkIssueUpdate {
  number: number;
  input: UpdateIssueInput;
}

/** Outcome of a bulk update: issues that failed, with their errors. */
export interface BulkResult {
  failed: { number: number; error: unknown }[];
}

/**
 * Updates several issues, one PATCH each. Individual failures (such as
 * an archived issue rejecting a tag change) do not stop the others; they
 * are reported in the result.
 */
export function useBulkUpdateIssues(key: string) {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: async (updates: BulkIssueUpdate[]): Promise<BulkResult> => {
      const failed: BulkResult['failed'] = [];

      await Promise.all(
        updates.map(async (u) => {
          try {
            const issue = await request<Issue>('PATCH', `/api/projects/${pk(key)}/issues/${u.number}`, u.input);
            qc.setQueryData(keys.issue(key, issue.number), issue);
          } catch (error) {
            failed.push({ number: u.number, error });
          }
        }),
      );

      return { failed };
    },
    onSettled: () =>
      Promise.all([qc.invalidateQueries({ queryKey: keys.issues(key) }), qc.invalidateQueries({ queryKey: keys.tags(key) })]),
  });
}

const commentsPath = (key: string, number: number) => `/api/projects/${pk(key)}/issues/${number}/comments`;

export function useComments(key: string, number: number) {
  return useQuery({ queryKey: keys.comments(key, number), queryFn: () => request<Comment[]>('GET', commentsPath(key, number)) });
}

function useCommentsChanged(key: string, number: number) {
  const qc = useQueryClient();

  return () => qc.invalidateQueries({ queryKey: keys.comments(key, number) });
}

export function useCreateComment(key: string, number: number) {
  const onSuccess = useCommentsChanged(key, number);

  return useMutation({
    mutationFn: (body: string) => request<Comment>('POST', commentsPath(key, number), { body }),
    onSuccess,
  });
}

export function useUpdateComment(key: string, number: number) {
  const onSuccess = useCommentsChanged(key, number);

  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: string }) =>
      request<Comment>('PATCH', `${commentsPath(key, number)}/${encodeURIComponent(id)}`, { body }),
    onSuccess,
  });
}

export function useDeleteComment(key: string, number: number) {
  const onSuccess = useCommentsChanged(key, number);

  return useMutation({
    mutationFn: (id: string) => request<null>('DELETE', `${commentsPath(key, number)}/${encodeURIComponent(id)}`),
    onSuccess,
  });
}

const attachmentsPath = (key: string, number: number) => `/api/projects/${pk(key)}/issues/${number}/attachments`;

/** Where an attachment's file is served (a download, or inline for images). */
export function attachmentUrl(key: string, number: number, id: string): string {
  return `${attachmentsPath(key, number)}/${encodeURIComponent(id)}`;
}

export function useAttachments(key: string, number: number) {
  return useQuery({ queryKey: keys.attachments(key, number), queryFn: () => request<Attachment[]>('GET', attachmentsPath(key, number)) });
}

function useAttachmentsChanged(key: string, number: number) {
  const qc = useQueryClient();

  return () => qc.invalidateQueries({ queryKey: keys.attachments(key, number) });
}

export function useUploadAttachment(key: string, number: number) {
  const onSuccess = useAttachmentsChanged(key, number);

  return useMutation({
    mutationFn: (file: File) => {
      const form = new FormData();
      form.append('file', file, file.name);
      return request<Attachment>('POST', attachmentsPath(key, number), form);
    },
    onSuccess,
  });
}

export function useDeleteAttachment(key: string, number: number) {
  const onSuccess = useAttachmentsChanged(key, number);

  return useMutation({
    mutationFn: (id: string) => request<null>('DELETE', attachmentUrl(key, number, id)),
    onSuccess,
  });
}

/** The audit log, newest first (admins only). Always refetched on open. */
export function useAuditLog(filter: AuditFilter) {
  return useInfiniteQuery({
    queryKey: keys.auditLog(filter),
    queryFn: ({ pageParam }) => {
      const params = new URLSearchParams();
      for (const a of filter.actions) params.append('action', a);
      if (filter.actor) params.set('actor', filter.actor);
      if (pageParam) params.set('cursor', pageParam);

      return request<Page<AuditEntry>>('GET', `/api/audit-log?${params.toString()}`);
    },
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    staleTime: 0,
  });
}

/** One parent's direct children (the roots for null), paginated by name. */
export function useStorageChildren(parent: string | null, enabled = true) {
  return useInfiniteQuery({
    queryKey: keys.storageChildren(parent),
    queryFn: ({ pageParam }) =>
      request<Page<Storage>>('GET', `/api/storages${query({ parent: parent ?? undefined, cursor: pageParam })}`),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    enabled,
  });
}

export function useCreateStorage() {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: (input: CreateStorageInput) => request<Storage>('POST', '/api/storages', input),
    // The parent's child count changes too, so reload every storage list.
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.storages }),
  });
}

/** Invalidates what a storage change can affect: lists, paths, and roles in it and its items. */
function invalidateStorages(qc: ReturnType<typeof useQueryClient>) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: keys.storages }),
    qc.invalidateQueries({ queryKey: keys.storagePaths }),
    qc.invalidateQueries({ queryKey: keys.storageItems }),
  ]);
}

export function useUpdateStorage() {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: ({ id, input }: { id: string; input: UpdateStorageInput }) =>
      request<Storage>('PATCH', `/api/storages/${encodeURIComponent(id)}`, input),
    // A move changes the paths through the storage and the roles inherited in it.
    onSuccess: () => invalidateStorages(qc),
  });
}

/** People given a role on the storage itself (not those inherited from above). */
export function useStorageMembers(id: string) {
  return useQuery({
    queryKey: keys.storageMembers(id),
    queryFn: () => request<ProjectMember[]>('GET', `/api/storages/${encodeURIComponent(id)}/members`),
  });
}

export function useSetStorageMember(id: string) {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: ({ userId, role }: { userId: string; role: ProjectRole }) =>
      request<ProjectMember>('PUT', `/api/storages/${encodeURIComponent(id)}/members/${encodeURIComponent(userId)}`, { role }),
    onSuccess: () => invalidateStorages(qc),
  });
}

export function useRemoveStorageMember(id: string) {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: (userId: string) =>
      request<null>('DELETE', `/api/storages/${encodeURIComponent(id)}/members/${encodeURIComponent(userId)}`),
    onSuccess: () => invalidateStorages(qc),
  });
}

const storageOptions = (id: string) =>
  queryOptions({ queryKey: keys.storage(id), queryFn: () => request<Storage>('GET', `/api/storages/${encodeURIComponent(id)}`) });

export function useStorage(id: string) {
  return useQuery(storageOptions(id));
}

/** What a storage path leads to: a storage, or the storage an item is kept in. */
export type StoragePathTarget = { storage: string } | { item: string };

/**
 * IDs of the target's storage and all its ancestors, from the storage up to
 * the root. Walks parent by parent through the cached single-storage queries.
 * Kept outside the storages prefix so storage changes do not refetch it.
 */
export function useStoragePath(target: StoragePathTarget | null) {
  const qc = useQueryClient();

  return useQuery({
    queryKey: [...keys.storagePaths, target] as const,
    queryFn: async () => {
      let id: string | null =
        target && 'item' in target ? (await qc.fetchQuery(storageItemOptions(target.item))).storageId : (target?.storage ?? null);
      const path: string[] = [];

      // The depth bound only guards against a cycle in bad data.
      while (id && path.length < 100) {
        path.push(id);

        try {
          id = (await qc.fetchQuery(storageOptions(id))).parentId;
        } catch (err) {
          // Storages above the topmost one the user may see are not found:
          // the path starts there.
          if (path.length > 1 && err instanceof ApiError && err.status === 404) {
            path.pop();
            break;
          }
          throw err;
        }
      }

      return path;
    },
    enabled: !!target,
    staleTime: Infinity,
    // Keep the previous path while the next one loads, so open nodes stay open.
    placeholderData: (prev) => prev,
  });
}

const flag = (on: boolean | undefined) => (on ? 'true' : undefined);

/** Query parameters of an item list. */
function itemParams(filter: StorageItemFilter, cursor: string) {
  return query({
    recursive: flag(filter.recursive),
    deleted: flag(filter.deleted),
    q: filter.q || undefined,
    typeId: filter.typeId,
    includeSubtypes: flag(filter.includeSubtypes),
    usable: filter.usable === undefined ? undefined : String(filter.usable),
    responsibleId: filter.responsibleId,
    decommissioned: filter.decommissioned === undefined ? undefined : String(filter.decommissioned),
    cursor,
  });
}

/** The items in one storage (or its subtree) matching filter, paginated by name. */
export function useStorageItems(storage: string, filter: StorageItemFilter) {
  return useInfiniteQuery({
    queryKey: keys.storageItemsIn(storage, filter),
    queryFn: ({ pageParam }) =>
      request<Page<StorageItem>>('GET', `/api/storages/${encodeURIComponent(storage)}/storage-items${itemParams(filter, pageParam)}`),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
  });
}

/** Items across all storages matching filter. */
export function useStorageItemSearch(filter: StorageItemFilter, enabled = true) {
  return useInfiniteQuery({
    queryKey: keys.storageItemSearch(filter),
    queryFn: ({ pageParam }) => request<Page<StorageItem>>('GET', `/api/storage-items${itemParams(filter, pageParam)}`),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    enabled,
  });
}

/** One item, deleted ones included. */
const storageItemOptions = (id: string) =>
  queryOptions({ queryKey: keys.storageItem(id), queryFn: () => request<StorageItem>('GET', itemPath(id)) });

export function useStorageItem(id: string) {
  return useQuery(storageItemOptions(id));
}

/** Live (not deleted) items matching q; the first page only. */
export function useStorageItemLookup(q: string) {
  return useQuery({
    queryKey: keys.storageItemLookup(q),
    queryFn: () => request<Page<StorageItem>>('GET', `/api/storage-items${query({ q, limit: '20' })}`),
    placeholderData: (prev) => prev,
  });
}

/** The issues of every project linking a storage item, newest first. */
export function useStorageItemIssues(id: string) {
  return useInfiniteQuery({
    queryKey: keys.storageItemIssues(id),
    queryFn: ({ pageParam }) =>
      request<Page<Issue>>('GET', `/api/storage-items/${encodeURIComponent(id)}/issues${query({ cursor: pageParam })}`),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
  });
}

/** Item changes also change the storages' and types' item counts. */
function useInvalidateStorageItems() {
  const qc = useQueryClient();

  return () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: keys.storageItems }),
      qc.invalidateQueries({ queryKey: keys.storages }),
      qc.invalidateQueries({ queryKey: keys.itemTypes }),
      qc.invalidateQueries({ queryKey: keys.manufacturers }), // item counts
      // Issues show the names and deletion state of their linked items.
      qc.invalidateQueries({ queryKey: ['issue'] }),
      qc.invalidateQueries({ queryKey: ['issues'] }),
    ]);
}

const itemPath = (id: string) => `/api/storage-items/${encodeURIComponent(id)}`;

export function useCreateStorageItem() {
  const onSuccess = useInvalidateStorageItems();

  return useMutation({
    mutationFn: (input: CreateStorageItemInput) => request<StorageItem>('POST', '/api/storage-items', input),
    onSuccess,
  });
}

export function useUpdateStorageItem() {
  const qc = useQueryClient();
  const invalidate = useInvalidateStorageItems();

  return useMutation({
    mutationFn: ({ id, input }: { id: string; input: UpdateStorageItemInput }) => request<StorageItem>('PATCH', itemPath(id), input),
    // A move changes the item's storage path too.
    onSuccess: () => Promise.all([invalidate(), qc.invalidateQueries({ queryKey: keys.storagePaths })]),
  });
}

export function useDeleteStorageItem() {
  const onSuccess = useInvalidateStorageItems();

  return useMutation({ mutationFn: (id: string) => request<null>('DELETE', itemPath(id)), onSuccess });
}

export function useRestoreStorageItem() {
  const onSuccess = useInvalidateStorageItems();

  return useMutation({ mutationFn: (id: string) => request<StorageItem>('POST', `${itemPath(id)}/restore`), onSuccess });
}

/** Children of an item type (roots for null), loaded page by page. */
export function useItemTypeChildren(parent: string | null, includeDeleted: boolean, enabled = true) {
  return useInfiniteQuery({
    queryKey: keys.itemTypeChildren(parent, includeDeleted),
    queryFn: ({ pageParam }) =>
      request<Page<ItemType>>(
        'GET',
        `/api/item-types${query({ parent: parent ?? undefined, includeDeleted: flag(includeDeleted), cursor: pageParam })}`,
      ),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    enabled,
  });
}

/** Live types of the whole tree whose name contains q, with their paths; the first page only. */
export function useItemTypeSearch(q: string, enabled = true) {
  return useQuery({
    queryKey: keys.itemTypeSearch(q),
    queryFn: () => request<Page<ItemTypeView>>('GET', `/api/item-types${query({ q, limit: '30' })}`),
    placeholderData: (prev) => prev,
    enabled: enabled && q !== '',
  });
}

export function useItemType(id: string | null) {
  return useQuery({
    queryKey: keys.itemType(id ?? ''),
    queryFn: () => request<ItemTypeView>('GET', `/api/item-types/${encodeURIComponent(id ?? '')}`),
    enabled: !!id,
  });
}

/** The proposed asset tag for a new item of the type; nothing is reserved. */
export function useNextAssetTag(typeId: string | null) {
  return useQuery({
    queryKey: keys.nextAssetTag(typeId ?? ''),
    queryFn: () => request<{ assetTag: string }>('GET', `/api/item-types/${encodeURIComponent(typeId ?? '')}/next-asset-tag`),
    enabled: !!typeId,
  });
}

/** Type changes rename items' types and change inherited data, so items reload too. */
function useInvalidateItemTypes() {
  const qc = useQueryClient();

  return () => Promise.all([qc.invalidateQueries({ queryKey: keys.itemTypes }), qc.invalidateQueries({ queryKey: keys.storageItems })]);
}

const typePath = (id: string) => `/api/item-types/${encodeURIComponent(id)}`;

export function useCreateItemType() {
  const onSuccess = useInvalidateItemTypes();

  return useMutation({ mutationFn: (input: CreateItemTypeInput) => request<ItemTypeView>('POST', '/api/item-types', input), onSuccess });
}

export function useUpdateItemType() {
  const onSuccess = useInvalidateItemTypes();

  return useMutation({
    mutationFn: ({ id, input }: { id: string; input: UpdateItemTypeInput }) => request<ItemTypeView>('PATCH', typePath(id), input),
    onSuccess,
  });
}

export function useDeleteItemType() {
  const onSuccess = useInvalidateItemTypes();

  return useMutation({ mutationFn: (id: string) => request<null>('DELETE', typePath(id)), onSuccess });
}

export function useRestoreItemType() {
  const onSuccess = useInvalidateItemTypes();

  return useMutation({ mutationFn: (id: string) => request<ItemTypeView>('POST', `${typePath(id)}/restore`), onSuccess });
}

/** Manufacturers whose name contains q (all for ''), loaded page by page. */
export function useManufacturers(q: string, includeDeleted = false, enabled = true) {
  return useInfiniteQuery({
    queryKey: keys.manufacturerList(q, includeDeleted),
    queryFn: ({ pageParam }) =>
      request<Page<Manufacturer>>('GET', `/api/manufacturers${query({ q: q || undefined, includeDeleted: flag(includeDeleted), cursor: pageParam })}`),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    placeholderData: (prev) => prev,
    enabled,
  });
}

/** A manufacturer's models whose name contains q (all for ''), loaded page by page. */
export function useHardwareModels(manufacturer: string | null, q: string, includeDeleted = false, enabled = true) {
  return useInfiniteQuery({
    queryKey: keys.hardwareModels(manufacturer ?? '', q, includeDeleted),
    queryFn: ({ pageParam }) =>
      request<Page<HardwareModel>>(
        'GET',
        `${manufacturerPath(manufacturer ?? '')}/models${query({ q: q || undefined, includeDeleted: flag(includeDeleted), cursor: pageParam })}`,
      ),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    placeholderData: (prev) => prev,
    enabled: enabled && !!manufacturer,
  });
}

/** Catalog changes rename what items show, so items reload too. */
function useInvalidateCatalog() {
  const qc = useQueryClient();

  return () => Promise.all([qc.invalidateQueries({ queryKey: keys.manufacturers }), qc.invalidateQueries({ queryKey: keys.storageItems })]);
}

const manufacturerPath = (id: string) => `/api/manufacturers/${encodeURIComponent(id)}`;
const modelPath = (id: string) => `/api/hardware-models/${encodeURIComponent(id)}`;

export function useCreateManufacturer() {
  const onSuccess = useInvalidateCatalog();

  return useMutation({ mutationFn: (name: string) => request<Manufacturer>('POST', '/api/manufacturers', { name }), onSuccess });
}

export function useRenameManufacturer() {
  const onSuccess = useInvalidateCatalog();

  return useMutation({
    mutationFn: ({ id, name }: { id: string; name: string }) => request<Manufacturer>('PATCH', manufacturerPath(id), { name }),
    onSuccess,
  });
}

export function useDeleteManufacturer() {
  const onSuccess = useInvalidateCatalog();

  return useMutation({ mutationFn: (id: string) => request<null>('DELETE', manufacturerPath(id)), onSuccess });
}

export function useRestoreManufacturer() {
  const onSuccess = useInvalidateCatalog();

  return useMutation({ mutationFn: (id: string) => request<Manufacturer>('POST', `${manufacturerPath(id)}/restore`), onSuccess });
}

export function useCreateHardwareModel() {
  const onSuccess = useInvalidateCatalog();

  return useMutation({
    mutationFn: ({ manufacturerId, name }: { manufacturerId: string; name: string }) =>
      request<HardwareModel>('POST', `${manufacturerPath(manufacturerId)}/models`, { name }),
    onSuccess,
  });
}

export function useRenameHardwareModel() {
  const onSuccess = useInvalidateCatalog();

  return useMutation({
    mutationFn: ({ id, name }: { id: string; name: string }) => request<HardwareModel>('PATCH', modelPath(id), { name }),
    onSuccess,
  });
}

export function useDeleteHardwareModel() {
  const onSuccess = useInvalidateCatalog();

  return useMutation({ mutationFn: (id: string) => request<null>('DELETE', modelPath(id)), onSuccess });
}

export function useRestoreHardwareModel() {
  const onSuccess = useInvalidateCatalog();

  return useMutation({ mutationFn: (id: string) => request<HardwareModel>('POST', `${modelPath(id)}/restore`), onSuccess });
}
