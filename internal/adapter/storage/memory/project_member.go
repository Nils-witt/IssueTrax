package memory

import (
	"context"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

// Compile-time check that ProjectMemberRepository satisfies the driven port.
var _ port.ProjectMemberRepository = (*ProjectMemberRepository)(nil)

// memberKey identifies a membership.
type memberKey struct {
	project domain.ProjectID
	user    domain.UserID
}

// ProjectMemberRepository implements port.ProjectMemberRepository on a Store.
type ProjectMemberRepository struct{ s *Store }

// NewProjectMemberRepository returns a ProjectMemberRepository backed by s.
func NewProjectMemberRepository(s *Store) *ProjectMemberRepository {
	return &ProjectMemberRepository{s: s}
}

// Get returns user's membership in project.
func (r *ProjectMemberRepository) Get(_ context.Context, project domain.ProjectID, user domain.UserID) (domain.ProjectMember, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()

	m, ok := r.s.data.projectMembers[memberKey{project, user}]
	if !ok {
		return domain.ProjectMember{}, domain.ErrProjectMemberNotFound
	}

	return m, nil
}

// List returns the members of project.
func (r *ProjectMemberRepository) List(_ context.Context, project domain.ProjectID) ([]domain.ProjectMember, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()

	members := []domain.ProjectMember{}

	for k, m := range r.s.data.projectMembers {
		if k.project == project {
			members = append(members, m)
		}
	}

	return members, nil
}

// Put creates or replaces a membership, keeping the original CreatedAt.
//
//nolint:dupl // StorageMemberRepository.Put is the same for storages
func (r *ProjectMemberRepository) Put(_ context.Context, m domain.ProjectMember) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()

	if _, ok := r.s.data.projects[m.Project]; !ok {
		return domain.ErrProjectNotFound
	}

	if _, ok := r.s.data.users[m.User]; !ok {
		return domain.ErrUserNotFound
	}

	k := memberKey{m.Project, m.User}
	if old, ok := r.s.data.projectMembers[k]; ok {
		m.CreatedAt = old.CreatedAt
	}

	r.s.data.projectMembers[k] = m

	return nil
}

// Delete removes a membership; unknown ones are ignored.
func (r *ProjectMemberRepository) Delete(_ context.Context, project domain.ProjectID, user domain.UserID) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()

	delete(r.s.data.projectMembers, memberKey{project, user})

	return nil
}

// EffectiveRoles returns user's role in every project they reach.
func (r *ProjectMemberRepository) EffectiveRoles(
	_ context.Context, user domain.UserID,
) (map[domain.ProjectKey]domain.ProjectRole, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()

	roles := map[domain.ProjectKey]domain.ProjectRole{}

	for id, p := range r.s.data.projects {
		role := domain.EffectiveProjectRole(p.DefaultRole, r.s.data.projectMembers[memberKey{id, user}].Role)
		if role != domain.ProjectRoleNone {
			roles[p.Key] = role
		}
	}

	return roles, nil
}
