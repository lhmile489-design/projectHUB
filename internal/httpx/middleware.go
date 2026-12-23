package httpx

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"projecthub/internal/domain"
)

// MaxBodyBytes is the request body limit from API.md and the technical design.
const MaxBodyBytes = 1 << 20

// Middleware wraps an HTTP handler.
type Middleware func(http.Handler) http.Handler

// Chain applies middleware in the given order: the first is outermost.
func Chain(handler http.Handler, middleware ...Middleware) http.Handler {
	for i := len(middleware) - 1; i >= 0; i-- {
		handler = middleware[i](handler)
	}
	return handler
}

// Recover catches panics, logs the stack and returns a generic 500.
func Recover(log *slog.Logger) Middleware {
	if log == nil {
		log = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writer := &statusWriter{ResponseWriter: w}
			defer func() {
				value := recover()
				if value == nil {
					return
				}
				traceID := TraceIDFromContext(r.Context())
				if traceID == "" {
					traceID = writer.Header().Get("X-Trace-Id")
				}
				log.Error("panic recovered",
					"panic", value,
					"stack", string(debug.Stack()),
					"traceId", traceID,
					"method", r.Method,
					"path", r.URL.Path,
				)
				if !writer.wroteHeader {
					WriteError(writer, r, &Error{
						Status:  http.StatusInternalServerError,
						Code:    "INTERNAL_ERROR",
						Message: "保存失败，请稍后重试",
					})
				}
			}()
			next.ServeHTTP(writer, r)
		})
	}
}

// TraceID assigns a trace id to the request and response.
func TraceID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		traceID := newTraceID()
		w.Header().Set("X-Trace-Id", traceID)
		ctx := context.WithValue(r.Context(), traceIDKey{}, traceID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// SecurityHeaders sets the baseline response headers from the technical design.
// publicHTTPS adds HSTS for deployments that users reach over https.
func SecurityHeaders(publicHTTPS bool) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Referrer-Policy", "same-origin")
			if publicHTTPS {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// BodyLimit rejects oversized bodies and wraps unknown-length bodies with a
// hard limit for handlers that read them.
func BodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > MaxBodyBytes {
			WriteError(w, r, &Error{
				Status:  http.StatusRequestEntityTooLarge,
				Code:    "PAYLOAD_TOO_LARGE",
				Message: "请求内容过大",
			})
			return
		}
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
		}
		next.ServeHTTP(w, r)
	})
}

// OriginCheck rejects cross-origin state-changing requests. A missing Origin
// falls back to the Referer's origin; if both are absent, the request is
// rejected. GET, HEAD and OPTIONS are not checked.
//
// publicOrigin is the canonical address users type when a reverse proxy
// terminates TLS; the service itself only sees plain HTTP there, so it compares
// against that fixed value and ignores any forwarded headers. When empty (LAN
// mode) the origin must match the request's own scheme and Host.
func OriginCheck(publicOrigin string) Middleware {
	return func(next http.Handler) http.Handler {
		return originCheck(publicOrigin, next)
	}
}

func originCheck(publicOrigin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}

		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin == "" {
			referer := strings.TrimSpace(r.Header.Get("Referer"))
			if referer != "" {
				if parsed, err := url.Parse(referer); err == nil && parsed.Scheme != "" && parsed.Host != "" {
					origin = parsed.Scheme + "://" + parsed.Host
				}
			}
		}
		if origin == "" {
			writeOriginRejected(w, r)
			return
		}

		parsed, err := url.Parse(origin)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" || !allowedOrigin(publicOrigin, parsed, r) {
			writeOriginRejected(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeOriginRejected(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, &Error{
		Status:  http.StatusForbidden,
		Code:    "ORIGIN_REJECTED",
		Message: "跨站请求被拒绝",
	})
}

func allowedOrigin(publicOrigin string, origin *url.URL, r *http.Request) bool {
	if publicOrigin == "" {
		return sameOrigin(origin, r)
	}
	got, err := domain.CanonicalOrigin(origin.Scheme + "://" + origin.Host)
	return err == nil && got == publicOrigin
}

func sameOrigin(origin *url.URL, r *http.Request) bool {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if !strings.EqualFold(origin.Scheme, scheme) {
		return false
	}
	return strings.EqualFold(normalizeHost(origin.Host, origin.Scheme), normalizeHost(r.Host, scheme))
}

func normalizeHost(host, scheme string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	name, port, err := net.SplitHostPort(host)
	if err != nil {
		return host
	}
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		return name
	}
	return net.JoinHostPort(name, port)
}

// DataUnavailable returns 503 for API routes other than health while the
// database is unavailable.
func DataUnavailable(unavailable bool) Middleware {
	if !unavailable {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := r.URL.Path
			if (path == "/api" || strings.HasPrefix(path, "/api/")) && path != "/api/health" {
				WriteError(w, r, &Error{
					Status:  http.StatusServiceUnavailable,
					Code:    "DATA_UNAVAILABLE",
					Message: "数据不可用，请联系管理员",
				})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// SessionPlaceholder is where M1 mounts session lookup and invalidation.
func SessionPlaceholder(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

// RequestLogger writes one structured line per request.
func RequestLogger(log *slog.Logger) Middleware {
	if log == nil {
		log = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			writer := &statusWriter{ResponseWriter: w}
			next.ServeHTTP(writer, r)
			log.LogAttrs(r.Context(), slog.LevelInfo, "http request",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", writer.statusCode()),
				slog.Duration("duration", time.Since(start)),
				slog.String("traceId", TraceIDFromContext(r.Context())),
			)
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	statusCodeValue int
	wroteHeader     bool
}

func (w *statusWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.statusCodeValue = code
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func (w *statusWriter) statusCode() int {
	if w.statusCodeValue == 0 {
		return http.StatusOK
	}
	return w.statusCodeValue
}

func (w *statusWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
