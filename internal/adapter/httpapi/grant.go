package httpapi

import (
	"context"
	"net/http"
	"strings"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

// grantResponse is the JSON representation of a grant.
type grantResponse struct {
	// AllScopes grants every scope, including ones added later.
	AllScopes bool     `json:"allScopes"`
	Scopes    []string `json:"scopes"`
	// AllProjects lets project-bound scopes reach every project.
	AllProjects bool     `json:"allProjects"`
	Projects    []string `json:"projects"`
	// AllStorages lets the storage scopes reach every storage.
	AllStorages bool `json:"allStorages"`
	// Storages are the IDs of the storages whose subtrees the storage
	// scopes reach.
	Storages []string `json:"storages"`
}

func toGrantResponse(g domain.Grant) grantResponse {
	resp := grantResponse{
		AllScopes: g.AllScopes, Scopes: []string{}, AllProjects: g.AllProjects, Projects: []string{},
		AllStorages: g.AllStorages, Storages: []string{},
	}

	for _, id := range g.Storages {
		resp.Storages = append(resp.Storages, id.String())
	}

	for _, s := range g.Scopes {
		resp.Scopes = append(resp.Scopes, string(s))
	}

	for _, p := range g.Projects {
		resp.Projects = append(resp.Projects, string(p))
	}

	return resp
}

// grantRequest is the JSON body that sets a grant. Scopes, Projects and
// Storages are ignored when AllScopes, AllProjects respectively AllStorages
// is true. A missing allStorages means true, so clients that predate
// storage limits keep granting every storage.
type grantRequest struct {
	AllScopes   bool     `json:"allScopes"`
	Scopes      []string `json:"scopes"`
	AllProjects bool     `json:"allProjects"`
	Projects    []string `json:"projects"`
	AllStorages *bool    `json:"allStorages"`
	Storages    []string `json:"storages"`
}

func (g grantRequest) toGrant() (domain.Grant, error) {
	return domain.NewGrant(domain.GrantParams{
		AllScopes: g.AllScopes, Scopes: g.Scopes, AllProjects: g.AllProjects, Projects: g.Projects,
		AllStorages: g.AllStorages == nil || *g.AllStorages, Storages: g.Storages,
	})
}

type grantKey struct{}

// withGrant returns r carrying what the caller may do.
func withGrant(r *http.Request, g domain.Grant) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), grantKey{}, g))
}

// grantOf returns what the caller of r may do. Requests that did not pass
// through authed get nothing.
func grantOf(r *http.Request) domain.Grant {
	g, _ := r.Context().Value(grantKey{}).(domain.Grant)

	return g
}

// scoped is like authed but also requires every one of scopes. When the
// route has a {key} project path value, the caller must also reach that
// project; otherwise it is answered as not found, so callers do not learn
// which projects exist. People hold every scope, but in each project only
// what their role there allows (else 403 project_role_required).
func (h *Handler) scoped(next func(http.ResponseWriter, *http.Request, domain.User), scopes ...domain.Scope) http.Handler {
	return h.authed(func(w http.ResponseWriter, r *http.Request, user domain.User) {
		g := grantOf(r)

		var missing []string

		for _, s := range scopes {
			if !g.Allows(s) {
				missing = append(missing, string(s))
			}
		}

		if len(missing) > 0 {
			w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_scope", scope="`+strings.Join(missing, " ")+`"`)
			h.writeDomainError(w, r, domain.ErrInsufficientScope)

			return
		}

		if key := r.PathValue("key"); key != "" {
			project := domain.NormalizeProjectKey(key)

			if !g.AllowsProject(project) {
				h.writeDomainError(w, r, domain.ErrProjectNotFound)
				return
			}

			for _, s := range scopes {
				if !g.RoleAllows(s, project) {
					h.writeDomainError(w, r, domain.ErrProjectRoleRequired)
					return
				}
			}
		}

		next(w, r, user)
	})
}
