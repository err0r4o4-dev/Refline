// Package branchrule decides who may use a branch as a base, merge into it or delete it through Refline.
package branchrule

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"refline/backend/internal/apperr"
	"refline/backend/internal/database/sqlc"
)

// Action is what a rule allows on a branch.
type Action string

const (
	Base   Action = "base"
	Merge  Action = "merge"
	Delete Action = "delete"
)

// strength orders the workspace roles that can change branches. A Viewer never can.
var strength = map[string]int{"member": 1, "admin": 2, "owner": 3}

// Allowed reports whether a person with the workspace role has a right that needs the minimum role or to be named.
// The minimum "none" leaves only the named people.
func Allowed(role, minimum string, named bool) bool {
	actual, needed := strength[role], strength[minimum]
	if actual == 0 || (needed == 0 && minimum != "none") {
		return false
	}
	return named || (needed > 0 && actual >= needed)
}

var errDenied = &apperr.Denied{Code: "branch_rule_denied", Message: "A branch rule does not allow this"}

// Check refuses an action on a branch that the rules do not allow the actor. The caller has confirmed the actor's access
// to the repository. Inside the transaction that holds the workspace lock, the answer stays valid until the end of it.
func Check(ctx context.Context, q *sqlc.Queries, workspace, repository, actor uuid.UUID, branch string, action Action) error {
	right, err := q.BranchRight(ctx, sqlc.BranchRightParams{Action: string(action), RepositoryID: repository, BranchName: branch, WorkspaceID: workspace, ActorID: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !Allowed(right.Role, right.Minimum, right.Named) {
		return errDenied
	}
	return nil
}

// ValidBranchName accepts the names that GitHub accepts for an existing branch.
func ValidBranchName(name string) bool {
	if name == "" || len(name) > 255 || !utf8.ValidString(name) || name == "@" || name == "HEAD" || strings.HasPrefix(name, "-") || strings.HasPrefix(name, "refs/") || strings.Contains(name, "..") || strings.Contains(name, "@{") || strings.HasSuffix(name, ".") {
		return false
	}
	for _, char := range name {
		if char <= 32 || char == 127 || strings.ContainsRune("~^:?*[\\", char) {
			return false
		}
	}
	for _, segment := range strings.Split(name, "/") {
		if segment == "" || strings.HasPrefix(segment, ".") || strings.HasSuffix(segment, ".lock") {
			return false
		}
	}
	return true
}
