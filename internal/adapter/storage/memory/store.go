// Package memory is an in-memory implementation of the storage ports, used
// by service unit tests. Data is lost when the process exits.
package memory

import (
	"context"
	"maps"
	"slices"
	"sync"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that Store satisfies the driven port.
var _ port.TxManager = (*Store)(nil)

// Store holds all in-memory data. Create one per test and build the
// repositories from it; it doubles as the TxManager.
//
// Transactions are serialized and roll back by restoring a snapshot taken at
// their start. Writes made outside a transaction while another transaction
// rolls back can be lost, which is acceptable for tests.
type Store struct {
	txMu sync.Mutex

	mu   sync.RWMutex
	data data
}

type data struct {
	projects   map[domain.ProjectID]domain.Project
	nextNumber map[domain.ProjectID]int64
	// projectMembers hold values that are replaced, never changed in place.
	projectMembers map[memberKey]domain.ProjectMember
	issues         map[domain.IssueID]domain.Issue
	tags           map[domain.TagID]domain.Tag
	comments       map[domain.CommentID]domain.Comment
	// attachments are never changed in place, so snapshots share content.
	attachments map[domain.AttachmentID]storedAttachment
	storages    map[domain.StorageID]domain.Storage
	// storageMembers hold values that are replaced, never changed in place.
	storageMembers map[storageMemberKey]domain.StorageMember
	// itemTypes and storageItems hold deep copies that are replaced,
	// never changed in place, so snapshots share them.
	itemTypes    map[domain.ItemTypeID]domain.ItemType
	storageItems map[domain.StorageItemID]domain.StorageItem
	// manufacturers and hardwareModels hold values that are replaced,
	// never changed in place.
	manufacturers  map[domain.ManufacturerID]domain.Manufacturer
	hardwareModels map[domain.HardwareModelID]domain.HardwareModel
	// assetTagCounters maps a lower-case prefix to its counter.
	assetTagCounters map[string]int64
	users            map[domain.UserID]domain.User
	sessions         map[string]domain.Session
	apiKeys          map[domain.APIKeyID]domain.APIKey
	// grants hold values that are replaced, never changed in place.
	grants map[domain.UserID]domain.Grant
	// owners maps a service account to the person who created it.
	owners map[domain.UserID]domain.UserID
	audit  []domain.AuditEntry
	// pushSubscriptions is keyed by endpoint; values are replaced, never
	// changed in place.
	pushSubscriptions map[string]domain.PushSubscription
}

// NewStore returns an empty Store.
func NewStore() *Store {
	return &Store{data: data{
		projects:          map[domain.ProjectID]domain.Project{},
		nextNumber:        map[domain.ProjectID]int64{},
		projectMembers:    map[memberKey]domain.ProjectMember{},
		issues:            map[domain.IssueID]domain.Issue{},
		tags:              map[domain.TagID]domain.Tag{},
		comments:          map[domain.CommentID]domain.Comment{},
		attachments:       map[domain.AttachmentID]storedAttachment{},
		storages:          map[domain.StorageID]domain.Storage{},
		storageMembers:    map[storageMemberKey]domain.StorageMember{},
		itemTypes:         map[domain.ItemTypeID]domain.ItemType{},
		storageItems:      map[domain.StorageItemID]domain.StorageItem{},
		manufacturers:     map[domain.ManufacturerID]domain.Manufacturer{},
		hardwareModels:    map[domain.HardwareModelID]domain.HardwareModel{},
		assetTagCounters:  map[string]int64{},
		users:             map[domain.UserID]domain.User{},
		sessions:          map[string]domain.Session{},
		apiKeys:           map[domain.APIKeyID]domain.APIKey{},
		grants:            map[domain.UserID]domain.Grant{},
		owners:            map[domain.UserID]domain.UserID{},
		pushSubscriptions: map[string]domain.PushSubscription{},
	}}
}

type txKey struct{}

// WithinTx runs fn atomically; see port.TxManager. Nested calls join the
// outer transaction.
func (s *Store) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if ctx.Value(txKey{}) != nil {
		return fn(ctx)
	}

	s.txMu.Lock()
	defer s.txMu.Unlock()

	s.mu.RLock()
	snapshot := s.data.clone()
	s.mu.RUnlock()

	if err := fn(context.WithValue(ctx, txKey{}, true)); err != nil {
		s.mu.Lock()
		s.data = snapshot
		s.mu.Unlock()

		return err
	}

	return nil
}

func (d data) clone() data {
	issues := make(map[domain.IssueID]domain.Issue, len(d.issues))
	for id, i := range d.issues {
		issues[id] = cloneIssue(i)
	}

	return data{
		projects:          maps.Clone(d.projects),
		nextNumber:        maps.Clone(d.nextNumber),
		projectMembers:    maps.Clone(d.projectMembers),
		issues:            issues,
		tags:              maps.Clone(d.tags),
		comments:          maps.Clone(d.comments),
		attachments:       maps.Clone(d.attachments),
		storages:          maps.Clone(d.storages),
		storageMembers:    maps.Clone(d.storageMembers),
		itemTypes:         maps.Clone(d.itemTypes),
		storageItems:      maps.Clone(d.storageItems),
		manufacturers:     maps.Clone(d.manufacturers),
		hardwareModels:    maps.Clone(d.hardwareModels),
		assetTagCounters:  maps.Clone(d.assetTagCounters),
		users:             maps.Clone(d.users),
		sessions:          maps.Clone(d.sessions),
		apiKeys:           maps.Clone(d.apiKeys),
		grants:            maps.Clone(d.grants),
		owners:            maps.Clone(d.owners),
		audit:             slices.Clone(d.audit),
		pushSubscriptions: maps.Clone(d.pushSubscriptions),
	}
}

// cloneIssue copies i's slices so stored issues never alias caller memory.
func cloneIssue(i domain.Issue) domain.Issue {
	i.Tags = slices.Clone(i.Tags)
	i.Assignees = slices.Clone(i.Assignees)
	i.StorageItems = slices.Clone(i.StorageItems)

	return i
}

// paginate cuts a sorted list that already starts after the cursor down to
// limit items and reports whether more items remain.
func paginate[T any](items []T, limit int) (page []T, more bool) {
	if len(items) > limit {
		return items[:limit], true
	}

	return items, false
}
