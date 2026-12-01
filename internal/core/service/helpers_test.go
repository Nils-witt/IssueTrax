package service_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/issuetrax/internal/adapter/storage/memory"
	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
	"nilswitt.dev/issuetrax/internal/core/service"
)

var testNow = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// testActor acts in tests that do not care who made a change.
var testActor = domain.UserID(uuid.MustParse("00000000-0000-0000-0000-0000000000ac"))

// testPerson is the person testActor identifies; tester adds them to a
// fixture.
var testPerson = domain.User{
	ID: testActor, Issuer: "iss", Subject: "tester", DisplayName: "Tester", CreatedAt: testNow, LastLoginAt: testNow,
}

// fixture wires all services to one fresh in-memory store.
type fixture struct {
	repos       service.Repositories
	projects    *service.ProjectService
	issues      *service.IssueService
	tags        *service.TagService
	comments    *service.CommentService
	attachments *service.AttachmentService
	storages    *service.StorageService
	itemTypes   *service.ItemTypeService
	items       *service.StorageItemService
	makers      *service.ManufacturerService
	models      *service.HardwareModelService
	users       *service.UserService
	// changes records every change the services announced.
	changes *changeRecorder
	// notes records every issue notification the services handed out.
	notes *notificationRecorder
}

// notificationRecorder is a port.IssueNotifier that remembers what it was told.
type notificationRecorder struct {
	mu   sync.Mutex
	seen []domain.IssueNotification
}

func (r *notificationRecorder) NotifyIssue(_ context.Context, n domain.IssueNotification) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.seen = append(r.seen, n)
}

// take returns the recorded notifications and forgets them.
func (r *notificationRecorder) take() []domain.IssueNotification {
	r.mu.Lock()
	defer r.mu.Unlock()

	seen := r.seen
	r.seen = nil

	return seen
}

// changeRecorder is a port.ChangeNotifier that remembers what it was told.
type changeRecorder struct {
	mu   sync.Mutex
	seen []domain.Change
}

func (r *changeRecorder) Notify(_ context.Context, c domain.Change) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.seen = append(r.seen, c)
}

// take returns the recorded changes and forgets them.
func (r *changeRecorder) take() []domain.Change {
	r.mu.Lock()
	defer r.mu.Unlock()

	seen := r.seen
	r.seen = nil

	return seen
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	store := memory.NewStore()
	repos := service.Repositories{
		Tx:                store,
		Projects:          memory.NewProjectRepository(store),
		ProjectMembers:    memory.NewProjectMemberRepository(store),
		Issues:            memory.NewIssueRepository(store),
		Tags:              memory.NewTagRepository(store),
		Comments:          memory.NewCommentRepository(store),
		Attachments:       memory.NewAttachmentRepository(store),
		Storages:          memory.NewStorageRepository(store),
		StorageMembers:    memory.NewStorageMemberRepository(store),
		ItemTypes:         memory.NewItemTypeRepository(store),
		Manufacturers:     memory.NewManufacturerRepository(store),
		HardwareModels:    memory.NewHardwareModelRepository(store),
		StorageItems:      memory.NewStorageItemRepository(store),
		AssetTagCounters:  memory.NewAssetTagCounterRepository(store),
		Users:             memory.NewUserRepository(store),
		Sessions:          memory.NewSessionRepository(store),
		APIKeys:           memory.NewAPIKeyRepository(store),
		Grants:            memory.NewGrantRepository(store),
		Owners:            memory.NewOwnerRepository(store),
		Audit:             memory.NewAuditRepository(store),
		PushSubscriptions: memory.NewPushSubscriptionRepository(store),
	}
	clock := service.WithClock(func() time.Time { return testNow })
	changes := &changeRecorder{}
	notify := service.WithChangeNotifier(changes)
	prefix := service.WithAssetTagPrefix("INV-")
	notes := &notificationRecorder{}
	notifyIssues := service.WithIssueNotifier(notes)

	return &fixture{
		repos:       repos,
		projects:    service.NewProjectService(repos, clock, notify),
		issues:      service.NewIssueService(repos, clock, notify, notifyIssues),
		tags:        service.NewTagService(repos, clock, notify),
		comments:    service.NewCommentService(repos, clock, notify, notifyIssues),
		attachments: service.NewAttachmentService(repos, clock, notify),
		storages:    service.NewStorageService(repos, clock, notify),
		itemTypes:   service.NewItemTypeService(repos, clock, notify, prefix),
		items:       service.NewStorageItemService(repos, clock, notify, prefix),
		makers:      service.NewManufacturerService(repos, clock, notify),
		models:      service.NewHardwareModelService(repos, clock, notify),
		users:       service.NewUserService(repos),
		changes:     changes,
		notes:       notes,
	}
}

func (f *fixture) addUser(t *testing.T, name string) domain.User {
	t.Helper()

	u, err := domain.NewUser(domain.UserID(uuid.New()), domain.Identity{Issuer: "iss", Subject: name, DisplayName: name}, testNow)
	if err != nil {
		t.Fatal(err)
	}

	if err := f.repos.Users.Create(t.Context(), u); err != nil {
		t.Fatal(err)
	}

	return u
}

// tester returns testPerson, adding them to the store on first use (project
// creators become members, so they must exist).
func (f *fixture) tester(t *testing.T) domain.User {
	t.Helper()

	if _, err := f.repos.Users.Get(t.Context(), testActor); errors.Is(err, domain.ErrUserNotFound) {
		if err := f.repos.Users.Create(t.Context(), testPerson); err != nil {
			t.Fatal(err)
		}
	}

	return testPerson
}

func (f *fixture) addProject(t *testing.T, key, name string) domain.Project {
	t.Helper()

	p, err := f.projects.Create(t.Context(), f.tester(t), port.CreateProjectInput{Key: key, Name: name})
	if err != nil {
		t.Fatalf("create project %s: %v", key, err)
	}

	return p
}

func (f *fixture) addIssue(t *testing.T, actor domain.UserID, key domain.ProjectKey, in port.CreateIssueInput) port.IssueView {
	t.Helper()

	v, err := f.issues.Create(t.Context(), actor, key, in)
	if err != nil {
		t.Fatalf("create issue %q: %v", in.Title, err)
	}

	return v
}

func firstPage(t *testing.T, limit int) domain.PageRequest {
	t.Helper()

	p, err := domain.NewPageRequest(limit, "")
	if err != nil {
		t.Fatal(err)
	}

	return p
}

// wantCode fails unless err is a domain error with code.
func wantCode(t *testing.T, err error, code string) {
	t.Helper()

	de, ok := errors.AsType[*domain.Error](err)
	if !ok || de.Code != code {
		t.Fatalf("error = %v, want code %q", err, code)
	}
}

// wantField fails unless err is a validation error flagging field with code.
func wantField(t *testing.T, err error, field, code string) {
	t.Helper()

	wantCode(t, err, domain.CodeValidationFailed)

	de, _ := errors.AsType[*domain.Error](err)
	if de.Fields[field] != code {
		t.Fatalf("fields = %v, want %s: %s", de.Fields, field, code)
	}
}
