// Package httpapi is the inbound HTTP adapter: it exposes the core's driving
// ports as a JSON API under /api, runs the browser sign-in flow under /auth
// and serves the embedded single-page app on every other path.
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"slices"

	"nilswitt.dev/issuetrax/internal/core/domain"
	"nilswitt.dev/issuetrax/internal/core/port"
	"nilswitt.dev/issuetrax/internal/version"
)

// minCookieKeyBytes is the minimum length of the cookie signing key.
const minCookieKeyBytes = 32

// Config holds the handler's dependencies and settings.
type Config struct {
	Auth     port.AuthService
	Projects port.ProjectService
	Issues   port.IssueService
	Tags     port.TagService
	Comments port.CommentService
	// Attachments stores and serves files attached to issues.
	Attachments port.AttachmentService
	// Storages manages the physical storage location tree.
	Storages port.StorageService
	// ItemTypes manages the item type tree (changes by admins only).
	ItemTypes port.ItemTypeService
	// StorageItems manages the items kept in storages.
	StorageItems port.StorageItemService
	// Manufacturers and HardwareModels manage the central list hardware
	// modules pick from.
	Manufacturers  port.ManufacturerService
	HardwareModels port.HardwareModelService
	Users          port.UserService
	// ServiceAccounts manages "bot-<name>" users and their API keys.
	ServiceAccounts port.ServiceAccountService
	// Audit reads the audit log (admins only).
	Audit port.AuditService
	// Push manages the Web Push subscriptions of browsers.
	Push port.PushService
	// Email keeps who wants notification emails.
	Email port.EmailService
	// Changes feeds /api/events, the WebSocket that tells clients what to reload.
	Changes port.ChangeFeed
	// Frontend contains the built SPA with index.html at its root.
	Frontend fs.FS
	// OpenAPISpec is the OpenAPI document (YAML) served at
	// /api/openapi.yaml. Optional: without it that path answers 404.
	OpenAPISpec []byte
	Logger      *slog.Logger
	// PublicURL is the origin browsers use, e.g. https://trax.example.com.
	// Cross-origin requests from it are trusted.
	PublicURL string
	// CookieKey signs the short-lived login-state cookie (>= 32 bytes).
	CookieKey []byte
	// InsecureCookies drops the Secure flag and __Host- prefix so cookies
	// work on http://localhost. Development only.
	InsecureCookies bool
}

// Handler routes HTTP requests to the core services and the SPA.
type Handler struct {
	auth           port.AuthService
	projects       port.ProjectService
	issues         port.IssueService
	tags           port.TagService
	comments       port.CommentService
	attachments    port.AttachmentService
	storages       port.StorageService
	itemTypes      port.ItemTypeService
	storageItems   port.StorageItemService
	manufacturers  port.ManufacturerService
	hardwareModels port.HardwareModelService
	users          port.UserService
	accounts       port.ServiceAccountService
	audit          port.AuditService
	push           port.PushService
	email          port.EmailService
	changes        port.ChangeFeed
	logger         *slog.Logger
	cookies        cookies
	openAPI        []byte
	// wsOrigins are the origins (besides the request host) allowed to
	// open WebSockets: the public URL's.
	wsOrigins []string
}

