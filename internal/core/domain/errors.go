package domain

import (
	"errors"
	"maps"
	"slices"
	"strings"
)

// Error kinds. Every error produced by the core wraps exactly one of these, so
// adapters can classify failures with errors.Is.
var (
	// ErrNotFound means the requested entity does not exist.
	ErrNotFound = errors.New("not found")
	// ErrInvalid means input violates a validation rule.
	ErrInvalid = errors.New("invalid input")
	// ErrConflict means the change clashes with existing state (e.g. a duplicate name).
	ErrConflict = errors.New("conflict")
	// ErrIssueArchived means an archived issue was asked to change more than its status.
	ErrIssueArchived = errors.New("issue is archived")
	// ErrUnauthenticated means no valid session was presented.
	ErrUnauthenticated = errors.New("unauthenticated")
	// ErrForbidden means the caller may not perform the change (e.g. edit someone else's comment).
	ErrForbidden = errors.New("forbidden")
)

// validationFailedMessage is the message of every validation error.
const validationFailedMessage = "validation failed"

// Stable error codes. Clients (e.g. the SPA's translations) key off these.
const (
	CodeValidationFailed = "validation_failed"
	CodeProjectNotFound  = "project_not_found"
	CodeIssueNotFound    = "issue_not_found"
	CodeTagNotFound      = "tag_not_found"
	CodeUserNotFound     = "user_not_found"
	CodeCommentNotFound  = "comment_not_found"
	// CodeProjectMemberNotFound is used by repositories only; removing a
	// non-member succeeds.
	CodeProjectMemberNotFound = "project_member_not_found"
	CodeProjectKeyTaken       = "project_key_taken"
	CodeProjectNameTaken      = "project_name_taken"
	CodeTagNameTaken          = "tag_name_taken"
	CodeIssueArchived         = "issue_archived"
	CodeUnauthenticated       = "unauthenticated"
	CodeLoginFailed           = "login_failed"
	CodeNotCommentAuthor      = "not_comment_author"

	CodeAttachmentNotFound    = "attachment_not_found"
	CodeNotAttachmentUploader = "not_attachment_uploader"

	CodeStorageNotFound  = "storage_not_found"
	CodeStorageNameTaken = "storage_name_taken"
	CodeStorageCycle     = "storage_cycle"
	// CodeStorageMemberNotFound is used by repositories only; removing a
	// non-member succeeds.
	CodeStorageMemberNotFound = "storage_member_not_found"

	CodeStorageItemNotFound   = "storage_item_not_found"
	CodeStorageItemDeleted    = "storage_item_deleted"
	CodeStorageItemNotDeleted = "storage_item_not_deleted"
	CodeAssetTagTaken         = "asset_tag_taken"

	CodeItemTypeNotFound   = "item_type_not_found"
	CodeItemTypeDeleted    = "item_type_deleted"
	CodeItemTypeNotDeleted = "item_type_not_deleted"
	CodeItemTypeNameTaken  = "item_type_name_taken"
	CodeItemTypeCycle      = "item_type_cycle"

	CodeManufacturerNotFound   = "manufacturer_not_found"
	CodeManufacturerDeleted    = "manufacturer_deleted"
	CodeManufacturerNotDeleted = "manufacturer_not_deleted"
	CodeManufacturerNameTaken  = "manufacturer_name_taken"

	CodeHardwareModelNotFound   = "hardware_model_not_found"
	CodeHardwareModelDeleted    = "hardware_model_deleted"
	CodeHardwareModelNotDeleted = "hardware_model_not_deleted"
	CodeHardwareModelNameTaken  = "hardware_model_name_taken"

	CodeServiceAccountNotFound  = "service_account_not_found"
	CodeServiceAccountNameTaken = "service_account_name_taken"
	CodeServiceAccountOwner     = "service_account_owner_required"
	CodeUserIdentityTaken       = "user_identity_taken"
	CodeAPIKeyNotFound          = "api_key_not_found" //nolint:gosec // an error code, not a credential
	CodeInvalidAPIKey           = "invalid_api_key"
	CodeSessionRequired         = "session_required"
	CodeAdminRequired           = "admin_required"
	CodeInsufficientScope       = "insufficient_scope"
	CodeProjectRoleRequired     = "project_role_required"
	CodeStorageRoleRequired     = "storage_role_required"
	CodePushDisabled            = "push_disabled"
)

