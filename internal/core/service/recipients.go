package service

import (
	"context"
	"fmt"
	"net/url"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

// usersWithAccess returns the users among ids who may see project: admins
// and people with a role there. Unknown users are dropped.
func usersWithAccess(ctx context.Context, repos Repositories, ids []domain.UserID, project domain.ProjectKey) ([]domain.User, error) {
	users, err := repos.Users.GetMany(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("get notification recipients: %w", err)
	}

	allowed := make([]domain.User, 0, len(users))

	for _, u := range users {
		if u.Admin {
			allowed = append(allowed, u)
			continue
		}

		roles, err := repos.ProjectMembers.EffectiveRoles(ctx, u.ID)
		if err != nil {
			return nil, fmt.Errorf("get project roles of %s: %w", u.ID, err)
		}

		if roles[project].ValidMemberRole() {
			allowed = append(allowed, u)
		}
	}

	return allowed, nil
}

// issuePath is the app path of an issue.
func issuePath(project domain.ProjectKey, number int64) string {
	return fmt.Sprintf("/p/%s/issues/%d", url.PathEscape(string(project)), number)
}
