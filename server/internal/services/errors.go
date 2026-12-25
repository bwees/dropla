package services

import "github.com/bwees/gusset/apperr"

var (
	ErrInvalidCredentials = apperr.New(apperr.KindUnauthorized, "invalid_credentials", "invalid username or password")
	ErrUsernameTaken      = apperr.New(apperr.KindConflict, "username_taken", "username already taken")
	ErrSetupComplete      = apperr.New(apperr.KindConflict, "setup_complete", "initial setup already complete")
	ErrNotFound           = apperr.ErrNotFound.With("not found")

	ErrShareNotFound = apperr.New(apperr.KindNotFound, "share_not_found", "share not found")
	ErrShareLocked   = apperr.New(apperr.KindUnauthorized, "share_locked", "this share is password protected")
	ErrShareClosed   = apperr.New(apperr.KindForbidden, "share_closed", "this share does not accept uploads")
	ErrShareExpired  = apperr.New(apperr.KindGone, "share_expired", "this share has expired")
	ErrWrongPassword = apperr.New(apperr.KindUnauthorized, "wrong_password", "incorrect password")
	ErrUploadBoxFull = apperr.New(apperr.KindForbidden, "upload_box_full", "this box is no longer accepting files")
	ErrQuotaExceeded = apperr.New(apperr.KindTooLarge, "quota_exceeded", "storage quota exceeded")
	ErrFileTooLarge  = apperr.New(apperr.KindTooLarge, "file_too_large", "file exceeds the maximum upload size")
)
