package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that ProjectService satisfies the driving port.
var _ port.ProjectService = (*ProjectService)(nil)

// ProjectService implements port.ProjectService.
type ProjectService struct {
	repos Repositories
	opts  options
}

// NewProjectService returns a ProjectService backed by repos.
func NewProjectService(repos Repositories, opts ...Option) *ProjectService {
	return &ProjectService{repos: repos, opts: newOptions(opts)}
}

// Create validates and stores a new project. A person who creates it
// becomes its maintainer.
func (s *ProjectService) Create(ctx context.Context, actor domain.User, in port.CreateProjectInput) (domain.Project, error) {
	now := s.opts.now()

	project, err := domain.NewProject(domain.NewProjectParams{
		ID:          domain.ProjectID(s.opts.newID()),
		Key:         in.Key,
		Name:        in.Name,
		Description: in.Description,
		DefaultRole: in.DefaultRole,
		Now:         now,
	})
	if err != nil {
		return domain.Project{}, err
	}

	err = s.repos.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.repos.Projects.Create(ctx, project); err != nil {
			return fmt.Errorf("create project %q: %w", project.Key, err)
		}

		changes := domain.AuditChanges{}
		changes.Initial("key", string(project.Key))
		changes.Initial("name", project.Name)
		changes.InitialText("description", project.Description)
		changes.Initial("defaultRole", string(project.DefaultRole))

		if !actor.IsServiceAccount() {
			member := domain.ProjectMember{Project: project.ID, User: actor.ID, Role: domain.ProjectRoleMaintainer, CreatedAt: now}
			if err := s.repos.ProjectMembers.Put(ctx, member); err != nil {
				return fmt.Errorf("add project creator: %w", err)
			}

			changes.Initial(memberField(actor), string(member.Role))
		}

		return record(ctx, s.repos, s.opts, projectEvent(actor.ID, domain.AuditProjectCreate, project, changes))
	})
	if err != nil {
		return domain.Project{}, err
	}

	s.opts.notify(ctx, domain.Change{Kind: domain.ChangeProject, Project: project.Key})

	return project, nil
}

// Get returns the project with key.
func (s *ProjectService) Get(ctx context.Context, key domain.ProjectKey) (domain.Project, error) {
	return projectByKey(ctx, s.repos.Projects, key)
}

// List returns one page of projects ordered by name.
func (s *ProjectService) List(
	ctx context.Context, access domain.ProjectAccess, page domain.PageRequest,
) (domain.Page[domain.Project], error) {
	projects, err := s.repos.Projects.List(ctx, access, page)
	if err != nil {
		return domain.Page[domain.Project]{}, fmt.Errorf("list projects: %w", err)
	}

	return projects, nil
}

// Update changes a project's name, description and/or default role.
func (s *ProjectService) Update(
	ctx context.Context, actor domain.User, key domain.ProjectKey, in port.UpdateProjectInput,
) (domain.Project, error) {
	if in.DefaultRole != nil && actor.IsServiceAccount() {
		return domain.Project{}, domain.ErrSessionRequired
	}

	var project domain.Project

	err := s.repos.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error

		project, err = projectByKey(ctx, s.repos.Projects, key)
		if err != nil {
			return err
		}

		before := project

		changes := domain.ProjectChanges{Name: in.Name, Description: in.Description, DefaultRole: in.DefaultRole}
		if err := project.Apply(changes, s.opts.now()); err != nil {
			return err
		}

		if err := s.repos.Projects.Update(ctx, project); err != nil {
			return fmt.Errorf("update project %q: %w", project.Key, err)
		}

		audit := domain.AuditChanges{}
		audit.Set("name", before.Name, project.Name)
		audit.Text("description", before.Description, project.Description)
		audit.Set("defaultRole", string(before.DefaultRole), string(project.DefaultRole))

		if len(audit) == 0 {
			return nil
		}

		return record(ctx, s.repos, s.opts, projectEvent(actor.ID, domain.AuditProjectUpdate, project, audit))
	})
	if err != nil {
		return domain.Project{}, err
	}

	s.opts.notify(ctx, domain.Change{Kind: domain.ChangeProject, Project: project.Key})

	return project, nil
}

// ListMembers returns the members of a project ordered by display name.
func (s *ProjectService) ListMembers(ctx context.Context, key domain.ProjectKey) ([]port.ProjectMemberView, error) {
	project, err := projectByKey(ctx, s.repos.Projects, key)
	if err != nil {
		return nil, err
	}

	members, err := s.repos.ProjectMembers.List(ctx, project.ID)
	if err != nil {
		return nil, fmt.Errorf("list members of %q: %w", project.Key, err)
	}

	views, err := withUsers(ctx, s.repos, "project members", members,
		func(m domain.ProjectMember) domain.UserID { return m.User },
		func(m domain.ProjectMember, u domain.User) port.ProjectMemberView {
			return port.ProjectMemberView{ProjectMember: m, User: u}
		})
	if err != nil {
		return nil, err
	}

	slices.SortFunc(views, func(a, b port.ProjectMemberView) int { return compareUsers(a.User, b.User) })

	return views, nil
}

