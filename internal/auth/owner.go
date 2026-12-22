package auth

import (
	"time"

	"github.com/Eganathan/sethu/internal/store"
)

// The owner's key belongs to no project, so it sees them all.
const (
	OwnerName   = "owner"
	OwnerScope  = "owner"
	OwnerScopes = "events.read,events.write,jobs.read,jobs.run,ops.read,owner"
	// With the second step on, a signed-in owner holds a session, and the row
	// named TwoFactorName records that it is on.
	SessionName   = "owner-session"
	TwoFactorName = "owner-2fa"
)

// RotateOwner makes a new owner key and stops every older one.
func RotateOwner(st *store.Store) (string, error) {
	plain, hash := NewAPIKey()
	if err := st.CreateKey(store.APIKey{Name: OwnerName, Scopes: OwnerScopes, KeyHash: hash}); err != nil {
		return "", err
	}
	return plain, st.RevokeOthers(OwnerName, "", hash)
}

// EndTwoFactor turns the second step off and ends every session except the
// one with keepHash ("" for none).
func EndTwoFactor(st *store.Store, keepHash string) error {
	if err := st.RevokeOthers(TwoFactorName, "", ""); err != nil {
		return err
	}
	if err := st.RevokeOthers(SessionName, "", keepHash); err != nil {
		return err
	}
	// Nothing ended is worth keeping.
	now := time.Unix(0, 0)
	if err := st.SweepSessions(TwoFactorName, now); err != nil {
		return err
	}
	return st.SweepSessions(SessionName, now)
}
