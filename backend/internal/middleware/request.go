package middleware

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

var errInvalidParameter = errors.New("invalid request parameter")

// ParseID accepts only canonical UUID v7 text.
func ParseID(value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil || id.Version() != 7 || id.String() != value {
		return uuid.Nil, errInvalidParameter
	}
	return id, nil
}

// PageLimit reads the bounded limit parameter.
func PageLimit(r *http.Request) (int, error) {
	query := r.URL.Query()
	if !query.Has("limit") {
		return 30, nil
	}
	limit, err := strconv.Atoi(query.Get("limit"))
	if err != nil || limit < 1 || limit > 100 {
		return 0, errInvalidParameter
	}
	return limit, nil
}

// PageParams reads the limit and a UUID v7 cursor.
func PageParams(r *http.Request) (int, pgtype.UUID, error) {
	limit, err := PageLimit(r)
	if err != nil {
		return 0, pgtype.UUID{}, err
	}
	query := r.URL.Query()
	if !query.Has("cursor") {
		return limit, pgtype.UUID{}, nil
	}
	id, err := ParseID(query.Get("cursor"))
	if err != nil {
		return 0, pgtype.UUID{}, err
	}
	return limit, pgtype.UUID{Bytes: id, Valid: true}, nil
}

// UserLimit is a process-local limit per authenticated user and minute.
type UserLimit struct {
	Max    int
	mutex  sync.Mutex
	window time.Time
	counts map[uuid.UUID]int
}

func (l *UserLimit) Allow(user uuid.UUID) bool {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if now := time.Now(); l.counts == nil || now.Sub(l.window) >= time.Minute {
		l.window = now
		l.counts = make(map[uuid.UUID]int)
	}
	if l.counts[user] >= l.Max {
		return false
	}
	l.counts[user]++
	return true
}

type userLimitsKey struct{}

type userLimits struct{ reads, writes *UserLimit }

// CountUser sets the limits of the routes behind it. Place it before the sign-in, which counts the request as soon as it
// knows the user. Later checks can call GitHub and fail, and such requests must count too.
func CountUser(reads, writes *UserLimit) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userLimitsKey{}, userLimits{reads, writes})))
		})
	}
}

// AllowUser counts a request of the signed-in user. Over the limit it answers 429 and returns false.
func AllowUser(w http.ResponseWriter, r *http.Request, user uuid.UUID) bool {
	limits, ok := r.Context().Value(userLimitsKey{}).(userLimits)
	if !ok {
		return true
	}
	limit := limits.writes
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		limit = limits.reads
	}
	if limit.Allow(user) {
		return true
	}
	Error(w, http.StatusTooManyRequests, "rate_limited", "Try again later")
	return false
}