// SetMember gives a person a role in a project.
func (s *ProjectService) SetMember(
	ctx context.Context, actor domain.User, key domain.ProjectKey, userID domain.UserID, role string,
) (port.ProjectMemberView, error) {
	if actor.IsServiceAccount() {
		return port.ProjectMemberView{}, domain.ErrSessionRequired
	}

	var (
		view    port.ProjectMemberView
		changed bool
	)

	err := s.repos.Tx.WithinTx(ctx, func(ctx context.Context) error {
		project, err := projectByKey(ctx, s.repos.Projects, key)
		if err != nil {
			return err
		}

		member, err := domain.NewProjectMember(project.ID, userID, role, s.opts.now())
		if err != nil {
			return err
		}

		user, err := memberUser(ctx, s.repos, userID)
		if err != nil {
			return err
		}

		before, err := s.repos.ProjectMembers.Get(ctx, project.ID, userID)

		switch {
		case err == nil:
			member.CreatedAt = before.CreatedAt
		case errors.Is(err, domain.ErrProjectMemberNotFound):
			before.Role = ""
		default:
			return fmt.Errorf("get member of %q: %w", project.Key, err)
		}

		view = port.ProjectMemberView{ProjectMember: member, User: user}

		if before.Role == member.Role {
			return nil
		}

		if err := s.repos.ProjectMembers.Put(ctx, member); err != nil {
			return fmt.Errorf("store member of %q: %w", project.Key, err)
		}

		changed = true
		changes := domain.AuditChanges{}
		changes.Set(memberField(user), string(before.Role), string(member.Role))

		return record(ctx, s.repos, s.opts, projectEvent(actor.ID, domain.AuditProjectMember, project, changes))
	})
	if err != nil {
		return port.ProjectMemberView{}, err
	}

	if changed {
		s.opts.notify(ctx, domain.Change{Kind: domain.ChangeProject, Project: domain.NormalizeProjectKey(string(key))})
	}

	return view, nil
}

// RemoveMember takes away a person's membership in a project.
func (s *ProjectService) RemoveMember(ctx context.Context, actor domain.User, key domain.ProjectKey, userID domain.UserID) error {
	if actor.IsServiceAccount() {
		return domain.ErrSessionRequired
	}

	removed := false

	err := s.repos.Tx.WithinTx(ctx, func(ctx context.Context) error {
		project, err := projectByKey(ctx, s.repos.Projects, key)
		if err != nil {
			return err
		}

		before, err := s.repos.ProjectMembers.Get(ctx, project.ID, userID)
		if errors.Is(err, domain.ErrProjectMemberNotFound) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("get member of %q: %w", project.Key, err)
		}

		if err := s.repos.ProjectMembers.Delete(ctx, project.ID, userID); err != nil {
			return fmt.Errorf("remove member of %q: %w", project.Key, err)
		}

		removed = true

		user, err := s.repos.Users.Get(ctx, userID)
		if err != nil {
			return fmt.Errorf("get member %s: %w", userID, err)
		}

		changes := domain.AuditChanges{}
		changes.Set(memberField(user), string(before.Role), "")

		return record(ctx, s.repos, s.opts, projectEvent(actor.ID, domain.AuditProjectMember, project, changes))
	})
	if err != nil {
		return err
	}

	if removed {
		s.opts.notify(ctx, domain.Change{Kind: domain.ChangeProject, Project: domain.NormalizeProjectKey(string(key))})
	}

	return nil
}

// memberUser loads the person who should become a project or storage
// member. Unknown users and service accounts (which have grants instead)
// are invalid.
func memberUser(ctx context.Context, repos Repositories, id domain.UserID) (domain.User, error) {
	user, err := repos.Users.Get(ctx, id)
	if errors.Is(err, domain.ErrUserNotFound) {
		return domain.User{}, domain.NewValidationError(map[string]string{"userId": domain.FieldUnknown})
	}

	if err != nil {
		return domain.User{}, fmt.Errorf("get user %s: %w", id, err)
	}

	if user.IsServiceAccount() {
		return domain.User{}, domain.NewValidationError(map[string]string{"userId": domain.FieldInvalid})
	}

	return user, nil
}

// compareUsers orders users by display name, ignoring case, then ID.
func compareUsers(a, b domain.User) int {
	return cmp.Or(
		cmp.Compare(strings.ToLower(a.DisplayName), strings.ToLower(b.DisplayName)),
		cmp.Compare(a.ID.String(), b.ID.String()),
	)
}

// memberField names a member's role in the audit log.
func memberField(u domain.User) string { return "member " + u.DisplayName }

func projectEvent(actor domain.UserID, action domain.AuditAction, p domain.Project, changes domain.AuditChanges) auditEvent {
	return auditEvent{
		actor: &actor, action: action, changes: changes,
		targetType: domain.AuditTargetProject, targetID: p.ID.String(), targetLabel: string(p.Key),
	}
}
