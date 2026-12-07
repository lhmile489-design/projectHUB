package domain

// API error codes from docs/API.md section 2.1.
const (
	CodeValidationFailed       = "VALIDATION_FAILED"
	CodeSessionInvalid         = "SESSION_INVALID"
	CodeLoginFailed            = "LOGIN_FAILED"
	CodeAccountLocked          = "ACCOUNT_LOCKED"
	CodeAccountDisabled        = "ACCOUNT_DISABLED"
	CodePasswordChangeRequired = "PASSWORD_CHANGE_REQUIRED"
	CodeForbidden              = "FORBIDDEN"
	CodeOriginRejected         = "ORIGIN_REJECTED"
	CodeNotFound               = "NOT_FOUND"
	CodeVersionConflict        = "VERSION_CONFLICT"
	CodeNameTaken              = "NAME_TAKEN"
	CodeNeedsConfirm           = "NEEDS_CONFIRM"
	CodeRuleViolation          = "RULE_VIOLATION"
	CodeAlreadyInitialized     = "ALREADY_INITIALIZED"
	CodeNotInitialized         = "NOT_INITIALIZED"
	CodePayloadTooLarge        = "PAYLOAD_TOO_LARGE"
	CodeInternalError          = "INTERNAL_ERROR"
	CodeBackupFailed           = "BACKUP_FAILED"
	CodeDataUnavailable        = "DATA_UNAVAILABLE"
)

// ErrorCodes lists every backend error code, matching contract/error-codes.json.
var ErrorCodes = []string{
	CodeValidationFailed,
	CodeSessionInvalid,
	CodeLoginFailed,
	CodeAccountLocked,
	CodeAccountDisabled,
	CodePasswordChangeRequired,
	CodeForbidden,
	CodeOriginRejected,
	CodeNotFound,
	CodeVersionConflict,
	CodeNameTaken,
	CodeNeedsConfirm,
	CodeRuleViolation,
	CodeAlreadyInitialized,
	CodeNotInitialized,
	CodePayloadTooLarge,
	CodeInternalError,
	CodeBackupFailed,
	CodeDataUnavailable,
}
