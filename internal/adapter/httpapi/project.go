package httpapi

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

type projectResponse struct {
	ID          string `json:"id"`
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// DefaultRole is the role of every signed-in person who is not a member.
	DefaultRole string `json:"defaultRole"`
	// Role is what the caller may do in the project.
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// projectResponder returns a function that renders projects for the caller
// of r, including the caller's role in each.
func projectResponder(r *http.Request) func(domain.Project) projectResponse {
	g := grantOf(r)

	return func(p domain.Project) projectResponse {
		return projectResponse{
			ID:          p.ID.String(),
			Key:         string(p.Key),
			Name:        p.Name,
			Description: p.Description,
			DefaultRole: string(p.DefaultRole),
			Role:        string(g.RoleIn(p.Key)),
			CreatedAt:   p.CreatedAt,
			UpdatedAt:   p.UpdatedAt,
		}
	}
}

type createProjectRequest struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	DefaultRole string `json:"defaultRole"`
}

type updateProjectRequest struct {
	// Key is accepted only to reject it with a clear error: keys are immutable.
	Key         *string `json:"key"`
	Name        *string `json:"name"`
	Description *string `json:"description"`
	DefaultRole *string `json:"defaultRole"`
}

type projectMemberResponse struct {
	User      userResponse `json:"user"`
	Role      string       `json:"role"`
	CreatedAt time.Time    `json:"createdAt"`
}

func toProjectMemberResponse(m port.ProjectMemberView) projectMemberResponse {
	return projectMemberResponse{User: toUserResponse(m.User), Role: string(m.Role), CreatedAt: m.CreatedAt}
}

type setProjectMemberRequest struct {
	Role string `json:"role"`
}

// GET /api/projects?limit=&cursor=.
func (h *Handler) listProjects(w http.ResponseWriter, r *http.Request, _ domain.User) {
	page, err := pageRequest(r.URL.Query())
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	projects, err := h.projects.List(r.Context(), grantOf(r).ProjectAccess(), page)
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, toPageResponse(projects, projectResponder(r)))
}

// POST /api/projects. A key limited to some projects may not create more.
func (h *Handler) createProject(w http.ResponseWriter, r *http.Request, user domain.User) {
	if !grantOf(r).MayCreateProjects() {
		h.writeDomainError(w, r, domain.ErrInsufficientScope)
		return
	}

	var req createProjectRequest
	if err := decodeJSON(w, r, &req); err != nil {
		h.writeRequestError(w, r, err)
		return
	}

	project, err := h.projects.Create(r.Context(), user, port.CreateProjectInput{
		Key: req.Key, Name: req.Name, Description: req.Description, DefaultRole: req.DefaultRole,
	})
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	// The creator's grant predates the project; as its creator a person is
	// its maintainer, a key reaching every project keeps its scopes.
	resp := projectResponder(r)(project)
	if !user.IsServiceAccount() {
		resp.Role = string(domain.ProjectRoleMaintainer)
	}

	writeJSON(w, http.StatusCreated, resp)
}

// GET /api/projects/{key}.
func (h *Handler) getProject(w http.ResponseWriter, r *http.Request, _ domain.User) {
	project, err := h.projects.Get(r.Context(), projectKey(r))
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, projectResponder(r)(project))
}

// PATCH /api/projects/{key}.
func (h *Handler) updateProject(w http.ResponseWriter, r *http.Request, user domain.User) {
	var req updateProjectRequest
	if err := decodeJSON(w, r, &req); err != nil {
		h.writeRequestError(w, r, err)
		return
	}

	if req.Key != nil {
		h.writeDomainError(w, r, domain.NewValidationError(map[string]string{"key": domain.FieldImmutable}))
		return
	}

	project, err := h.projects.Update(r.Context(), user, projectKey(r), port.UpdateProjectInput{
		Name: req.Name, Description: req.Description, DefaultRole: req.DefaultRole,
	})
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, projectResponder(r)(project))
}

// GET /api/projects/{key}/members.
func (h *Handler) listProjectMembers(w http.ResponseWriter, r *http.Request, _ domain.User) {
	members, err := h.projects.ListMembers(r.Context(), projectKey(r))
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	resp := make([]projectMemberResponse, 0, len(members))
	for _, m := range members {
		resp = append(resp, toProjectMemberResponse(m))
	}

	writeJSON(w, http.StatusOK, resp)
}

// PUT /api/projects/{key}/members/{userId}.
func (h *Handler) setProjectMember(w http.ResponseWriter, r *http.Request, user domain.User) {
	id, ok := memberID(r)
	if !ok {
		h.writeDomainError(w, r, domain.NewValidationError(map[string]string{"userId": domain.FieldInvalid}))
		return
	}

	var req setProjectMemberRequest
	if err := decodeJSON(w, r, &req); err != nil {
		h.writeRequestError(w, r, err)
		return
	}

	member, err := h.projects.SetMember(r.Context(), user, projectKey(r), id, req.Role)
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, toProjectMemberResponse(member))
}

// DELETE /api/projects/{key}/members/{userId}.
func (h *Handler) removeProjectMember(w http.ResponseWriter, r *http.Request, user domain.User) {
	id, ok := memberID(r)
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if err := h.projects.RemoveMember(r.Context(), user, projectKey(r), id); err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func memberID(r *http.Request) (domain.UserID, bool) {
	id, err := uuid.Parse(r.PathValue("userId"))

	return domain.UserID(id), err == nil
}

func projectKey(r *http.Request) domain.ProjectKey { return domain.ProjectKey(r.PathValue("key")) }