// NewHandler builds the root http.Handler.
func NewHandler(cfg Config) (http.Handler, error) {
	if len(cfg.CookieKey) < minCookieKeyBytes {
		return nil, fmt.Errorf("cookie key must be at least %d bytes", minCookieKeyBytes)
	}

	if cfg.missingDependency() {
		return nil, errors.New("all services and the logger are required")
	}

	h := &Handler{
		auth:           cfg.Auth,
		projects:       cfg.Projects,
		issues:         cfg.Issues,
		tags:           cfg.Tags,
		comments:       cfg.Comments,
		attachments:    cfg.Attachments,
		storages:       cfg.Storages,
		itemTypes:      cfg.ItemTypes,
		storageItems:   cfg.StorageItems,
		manufacturers:  cfg.Manufacturers,
		hardwareModels: cfg.HardwareModels,
		users:          cfg.Users,
		accounts:       cfg.ServiceAccounts,
		audit:          cfg.Audit,
		push:           cfg.Push,
		email:          cfg.Email,
		changes:        cfg.Changes,
		logger:         cfg.Logger,
		cookies:        cookies{secure: !cfg.InsecureCookies, key: cfg.CookieKey},
		openAPI:        cfg.OpenAPISpec,
	}

	csrf, err := crossOriginProtection(cfg.PublicURL)
	if err != nil {
		return nil, err
	}

	// crossOriginProtection has validated the URL.
	if u, err := url.Parse(cfg.PublicURL); err == nil {
		h.wsOrigins = []string{u.Scheme + "://" + u.Host}
	}

	spa, err := newSPAHandler(cfg.Frontend)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", h.healthz)
	mux.HandleFunc("GET /api/version", h.version)

	if len(h.openAPI) > 0 {
		mux.HandleFunc("GET /api/openapi.yaml", h.openAPISpec)
	}

	mux.HandleFunc("GET /auth/login", h.login)
	mux.HandleFunc("GET /auth/callback", h.callback)
	mux.HandleFunc("POST /auth/logout", h.logout)
	mux.HandleFunc("/auth/", notFound)

	// Everything else under /api requires a session or an API key. API
	// keys need the scopes named per route (and access to the {key}
	// project), people a role in the {key} project that allows those
	// scopes; storage roles are checked by the storage services; service accounts are managed by people only, and the audit
	// log is read by admins (checked by the audit service).
	mux.Handle("GET /api/me", h.authed(h.me))
	mux.Handle("GET /api/users", h.scoped(h.listUsers, domain.ScopeUsersRead))
	mux.Handle("GET /api/service-accounts", h.sessionOnly(h.listServiceAccounts))
	mux.Handle("POST /api/service-accounts", h.sessionOnly(h.createServiceAccount))
	mux.Handle("PUT /api/service-accounts/{id}/grant", h.sessionOnly(h.setServiceAccountGrant))
	mux.Handle("GET /api/service-accounts/{id}/keys", h.sessionOnly(h.listAPIKeys))
	mux.Handle("POST /api/service-accounts/{id}/keys", h.sessionOnly(h.createAPIKey))
	mux.Handle("DELETE /api/service-accounts/{id}/keys/{keyId}", h.sessionOnly(h.revokeAPIKey))
	mux.Handle("GET /api/audit-log", h.sessionOnly(h.listAuditLog))
	mux.Handle("GET /api/events", h.authed(h.events))
	mux.Handle("GET /api/push", h.authed(h.pushSettings))
	mux.Handle("POST /api/push/subscriptions", h.sessionOnly(h.subscribePush))
	mux.Handle("DELETE /api/push/subscriptions", h.sessionOnly(h.unsubscribePush))
	mux.Handle("GET /api/me/email-notifications", h.sessionOnly(h.emailSettings))
	mux.Handle("PUT /api/me/email-notifications", h.sessionOnly(h.setEmailSettings))
	mux.Handle("GET /api/projects", h.scoped(h.listProjects, domain.ScopeProjectsRead))
	mux.Handle("POST /api/projects", h.scoped(h.createProject, domain.ScopeProjectsWrite))
	mux.Handle("GET /api/projects/{key}", h.scoped(h.getProject, domain.ScopeProjectsRead))
	mux.Handle("PATCH /api/projects/{key}", h.scoped(h.updateProject, domain.ScopeProjectsWrite))
	mux.Handle("GET /api/projects/{key}/members", h.scoped(h.listProjectMembers, domain.ScopeProjectsRead))
	mux.Handle("PUT /api/projects/{key}/members/{userId}", h.scoped(h.setProjectMember, domain.ScopeProjectsWrite))
	mux.Handle("DELETE /api/projects/{key}/members/{userId}", h.scoped(h.removeProjectMember, domain.ScopeProjectsWrite))
	mux.Handle("GET /api/projects/{key}/tags", h.scoped(h.listTags, domain.ScopeIssuesRead))
	mux.Handle("PATCH /api/projects/{key}/tags/{tagId}", h.scoped(h.updateTag, domain.ScopeProjectsWrite))
	mux.Handle("GET /api/projects/{key}/issues", h.scoped(h.listIssues, domain.ScopeIssuesRead))
	mux.Handle("POST /api/projects/{key}/issues", h.scoped(h.createIssue, domain.ScopeIssuesWrite))
	mux.Handle("GET /api/projects/{key}/issues/{number}", h.scoped(h.getIssue, domain.ScopeIssuesRead))
	mux.Handle("PATCH /api/projects/{key}/issues/{number}", h.scoped(h.updateIssue, domain.ScopeIssuesWrite))
	mux.Handle("GET /api/projects/{key}/issues/{number}/comments", h.scoped(h.listComments, domain.ScopeIssuesRead))
	mux.Handle("POST /api/projects/{key}/issues/{number}/comments", h.scoped(h.createComment, domain.ScopeCommentsWrite))
	mux.Handle("PATCH /api/projects/{key}/issues/{number}/comments/{commentId}", h.scoped(h.updateComment, domain.ScopeCommentsWrite))
	mux.Handle("DELETE /api/projects/{key}/issues/{number}/comments/{commentId}", h.scoped(h.deleteComment, domain.ScopeCommentsWrite))
	mux.Handle("GET /api/projects/{key}/issues/{number}/attachments", h.scoped(h.listAttachments, domain.ScopeIssuesRead))
	mux.Handle("POST /api/projects/{key}/issues/{number}/attachments", h.scoped(h.uploadAttachment, domain.ScopeAttachmentsWrite))
	mux.Handle("GET /api/projects/{key}/issues/{number}/attachments/{attachmentId}", h.scoped(h.downloadAttachment, domain.ScopeIssuesRead))
	mux.Handle("DELETE /api/projects/{key}/issues/{number}/attachments/{attachmentId}", h.scoped(h.deleteAttachment, domain.ScopeAttachmentsWrite))
	h.storageRoutes(mux)
	mux.Handle("GET /api/item-types", h.scoped(h.listItemTypes, domain.ScopeCatalogRead))
	mux.Handle("POST /api/item-types", h.scoped(h.createItemType, domain.ScopeCatalogWrite))
	mux.Handle("GET /api/item-types/{id}", h.scoped(h.getItemType, domain.ScopeCatalogRead))
	mux.Handle("PATCH /api/item-types/{id}", h.scoped(h.updateItemType, domain.ScopeCatalogWrite))
	mux.Handle("DELETE /api/item-types/{id}", h.scoped(h.deleteItemType, domain.ScopeCatalogWrite))
	mux.Handle("POST /api/item-types/{id}/restore", h.scoped(h.restoreItemType, domain.ScopeCatalogWrite))
	mux.Handle("GET /api/item-types/{id}/next-asset-tag", h.scoped(h.nextAssetTag, domain.ScopeCatalogRead))
	h.catalogRoutes(mux)

	// Unknown /api paths must 404 as JSON rather than fall through to the SPA.
	mux.HandleFunc("/api/", notFound)
	mux.Handle("/", spa)

	return securityHeaders(csrf.Handler(withRequestInfo(mux)), !cfg.InsecureCookies), nil
}

