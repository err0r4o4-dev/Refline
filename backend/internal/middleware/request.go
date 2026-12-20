package middleware

import (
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
