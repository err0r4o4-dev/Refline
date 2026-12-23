package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Timeout bounds request work, including the wait for a database connection.
func Timeout(limit time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), limit)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// LogFailure records a fixed error class. Error text can contain credentials or user data and is never logged.
func LogFailure(logger *slog.Logger, w http.ResponseWriter, operation string, err error) {
	logger.Error("request failed", "request_id", w.Header().Get("X-Request-ID"), "operation", operation, "error_class", ErrorClass(err))
}

// ErrorClass names an error without its text.
func ErrorClass(err error) string {
	var safe interface{ SafeCode() string }
	var pgErr *pgconn.PgError
	var connectErr *pgconn.ConnectError
	switch {
	case errors.As(err, &safe):
		return safe.SafeCode()
	case errors.As(err, &pgErr):
		return "sqlstate_" + pgErr.Code
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.As(err, &connectErr):
		return "database_connect"
	default:
		return "unexpected"
	}
}

func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func Error(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, map[string]string{"code": code, "message": message, "request_id": w.Header().Get("X-Request-ID")})
}

func DecodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	return DecodeJSONLimit(w, r, target, 16*1024)
}

func DecodeJSONLimit(w http.ResponseWriter, r *http.Request, target any, limit int64) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return errors.New("invalid content type")
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return errors.New("invalid JSON")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("invalid JSON")
	}
	return nil
}