// storageRoutes registers the storage and storage item routes. Storage
// roles are checked by the storage services.
func (h *Handler) storageRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/storages", h.scoped(h.listStorages, domain.ScopeStorageRead))
	mux.Handle("POST /api/storages", h.scoped(h.createStorage, domain.ScopeStorageWrite))
	mux.Handle("GET /api/storages/{id}", h.scoped(h.getStorage, domain.ScopeStorageRead))
	mux.Handle("PATCH /api/storages/{id}", h.scoped(h.updateStorage, domain.ScopeStorageWrite))
	mux.Handle("GET /api/storages/{id}/members", h.scoped(h.listStorageMembers, domain.ScopeStorageRead))
	mux.Handle("PUT /api/storages/{id}/members/{userId}", h.scoped(h.setStorageMember, domain.ScopeStorageWrite))
	mux.Handle("DELETE /api/storages/{id}/members/{userId}", h.scoped(h.removeStorageMember, domain.ScopeStorageWrite))
	mux.Handle("GET /api/storages/{id}/storage-items", h.scoped(h.listStorageItemsInStorage, domain.ScopeStorageRead))
	mux.Handle("GET /api/storage-items", h.scoped(h.searchStorageItems, domain.ScopeStorageRead))
	mux.Handle("POST /api/storage-items", h.scoped(h.createStorageItem, domain.ScopeStorageWrite))
	mux.Handle("GET /api/storage-items/{id}", h.scoped(h.getStorageItem, domain.ScopeStorageRead))
	mux.Handle("PATCH /api/storage-items/{id}", h.scoped(h.updateStorageItem, domain.ScopeStorageWrite))
	mux.Handle("DELETE /api/storage-items/{id}", h.scoped(h.deleteStorageItem, domain.ScopeStorageWrite))
	mux.Handle("POST /api/storage-items/{id}/restore", h.scoped(h.restoreStorageItem, domain.ScopeStorageWrite))
	mux.Handle("GET /api/storage-items/{id}/issues", h.scoped(h.listStorageItemIssues, domain.ScopeStorageRead, domain.ScopeIssuesRead))
}

