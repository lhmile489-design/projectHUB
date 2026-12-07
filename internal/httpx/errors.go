package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Error is an HTTP error that is safe to return to the client.
type Error struct {
	Status  int
	Code    string
	Message string
	Details any
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

type traceIDKey struct{}

// TraceIDFromContext returns the trace id assigned to the request.
func TraceIDFromContext(ctx context.Context) string {
	value, _ := ctx.Value(traceIDKey{}).(string)
	return value
}

// WriteError writes an error response. Only *Error is exposed as-is; every
// other error becomes a generic 500 without leaking internal details.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var httpErr *Error
	if !errors.As(err, &httpErr) || httpErr == nil {
		httpErr = &Error{
			Status:  http.StatusInternalServerError,
			Code:    "INTERNAL_ERROR",
			Message: "保存失败，请稍后重试",
		}
	}
	if httpErr.Status < 400 || httpErr.Status > 599 {
		httpErr = &Error{
			Status:  http.StatusInternalServerError,
			Code:    "INTERNAL_ERROR",
			Message: "保存失败，请稍后重试",
		}
	}

	traceID := TraceIDFromContext(r.Context())
	if traceID == "" {
		traceID = w.Header().Get("X-Trace-Id")
	}
	if traceID == "" {
		traceID = newTraceID()
	}
	w.Header().Set("X-Trace-Id", traceID)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(httpErr.Status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Details any    `json:"details,omitempty"`
			TraceID string `json:"traceId"`
		}{
			Code:    httpErr.Code,
			Message: httpErr.Message,
			Details: httpErr.Details,
			TraceID: traceID,
		},
	})
}

func newTraceID() string {
	var bytes [8]byte
	if _, err := rand.Read(bytes[:]); err == nil {
		return hex.EncodeToString(bytes[:])
	}
	return fmt.Sprintf("%016x", time.Now().UnixNano())[:16]
}