// Stable per-field validation codes, used in Error.Fields.
const (
	FieldRequired   = "required"
	FieldTooLong    = "too_long"
	FieldInvalid    = "invalid"
	FieldUnknown    = "unknown"
	FieldOutOfRange = "out_of_range"
	FieldImmutable  = "immutable"
	// FieldOutOfOrder marks a date before one that must come first.
	FieldOutOfOrder = "out_of_order"
	// FieldTooFew marks a module kind an item has fewer instances of than
	// its type requires (field "modules.<kind>").
	FieldTooFew = "too_few"
)

// Error is a classified domain error with a stable machine-readable code.
type Error struct {
	kind error
	// Code is a stable identifier such as "issue_archived".
	Code string
	// Message is a human-readable English description.
	Message string
	// Fields maps an input field name to a Field* code. Set only for
	// validation errors.
	Fields map[string]string
}

func (e *Error) Error() string {
	if len(e.Fields) == 0 {
		return e.Message
	}

	parts := make([]string, 0, len(e.Fields))
	for _, k := range slices.Sorted(maps.Keys(e.Fields)) {
		parts = append(parts, k+": "+e.Fields[k])
	}

	return e.Message + " (" + strings.Join(parts, ", ") + ")"
}

// Unwrap returns the error kind (ErrNotFound, ErrInvalid, ...).
func (e *Error) Unwrap() error { return e.kind }