// missingDependency reports whether a required service or the logger is nil.
func (c Config) missingDependency() bool {
	// Only interface values: a nil pointer in an any is not == nil.
	services := []any{
		c.Auth, c.Projects, c.Issues, c.Tags, c.Comments, c.Attachments, c.Storages, c.ItemTypes, c.StorageItems,
		c.Manufacturers, c.HardwareModels, c.Users, c.ServiceAccounts, c.Audit, c.Push, c.Email, c.Changes,
	}

	return c.Logger == nil || slices.Contains(services, nil)
}

// crossOriginProtection rejects cross-origin state-changing requests
// (CSRF), using Sec-Fetch-Site / Origin. The public URL is trusted so the
// app also works behind proxies that rewrite the Host header.
func crossOriginProtection(publicURL string) (*http.CrossOriginProtection, error) {
	cop := http.NewCrossOriginProtection()

	u, err := url.Parse(publicURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid public url %q", publicURL)
	}

	if err := cop.AddTrustedOrigin(u.Scheme + "://" + u.Host); err != nil {
		return nil, fmt.Errorf("trust public url: %w", err)
	}

	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusForbidden, codeCrossOrigin, "cross-origin request rejected")
	}))

	return cop, nil
}

func (h *Handler) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) version(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"version": version.Version,
		"commit":  version.Commit,
	})
}

// openAPISpec serves the API description. It is public, like /api/version:
// it documents the API but grants no access to it.
func (h *Handler) openAPISpec(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(h.openAPI)
}

func notFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, codeNotFound, "not found")
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) //nolint:errchkjson // headers are already sent; nothing useful to do on failure
}

// contentSecurityPolicy allows only same-origin scripts, styles and
// connections. Images may also come from https URLs because issue
// descriptions are Markdown and may embed them.
const contentSecurityPolicy = "default-src 'self'; img-src 'self' data: https:; style-src 'self' 'unsafe-inline'; " +
	"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

func securityHeaders(next http.Handler, hsts bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Content-Security-Policy", contentSecurityPolicy)

		if hsts {
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}

		next.ServeHTTP(w, r)
	})
}
