package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

const (
	// OneTimePasswordTTL limits how long a password handed over by an admin can be used.
	OneTimePasswordTTL = 7 * 24 * time.Hour

	minPasswordLength = 12
	maxPasswordBytes  = 72 // bcrypt ignores or rejects anything beyond

	// oneTimeAlphabet has no characters that are easily confused.
	oneTimeAlphabet    = "abcdefghjkmnpqrstuvwxyz23456789"
	oneTimeGroups      = 4
	oneTimeGroupLength = 5
)

// PasswordChanger is implemented by providers that manage passwords themselves.
type PasswordChanger interface {
	ChangePassword(ctx context.Context, id domain.UserID, current, next string) (TokenPair, error)
}

// passwordStore persists passwords and logins of local users.
type passwordStore interface {
	SetUserPassword(ctx context.Context, id domain.UserID, upd domain.PasswordUpdate) (domain.User, error)
	RecordUserLogin(ctx context.Context, id domain.UserID, at time.Time) error
}

// NewOneTimePassword generates a password (about 99 bits) and the matching update for the store.
func NewOneTimePassword(now time.Time) (string, domain.PasswordUpdate, error) {
	groups := make([]string, oneTimeGroups)
	size := big.NewInt(int64(len(oneTimeAlphabet)))
	for g := range groups {
		chars := make([]byte, oneTimeGroupLength)
		for i := range chars {
			n, err := rand.Int(rand.Reader, size)
			if err != nil {
				return "", domain.PasswordUpdate{}, fmt.Errorf("generating one-time password: %w", err)
			}
			chars[i] = oneTimeAlphabet[n.Int64()]
		}
		groups[g] = string(chars)
	}
	password := strings.Join(groups, "-")
	hash, err := HashPassword(password)
	if err != nil {
		return "", domain.PasswordUpdate{}, err
	}
	expires := now.Add(OneTimePasswordTTL)
	return password, domain.PasswordUpdate{Hash: hash, TempExpiresAt: &expires}, nil
}

// ValidateNewPassword checks the length rules for passwords chosen by users.
func ValidateNewPassword(password string) error {
	if utf8.RuneCountInString(password) < minPasswordLength {
		return fmt.Errorf("%w: password must have at least %d characters", domain.ErrValidation, minPasswordLength)
	}
	if len(password) > maxPasswordBytes {
		return fmt.Errorf("%w: password must not exceed %d bytes", domain.ErrValidation, maxPasswordBytes)
	}
	return nil
}

// dummyHash keeps the login duration the same for unknown users.
var dummyHash = sync.OnceValue(func() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte("unknown-user"), bcrypt.DefaultCost)
	if err != nil {
		return nil
	}
	return hash
})

// ChangePassword replaces the user's own password, ends all sessions and returns a new one.
func (a *LocalAuthenticator) ChangePassword(ctx context.Context, id domain.UserID, current, next string) (TokenPair, error) {
	ps, ok := a.users.(passwordStore)
	if !ok {
		return TokenPair{}, errors.New("user store does not support password changes")
	}
	user, err := a.users.GetUserByID(ctx, id)
	if err != nil {
		return TokenPair{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(current)) != nil {
		return TokenPair{}, fmt.Errorf("%w: current password is wrong", domain.ErrValidation)
	}
	if err := ValidateNewPassword(next); err != nil {
		return TokenPair{}, err
	}
	if next == current {
		return TokenPair{}, fmt.Errorf("%w: new password must differ from the current one", domain.ErrValidation)
	}
	hash, err := HashPassword(next)
	if err != nil {
		return TokenPair{}, err
	}
	updated, err := ps.SetUserPassword(ctx, id, domain.PasswordUpdate{Hash: hash})
	if err != nil {
		return TokenPair{}, err
	}
	return a.issueTokens(updated)
}