// Predefined errors. Compare with errors.Is; they also match their kind.
var (
	ErrProjectNotFound       = &Error{kind: ErrNotFound, Code: CodeProjectNotFound, Message: "project not found"}
	ErrIssueNotFound         = &Error{kind: ErrNotFound, Code: CodeIssueNotFound, Message: "issue not found"}
	ErrTagNotFound           = &Error{kind: ErrNotFound, Code: CodeTagNotFound, Message: "tag not found"}
	ErrUserNotFound          = &Error{kind: ErrNotFound, Code: CodeUserNotFound, Message: "user not found"}
	ErrCommentNotFound       = &Error{kind: ErrNotFound, Code: CodeCommentNotFound, Message: "comment not found"}
	ErrProjectMemberNotFound = &Error{kind: ErrNotFound, Code: CodeProjectMemberNotFound, Message: "project member not found"}
	ErrProjectKeyTaken       = &Error{kind: ErrConflict, Code: CodeProjectKeyTaken, Message: "project key is already taken"}
	ErrProjectNameTaken      = &Error{kind: ErrConflict, Code: CodeProjectNameTaken, Message: "project name is already taken"}
	ErrTagNameTaken          = &Error{kind: ErrConflict, Code: CodeTagNameTaken, Message: "tag name is already taken"}
	ErrArchived              = &Error{kind: ErrIssueArchived, Code: CodeIssueArchived, Message: "archived issues can only change their status"}
	ErrNoSession             = &Error{kind: ErrUnauthenticated, Code: CodeUnauthenticated, Message: "authentication required"}
	ErrLoginFailed           = &Error{kind: ErrUnauthenticated, Code: CodeLoginFailed, Message: "sign-in failed"}
	ErrNotCommentAuthor      = &Error{kind: ErrForbidden, Code: CodeNotCommentAuthor, Message: "only the author can change a comment"}

	ErrAttachmentNotFound    = &Error{kind: ErrNotFound, Code: CodeAttachmentNotFound, Message: "attachment not found"}
	ErrNotAttachmentUploader = &Error{kind: ErrForbidden, Code: CodeNotAttachmentUploader, Message: "only the uploader can delete an attachment"}

	ErrStorageNotFound  = &Error{kind: ErrNotFound, Code: CodeStorageNotFound, Message: "storage not found"}
	ErrStorageNameTaken = &Error{kind: ErrConflict, Code: CodeStorageNameTaken, Message: "a storage with this name already exists here"}
	ErrStorageCycle     = &Error{kind: ErrConflict, Code: CodeStorageCycle, Message: "a storage cannot be moved into its own subtree"}

	ErrStorageMemberNotFound = &Error{kind: ErrNotFound, Code: CodeStorageMemberNotFound, Message: "storage member not found"}
	// ErrStorageParentNotFound is a validation error: the requested parent
	// storage does not exist.
	ErrStorageParentNotFound = &Error{
		kind: ErrInvalid, Code: CodeValidationFailed, Message: validationFailedMessage,
		Fields: map[string]string{"parentId": FieldInvalid},
	}

	ErrStorageItemNotFound = &Error{kind: ErrNotFound, Code: CodeStorageItemNotFound, Message: "storage item not found"}
	ErrStorageItemDeleted  = &Error{
		kind: ErrConflict, Code: CodeStorageItemDeleted, Message: "the storage item is deleted; restore it first",
	}
	ErrStorageItemNotDeleted = &Error{kind: ErrConflict, Code: CodeStorageItemNotDeleted, Message: "the storage item is not deleted"}
	// ErrStorageItemStorageNotFound is a validation error: the storage an
	// item should be kept in does not exist.
	ErrStorageItemStorageNotFound = &Error{
		kind: ErrInvalid, Code: CodeValidationFailed, Message: validationFailedMessage,
		Fields: map[string]string{"storageId": FieldInvalid},
	}

	ErrAssetTagTaken = &Error{kind: ErrConflict, Code: CodeAssetTagTaken, Message: "the asset tag is already taken"}
	// ErrStorageItemTypeNotFound is a validation error: the type an item
	// should have does not exist.
	ErrStorageItemTypeNotFound = &Error{
		kind: ErrInvalid, Code: CodeValidationFailed, Message: validationFailedMessage,
		Fields: map[string]string{"typeId": FieldInvalid},
	}
	// ErrStorageItemResponsibleInvalid is a validation error: the
	// responsible user does not exist or is a service account.
	ErrStorageItemResponsibleInvalid = &Error{
		kind: ErrInvalid, Code: CodeValidationFailed, Message: validationFailedMessage,
		Fields: map[string]string{"personResponsibleId": FieldInvalid},
	}

	ErrItemTypeNotFound   = &Error{kind: ErrNotFound, Code: CodeItemTypeNotFound, Message: "item type not found"}
	ErrItemTypeDeleted    = &Error{kind: ErrConflict, Code: CodeItemTypeDeleted, Message: "the item type is deleted"}
	ErrItemTypeNotDeleted = &Error{kind: ErrConflict, Code: CodeItemTypeNotDeleted, Message: "the item type is not deleted"}
	ErrItemTypeNameTaken  = &Error{kind: ErrConflict, Code: CodeItemTypeNameTaken, Message: "an item type with this name already exists here"}
	ErrItemTypeCycle      = &Error{kind: ErrConflict, Code: CodeItemTypeCycle, Message: "an item type cannot be moved into its own subtree"}
	// ErrItemTypeParentNotFound is a validation error: the requested parent
	// type does not exist.
	ErrItemTypeParentNotFound = &Error{
		kind: ErrInvalid, Code: CodeValidationFailed, Message: validationFailedMessage,
		Fields: map[string]string{"parentId": FieldInvalid},
	}

	ErrManufacturerNotFound   = &Error{kind: ErrNotFound, Code: CodeManufacturerNotFound, Message: "manufacturer not found"}
	ErrManufacturerDeleted    = &Error{kind: ErrConflict, Code: CodeManufacturerDeleted, Message: "the manufacturer is deleted"}
	ErrManufacturerNotDeleted = &Error{kind: ErrConflict, Code: CodeManufacturerNotDeleted, Message: "the manufacturer is not deleted"}
	ErrManufacturerNameTaken  = &Error{kind: ErrConflict, Code: CodeManufacturerNameTaken, Message: "a manufacturer with this name already exists"}

	ErrHardwareModelNotFound   = &Error{kind: ErrNotFound, Code: CodeHardwareModelNotFound, Message: "hardware model not found"}
	ErrHardwareModelDeleted    = &Error{kind: ErrConflict, Code: CodeHardwareModelDeleted, Message: "the hardware model is deleted"}
	ErrHardwareModelNotDeleted = &Error{kind: ErrConflict, Code: CodeHardwareModelNotDeleted, Message: "the hardware model is not deleted"}
	ErrHardwareModelNameTaken  = &Error{
		kind: ErrConflict, Code: CodeHardwareModelNameTaken, Message: "this manufacturer already has a model with this name",
	}

	ErrServiceAccountNotFound  = &Error{kind: ErrNotFound, Code: CodeServiceAccountNotFound, Message: "service account not found"}
	ErrServiceAccountNameTaken = &Error{kind: ErrConflict, Code: CodeServiceAccountNameTaken, Message: "service account name is already taken"}
	// ErrServiceAccountOwnerRequired means only the person who created a
	// service account (or an admin) may change its grant and keys.
	ErrServiceAccountOwnerRequired = &Error{
		kind: ErrForbidden, Code: CodeServiceAccountOwner,
		Message: "only the creator of this service account or an administrator can manage it",
	}
	// ErrUserIdentityTaken is returned by user repositories when another
	// user already has the same issuer and subject.
	ErrUserIdentityTaken = &Error{kind: ErrConflict, Code: CodeUserIdentityTaken, Message: "user identity is already taken"}
	ErrAPIKeyNotFound    = &Error{kind: ErrNotFound, Code: CodeAPIKeyNotFound, Message: "api key not found"}
	ErrInvalidAPIKey     = &Error{kind: ErrUnauthenticated, Code: CodeInvalidAPIKey, Message: "invalid, expired or revoked api key"}
	ErrSessionRequired   = &Error{kind: ErrForbidden, Code: CodeSessionRequired, Message: "this action requires a signed-in person, not an api key"}
	ErrAdminRequired     = &Error{kind: ErrForbidden, Code: CodeAdminRequired, Message: "this action requires an administrator"}
	// ErrInsufficientScope means an API key lacks the scope an action needs.
	ErrInsufficientScope = &Error{kind: ErrForbidden, Code: CodeInsufficientScope, Message: "the api key is not granted this action"}
	// ErrProjectRoleRequired means a person's role in a project does not
	// allow an action (e.g. a viewer editing an issue).
	ErrProjectRoleRequired = &Error{
		kind: ErrForbidden, Code: CodeProjectRoleRequired, Message: "your role in this project does not allow this action",
	}
	// ErrStorageRoleRequired means a person's role in a storage does not
	// allow an action (e.g. a viewer adding an item).
	ErrStorageRoleRequired = &Error{
		kind: ErrForbidden, Code: CodeStorageRoleRequired, Message: "your role in this storage does not allow this action",
	}
	ErrPushDisabled = &Error{kind: ErrConflict, Code: CodePushDisabled, Message: "push notifications are not configured on this server"}
)

// NewValidationError returns an ErrInvalid error for the given field codes.
func NewValidationError(fields map[string]string) error {
	return &Error{kind: ErrInvalid, Code: CodeValidationFailed, Message: validationFailedMessage, Fields: fields}
}

// fieldErrors collects validation failures; the first code per field wins.
type fieldErrors map[string]string

func (f fieldErrors) add(field, code string) {
	if _, ok := f[field]; !ok {
		f[field] = code
	}
}

func (f fieldErrors) err() error {
	if len(f) == 0 {
		return nil
	}

	return NewValidationError(f)
}
