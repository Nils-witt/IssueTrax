package httpapi

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
)

type storageResponse struct {
	ID string `json:"id"`
	// ParentID is null for a root storage.
	ParentID   *string `json:"parentId"`
	Name       string  `json:"name"`
	ChildCount int64   `json:"childCount"`
	// ItemCount counts the live items of every kind kept directly in it.
	ItemCount int64 `json:"itemCount"`
	// DefaultRole is every signed-in person's role in the storage and its
	// subtree ("none" on a child storage: it only inherits).
	DefaultRole string `json:"defaultRole"`
	// Role is what the caller may do in the storage.
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toStorageResponse(s port.StorageView) storageResponse {
	resp := storageResponse{
		ID:          s.ID.String(),
		Name:        s.Name,
		ChildCount:  s.ChildCount,
		ItemCount:   s.ItemCount,
		DefaultRole: string(s.DefaultRole),
		Role:        string(s.Role),
		CreatedAt:   s.CreatedAt,
		UpdatedAt:   s.UpdatedAt,
	}

	if s.ParentID != nil {
		parent := s.ParentID.String()
		resp.ParentID = &parent
	}

	return resp
}

type createStorageRequest struct {
	Name        string  `json:"name"`
	ParentID    *string `json:"parentId"`
	DefaultRole string  `json:"defaultRole"`
}

type updateStorageRequest struct {
	Name *string `json:"name"`
	// ParentID moves the storage when present; null makes it a root.
	ParentID    optional[string] `json:"parentId"`
	DefaultRole *string          `json:"defaultRole"`
}

type storageMemberResponse struct {
	User      userResponse `json:"user"`
	Role      string       `json:"role"`
	CreatedAt time.Time    `json:"createdAt"`
}

func toStorageMemberResponse(m port.StorageMemberView) storageMemberResponse {
	return storageMemberResponse{User: toUserResponse(m.User), Role: string(m.Role), CreatedAt: m.CreatedAt}
}

// GET /api/storages?parent=&limit=&cursor=. Without parent it lists the
// topmost storages the caller reaches.
func (h *Handler) listStorages(w http.ResponseWriter, r *http.Request, _ domain.User) {
	q := r.URL.Query()

	page, err := pageRequest(q)
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	var parent *domain.StorageID

	if q.Has("parent") {
		if parent, err = parseStorageID(q.Get("parent"), "parent"); err != nil {
			h.writeDomainError(w, r, err)
			return
		}
	}

	storages, err := h.storages.List(r.Context(), grantOf(r), parent, page)
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, toPageResponse(storages, toStorageResponse))
}

// POST /api/storages.
func (h *Handler) createStorage(w http.ResponseWriter, r *http.Request, user domain.User) {
	var req createStorageRequest
	if err := decodeJSON(w, r, &req); err != nil {
		h.writeRequestError(w, r, err)
		return
	}

	in := port.CreateStorageInput{Name: req.Name, DefaultRole: req.DefaultRole}

	if req.ParentID != nil {
		parent, err := parseStorageID(*req.ParentID, "parentId")
		if err != nil {
			h.writeDomainError(w, r, err)
			return
		}

		in.ParentID = parent
	}

	storage, err := h.storages.Create(r.Context(), user, grantOf(r), in)
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, toStorageResponse(storage))
}

// GET /api/storages/{id}.
func (h *Handler) getStorage(w http.ResponseWriter, r *http.Request, _ domain.User) {
	id, ok := storagePathID(r)
	if !ok {
		h.writeDomainError(w, r, domain.ErrStorageNotFound)
		return
	}

	storage, err := h.storages.Get(r.Context(), grantOf(r), id)
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, toStorageResponse(storage))
}

// PATCH /api/storages/{id}.
func (h *Handler) updateStorage(w http.ResponseWriter, r *http.Request, user domain.User) {
	id, ok := storagePathID(r)
	if !ok {
		h.writeDomainError(w, r, domain.ErrStorageNotFound)
		return
	}

	var req updateStorageRequest
	if err := decodeJSON(w, r, &req); err != nil {
		h.writeRequestError(w, r, err)
		return
	}

	in := port.UpdateStorageInput{Name: req.Name, DefaultRole: req.DefaultRole}

	if req.ParentID.Set {
		in.Parent = &domain.StorageParentChange{}

		if req.ParentID.Value != nil {
			parent, err := parseStorageID(*req.ParentID.Value, "parentId")
			if err != nil {
				h.writeDomainError(w, r, err)
				return
			}

			in.Parent.ID = parent
		}
	}

	storage, err := h.storages.Update(r.Context(), user, grantOf(r), id, in)
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, toStorageResponse(storage))
}

// GET /api/storages/{id}/members lists the members of the storage itself
// (not those of its ancestors).
func (h *Handler) listStorageMembers(w http.ResponseWriter, r *http.Request, _ domain.User) {
	id, ok := storagePathID(r)
	if !ok {
		h.writeDomainError(w, r, domain.ErrStorageNotFound)
		return
	}

	members, err := h.storages.ListMembers(r.Context(), grantOf(r), id)
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	resp := make([]storageMemberResponse, 0, len(members))
	for _, m := range members {
		resp = append(resp, toStorageMemberResponse(m))
	}

	writeJSON(w, http.StatusOK, resp)
}

// PUT /api/storages/{id}/members/{userId}.
func (h *Handler) setStorageMember(w http.ResponseWriter, r *http.Request, user domain.User) {
	id, ok := storagePathID(r)
	if !ok {
		h.writeDomainError(w, r, domain.ErrStorageNotFound)
		return
	}

	userID, ok := memberID(r)
	if !ok {
		h.writeDomainError(w, r, domain.NewValidationError(map[string]string{"userId": domain.FieldInvalid}))
		return
	}

	var req setProjectMemberRequest
	if err := decodeJSON(w, r, &req); err != nil {
		h.writeRequestError(w, r, err)
		return
	}

	member, err := h.storages.SetMember(r.Context(), user, grantOf(r), id, userID, req.Role)
	if err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, toStorageMemberResponse(member))
}

// DELETE /api/storages/{id}/members/{userId}.
func (h *Handler) removeStorageMember(w http.ResponseWriter, r *http.Request, user domain.User) {
	id, ok := storagePathID(r)
	if !ok {
		h.writeDomainError(w, r, domain.ErrStorageNotFound)
		return
	}

	userID, ok := memberID(r)
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if err := h.storages.RemoveMember(r.Context(), user, grantOf(r), id, userID); err != nil {
		h.writeDomainError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// parseStorageID parses a storage UUID; field names the input in the
// validation error.
func parseStorageID(raw, field string) (*domain.StorageID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, domain.NewValidationError(map[string]string{field: domain.FieldInvalid})
	}

	sid := domain.StorageID(id)

	return &sid, nil
}

func storagePathID(r *http.Request) (domain.StorageID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))

	return domain.StorageID(id), err == nil
}
