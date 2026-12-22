package domain

import (
	"errors"
	"time"
)

// Sentinel errors of the local user management (SPEC-0023).
var (
	ErrEmailTaken = errors.New("email address is already in use")
	ErrLastAdmin  = errors.New("at least one active admin must remain")
	ErrSelfChange = errors.New("not allowed for your own account")
)

// User represents a local user record.
type User struct {
	ID                    UserID     `json:"id"`
	Email                 string     `json:"email"`
	DisplayName           string     `json:"display_name"`
	PasswordHash          string     `json:"-"`
	Roles                 []Role     `json:"roles"`
	IsActive              bool       `json:"is_active"`
	MustChangePassword    bool       `json:"must_change_password"`
	TempPasswordExpiresAt *time.Time `json:"-"`
	SessionVersion        int        `json:"-"`
	LastLoginAt           *time.Time `json:"last_login_at,omitempty"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

// UserStatus is the state shown in the user administration.
type UserStatus string

const (
	UserStatusActive          UserStatus = "active"
	UserStatusPasswordPending UserStatus = "password_pending"
	UserStatusInactive        UserStatus = "inactive"
)

// Status derives the administrative state of the user.
func (u User) Status() UserStatus {
	switch {
	case !u.IsActive:
		return UserStatusInactive
	case u.MustChangePassword:
		return UserStatusPasswordPending
	default:
		return UserStatusActive
	}
}

// Role returns the highest role of the user.
func (u User) Role() Role {
	return HighestRole(u.Roles)
}

// UserFilter narrows the admin user list.
type UserFilter struct {
	Query  string
	Role   Role
	Status UserStatus
	Limit  int
	Offset int
}

// ManagedUser is a user together with the number of Fact Sheets they own.
type ManagedUser struct {
	User
	OwnedComponents int
}

// PasswordUpdate describes a password change. It always ends existing sessions.
type PasswordUpdate struct {
	Hash string
	// TempExpiresAt marks a one-time password that has to be replaced after login.
	TempExpiresAt *time.Time
	RevokeTokens  bool
	Activate      bool
}

// Rank orders the roles, each role includes the ones below. Unknown roles rank 0.
func (r Role) Rank() int {
	switch r {
	case RoleViewer:
		return 1
	case RoleContributor:
		return 2
	case RoleArchitect:
		return 3
	case RoleAdmin:
		return 4
	default:
		return 0
	}
}

// HighestRole returns the role with the highest rank, or "" if there is none.
func HighestRole(roles []Role) Role {
	var best Role
	for _, r := range roles {
		if r.Rank() > best.Rank() {
			best = r
		}
	}
	return best
}
